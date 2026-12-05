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
}

func TestAttachCommand_Backends(t *testing.T) {
	defer SetGOOSForTesting(func() string { return "linux" })()

	t.Run("lxd backend", func(t *testing.T) {
		defer SetLookPathForTesting(func(bin string) (string, error) {
			if bin == "lxc" {
				return "/usr/bin/lxc", nil
			}
			return "", exec.ErrNotFound
		})()
		if got := AttachCommand("db-1"); got != "lxc exec db-1 -- sh" {
			t.Errorf("AttachCommand(db-1) = %q, want %q", got, "lxc exec db-1 -- sh")
		}
	})

	t.Run("no backend falls back to lxc-attach", func(t *testing.T) {
		defer SetLookPathForTesting(func(string) (string, error) {
			return "", exec.ErrNotFound
		})()
		if got := AttachCommand("box-1"); got != "lxc-attach -n box-1" {
			t.Errorf("AttachCommand(box-1) = %q, want %q", got, "lxc-attach -n box-1")
		}
	})
}

func TestGetSummary_LXDErrorAndRunnerNotFound(t *testing.T) {
	defer SetGOOSForTesting(func() string { return "linux" })()

	t.Run("lxd backend success", func(t *testing.T) {
		defer SetLookPathForTesting(func(bin string) (string, error) {
			if bin == "lxc" {
				return "/usr/bin/lxc", nil
			}
			return "", exec.ErrNotFound
		})()
		defer SetCommandRunnerForTesting(func(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
			if name != "lxc" || strings.Join(args, " ") != "list --format json" {
				t.Fatalf("unexpected command: %s %v", name, args)
			}
			return []byte(`[{"name":"c1","status":"Running","type":"","state":{"status":"Running","pid":10,"memory":{"usage":2048}}}]`), nil, nil
		})()

		s := GetSummary()
		if !s.Available || s.Status != StatusAvailable || s.Backend != BackendLXD || len(s.Containers) != 1 {
			t.Fatalf("unexpected LXD summary: %+v", s)
		}
		if s.Containers[0].Type != "container" || s.Containers[0].MemoryDisplay != "2.0 KB" {
			t.Fatalf("unexpected LXD container normalization: %+v", s.Containers[0])
		}
	})

	t.Run("non-permission CLI error sets StatusError", func(t *testing.T) {
		defer SetLookPathForTesting(func(bin string) (string, error) {
			if bin == "incus" {
				return "/usr/bin/incus", nil
			}
			return "", exec.ErrNotFound
		})()
		defer SetCommandRunnerForTesting(func(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
			return nil, []byte("daemon unreachable"), errors.New("exit status 1")
		})()

		s := GetSummary()
		if !s.Available || s.Status != StatusError || !strings.Contains(s.Error, "daemon unreachable") {
			t.Fatalf("unexpected StatusError summary: %+v", s)
		}
	})

	t.Run("exec.ErrNotFound sets StatusNotInstalled", func(t *testing.T) {
		defer SetLookPathForTesting(func(bin string) (string, error) {
			if bin == "incus" {
				return "/usr/bin/incus", nil
			}
			return "", exec.ErrNotFound
		})()
		defer SetCommandRunnerForTesting(func(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
			return nil, nil, exec.ErrNotFound
		})()

		s := GetSummary()
		if s.Available || s.Status != StatusNotInstalled {
			t.Fatalf("expected StatusNotInstalled when runner returns ErrNotFound, got: %+v", s)
		}
	})
}

