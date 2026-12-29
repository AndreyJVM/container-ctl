package operations

import (
	"context"
	"github.com/AndreyJVM/container-ctl/internal/monitor/docker/engine"
	"net/http"
	"testing"
)

func TestAuditLogsHTTPError(t *testing.T) {
	f, c, r := engine.DockerSocketFinder, engine.SocketClientFactory, engine.DockerCLIRunner
	defer func() { engine.DockerSocketFinder, engine.SocketClientFactory, engine.DockerCLIRunner = f, c, r }()
	engine.DockerSocketFinder = func() string { return "/mock" }
	engine.SocketClientFactory = func(string) *http.Client {
		return newMockHTTPClient(func(*http.Request) (*http.Response, error) { return mockStringResponse(500, "engine error"), nil })
	}
	engine.DockerCLIRunner = func(context.Context, ...string) ([]byte, error) { return []byte("CLI"), nil }
	if _, err := GetContainerLogs("example", 10); err == nil {
		t.Error("explicit HTTP 500 lost in CLI fallback")
	}
}
