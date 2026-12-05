package monitor_test

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"github.com/AndreyJVM/container-ctl/internal/monitor"
)

func TestFacadeExports(t *testing.T) {
	// Verify that key types are accessible through the monitor facade
	var (
		_ monitor.ContainerItem
		_ monitor.ContainerDetail
		_ monitor.DockerSummary
		_ monitor.DockerDiskUsage
		_ monitor.ComposeProject
		_ monitor.SwarmSummary
	)

	// Verify constants
	if monitor.StatusRunning != "running" {
		t.Errorf("expected StatusRunning == 'running', got %s", monitor.StatusRunning)
	}
	if monitor.StatusPartial != "partial" || monitor.StatusStopped != "stopped" {
		t.Errorf("unexpected compose statuses")
	}
	if monitor.ActionRestart != "restart" || monitor.ActionStop != "stop" || monitor.ActionStart != "start" || monitor.ActionDown != "down" {
		t.Errorf("unexpected compose actions")
	}

	// Verify health status parser
	if monitor.ParseHealthStatus("healthy") != monitor.HealthStatusHealthy {
		t.Errorf("expected HealthStatusHealthy")
	}
	if monitor.ParseHealthStatus("unhealthy") != monitor.HealthStatusUnhealthy {
		t.Errorf("expected HealthStatusUnhealthy")
	}
	if monitor.ParseHealthStatus("starting") != monitor.HealthStatusStarting {
		t.Errorf("expected HealthStatusStarting")
	}
	if monitor.ParseHealthStatus("unknown") != "" {
		t.Errorf("expected empty for unknown health")
	}

	// Verify exit code parser and container failed
	failed, code := monitor.ParseExitCode("Exited (137) 2 hours ago")
	if !failed || code != 137 {
		t.Errorf("expected failed=true, code=137, got %v, %d", failed, code)
	}
	failed, code = monitor.IsContainerFailed("exited", "Exited (1) 5 mins ago")
	if !failed || code != 1 {
		t.Errorf("expected failed=true, code=1, got %v, %d", failed, code)
	}

	// Verify format bytes
	if formatted := monitor.FormatBytes(1024 * 1024); formatted != "1.0 MB" {
		t.Errorf("expected '1.0 MB', got %s", formatted)
	}
	if formatted := monitor.FormatUintBytes(2 * 1024 * 1024); formatted != "2.0 MB" {
		t.Errorf("expected '2.0 MB', got %s", formatted)
	}

	// Verify socket & CLI checker and custom path
	if monitor.SocketDialTimeout <= 0 || monitor.SocketClientTimeout <= 0 {
		t.Errorf("expected positive socket timeouts")
	}
	monitor.SetCustomSocketPath("/tmp/custom.sock")
	monitor.ResetSocketClientsPool()
	monitor.SetCustomSocketPath("")

	_ = monitor.FindDockerSocket()
	_ = monitor.GetContainerCLI()
	if !monitor.IsPodmanSocket("/run/user/1000/podman/podman.sock") {
		t.Errorf("expected IsPodmanSocket to return true for podman socket")
	}
	restore := monitor.SetDockerCLIAvailableCheckerForTesting(func() bool { return true })
	if !monitor.IsDockerCLIAvailable() {
		t.Errorf("expected CLI to be available via mocked checker")
	}
	restore()

	// Verify exec command builders
	cmd := monitor.GetContainerExecCommand("c123")
	if cmd == nil || len(cmd.Args) == 0 {
		t.Errorf("expected valid exec command")
	}
	cmdOpt := monitor.GetContainerExecCommandWithOptions("c123", monitor.ExecOptions{
		Mode:      "custom",
		User:      "root",
		CustomCmd: "sh",
	})
	if cmdOpt == nil || len(cmdOpt.Args) == 0 {
		t.Errorf("expected valid exec command with options")
	}

	// Verify compose facade functions
	containers := []monitor.ContainerItem{
		{ID: "c1", Name: "proj_web_1", ComposeProject: "proj", ComposeService: "web", State: "running"},
	}
	projects := monitor.GetComposeProjects(containers)
	if len(projects) != 1 || projects[0].Name != "proj" {
		t.Errorf("expected 1 compose project 'proj'")
	}
	_, _ = monitor.GetComposeProjectLogs("proj", containers, 10)
	_ = monitor.RestartComposeProject("proj", containers)
	_ = monitor.StopComposeProject("proj", containers)
	_ = monitor.StartComposeProject("proj", containers)
	_ = monitor.DownComposeProject("proj", containers)

	// Verify swarm facade functions
	_ = monitor.GetSwarmSummary()
	_, _ = monitor.GetSwarmServiceLogs("srv1", 10)

	// Verify prune facade functions
	_, _ = monitor.PruneContainers()
	_, _ = monitor.PruneImages()
	_, _ = monitor.PruneVolumes()
	_, _ = monitor.PruneAll()

	// Verify docker client facade functions (safely invoked without panic)
	_ = monitor.GetDockerSummary()
	_, _ = monitor.GetContainerDetail("non-existent-id")
	_, _ = monitor.GetContainerLogs("non-existent-id", 5)
	_, _ = monitor.GetDockerImages()
	_ = monitor.RemoveDockerImage("non-existent-id", false)
	_ = monitor.RemoveDockerNetwork("non-existent-net")
	_ = monitor.RemoveDockerVolume("non-existent-vol", false)
	_, _ = monitor.GetDockerNetworks()
	_, _ = monitor.GetDockerVolumes()
	_, _ = monitor.GetDockerDiskUsage()
	_ = monitor.StartContainer("c1")
	_ = monitor.StopContainer("c1")
	_ = monitor.RestartContainer("c1")
	_ = monitor.KillContainer("c1")
	_ = monitor.RemoveContainer("c1")
}

