package operations

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/AndreyJVM/container-ctl/internal/monitor/docker/engine"
)

func TestGetContainerLogs_EmptyID(t *testing.T) {
	_, err := GetContainerLogs("   ", 10)
	if err == nil {
		t.Errorf("expected error for empty container ID")
	}
}

func TestGetContainerLogs_SocketAndCLI(t *testing.T) {
	origFinder := engine.DockerSocketFinder
	origFactory := engine.SocketClientFactory
	origRunner := engine.DockerCLIRunner
	defer func() {
		engine.DockerSocketFinder = origFinder
		engine.SocketClientFactory = origFactory
		engine.DockerCLIRunner = origRunner
	}()

	t.Run("socket success path with demuxing", func(t *testing.T) {
		engine.DockerSocketFinder = func() string { return "/tmp/mock.sock" }
		engine.SocketClientFactory = func(_ string) *http.Client {
			return newMockHTTPClient(func(req *http.Request) (*http.Response, error) {
				if strings.Contains(req.URL.Path, "/containers/test-c/logs") {
					return mockStringResponse(http.StatusOK, "socket log line 1\nsocket log line 2\n"), nil
				}
				return mockStringResponse(http.StatusNotFound, "not found"), nil
			})
		}

		logs, err := GetContainerLogs("test-c", 50)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(logs, "socket log line 1") {
			t.Errorf("expected socket logs, got %q", logs)
		}
	})

	t.Run("socket failure falls back to CLI success with default tail lines", func(t *testing.T) {
		engine.DockerSocketFinder = func() string { return "/tmp/mock.sock" }
		engine.SocketClientFactory = func(_ string) *http.Client {
			return newMockHTTPClient(func(_ *http.Request) (*http.Response, error) {
				return mockStringResponse(http.StatusInternalServerError, "socket error"), nil
			})
		}
		engine.DockerCLIRunner = func(_ context.Context, args ...string) ([]byte, error) {
			// Verify defaultTailLines is passed when tailLines <= 0
			if len(args) >= 3 && args[1] == "--tail" && args[2] == "100" {
				return []byte("cli fallback log output\n"), nil
			}
			return []byte("unexpected args\n"), nil
		}

		logs, err := GetContainerLogs("test-c", -1)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(logs, "cli fallback log output") {
			t.Errorf("expected cli fallback logs, got %q", logs)
		}
	})

	t.Run("CLI failure with stderr message", func(t *testing.T) {
		engine.DockerSocketFinder = func() string { return "" }
		engine.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
			return []byte("Error: container stopped"), errors.New("exit code 1")
		}

		_, err := GetContainerLogs("test-c", 10)
		if err == nil {
			t.Fatalf("expected error from CLI failure")
		}
		if !strings.Contains(err.Error(), "Error: container stopped") {
			t.Errorf("expected stderr in error, got %v", err)
		}
	})

	t.Run("CLI failure with empty output returns original error", func(t *testing.T) {
		engine.DockerSocketFinder = func() string { return "" }
		engine.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
			return nil, errors.New("command not found")
		}

		_, err := GetContainerLogs("test-c", 10)
		if err == nil {
			t.Fatalf("expected error from CLI failure")
		}
		if !strings.Contains(err.Error(), "command not found") {
			t.Errorf("expected original error, got %v", err)
		}
	})
}

func TestDemuxDockerLogs(t *testing.T) {
	t.Run("plain text without headers", func(t *testing.T) {
		plain := "Hello world log output"
		res := DemuxDockerLogs(strings.NewReader(plain))
		if res != plain {
			t.Errorf("expected '%s', got '%s'", plain, res)
		}
	})

	t.Run("multiplexed stdout and stderr frames", func(t *testing.T) {
		var buf bytes.Buffer

		// Frame 1: stdout (streamType 1)
		stdoutMsg := "Line from stdout\n"
		var hdr1 [8]byte
		hdr1[0] = 1 // stdout
		binary.BigEndian.PutUint32(hdr1[4:8], uint32(len(stdoutMsg)))
		buf.Write(hdr1[:])
		buf.WriteString(stdoutMsg)

		// Frame 2: stderr (streamType 2)
		stderrMsg := "Line from stderr\n"
		var hdr2 [8]byte
		hdr2[0] = 2 // stderr
		binary.BigEndian.PutUint32(hdr2[4:8], uint32(len(stderrMsg)))
		buf.Write(hdr2[:])
		buf.WriteString(stderrMsg)

		expected := stdoutMsg + stderrMsg
		res := DemuxDockerLogs(&buf)
		if res != expected {
			t.Errorf("expected demuxed %q, got %q", expected, res)
		}
	})

	t.Run("empty input", func(t *testing.T) {
		if res := DemuxDockerLogs(strings.NewReader("")); res != "" {
			t.Errorf("expected empty string for empty input, got %q", res)
		}
	})

	t.Run("multiplexed stream with zero-length payload frame", func(t *testing.T) {
		var buf bytes.Buffer
		var hdr [8]byte
		hdr[0] = 1 // stdout
		binary.BigEndian.PutUint32(hdr[4:8], 0)
		buf.Write(hdr[:])

		res := DemuxDockerLogs(&buf)
		if res != "" {
			t.Errorf("expected empty string for empty frame payload, got %q", res)
		}
	})

	t.Run("plain text shorter than 8 byte header", func(t *testing.T) {
		shortText := "info"
		res := DemuxDockerLogs(strings.NewReader(shortText))
		if res != shortText {
			t.Errorf("expected %q, got %q", shortText, res)
		}
	})
}