func TestGetSummary_ClassicLXC_EdgeCasesAndInfoCap(t *testing.T) {
	defer SetGOOSForTesting(func() string { return "linux" })()

	t.Run("lxc-ls error and permission denied", func(t *testing.T) {
		defer SetLookPathForTesting(func(bin string) (string, error) {
			if bin == "lxc-ls" {
				return "/usr/bin/lxc-ls", nil
			}
			return "", exec.ErrNotFound
		})()
		defer SetCommandRunnerForTesting(func(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
			return nil, []byte("Operation not permitted"), errors.New("exit status 1")
		})()

		s := GetSummary()
		if !s.Available || s.Status != StatusPermissionDenied {
			t.Fatalf("expected StatusPermissionDenied, got: %+v", s)
		}
	})

	t.Run("empty lxc-ls output returns zero containers", func(t *testing.T) {
		defer SetLookPathForTesting(func(bin string) (string, error) {
			if bin == "lxc-ls" {
				return "/usr/bin/lxc-ls", nil
			}
			return "", exec.ErrNotFound
		})()
		defer SetCommandRunnerForTesting(func(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
			return []byte("\n  \n"), nil, nil
		})()

		s := GetSummary()
		if !s.Available || s.Status != StatusAvailable || len(s.Containers) != 0 {
			t.Fatalf("expected empty available classic summary, got: %+v", s)
		}
	})

	t.Run("missing lxc-info leaves state unknown", func(t *testing.T) {
		defer SetLookPathForTesting(func(bin string) (string, error) {
			if bin == "lxc-ls" {
				return "/usr/bin/lxc-ls", nil
			}
			return "", exec.ErrNotFound
		})()
		defer SetCommandRunnerForTesting(func(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
			if name == "lxc-ls" {
				return []byte("c1\nc2\n"), nil, nil
			}
			return nil, nil, errors.New("lxc-info should not be called")
		})()

		s := GetSummary()
		if len(s.Containers) != 2 || s.Containers[0].State != "unknown" || s.Containers[1].State != "unknown" {
			t.Fatalf("expected unknown state without lxc-info, got: %+v", s.Containers)
		}
	})

	t.Run("info error fallback and MaxClassicInfoContainers cap", func(t *testing.T) {
		defer SetLookPathForTesting(func(bin string) (string, error) {
			if bin == "lxc-ls" || bin == "lxc-info" {
				return "/usr/bin/" + bin, nil
			}
			return "", exec.ErrNotFound
		})()

		var names []string
		for i := 0; i < MaxClassicInfoContainers+2; i++ {
			names = append(names, "ct-"+string(rune('a'+(i/26)))+string(rune('a'+(i%26))))
		}

		defer SetCommandRunnerForTesting(func(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
			if name == "lxc-ls" {
				return []byte(strings.Join(names, "\n")), nil, nil
			}
			if name == "lxc-info" && len(args) == 2 {
				if args[1] == names[0] {
					return nil, []byte("info failed"), errors.New("exit status 1")
				}
				return []byte("State: RUNNING\nPID: -5\nmalformed-line\nEmpty:\n"), nil, nil
			}
			return nil, nil, errors.New("unexpected command")
		})()

		s := GetSummary()
		if len(s.Containers) != MaxClassicInfoContainers+2 {
			t.Fatalf("expected %d containers, got %d", MaxClassicInfoContainers+2, len(s.Containers))
		}
		if s.Containers[0].State != "unknown" {
			t.Errorf("expected failed lxc-info container to default to unknown, got %+v", s.Containers[0])
		}
		if s.Containers[1].State != "running" || s.Containers[1].PID != 0 {
			t.Errorf("expected parsed running container with non-positive PID ignored, got %+v", s.Containers[1])
		}
		last := s.Containers[len(s.Containers)-1]
		if last.State != "unknown" {
			t.Errorf("expected container beyond MaxClassicInfoContainers to skip lxc-info and stay unknown, got %+v", last)
		}
	})
}

