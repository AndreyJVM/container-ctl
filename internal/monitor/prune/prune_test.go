package prune

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/AndreyJVM/container-ctl/internal/monitor/docker"
)

func TestPruneContainers_Socket(t *testing.T) {
	origFinder := docker.DockerSocketFinder
	origFactory := docker.SocketClientFactory
	defer func() {
		docker.DockerSocketFinder = origFinder
		docker.SocketClientFactory = origFactory
	}()

	docker.DockerSocketFinder = func() string { return "/tmp/mock-docker.sock" }
	docker.SocketClientFactory = func(_ string) *http.Client {
		return newMockHTTPClient(func(req *http.Request) (*http.Response, error) {
			if strings.Contains(req.URL.Path, "/containers/prune") {
				return mockJSONResponse(http.StatusOK, map[string]interface{}{
					"ContainersDeleted": []string{"c1", "c2"},
					"SpaceReclaimed":    2097152,
				}), nil
			}
			return mockStringResponse(http.StatusNotFound, "not found"), nil
		})
	}

	res, err := PruneContainers()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res, "2") || !strings.Contains(res, "2.0 MB") {
		t.Errorf("unexpected prune containers result: %s", res)
	}
}

func TestPruneContainers_CLIFallback(t *testing.T) {
	origFinder := docker.DockerSocketFinder
	origRunner := docker.DockerCLIRunner
	defer func() {
		docker.DockerSocketFinder = origFinder
		docker.DockerCLIRunner = origRunner
	}()

	docker.DockerSocketFinder = func() string { return "" }
	docker.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
		return []byte("Deleted Containers:\nabc\ndef\nTotal reclaimed space: 15.5MB"), nil
	}

	res, err := PruneContainers()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res, "15.5MB") {
		t.Errorf("unexpected CLI prune result: %s", res)
	}
}

func TestPruneContainers_CLIError(t *testing.T) {
	origFinder := docker.DockerSocketFinder
	origRunner := docker.DockerCLIRunner
	defer func() {
		docker.DockerSocketFinder = origFinder
		docker.DockerCLIRunner = origRunner
	}()

	docker.DockerSocketFinder = func() string { return "" }
	docker.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
		return []byte("docker daemon not running"), errors.New("exit status 1")
	}

	_, err := PruneContainers()
	if err == nil {
		t.Errorf("expected error when CLI prune fails")
	}
}

func TestPruneImages_Socket(t *testing.T) {
	origFinder := docker.DockerSocketFinder
	origFactory := docker.SocketClientFactory
	defer func() {
		docker.DockerSocketFinder = origFinder
		docker.SocketClientFactory = origFactory
	}()

	docker.DockerSocketFinder = func() string { return "/tmp/mock-docker.sock" }
	docker.SocketClientFactory = func(_ string) *http.Client {
		return newMockHTTPClient(func(req *http.Request) (*http.Response, error) {
			if strings.Contains(req.URL.Path, "/images/prune") {
				return mockJSONResponse(http.StatusOK, map[string]interface{}{
					"ImagesDeleted":  []map[string]interface{}{{"Deleted": "img1"}},
					"SpaceReclaimed": 5242880,
				}), nil
			}
			return mockStringResponse(http.StatusNotFound, "not found"), nil
		})
	}

	res, err := PruneImages()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res, "1") || !strings.Contains(res, "5.0 MB") {
		t.Errorf("unexpected prune images result: %s", res)
	}
}

func TestPruneImages_CLIFallback(t *testing.T) {
	origFinder := docker.DockerSocketFinder
	origRunner := docker.DockerCLIRunner
	defer func() {
		docker.DockerSocketFinder = origFinder
		docker.DockerCLIRunner = origRunner
	}()

	docker.DockerSocketFinder = func() string { return "" }
	docker.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
		return []byte("Total reclaimed space: 120MB"), nil
	}

	res, err := PruneImages()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res, "120MB") {
		t.Errorf("unexpected CLI prune images result: %s", res)
	}
}

func TestPruneImages_CLIError(t *testing.T) {
	origFinder := docker.DockerSocketFinder
	origRunner := docker.DockerCLIRunner
	defer func() {
		docker.DockerSocketFinder = origFinder
		docker.DockerCLIRunner = origRunner
	}()

	docker.DockerSocketFinder = func() string { return "" }
	docker.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
		return []byte("error pruning images"), errors.New("exit status 1")
	}

	_, err := PruneImages()
	if err == nil {
		t.Errorf("expected error when CLI image prune fails")
	}
}

