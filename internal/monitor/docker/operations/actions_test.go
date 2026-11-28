package operations

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/AndreyJVM/container-ctl/internal/monitor/docker/engine"
)

func TestContainerOperationsEmptyID(t *testing.T) {
	emptyID := "   "

	if err := StartContainer(emptyID); err == nil {
		t.Errorf("expected error when starting empty container ID")
	}

	if err := StopContainer(emptyID); err == nil {
		t.Errorf("expected error when stopping empty container ID")
	}

	if err := RestartContainer(emptyID); err == nil {
		t.Errorf("expected error when restarting empty container ID")
	}

	if err := KillContainer(emptyID); err == nil {
		t.Errorf("expected error when killing empty container ID")
	}

	if err := RemoveContainer(emptyID); err == nil {
		t.Errorf("expected error when removing empty container ID")
	}

	if _, err := GetContainerLogs(emptyID, 10); err == nil {
		t.Errorf("expected error when fetching logs for empty container ID")
	}

	if _, err := GetContainerDetail(emptyID); err == nil {
		t.Errorf("expected error when fetching details for empty container ID")
	}

	if cmd := GetContainerExecCommand(emptyID); cmd != nil {
		t.Errorf("expected nil exec command for empty container ID")
	}
}

func TestContainerOperationsInvalidID(t *testing.T) {
	invalidID := "non-existent-container-99999"

	// All operations on invalid ID should safely return an error without panic
	if err := StartContainer(invalidID); err == nil {
		t.Errorf("expected error when starting invalid container ID")
	}

	if err := StopContainer(invalidID); err == nil {
		t.Errorf("expected error when stopping invalid container ID")
	}

	if err := RestartContainer(invalidID); err == nil {
		t.Errorf("expected error when restarting invalid container ID")
	}

	if err := KillContainer(invalidID); err == nil {
		t.Errorf("expected error when killing invalid container ID")
	}

	if err := RemoveContainer(invalidID); err == nil {
		t.Errorf("expected error when removing invalid container ID")
	}

	if _, err := GetContainerLogs(invalidID, 10); err == nil {
		t.Errorf("expected error when fetching logs for invalid container ID")
	}

	if _, err := GetContainerDetail(invalidID); err == nil {
		t.Errorf("expected error when fetching details for invalid container ID")
	}
}

func TestContainerActions_Socket(t *testing.T) {
	origFinder := engine.DockerSocketFinder
	origFactory := engine.SocketClientFactory
	defer func() {
		engine.DockerSocketFinder = origFinder
		engine.SocketClientFactory = origFactory
	}()

	engine.DockerSocketFinder = func() string { return "/tmp/mock.sock" }
	engine.SocketClientFactory = func(_ string) *http.Client {
		return newMockHTTPClient(func(req *http.Request) (*http.Response, error) {
			if strings.Contains(req.URL.Path, "/containers/test-c/") {
				return mockStringResponse(http.StatusNoContent, ""), nil
			}
			return mockStringResponse(http.StatusNotFound, "not found"), nil
		})
	}

	if err := StartContainer("test-c"); err != nil {
		t.Errorf("StartContainer failed: %v", err)
	}
	if err := StopContainer("test-c"); err != nil {
		t.Errorf("StopContainer failed: %v", err)
	}
	if err := RestartContainer("test-c"); err != nil {
		t.Errorf("RestartContainer failed: %v", err)
	}
	if err := KillContainer("test-c"); err != nil {
		t.Errorf("KillContainer failed: %v", err)
	}
}

func TestContainerActions_CLIFallback(t *testing.T) {
	origFinder := engine.DockerSocketFinder
	origRunner := engine.DockerCLIRunner
	defer func() {
		engine.DockerSocketFinder = origFinder
		engine.DockerCLIRunner = origRunner
	}()

	engine.DockerSocketFinder = func() string { return "" }
	var lastAction string
	engine.DockerCLIRunner = func(_ context.Context, args ...string) ([]byte, error) {
		if len(args) > 0 {
			lastAction = args[0]
		}
		return []byte("ok"), nil
	}

	if err := StartContainer("test-cli"); err != nil || lastAction != "start" {
		t.Errorf("StartContainer fallback failed: %v, lastAction: %s", err, lastAction)
	}
	if err := StopContainer("test-cli"); err != nil || lastAction != "stop" {
		t.Errorf("StopContainer fallback failed: %v, lastAction: %s", err, lastAction)
	}
	if err := RestartContainer("test-cli"); err != nil || lastAction != "restart" {
		t.Errorf("RestartContainer fallback failed: %v, lastAction: %s", err, lastAction)
	}
	if err := KillContainer("test-cli"); err != nil || lastAction != "kill" {
		t.Errorf("KillContainer fallback failed: %v, lastAction: %s", err, lastAction)
	}
}

