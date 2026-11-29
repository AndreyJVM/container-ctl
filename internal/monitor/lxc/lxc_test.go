package lxc

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func TestCappedBuffer_BoundsMemory(t *testing.T) {
	t.Parallel()

	buf := &cappedBuffer{limit: 10}
	n, err := buf.Write([]byte("123456"))
	if err != nil || n != 6 {
		t.Fatalf("expected write 6 nil, got %d %v", n, err)
	}
	n, err = buf.Write([]byte("7890ABCDEF"))
	if err != nil || n != 10 {
		t.Fatalf("expected write 10 nil, got %d %v", n, err)
	}
	if got := string(buf.Bytes()); got != "1234567890" {
		t.Fatalf("expected capped bytes %q, got %q", "1234567890", got)
	}
}

func TestValidateContainerName(t *testing.T) {
	t.Parallel()

	valid := []string{"ubuntu-dev", "web_01", "db.prod", "node1"}
	for _, name := range valid {
		if err := validateContainerName(name); err != nil {
			t.Errorf("expected %q valid, got %v", name, err)
		}
	}

	invalid := []string{"", "   ", " lead", "trail ", "-rf", "--force", "a b", "a/b", "a\nb", "a\x00b"}
	for _, name := range invalid {
		if err := validateContainerName(name); err == nil {
			t.Errorf("expected %q invalid, got nil", name)
		}
	}
}

func TestDetectBackend_PriorityAndOS(t *testing.T) {
	defer SetGOOSForTesting(func() string { return "linux" })()

	t.Run("prefers incus over lxc and lxc-ls", func(t *testing.T) {
		defer SetLookPathForTesting(func(bin string) (string, error) {
			return "/usr/bin/" + bin, nil
		})()
		if got := DetectBackend(); got != BackendIncus {
			t.Fatalf("expected %q, got %q", BackendIncus, got)
		}
	})

	t.Run("falls back to lxd when incus missing", func(t *testing.T) {
		defer SetLookPathForTesting(func(bin string) (string, error) {
			if bin == "lxc" {
				return "/usr/bin/lxc", nil
			}
			return "", exec.ErrNotFound
		})()
		if got := DetectBackend(); got != BackendLXD {
			t.Fatalf("expected %q, got %q", BackendLXD, got)
		}
	})

	t.Run("falls back to classic lxc-ls", func(t *testing.T) {
		defer SetLookPathForTesting(func(bin string) (string, error) {
			if bin == "lxc-ls" {
				return "/usr/bin/lxc-ls", nil
			}
			return "", exec.ErrNotFound
		})()
		if got := DetectBackend(); got != BackendClassic {
			t.Fatalf("expected %q, got %q", BackendClassic, got)
		}
	})

	t.Run("non-linux returns none", func(t *testing.T) {
		defer SetGOOSForTesting(func() string { return "freebsd" })()
		defer SetLookPathForTesting(func(bin string) (string, error) {
			return "/usr/bin/" + bin, nil
		})()
		if got := DetectBackend(); got != BackendNone {
			t.Fatalf("expected empty backend on non-linux, got %q", got)
		}
		if IsAvailable() {
			t.Fatalf("expected IsAvailable()=false on non-linux")
		}
	})
}

func TestGetSummary_NotInstalledAndPermissionDenied(t *testing.T) {
	defer SetGOOSForTesting(func() string { return "linux" })()

	t.Run("not installed", func(t *testing.T) {
		defer SetLookPathForTesting(func(string) (string, error) {
			return "", exec.ErrNotFound
		})()
		s := GetSummary()
		if s.Available || s.Status != StatusNotInstalled || s.Backend != BackendNone {
			t.Fatalf("unexpected not_installed summary: %+v", s)
		}
	})

	t.Run("permission denied", func(t *testing.T) {
		defer SetLookPathForTesting(func(bin string) (string, error) {
			if bin == "incus" {
				return "/usr/bin/incus", nil
			}
			return "", exec.ErrNotFound
		})()
		defer SetCommandRunnerForTesting(func(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
			if _, ok := ctx.Deadline(); !ok {
				t.Errorf("expected context deadline on command runner")
			}
			return nil, []byte("Error: permission denied accessing unix socket"), errors.New("exit status 1")
		})()

		s := GetSummary()
		if !s.Available || s.Status != StatusPermissionDenied || s.Backend != BackendIncus {
			t.Fatalf("unexpected permission_denied summary: %+v", s)
		}
		if !strings.Contains(s.Error, "permission denied") {
			t.Fatalf("expected permission denied in error, got %q", s.Error)
		}
	})

	t.Run("timeout produces non-empty contextual error", func(t *testing.T) {
		defer SetLookPathForTesting(func(bin string) (string, error) {
			if bin == "lxc" {
				return "/usr/bin/lxc", nil
			}
			return "", exec.ErrNotFound
		})()
		defer SetCommandRunnerForTesting(func(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
			return nil, nil, context.DeadlineExceeded
		})()

		s := GetSummary()
		if s.Status != StatusError || !strings.Contains(s.Error, "timed out") {
			t.Fatalf("unexpected timeout summary: %+v", s)
		}
	})
}

