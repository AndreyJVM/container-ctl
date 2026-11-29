package operations

import (
	"github.com/AndreyJVM/container-ctl/internal/monitor/docker/engine"
)

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestGetContainerDetail_Socket(t *testing.T) {
	origFinder := engine.DockerSocketFinder
	origFactory := engine.SocketClientFactory
	defer func() {
		engine.DockerSocketFinder = origFinder
		engine.SocketClientFactory = origFactory
	}()

	engine.DockerSocketFinder = func() string { return "/tmp/mock.sock" }
	engine.SocketClientFactory = func(_ string) *http.Client {
		return newMockHTTPClient(func(req *http.Request) (*http.Response, error) {
			path := req.URL.Path
			if strings.Contains(path, "/containers/detail-c/json") {
				return mockStringResponse(http.StatusOK, `{
					"Name": "/my-app",
					"Created": "2026-01-01T00:00:00Z",
					"State": {
						"Status": "running",
						"ExitCode": 0,
						"Health": {"Status": "healthy"}
					},
					"Config": {
						"Image": "my-app:v1",
						"Cmd": ["app", "start"],
						"Env": ["PORT=8080"]
					},
					"HostConfig": {
						"RestartPolicy": {"Name": "unless-stopped"}
					},
					"NetworkSettings": {
						"IPAddress": "172.17.0.2",
						"Gateway": "172.17.0.1",
						"MacAddress": "02:42:ac:11:00:02"
					},
					"Mounts": [
						{"Source": "/host/data", "Destination": "/app/data", "Mode": "rw"}
					]
				}`), nil
			}
			if strings.Contains(path, "/stats") {
				return mockStringResponse(http.StatusOK, `{}`), nil
			}
			return mockStringResponse(http.StatusNotFound, "not found"), nil
		})
	}

	detail, err := GetContainerDetail("detail-c")
	if err != nil {
		t.Fatalf("GetContainerDetail failed: %v", err)
	}
	if detail.Name != "my-app" || detail.Image != "my-app:v1" || detail.Health != "healthy" {
		t.Errorf("unexpected detail: %+v", detail)
	}
	if detail.IP != "172.17.0.2" || detail.Command != "app start" || detail.RestartPolicy != "unless-stopped" {
		t.Errorf("unexpected network/cmd/restart: IP=%s Cmd=%s Restart=%s", detail.IP, detail.Command, detail.RestartPolicy)
	}
}

func TestGetContainerDetail_NetworkFallback(t *testing.T) {
	origFinder := engine.DockerSocketFinder
	origFactory := engine.SocketClientFactory
	defer func() {
		engine.DockerSocketFinder = origFinder
		engine.SocketClientFactory = origFactory
	}()

	engine.DockerSocketFinder = func() string { return "/tmp/mock.sock" }
	engine.SocketClientFactory = func(_ string) *http.Client {
		return newMockHTTPClient(func(req *http.Request) (*http.Response, error) {
			if strings.Contains(req.URL.Path, "/containers/net-fallback/json") {
				return mockStringResponse(http.StatusOK, `{
					"Name": "/custom-net-app",
					"State": {"Status": "running"},
					"HostConfig": {"RestartPolicy": {"Name": "always"}},
					"NetworkSettings": {
						"IPAddress": "",
						"Networks": {
							"my-bridge": {
								"IPAddress": "172.20.0.10",
								"Gateway": "172.20.0.1",
								"MacAddress": "02:42:ac:14:00:0a"
							}
						}
					}
				}`), nil
			}
			return mockStringResponse(http.StatusOK, `{}`), nil
		})
	}

	detail, err := GetContainerDetail("net-fallback")
	if err != nil {
		t.Fatalf("GetContainerDetail failed: %v", err)
	}
	if detail.IP != "172.20.0.10" || detail.Gateway != "172.20.0.1" || detail.MACAddress != "02:42:ac:14:00:0a" {
		t.Errorf("expected network fallback values, got: %+v", detail)
	}
	if detail.RestartPolicy != "always" {
		t.Errorf("expected RestartPolicy always, got: %q", detail.RestartPolicy)
	}
}

func TestGetContainerDetail_CLIFallback(t *testing.T) {
	origFinder := engine.DockerSocketFinder
	origRunner := engine.DockerCLIRunner
	defer func() {
		engine.DockerSocketFinder = origFinder
		engine.DockerCLIRunner = origRunner
	}()

	engine.DockerSocketFinder = func() string { return "" }
	engine.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
		return []byte(`[{"Name":"/cli-app","State":{"Status":"running","Health":{"Status":"healthy"}}}]`), nil
	}

	detail, err := GetContainerDetail("cli-c")
	if err != nil {
		t.Fatalf("GetContainerDetail CLI failed: %v", err)
	}
	if detail.Name != "cli-app" || detail.State != "running" || detail.Health != "healthy" {
		t.Errorf("unexpected CLI detail: %+v", detail)
	}
}