func TestCleanLogSnippet(t *testing.T) {
	// Empty input
	if got := CleanLogSnippet("", 3); got != "" {
		t.Errorf("expected empty string, got %q", got)
	}
	if got := CleanLogSnippet("  \n\n  ", 3); got != "" {
		t.Errorf("expected empty string for whitespace, got %q", got)
	}

	// Fewer lines than max
	input := "line 1\nline 2"
	if got := CleanLogSnippet(input, 3); got != "line 1\nline 2" {
		t.Errorf("unexpected snippet: %q", got)
	}

	// More lines than max
	inputLong := "line 1\nline 2\nline 3\nline 4\nline 5\n"
	expected := "line 3\nline 4\nline 5"
	if got := CleanLogSnippet(inputLong, 3); got != expected {
		t.Errorf("CleanLogSnippet = %q, want %q", got, expected)
	}

	// Default fallback when maxLines <= 0
	if got := CleanLogSnippet(inputLong, 0); got != expected {
		t.Errorf("CleanLogSnippet with 0 maxLines = %q, want %q", got, expected)
	}
}

func TestDemuxDockerLogs_TruncatesAtLimit(t *testing.T) {
	t.Run("plain text exceeding MaxLogReadBytes is capped with notice", func(t *testing.T) {
		oversized := strings.Repeat("a", int(engine.MaxLogReadBytes)+256)
		res := DemuxDockerLogs(strings.NewReader(oversized))
		if !strings.HasSuffix(res, "\n... [logs truncated at 4 MiB limit]") {
			t.Errorf("expected truncation notice suffix, got suffix %q", res[max(0, len(res)-64):])
		}
		if int64(len(res)) > engine.MaxLogReadBytes+64 {
			t.Errorf("expected output bounded near MaxLogReadBytes, got %d", len(res))
		}
	})

	t.Run("multiplexed frame exceeding MaxLogReadBytes drops header and caps safely", func(t *testing.T) {
		var buf bytes.Buffer
		payloadLen := int(engine.MaxLogReadBytes) + 128
		var hdr [8]byte
		hdr[0] = 1
		binary.BigEndian.PutUint32(hdr[4:8], uint32(payloadLen))
		buf.Write(hdr[:])
		buf.Write(bytes.Repeat([]byte("b"), payloadLen))

		res := DemuxDockerLogs(&buf)
		if !strings.HasSuffix(res, "\n... [logs truncated at 4 MiB limit]") {
			t.Errorf("expected truncation notice suffix, got %q", res[max(0, len(res)-64):])
		}
		if strings.HasPrefix(res, string(hdr[:])) {
			t.Errorf("expected binary 8-byte frame header to be stripped on truncated frame")
		}
	})
}

func TestGetContainerLogs_CLIFallback_TruncatesAtLimit(t *testing.T) {
	origFinder := engine.DockerSocketFinder
	origRunner := engine.DockerCLIRunner
	defer func() {
		engine.DockerSocketFinder = origFinder
		engine.DockerCLIRunner = origRunner
	}()

	engine.DockerSocketFinder = func() string { return "" }
	engine.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
		return bytes.Repeat([]byte("a"), int(engine.MaxLogReadBytes)+256), nil
	}

	logs, err := GetContainerLogs("test-c", 50)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasSuffix(logs, "\n... [logs truncated at 4 MiB limit]") {
		t.Errorf("expected truncation notice suffix, got %q", logs[max(0, len(logs)-64):])
	}
	if int64(len(logs)) > engine.MaxLogReadBytes+64 {
		t.Errorf("expected CLI logs bounded near MaxLogReadBytes, got %d", len(logs))
	}
}