func TestPruneVolumes_Socket(t *testing.T) {
	origFinder := docker.DockerSocketFinder
	origFactory := docker.SocketClientFactory
	defer func() {
		docker.DockerSocketFinder = origFinder
		docker.SocketClientFactory = origFactory
	}()

	docker.DockerSocketFinder = func() string { return "/tmp/mock-docker.sock" }
	docker.SocketClientFactory = func(_ string) *http.Client {
		return newMockHTTPClient(func(req *http.Request) (*http.Response, error) {
			if strings.Contains(req.URL.Path, "/volumes/prune") {
				return mockJSONResponse(http.StatusOK, map[string]interface{}{
					"VolumesDeleted": []string{"v1", "v2"},
					"SpaceReclaimed": 10485760,
				}), nil
			}
			return mockStringResponse(http.StatusNotFound, "not found"), nil
		})
	}

	res, err := PruneVolumes()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res, "2") || !strings.Contains(res, "10.0 MB") {
		t.Errorf("unexpected prune volumes result: %s", res)
	}
}

func TestPruneVolumes_CLIFallback(t *testing.T) {
	origFinder := docker.DockerSocketFinder
	origRunner := docker.DockerCLIRunner
	defer func() {
		docker.DockerSocketFinder = origFinder
		docker.DockerCLIRunner = origRunner
	}()

	docker.DockerSocketFinder = func() string { return "" }
	docker.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
		return []byte("Total reclaimed space: 50MB"), nil
	}

	res, err := PruneVolumes()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res, "50MB") {
		t.Errorf("unexpected CLI prune volumes result: %s", res)
	}
}

func TestPruneVolumes_CLIError(t *testing.T) {
	origFinder := docker.DockerSocketFinder
	origRunner := docker.DockerCLIRunner
	defer func() {
		docker.DockerSocketFinder = origFinder
		docker.DockerCLIRunner = origRunner
	}()

	docker.DockerSocketFinder = func() string { return "" }
	docker.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
		return []byte("error pruning volumes"), errors.New("exit status 1")
	}

	_, err := PruneVolumes()
	if err == nil {
		t.Errorf("expected error when CLI volume prune fails")
	}
}

func TestPruneAll_Socket(t *testing.T) {
	origFinder := docker.DockerSocketFinder
	origFactory := docker.SocketClientFactory
	defer func() {
		docker.DockerSocketFinder = origFinder
		docker.SocketClientFactory = origFactory
	}()

	docker.DockerSocketFinder = func() string { return "/tmp/mock-docker.sock" }
	docker.SocketClientFactory = func(_ string) *http.Client {
		return newMockHTTPClient(func(req *http.Request) (*http.Response, error) {
			path := req.URL.Path
			switch {
			case strings.Contains(path, "/containers/prune"):
				return mockJSONResponse(http.StatusOK, map[string]interface{}{
					"ContainersDeleted": []string{"c1"},
					"SpaceReclaimed":    1048576,
				}), nil
			case strings.Contains(path, "/images/prune"):
				return mockJSONResponse(http.StatusOK, map[string]interface{}{
					"ImagesDeleted":  []map[string]interface{}{{"Deleted": "i1"}},
					"SpaceReclaimed": 2097152,
				}), nil
			case strings.Contains(path, "/volumes/prune"):
				return mockJSONResponse(http.StatusOK, map[string]interface{}{
					"VolumesDeleted": []string{"v1"},
					"SpaceReclaimed": 3145728,
				}), nil
			case strings.Contains(path, "/build/prune"):
				return mockJSONResponse(http.StatusOK, map[string]interface{}{
					"CachesDeleted":  []string{"bc1", "bc2"},
					"SpaceReclaimed": 4194304,
				}), nil
			default:
				return mockStringResponse(http.StatusNotFound, "not found"), nil
			}
		})
	}

	res, err := PruneAll()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res, "containers") || !strings.Contains(res, "images") ||
		!strings.Contains(res, "volumes") || !strings.Contains(res, "Build cache") {
		t.Errorf("unexpected PruneAll result: %s", res)
	}
}

func TestPruneAll_CLIFallback(t *testing.T) {
	origFinder := docker.DockerSocketFinder
	origRunner := docker.DockerCLIRunner
	defer func() {
		docker.DockerSocketFinder = origFinder
		docker.DockerCLIRunner = origRunner
	}()

	docker.DockerSocketFinder = func() string { return "" }
	docker.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
		return []byte("Total reclaimed space: 250MB"), nil
	}

	res, err := PruneAll()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res, "250MB") {
		t.Errorf("unexpected CLI prune all result: %s", res)
	}
}

func TestPruneAll_CLIError(t *testing.T) {
	origFinder := docker.DockerSocketFinder
	origRunner := docker.DockerCLIRunner
	defer func() {
		docker.DockerSocketFinder = origFinder
		docker.DockerCLIRunner = origRunner
	}()

	docker.DockerSocketFinder = func() string { return "" }
	docker.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
		return []byte("error pruning all"), errors.New("exit status 1")
	}

	_, err := PruneAll()
	if err == nil {
		t.Errorf("expected error when CLI prune all fails")
	}
}

func TestFormatPruneCLIOutput(t *testing.T) {
	outputWithReclaimed := "Deleted Containers:\nabc123\nTotal reclaimed space: 14.5MB"
	res := formatPruneCLIOutput(outputWithReclaimed, "containers")
	if !strings.Contains(res, "14.5MB") || !strings.Contains(res, "containers") {
		t.Errorf("unexpected output: %s", res)
	}

	outputWithoutReclaimed := "Deleted Images: 0"
	res2 := formatPruneCLIOutput(outputWithoutReclaimed, "images")
	if !strings.Contains(res2, "successfully") {
		t.Errorf("unexpected fallback output: %s", res2)
	}
}