func TestGetContainerDetail_Validation(t *testing.T) {
	tests := []struct {
		name string
		id   string
	}{
		{"empty string", ""},
		{"whitespace only", "   "},
		{"tab and spaces", "\t \n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := GetContainerDetail(tt.id)
			if err == nil {
				t.Errorf("expected error for empty/whitespace container ID %q", tt.id)
			}
			if !strings.Contains(err.Error(), "container ID cannot be empty") {
				t.Errorf("unexpected error message: %v", err)
			}
		})
	}
}

func TestGetContainerDetail_Socket_Errors(t *testing.T) {
	origFinder := engine.DockerSocketFinder
	origFactory := engine.SocketClientFactory
	origRunner := engine.DockerCLIRunner
	defer func() {
		engine.DockerSocketFinder = origFinder
		engine.SocketClientFactory = origFactory
		engine.DockerCLIRunner = origRunner
	}()

	engine.DockerSocketFinder = func() string { return "/tmp/mock.sock" }

	t.Run("http client request error falls back to CLI", func(t *testing.T) {
		engine.SocketClientFactory = func(_ string) *http.Client {
			return newMockHTTPClient(func(_ *http.Request) (*http.Response, error) {
				return nil, errors.New("connection refused")
			})
		}
		engine.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
			return []byte(`[{"Name":"/fallback-app","State":{"Status":"running"}}]`), nil
		}

		detail, err := GetContainerDetail("c-conn-err")
		if err != nil {
			t.Fatalf("expected CLI fallback on socket conn error, got: %v", err)
		}
		if detail.Name != "fallback-app" {
			t.Errorf("expected fallback-app, got: %s", detail.Name)
		}
	})

	t.Run("non-200 status code falls back to CLI", func(t *testing.T) {
		engine.SocketClientFactory = func(_ string) *http.Client {
			return newMockHTTPClient(func(_ *http.Request) (*http.Response, error) {
				return mockStringResponse(http.StatusNotFound, "no such container"), nil
			})
		}
		engine.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
			return []byte(`[{"Name":"/fallback-app-404","State":{"Status":"running"}}]`), nil
		}

		detail, err := GetContainerDetail("c-404")
		if err != nil {
			t.Fatalf("expected CLI fallback on 404, got: %v", err)
		}
		if detail.Name != "fallback-app-404" {
			t.Errorf("expected fallback-app-404, got: %s", detail.Name)
		}
	})

	t.Run("malformed json body falls back to CLI", func(t *testing.T) {
		engine.SocketClientFactory = func(_ string) *http.Client {
			return newMockHTTPClient(func(_ *http.Request) (*http.Response, error) {
				return mockStringResponse(http.StatusOK, "{invalid-json"), nil
			})
		}
		engine.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
			return []byte(`[{"Name":"/fallback-app-json","State":{"Status":"running"}}]`), nil
		}

		detail, err := GetContainerDetail("c-bad-json")
		if err != nil {
			t.Fatalf("expected CLI fallback on bad json, got: %v", err)
		}
		if detail.Name != "fallback-app-json" {
			t.Errorf("expected fallback-app-json, got: %s", detail.Name)
		}
	})
}