func TestInspectAndCustomSocketFacade(t *testing.T) {
	_, _ = monitor.GetNetworkInspectJSON("bridge")
	_, _ = monitor.GetVolumeInspectJSON("my-vol")
	_ = monitor.ScaleSwarmService("service-1", 3)
	_ = monitor.MatchContainersForVolume("v", nil)
	_ = monitor.EnrichVolumesWithContainers(nil, nil)

	// Verify LXC facade exports safely via mocked hooks
	defer monitor.SetLxcGOOSForTesting(func() string { return "linux" })()
	defer monitor.SetLxcLookPathForTesting(func(bin string) (string, error) {
		if bin == "incus" {
			return "/usr/bin/incus", nil
		}
		return "", exec.ErrNotFound
	})()
	var lxcCalls []string
	defer monitor.SetLxcCommandRunnerForTesting(func(_ context.Context, name string, args ...string) ([]byte, []byte, error) {
		lxcCalls = append(lxcCalls, name+" "+strings.Join(args, " "))
		if len(args) > 0 && args[0] == "list" {
			return []byte(`[{"name":"web1","status":"Running","type":"container","state":{"status":"Running","pid":42}}]`), nil, nil
		}
		if len(args) > 0 && args[0] == "info" {
			return []byte("Name: web1\nStatus: RUNNING"), nil, nil
		}
		return nil, nil, nil
	})()

	if monitor.DetectLxcBackend() != monitor.LxcBackendIncus || !monitor.IsLxcAvailable() {
		t.Errorf("expected LXC incus backend available via facade")
	}
	if monitor.LxcAttachCommand("web1") != "incus exec web1 -- sh" {
		t.Errorf("unexpected LxcAttachCommand output: %q", monitor.LxcAttachCommand("web1"))
	}
	lxcSummary := monitor.GetLxcSummary()
	if !lxcSummary.Available || lxcSummary.RunningContainers != 1 || len(lxcSummary.Containers) != 1 {
		t.Errorf("unexpected GetLxcSummary facade result: %+v", lxcSummary)
	}
	if info, err := monitor.GetLxcContainerInfo("web1"); err != nil || !strings.Contains(info, "Name: web1") {
		t.Errorf("unexpected GetLxcContainerInfo facade result: %q %v", info, err)
	}
	if err := monitor.StartLxcContainer("web1"); err != nil {
		t.Errorf("StartLxcContainer error: %v", err)
	}
	if err := monitor.StopLxcContainer("web1"); err != nil {
		t.Errorf("StopLxcContainer error: %v", err)
	}
	if err := monitor.RestartLxcContainer("web1"); err != nil {
		t.Errorf("RestartLxcContainer error: %v", err)
	}
	if len(lxcCalls) != 5 {
		t.Errorf("expected 5 LXC facade calls, got %v", lxcCalls)
	}

	// Verify Compose command runner facade hook
	defer monitor.SetComposeCommandRunnerForTesting(func(_ context.Context, args ...string) ([]byte, error) {
		return []byte("compose-ok"), nil
	})()
	if err := monitor.StartComposeProject("proj", []monitor.ContainerItem{{ID: "c1", ComposeProject: "proj"}}); err != nil {
		t.Errorf("StartComposeProject with mock runner error: %v", err)
	}
}