func TestPruneResources_MalformedJSON_Fallback(t *testing.T) {
	origFinder := docker.DockerSocketFinder
	origFactory := docker.SocketClientFactory
	origRunner := docker.DockerCLIRunner
	defer func() {
		docker.DockerSocketFinder = origFinder
		docker.SocketClientFactory = origFactory
		docker.DockerCLIRunner = origRunner
	}()

	docker.DockerSocketFinder = func() string { return "/tmp/mock-docker.sock" }
	docker.SocketClientFactory = func(_ string) *http.Client {
		return newMockHTTPClient(func(_ *http.Request) (*http.Response, error) {
			return mockStringResponse(http.StatusOK, "{malformed json"), nil
		})
	}
	docker.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
		return []byte("Total reclaimed space: 10MB"), nil
	}

	// 1. Containers malformed json
	res, err := PruneContainers()
	if err != nil || !strings.Contains(res, "10MB") {
		t.Fatalf("expected fallback to CLI on malformed containers json, got: %s (err: %v)", res, err)
	}

	// 2. Images malformed json
	res, err = PruneImages()
	if err != nil || !strings.Contains(res, "10MB") {
		t.Fatalf("expected fallback to CLI on malformed images json, got: %s (err: %v)", res, err)
	}

	// 3. Volumes malformed json
	res, err = PruneVolumes()
	if err != nil || !strings.Contains(res, "10MB") {
		t.Fatalf("expected fallback to CLI on malformed volumes json, got: %s (err: %v)", res, err)
	}
}

func TestPruneBuildCacheSocket_EdgeCases(t *testing.T) {
	origFactory := docker.SocketClientFactory
	defer func() { docker.SocketClientFactory = origFactory }()

	t.Run("status non-200 returns empty string", func(t *testing.T) {
		docker.SocketClientFactory = func(_ string) *http.Client {
			return newMockHTTPClient(func(_ *http.Request) (*http.Response, error) {
				return mockStringResponse(http.StatusNotFound, "not found"), nil
			})
		}
		res := pruneBuildCacheSocket("/tmp/mock.sock")
		if res != "" {
			t.Errorf("expected empty string on 404, got %q", res)
		}
	})

	t.Run("client error returns empty string", func(t *testing.T) {
		docker.SocketClientFactory = func(_ string) *http.Client {
			return newMockHTTPClient(func(_ *http.Request) (*http.Response, error) {
				return nil, errors.New("timeout")
			})
		}
		res := pruneBuildCacheSocket("/tmp/mock.sock")
		if res != "" {
			t.Errorf("expected empty string on error, got %q", res)
		}
	})

	t.Run("empty caches deleted list returns empty string", func(t *testing.T) {
		docker.SocketClientFactory = func(_ string) *http.Client {
			return newMockHTTPClient(func(_ *http.Request) (*http.Response, error) {
				return mockJSONResponse(http.StatusOK, map[string]interface{}{
					"CachesDeleted":  []string{},
					"SpaceReclaimed": 0,
				}), nil
			})
		}
		res := pruneBuildCacheSocket("/tmp/mock.sock")
		if res != "" {
			t.Errorf("expected empty string on empty cache list, got %q", res)
		}
	})
}

type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func newMockHTTPClient(fn roundTripFunc) *http.Client {
	return &http.Client{
		Transport: fn,
	}
}

func mockJSONResponse(statusCode int, obj interface{}) *http.Response {
	data, _ := json.Marshal(obj)
	return &http.Response{
		StatusCode: statusCode,
		Body:       io.NopCloser(bytes.NewReader(data)),
		Header:     make(http.Header),
	}
}

func mockStringResponse(statusCode int, body string) *http.Response {
	return &http.Response{
		StatusCode: statusCode,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     make(http.Header),
	}
}

func TestPrune_EmptyCLIOutputError(t *testing.T) {
	origFinder := docker.DockerSocketFinder
	origRunner := docker.DockerCLIRunner
	defer func() {
		docker.DockerSocketFinder = origFinder
		docker.DockerCLIRunner = origRunner
	}()

	docker.DockerSocketFinder = func() string { return "" }
	docker.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
		return []byte("\n"), errors.New("exit status 1")
	}

	if _, err := PruneContainers(); err == nil || !strings.Contains(err.Error(), "prune containers failed") || !strings.Contains(err.Error(), "exit status 1") {
		t.Errorf("expected contextual error from PruneContainers, got: %v", err)
	}
	if _, err := PruneAll(); err == nil || !strings.Contains(err.Error(), "prune system failed") || !strings.Contains(err.Error(), "exit status 1") {
		t.Errorf("expected contextual error from PruneAll, got: %v", err)
	}
}