func TestGetContainerDetail_CLIFallback_Extended(t *testing.T) {
	origFinder := engine.DockerSocketFinder
	origRunner := engine.DockerCLIRunner
	defer func() {
		engine.DockerSocketFinder = origFinder
		engine.DockerCLIRunner = origRunner
	}()

	engine.DockerSocketFinder = func() string { return "" }

	t.Run("cli command error", func(t *testing.T) {
		engine.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
			return nil, errors.New("docker daemon down")
		}

		_, err := GetContainerDetail("c-cli-fail")
		if err == nil {
			t.Errorf("expected error when CLI inspect fails")
		}
		if !strings.Contains(err.Error(), "container not found: c-cli-fail") {
			t.Errorf("unexpected error text: %v", err)
		}
	})

	t.Run("cli empty json array or invalid format", func(t *testing.T) {
		engine.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
			return []byte(`[]`), nil
		}

		_, err := GetContainerDetail("c-empty-arr")
		if err == nil {
			t.Errorf("expected error when CLI returns empty array")
		}
		if !strings.Contains(err.Error(), "container not found: c-empty-arr") {
			t.Errorf("unexpected error text: %v", err)
		}
	})

	t.Run("cli full inspect fields with restart policy and network settings", func(t *testing.T) {
		engine.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
			return []byte(`[{
				"Name": "/db-server",
				"Created": "2026-03-01T12:00:00Z",
				"State": {
					"Status": "running",
					"Health": {"Status": "unhealthy"}
				},
				"Config": {
					"Image": "postgres:16-alpine",
					"Cmd": ["postgres", "-c", "shared_buffers=256MB"],
					"Env": ["POSTGRES_PASSWORD=secret", "PGDATA=/var/lib/postgresql/data"]
				},
				"Mounts": [
					{"Source": "/srv/pgdata", "Destination": "/var/lib/postgresql/data", "Mode": "rw"}
				],
				"HostConfig": {
					"RestartPolicy": {"Name": "unless-stopped"}
				},
				"NetworkSettings": {
					"Networks": {
						"custom_nw": {
							"IPAddress": "10.0.1.5",
							"Gateway": "10.0.1.1",
							"MacAddress": "02:42:0a:00:01:05"
						}
					}
				}
			}]`), nil
		}

		detail, err := GetContainerDetail("db-c")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if detail.Name != "db-server" {
			t.Errorf("expected db-server, got %q", detail.Name)
		}
		if detail.Created != "2026-03-01T12:00:00Z" {
			t.Errorf("expected created timestamp, got %q", detail.Created)
		}
		if detail.Image != "postgres:16-alpine" {
			t.Errorf("expected image postgres:16-alpine, got %q", detail.Image)
		}
		if detail.Command != "postgres -c shared_buffers=256MB" {
			t.Errorf("expected command postgres -c shared_buffers=256MB, got %q", detail.Command)
		}
		if len(detail.Env) != 2 || detail.Env[0] != "POSTGRES_PASSWORD=secret" {
			t.Errorf("unexpected env: %v", detail.Env)
		}
		if len(detail.Mounts) != 1 || !strings.Contains(detail.Mounts[0], "/srv/pgdata -> /var/lib/postgresql/data (rw)") {
			t.Errorf("unexpected mounts: %v", detail.Mounts)
		}
		if detail.State != "running" || detail.Status != "running" || detail.Health != "unhealthy" {
			t.Errorf("unexpected state/status/health: %+v", detail)
		}
		if detail.RestartPolicy != "unless-stopped" {
			t.Errorf("expected RestartPolicy unless-stopped, got %q", detail.RestartPolicy)
		}
		if detail.IP != "10.0.1.5" || detail.Gateway != "10.0.1.1" || detail.MACAddress != "02:42:0a:00:01:05" {
			t.Errorf("unexpected network values: IP=%s GW=%s MAC=%s", detail.IP, detail.Gateway, detail.MACAddress)
		}
	})

	t.Run("cli health inferred from status string if health block absent", func(t *testing.T) {
		engine.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
			return []byte(`[{
				"Name": "/web-status-health",
				"State": {
					"Status": "Up 2 hours (healthy)"
				}
			}]`), nil
		}

		detail, err := GetContainerDetail("web-h")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if detail.Health != "healthy" {
			t.Errorf("expected inferred healthy, got %q", detail.Health)
		}
	})
}

func TestGetContainerDetail_DiagnosticMetadata(t *testing.T) {
	origFinder := engine.DockerSocketFinder
	origFactory := engine.SocketClientFactory
	origRunner := engine.DockerCLIRunner
	defer func() {
		engine.DockerSocketFinder = origFinder
		engine.SocketClientFactory = origFactory
		engine.DockerCLIRunner = origRunner
	}()

	t.Run("socket inspect populates OOMKilled, ExitCode, RestartCount, and limits", func(t *testing.T) {
		engine.DockerSocketFinder = func() string { return "/tmp/mock.sock" }
		engine.SocketClientFactory = func(_ string) *http.Client {
			return newMockHTTPClient(func(req *http.Request) (*http.Response, error) {
				if strings.Contains(req.URL.Path, "/containers/oom-c/json") {
					return mockStringResponse(http.StatusOK, `{
						"Name": "/oom-app",
						"RestartCount": 6,
						"State": {"Status": "exited", "ExitCode": 137, "OOMKilled": true},
						"HostConfig": {"RestartPolicy": {"Name": "unless-stopped"}, "Memory": 268435456, "NanoCpus": 0, "CpuQuota": 50000}
					}`), nil
				}
				return mockStringResponse(http.StatusNotFound, "not found"), nil
			})
		}

		detail, err := GetContainerDetail("oom-c")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !detail.OOMKilled || detail.ExitCode != 137 || detail.RestartCount != 6 {
			t.Errorf("unexpected OOM/exit/restart fields: %+v", detail)
		}
		if detail.MemoryLimitBytes != 268435456 || !detail.HasCPULimit || !detail.LimitsKnown {
			t.Errorf("unexpected limit fields: %+v", detail)
		}
	})

	t.Run("CLI inspect populates diagnostic metadata and handles Podman NanoCPUs casing", func(t *testing.T) {
		engine.DockerSocketFinder = func() string { return "" }
		engine.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
			return []byte(`[{
				"Name": "/podman-c",
				"RestartCount": 3,
				"State": {"Status": "running", "ExitCode": 0, "OOMKilled": false},
				"HostConfig": {"RestartPolicy": {"Name": "always"}, "Memory": 0, "NanoCPUs": 2000000000}
			}]`), nil
		}

		detail, err := GetContainerDetail("podman-c")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if detail.RestartCount != 3 || detail.NanoCPUs != 2000000000 || !detail.HasCPULimit || !detail.LimitsKnown || detail.MemoryLimitBytes != 0 {
			t.Errorf("unexpected CLI diagnostic metadata: %+v", detail)
		}
	})
}