func TestRemoveContainer_Socket(t *testing.T) {
	origFinder := engine.DockerSocketFinder
	origFactory := engine.SocketClientFactory
	defer func() {
		engine.DockerSocketFinder = origFinder
		engine.SocketClientFactory = origFactory
	}()

	engine.DockerSocketFinder = func() string { return "/tmp/mock.sock" }
	engine.SocketClientFactory = func(_ string) *http.Client {
		return newMockHTTPClient(func(req *http.Request) (*http.Response, error) {
			if req.Method == http.MethodDelete && strings.Contains(req.URL.Path, "/containers/test-rm") {
				return mockStringResponse(http.StatusNoContent, ""), nil
			}
			return mockStringResponse(http.StatusNotFound, "not found"), nil
		})
	}

	if err := RemoveContainer("test-rm"); err != nil {
		t.Errorf("RemoveContainer socket failed: %v", err)
	}
}

func TestRemoveContainer_CLIFallback(t *testing.T) {
	origFinder := engine.DockerSocketFinder
	origRunner := engine.DockerCLIRunner
	defer func() {
		engine.DockerSocketFinder = origFinder
		engine.DockerCLIRunner = origRunner
	}()

	engine.DockerSocketFinder = func() string { return "" }
	engine.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
		return []byte("test-rm-cli"), nil
	}

	if err := RemoveContainer("test-rm-cli"); err != nil {
		t.Errorf("RemoveContainer CLI failed: %v", err)
	}
}

func TestContainerActions_EmptyCLIOutputError(t *testing.T) {
	origFinder := engine.DockerSocketFinder
	origRunner := engine.DockerCLIRunner
	defer func() {
		engine.DockerSocketFinder = origFinder
		engine.DockerCLIRunner = origRunner
	}()

	engine.DockerSocketFinder = func() string { return "" }
	engine.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
		return []byte("   "), errors.New("exit status 1")
	}

	if err := StartContainer("c-empty"); err == nil || !strings.Contains(err.Error(), "start container c-empty failed") || !strings.Contains(err.Error(), "exit status 1") {
		t.Errorf("expected contextual error from StartContainer, got: %v", err)
	}
	if err := RemoveContainer("c-empty"); err == nil || !strings.Contains(err.Error(), "remove container c-empty failed") || !strings.Contains(err.Error(), "exit status 1") {
		t.Errorf("expected contextual error from RemoveContainer, got: %v", err)
	}
}

func TestContainerActions_SeparateSocketAndCLITimeouts(t *testing.T) {
	origFinder := engine.DockerSocketFinder
	origFactory := engine.SocketClientFactory
	origRunner := engine.DockerCLIRunner
	defer func() {
		engine.DockerSocketFinder = origFinder
		engine.SocketClientFactory = origFactory
		engine.DockerCLIRunner = origRunner
	}()

	engine.DockerSocketFinder = func() string { return "/tmp/mock.sock" }
	engine.SocketClientFactory = func(_ string) *http.Client {
		return newMockHTTPClient(func(req *http.Request) (*http.Response, error) {
			if _, ok := req.Context().Deadline(); !ok {
				t.Errorf("expected socket request context to have deadline")
			}
			return nil, context.DeadlineExceeded
		})
	}

	cliCalled := false
	engine.DockerCLIRunner = func(ctx context.Context, args ...string) ([]byte, error) {
		cliCalled = true
		if ctx.Err() != nil {
			t.Errorf("expected fresh CLI context without inherited socket timeout error, got %v", ctx.Err())
		}
		if _, ok := ctx.Deadline(); !ok {
			t.Errorf("expected CLI fallback context to have explicit deadline")
		}
		return []byte("ok"), nil
	}

	if err := StartContainer("c-timeout"); err != nil {
		t.Fatalf("expected CLI fallback to succeed after socket timeout, got: %v", err)
	}
	if !cliCalled {
		t.Errorf("expected CLI fallback to be called")
	}
}