func TestGetSummary_IncusAndLXDJSON(t *testing.T) {
	defer SetGOOSForTesting(func() string { return "linux" })()
	defer SetLookPathForTesting(func(bin string) (string, error) {
		if bin == "incus" {
			return "/usr/bin/incus", nil
		}
		return "", exec.ErrNotFound
	})()

	sampleJSON := `[
		{
			"name": "zeta-db",
			"status": "Stopped",
			"type": "container",
			"architecture": "x86_64",
			"created_at": "2026-02-01T14:30:00Z",
			"config": {
				"boot.autostart": "false",
				"image.os": "Debian",
				"image.release": "bookworm"
			},
			"state": {
				"status": "Stopped",
				"pid": 0,
				"memory": {"usage": 0},
				"network": {}
			}
		},
		{
			"name": "alpha-web",
			"status": "Running",
			"type": "container",
			"architecture": "x86_64",
			"created_at": "2026-01-15T09:15:22Z",
			"config": {
				"boot.autostart": "true",
				"image.description": "Ubuntu 24.04 LTS"
			},
			"state": {
				"status": "Running",
				"pid": 4321,
				"memory": {"usage": 134217728},
				"network": {
					"lo": {
						"addresses": [{"family": "inet", "address": "127.0.0.1", "scope": "local"}]
					},
					"eth0": {
						"addresses": [
							{"family": "inet", "address": "10.10.10.25", "scope": "global"},
							{"family": "inet6", "address": "fd42::25", "scope": "global"}
						]
					}
				}
			}
		}
	]`

	defer SetCommandRunnerForTesting(func(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
		if name != "incus" || strings.Join(args, " ") != "list --format json" {
			t.Fatalf("unexpected command: %s %v", name, args)
		}
		return []byte(sampleJSON), []byte("non-fatal stderr notice"), nil
	})()

	s := GetSummary()
	if !s.Available || s.Status != StatusAvailable || s.Backend != BackendIncus {
		t.Fatalf("unexpected summary header: %+v", s)
	}
	if s.RunningContainers != 1 || s.StoppedContainers != 1 || len(s.Containers) != 2 {
		t.Fatalf("unexpected counts: %+v", s)
	}

	// Sorted alphabetically: alpha-web first, zeta-db second
	c0 := s.Containers[0]
	if c0.Name != "alpha-web" || c0.State != "running" || c0.IPv4 != "10.10.10.25" || c0.IPv6 != "fd42::25" {
		t.Fatalf("unexpected first container: %+v", c0)
	}
	if c0.PID != 4321 || c0.MemoryDisplay != "128.0 MB" || c0.Autostart != "yes" || c0.Image != "Ubuntu 24.04 LTS" || c0.CreatedAt != "2026-01-15 09:15" {
		t.Fatalf("unexpected container details: %+v", c0)
	}

	c1 := s.Containers[1]
	if c1.Name != "zeta-db" || c1.State != "stopped" || c1.Autostart != "no" || c1.Image != "Debian bookworm" {
		t.Fatalf("unexpected second container: %+v", c1)
	}
}

func TestGetSummary_ClassicLXC(t *testing.T) {
	defer SetGOOSForTesting(func() string { return "linux" })()
	defer SetLookPathForTesting(func(bin string) (string, error) {
		if bin == "lxc-ls" || bin == "lxc-info" {
			return "/usr/bin/" + bin, nil
		}
		return "", exec.ErrNotFound
	})()

	defer SetCommandRunnerForTesting(func(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Errorf("expected context deadline for %s", name)
		}
		if name == "lxc-ls" {
			return []byte("app-01\ndb-01\napp-01\n-badname\n"), nil, nil
		}
		if name == "lxc-info" && len(args) == 2 && args[0] == "-n" {
			switch args[1] {
			case "app-01":
				return []byte("Name:           app-01\nState:          RUNNING\nPID:            912\nIP:             10.0.3.14\nIP:             fd00::14\nMemory use:     42.10 MiB\n"), nil, nil
			case "db-01":
				return []byte("Name:           db-01\nState:          STOPPED\n"), nil, nil
			}
		}
		return nil, nil, errors.New("unexpected command")
	})()

	s := GetSummary()
	if !s.Available || s.Status != StatusAvailable || s.Backend != BackendClassic {
		t.Fatalf("unexpected classic summary: %+v", s)
	}
	if s.RunningContainers != 1 || s.StoppedContainers != 1 || len(s.Containers) != 2 {
		t.Fatalf("unexpected classic counts: %+v", s)
	}

	if s.Containers[0].Name != "app-01" || s.Containers[0].State != "running" || s.Containers[0].PID != 912 || s.Containers[0].IPv4 != "10.0.3.14" || s.Containers[0].IPv6 != "fd00::14" || s.Containers[0].MemoryDisplay != "42.10 MiB" {
		t.Fatalf("unexpected app-01: %+v", s.Containers[0])
	}
	if s.Containers[1].Name != "db-01" || s.Containers[1].State != "stopped" {
		t.Fatalf("unexpected db-01: %+v", s.Containers[1])
	}
}