func TestGetContainerInfoAndLifecycle_ErrorAndLXDPaths(t *testing.T) {
	t.Run("non-linux returns error", func(t *testing.T) {
		defer SetGOOSForTesting(func() string { return "freebsd" })()
		if _, err := GetContainerInfo("web1"); err == nil {
			t.Errorf("expected error on non-linux")
		}
		if err := StartContainer("web1"); err == nil {
			t.Errorf("expected lifecycle error on non-linux")
		}
	})

	defer SetGOOSForTesting(func() string { return "linux" })()

	t.Run("no backend returns error", func(t *testing.T) {
		defer SetLookPathForTesting(func(string) (string, error) {
			return "", exec.ErrNotFound
		})()
		if _, err := GetContainerInfo("web1"); err == nil {
			t.Errorf("expected error when no backend installed")
		}
		if err := StopContainer("web1"); err == nil {
			t.Errorf("expected error when no backend installed")
		}
	})

	t.Run("lxd backend info and lifecycle errors", func(t *testing.T) {
		defer SetLookPathForTesting(func(bin string) (string, error) {
			if bin == "lxc" {
				return "/usr/bin/lxc", nil
			}
			return "", exec.ErrNotFound
		})()
		var calls []string
		defer SetCommandRunnerForTesting(func(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
			calls = append(calls, name+" "+strings.Join(args, " "))
			if len(args) > 0 && args[0] == "stop" {
				return nil, []byte("cannot stop"), errors.New("exit status 1")
			}
			return []byte("Name: c1\nStatus: Stopped"), nil, nil
		})()

		info, err := GetContainerInfo("c1")
		if err != nil || !strings.Contains(info, "Name: c1") {
			t.Fatalf("unexpected GetContainerInfo LXD result: %q %v", info, err)
		}
		if err := StartContainer("c1"); err != nil {
			t.Fatalf("unexpected StartContainer error: %v", err)
		}
		if err := StopContainer("c1"); err == nil || !strings.Contains(err.Error(), "cannot stop") {
			t.Fatalf("expected wrapped CLI error from StopContainer, got %v", err)
		}
		if len(calls) != 3 || calls[0] != "lxc info -- c1" || calls[1] != "lxc start -- c1" || calls[2] != "lxc stop -- c1" {
			t.Errorf("unexpected LXD command sequence: %v", calls)
		}
	})

	t.Run("classic backend info and unsupported action/backend", func(t *testing.T) {
		defer SetLookPathForTesting(func(bin string) (string, error) {
			if bin == "lxc-ls" {
				return "/usr/bin/lxc-ls", nil
			}
			return "", exec.ErrNotFound
		})()
		defer SetCommandRunnerForTesting(func(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
			if name != "lxc-info" || strings.Join(args, " ") != "-n web1" {
				t.Fatalf("unexpected classic info command: %s %v", name, args)
			}
			return []byte("Name: web1"), nil, nil
		})()

		info, err := GetContainerInfo("web1")
		if err != nil || info != "Name: web1" {
			t.Fatalf("unexpected classic GetContainerInfo result: %q %v", info, err)
		}
		if err := runLifecycleAction("freeze", "web1"); err == nil || !strings.Contains(err.Error(), "unsupported LXC action") {
			t.Errorf("expected unsupported action error, got %v", err)
		}
	})
}

func TestFormatMemoryBytesAndRunnerHelpers(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{-1, ""},
		{0, ""},
		{512, "512 B"},
		{2048, "2.0 KB"},
		{3 * 1024 * 1024, "3.0 MB"},
		{2 * 1024 * 1024 * 1024, "2.0 GB"},
	}
	for _, tc := range cases {
		if got := formatMemoryBytes(tc.in); got != tc.want {
			t.Errorf("formatMemoryBytes(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}

	// cappedBuffer with non-positive limit writes unbounded
	unbounded := &cappedBuffer{limit: 0}
	if _, err := unbounded.Write([]byte("hello world")); err != nil || string(unbounded.Bytes()) != "hello world" {
		t.Errorf("unexpected cappedBuffer(0) behavior: %q %v", string(unbounded.Bytes()), err)
	}

	// Set*ForTesting(nil) restores defaults cleanly
	SetLookPathForTesting(nil)()
	SetCommandRunnerForTesting(nil)()
	SetGOOSForTesting(nil)()

	// isPermissionError variants
	for _, msg := range []string{"operation not permitted", "must be root", "user is not in the incus-admin group", "not in the lxd group"} {
		if !isPermissionError(nil, nil, []byte(msg)) {
			t.Errorf("expected isPermissionError=true for %q", msg)
		}
	}

	// formatCLIError branches
	if e := formatCLIError("op", "tgt", []byte("out msg"), nil, nil); e == nil || !strings.Contains(e.Error(), "op tgt failed: out msg") {
		t.Errorf("unexpected formatCLIError stdout-only result: %v", e)
	}
	if e := formatCLIError("op", "", nil, []byte("err msg"), nil); e == nil || !strings.Contains(e.Error(), "op failed: err msg") {
		t.Errorf("unexpected formatCLIError empty-target result: %v", e)
	}
	if e := formatCLIError("op", "tgt", nil, nil, errors.New("boom")); e == nil || !strings.Contains(e.Error(), "op tgt failed: boom") {
		t.Errorf("unexpected formatCLIError target+err result: %v", e)
	}
	if e := formatCLIError("op", "tgt", nil, nil, nil); e == nil || !strings.Contains(e.Error(), "op tgt failed: unknown error") {
		t.Errorf("unexpected formatCLIError unknown target error: %v", e)
	}
	if e := formatCLIError("op", "", nil, nil, nil); e == nil || !strings.Contains(e.Error(), "op failed: unknown error") {
		t.Errorf("unexpected formatCLIError unknown error: %v", e)
	}
	_ = bytes.Buffer{}
}
