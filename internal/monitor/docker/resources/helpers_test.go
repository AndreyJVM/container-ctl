package resources

import (
	"errors"
	"net/http"
	"reflect"
	"testing"

	"github.com/AndreyJVM/container-ctl/internal/monitor/docker/engine"
)

func TestTruncateResourceID(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"", ""},
		{"   ", ""},
		{"1234567890", "1234567890"},
		{"123456789012", "123456789012"},
		{"1234567890123456", "123456789012"},
		{"  abcdef123456789  ", "abcdef123456"},
	}

	for _, tt := range tests {
		got := TruncateResourceID(tt.input)
		if got != tt.expected {
			t.Errorf("TruncateResourceID(%q) = %q, want %q", tt.input, got, tt.expected)
		}
	}
}

func TestParseBool(t *testing.T) {
	tests := []struct {
		input    string
		expected bool
	}{
		{"true", true},
		{"True", true},
		{"TRUE", true},
		{"1", true},
		{"t", true},
		{"false", false},
		{"0", false},
		{"", false},
		{"notabool", false},
		{"  true  ", true},
	}

	for _, tt := range tests {
		got := ParseBool(tt.input)
		if got != tt.expected {
			t.Errorf("ParseBool(%q) = %v, want %v", tt.input, got, tt.expected)
		}
	}
}

func TestNonEmptyLines(t *testing.T) {
	tests := []struct {
		input    string
		expected []string
	}{
		{"", nil},
		{"   \n\n  \t  \n", nil},
		{"line1\nline2", []string{"line1", "line2"}},
		{" line1 \n\n  line2  \n line3\n", []string{"line1", "line2", "line3"}},
	}

	for _, tt := range tests {
		got := NonEmptyLines(tt.input)
		if !reflect.DeepEqual(got, tt.expected) {
			t.Errorf("NonEmptyLines(%q) = %v, want %v", tt.input, got, tt.expected)
		}
	}
}

func TestLabelValue(t *testing.T) {
	tests := []struct {
		labels   string
		key      string
		expected string
	}{
		{"", "app", ""},
		{"app=frontend,env=prod", "app", "frontend"},
		{"app=frontend,env=prod", "env", "prod"},
		{"app=frontend,env=prod", "missing", ""},
		{"key_only,foo=bar", "foo", "bar"},
		{"key_only", "key_only", ""},
		{"  app=api , env=stage  ", "env", "stage"},
	}

	for _, tt := range tests {
		got := LabelValue(tt.labels, tt.key)
		if got != tt.expected {
			t.Errorf("LabelValue(%q, %q) = %q, want %q", tt.labels, tt.key, got, tt.expected)
		}
	}
}

func TestFetchDockerResourceJSON(t *testing.T) {
	origFactory := engine.SocketClientFactory
	defer func() { engine.SocketClientFactory = origFactory }()

	t.Run("successful decode", func(t *testing.T) {
		engine.SocketClientFactory = func(_ string) *http.Client {
			return newMockHTTPClient(func(req *http.Request) (*http.Response, error) {
				if req.URL.Path == "/test" {
					return mockStringResponse(http.StatusOK, `{"name":"test-resource"}`), nil
				}
				return mockStringResponse(http.StatusNotFound, "not found"), nil
			})
		}

		var target struct {
			Name string `json:"name"`
		}
		err := engine.FetchDockerResourceJSON("/tmp/test.sock", "/test", &target)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if target.Name != "test-resource" {
			t.Errorf("expected target.Name 'test-resource', got %q", target.Name)
		}
	})

	t.Run("http client error", func(t *testing.T) {
		engine.SocketClientFactory = func(_ string) *http.Client {
			return newMockHTTPClient(func(_ *http.Request) (*http.Response, error) {
				return nil, errors.New("socket dial error")
			})
		}

		var target map[string]interface{}
		err := engine.FetchDockerResourceJSON("/tmp/test.sock", "/test", &target)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("non-200 status code", func(t *testing.T) {
		engine.SocketClientFactory = func(_ string) *http.Client {
			return newMockHTTPClient(func(_ *http.Request) (*http.Response, error) {
				return mockStringResponse(http.StatusInternalServerError, "error"), nil
			})
		}

		var target map[string]interface{}
		err := engine.FetchDockerResourceJSON("/tmp/test.sock", "/test", &target)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})
}

func TestDecodeJSONLinesAndFlexTypes(t *testing.T) {
	type sampleItem struct {
		Name     string     `json:"Name"`
		Internal flexBool   `json:"Internal"`
		Labels   flexLabels `json:"Labels"`
		Size     flexSize   `json:"Size"`
	}

	t.Run("handles NDJSON and Podman-style JSON array", func(t *testing.T) {
		ndjson := []byte(`{"Name":"n1","Internal":"true","Labels":"com.docker.compose.project=app","Size":"10MB"}` + "\n")
		items, err := decodeJSONLines[sampleItem](ndjson)
		if err != nil || len(items) != 1 {
			t.Fatalf("expected 1 NDJSON item, got (%d, %v)", len(items), err)
		}
		if !bool(items[0].Internal) || items[0].Labels.Get("com.docker.compose.project") != "app" || int64(items[0].Size) != 10*1024*1024 {
			t.Errorf("unexpected decoded NDJSON item: %+v", items[0])
		}

		jsonArray := []byte(`[{"Name":"n2","Internal":false,"Labels":{"com.docker.compose.project":"web"},"Size":2048}]`)
		arrItems, err := decodeJSONLines[sampleItem](jsonArray)
		if err != nil || len(arrItems) != 1 {
			t.Fatalf("expected 1 array item, got (%d, %v)", len(arrItems), err)
		}
		if bool(arrItems[0].Internal) || arrItems[0].Labels.Get("com.docker.compose.project") != "web" || int64(arrItems[0].Size) != 2048 {
			t.Errorf("unexpected decoded array item: %+v", arrItems[0])
		}
	})

	t.Run("empty input and malformed input", func(t *testing.T) {
		items, err := decodeJSONLines[sampleItem]([]byte("   \n\t "))
		if err != nil || len(items) != 0 {
			t.Fatalf("expected empty nil slice for empty input, got (%v, %v)", items, err)
		}

		if _, err := decodeJSONLines[sampleItem]([]byte("plain text line")); err == nil {
			t.Errorf("expected error for non-JSON object line")
		}
		if _, err := decodeJSONLines[sampleItem]([]byte(`[{"Name":`)); err == nil {
			t.Errorf("expected error for malformed JSON array")
		}
	})
}