func TestLifecycleActionsAndInfo(t *testing.T) {
	defer SetGOOSForTesting(func() string { return "linux" })()

	t.Run("incus discrete args and errors", func(t *testing.T) {
		defer SetLookPathForTesting(func(bin string) (string, error) {
			if bin == "incus" {
				return "/usr/bin/incus", nil
			}
			return "", exec.ErrNotFound
		})()

		var calls []string
		defer SetCommandRunnerForTesting(func(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
			calls = append(calls, name+" "+strings.Join(args, " "))
			if len(args) > 0 && args[0] == "info" {
				return []byte("Name: web1\nStatus: RUNNING\n"), nil, nil
			}
			return nil, nil, nil
		})()

		if err := StartContainer("web1"); err != nil {
			t.Fatalf("StartContainer error: %v", err)
		}
		if err := StopContainer("web1"); err != nil {
			t.Fatalf("StopContainer error: %v", err)
		}
		if err := RestartContainer("web1"); err != nil {
			t.Fatalf("RestartContainer error: %v", err)
		}
		info, err := GetContainerInfo("web1")
		if err != nil || !strings.Contains(info, "Name: web1") {
			t.Fatalf("GetContainerInfo failed: %q %v", info, err)
		}

		expected := []string{
			"incus start -- web1",
			"incus stop -- web1",
			"incus restart -- web1",
			"incus info -- web1",
		}
		if len(calls) != len(expected) {
			t.Fatalf("expected %d calls, got %v", len(expected), calls)
		}
		for i := range expected {
			if calls[i] != expected[i] {
				t.Errorf("call %d = %q, want %q", i, calls[i], expected[i])
			}
		}

		if cmd := AttachCommand("web1"); cmd != "incus exec web1 -- sh" {
			t.Errorf("unexpected attach cmd: %q", cmd)
		}
	})

	t.Run("classic lxc lifecycle commands", func(t *testing.T) {
		defer SetLookPathForTesting(func(bin string) (string, error) {
			if bin == "lxc-ls" {
				return "/usr/bin/lxc-ls", nil
			}
			return "", exec.ErrNotFound
		})()

		var calls []string
		defer SetCommandRunnerForTesting(func(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
			calls = append(calls, name+" "+strings.Join(args, " "))
			return nil, nil, nil
		})()

		if err := StartContainer("db1"); err != nil {
			t.Fatalf("StartContainer error: %v", err)
		}
		if err := StopContainer("db1"); err != nil {
			t.Fatalf("StopContainer error: %v", err)
		}
		if err := RestartContainer("db1"); err != nil {
			t.Fatalf("RestartContainer error: %v", err)
		}

		expected := []string{
			"lxc-start -n db1 -d",
			"lxc-stop -n db1",
			"lxc-stop -n db1 -r",
		}
		for i := range expected {
			if calls[i] != expected[i] {
				t.Errorf("call %d = %q, want %q", i, calls[i], expected[i])
			}
		}
		if cmd := AttachCommand("db1"); cmd != "lxc-attach -n db1" {
			t.Errorf("unexpected attach cmd: %q", cmd)
		}
	})

	t.Run("rejects unsafe container names", func(t *testing.T) {
		for _, bad := range []string{"", "--help", "bad name", "bad/name"} {
			if err := StartContainer(bad); err == nil {
				t.Errorf("StartContainer(%q) expected error, got nil", bad)
			}
			if _, err := GetContainerInfo(bad); err == nil {
				t.Errorf("GetContainerInfo(%q) expected error, got nil", bad)
			}
			if cmd := AttachCommand(bad); cmd != "" {
				t.Errorf("AttachCommand(%q) expected empty string, got %q", bad, cmd)
			}
		}
	})
}

func TestParseLXDInstancesJSON_Invalid(t *testing.T) {
	t.Parallel()

	if res, err := parseLXDInstancesJSON([]byte("   "), BackendIncus); err != nil || len(res) != 0 {
		t.Fatalf("expected nil result for blank input, got %+v %v", res, err)
	}
	if _, err := parseLXDInstancesJSON([]byte("{invalid"), BackendLXD); err == nil {
		t.Fatalf("expected error for malformed JSON")
	}
	_ = bytes.Buffer{}
}
