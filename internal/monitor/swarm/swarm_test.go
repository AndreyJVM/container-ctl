package swarm

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/AndreyJVM/container-ctl/internal/monitor/docker"
)

func TestGetSwarmSummary(t *testing.T) {
	summary := GetSwarmSummary()
	// Should safely return summary without panic
	if summary.Text == "" {
		t.Errorf("expected non-empty Swarm summary text")
	}
}

func TestGetSwarmSummary_SocketActive(t *testing.T) {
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
			case strings.Contains(path, "/info"):
				return mockStringResponse(http.StatusOK, `{
					"Swarm": {
						"LocalNodeState": "active",
						"ControlAvailable": true,
						"NodeID": "mgrnode12345678",
						"Nodes": 3,
						"Managers": 1
					}
				}`), nil
			case strings.Contains(path, "/tasks"):
				return mockStringResponse(http.StatusOK, `[
					{"ID":"t1","ServiceID":"s1","NodeID":"mgrnode12345678","Status":{"State":"running"}}
				]`), nil
			case strings.Contains(path, "/nodes"):
				return mockStringResponse(http.StatusOK, `[
					{"ID":"mgrnode12345678","Spec":{"Role":"manager"},"Description":{"Hostname":"master-1"},"Status":{"State":"ready"},"ManagerStatus":{"Leader":true}}
				]`), nil
			case strings.Contains(path, "/services"):
				return mockStringResponse(http.StatusOK, `[
					{"ID":"s1","Spec":{"Name":"web","TaskTemplate":{"ContainerSpec":{"Image":"nginx"}},"Mode":{"Replicated":{"Replicas":1}}}}
				]`), nil
			default:
				return mockStringResponse(http.StatusNotFound, "not found"), nil
			}
		})
	}

	summary := GetSwarmSummary()
	if !summary.IsActive || !summary.IsManager {
		t.Errorf("expected active manager Swarm summary, got %+v", summary)
	}
	if summary.NodesCount != 3 || len(summary.Nodes) != 1 || len(summary.Services) != 1 {
		t.Errorf("unexpected counts: nodes=%d, services=%d", len(summary.Nodes), len(summary.Services))
	}
	if !strings.Contains(summary.Text, "3 nodes") {
		t.Errorf("unexpected summary text: %s", summary.Text)
	}
}

func TestGetSwarmSummary_CLIFallback(t *testing.T) {
	origFinder := docker.DockerSocketFinder
	origRunner := docker.DockerCLIRunner
	defer func() {
		docker.DockerSocketFinder = origFinder
		docker.DockerCLIRunner = origRunner
	}()

	docker.DockerSocketFinder = func() string { return "" }
	docker.DockerCLIRunner = func(_ context.Context, args ...string) ([]byte, error) {
		if len(args) > 0 {
			switch args[0] {
			case "info":
				return []byte("active true 4 2"), nil
			case "node":
				return []byte(`{"ID":"node1234567890","Hostname":"mgr-1","Status":"Ready","Availability":"Active","ManagerStatus":"Leader"}` + "\n"), nil
			case "service":
				return []byte(`{"ID":"svc1234567890","Name":"web","Mode":"replicated","Replicas":"2/2","Image":"nginx:alpine","Ports":""}` + "\n"), nil
			}
		}
		return []byte(""), nil
	}

	summary := GetSwarmSummary()
	if !summary.IsActive || !summary.IsManager {
		t.Errorf("expected active manager Swarm summary from CLI: %+v", summary)
	}
	if summary.NodesCount != 4 || summary.ManagersCount != 2 {
		t.Errorf("expected 4 nodes, 2 managers, got %d/%d", summary.NodesCount, summary.ManagersCount)
	}
	if len(summary.Nodes) != 1 || summary.Nodes[0].Role != "manager" || !summary.Nodes[0].IsLeader {
		t.Errorf("expected 1 parsed leader manager node, got %+v", summary.Nodes)
	}
	if len(summary.Services) != 1 || summary.Services[0].Name != "web" {
		t.Errorf("expected 1 parsed service, got %+v", summary.Services)
	}
}

func TestGetSwarmSummary_CLIFallback_Inactive(t *testing.T) {
	origFinder := docker.DockerSocketFinder
	origRunner := docker.DockerCLIRunner
	defer func() {
		docker.DockerSocketFinder = origFinder
		docker.DockerCLIRunner = origRunner
	}()

	docker.DockerSocketFinder = func() string { return "" }
	docker.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
		return []byte("inactive false 0 0"), nil
	}

	summary := GetSwarmSummary()
	if summary.IsActive {
		t.Errorf("expected inactive Swarm summary from CLI")
	}
	if !strings.Contains(summary.Text, "not active") {
		t.Errorf("expected inactive text, got %q", summary.Text)
	}
}

func TestFetchSocketAPI_Errors(t *testing.T) {
	// Nil client
	if _, err := fetchSocketAPI(nil, "/test", swarmTimeout); err == nil {
		t.Errorf("expected error for nil client")
	}

	// Non-200 status code
	client404 := newMockHTTPClient(func(_ *http.Request) (*http.Response, error) {
		return mockStringResponse(http.StatusNotFound, "not found"), nil
	})
	if _, err := fetchSocketAPI(client404, "/test", swarmTimeout); err == nil {
		t.Errorf("expected error for 404 response")
	}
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

func TestFetchSocketAPI_ExceedsLimit(t *testing.T) {
	oversized := bytes.Repeat([]byte("a"), int(docker.MaxAPIResponseBytes)+1)
	client := newMockHTTPClient(func(_ *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(bytes.NewReader(oversized)),
			Header:     make(http.Header),
		}, nil
	})
	if _, err := fetchSocketAPI(client, "/nodes", swarmTimeout); err == nil || !strings.Contains(err.Error(), "byte limit") {
		t.Errorf("expected byte limit error, got %v", err)
	}
}

func TestSwarmCLI_EmptyOutputErrors(t *testing.T) {
	origFinder := docker.DockerSocketFinder
	origRunner := docker.DockerCLIRunner
	defer func() {
		docker.DockerSocketFinder = origFinder
		docker.DockerCLIRunner = origRunner
	}()

	docker.DockerSocketFinder = func() string { return "" }
	docker.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
		return []byte("   "), context.DeadlineExceeded
	}

	if _, err := GetSwarmServiceLogs("svc-1", 10); err == nil || !strings.Contains(err.Error(), "get swarm service logs svc-1 failed") {
		t.Errorf("expected contextual error from GetSwarmServiceLogs, got: %v", err)
	}
	if err := ScaleSwarmService("svc-1", 2); err == nil || !strings.Contains(err.Error(), "scale swarm service svc-1 failed") {
		t.Errorf("expected contextual error from ScaleSwarmService, got: %v", err)
	}
}
