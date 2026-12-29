package integration

import (
	"os"
	"strings"
	"testing"

	"github.com/AndreyJVM/container-ctl/internal/monitor/docker"
	"github.com/AndreyJVM/container-ctl/internal/monitor/lxc"
)

// TestRuntimeFixture only reads fixtures owned by a disposable CI runner.
func TestRuntimeFixture(t *testing.T) {
	runtime := os.Getenv("CTL_TEST_RUNTIME")
	if runtime == "" {
		t.Skip("requires a disposable runtime fixture")
	}
	if runtime == "lxc" {
		summary := lxc.GetSummary()
		if summary.Backend != lxc.BackendClassic || summary.Status != lxc.StatusAvailable {
			t.Fatalf("classic LXC listing failed: %+v", summary)
		}
		return
	}
	name := os.Getenv("CTL_TEST_NAME")
	if name == "" {
		t.Fatal("fixture name missing")
	}
	summary := docker.GetDockerSummary()
	if summary.IsPodman != (runtime == "podman") || summary.Status != docker.DockerStatusRunning {
		t.Fatalf("unexpected engine %s (podman=%t)", summary.Status, summary.IsPodman)
	}
	var id string
	for _, item := range summary.Containers {
		if item.Name == name {
			id = item.ID
		}
	}
	if id == "" {
		t.Fatal("fixture container not found")
	}
	detail, err := docker.GetContainerDetail(id)
	if err != nil || detail.ID == "" {
		t.Fatalf("fixture inspect failed: %v", err)
	}
	logs, err := docker.GetContainerLogs(id, 10)
	if err != nil || !strings.Contains(logs, "fixture-ready") {
		t.Fatalf("missing fixture logs: %v", err)
	}
	vols, err := docker.GetDockerVolumes()
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vols {
		if v.Name == name {
			return
		}
	}
	t.Fatal("fixture volume not found")
}
