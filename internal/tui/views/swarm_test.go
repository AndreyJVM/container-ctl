package views

import (
	"strings"
	"testing"

	"github.com/AndreyJVM/container-ctl/internal/monitor"
	"github.com/AndreyJVM/container-ctl/internal/testutil"
	"github.com/AndreyJVM/container-ctl/internal/tui/components"
	"github.com/charmbracelet/lipgloss"
)

func TestRenderSwarm_InactiveCluster(t *testing.T) {
	t.Parallel()

	view := RenderSwarm(SwarmContext{
		Swarm: monitor.SwarmSummary{
			IsActive:      false,
			StatusDisplay: "Inactive",
		},
		FormatStatus: func(isActive bool) string {
			if isActive {
				return "Active"
			}
			return "Inactive"
		},
		Width: 80,
	})

	testutil.AssertContainsAll(t, view,
		"DOCKER SWARM CLUSTER",
		"Status: Inactive",
		"Host is not part of an active Swarm cluster.",
		"To initialize a cluster, run: docker swarm init",
	)

	if strings.Contains(view, "CLUSTER NODES:") || strings.Contains(view, "SWARM SERVICES:") {
		t.Errorf("expected nodes and services tables absent when swarm is inactive, got: %s", view)
	}
}

func TestRenderSwarm_ActiveClusterHeader(t *testing.T) {
	t.Parallel()

	view := RenderSwarm(SwarmContext{
		Swarm: monitor.SwarmSummary{
			IsActive:      true,
			NodesCount:    5,
			ManagersCount: 3,
		},
		FormatStatus: func(_ bool) string { return "Active (Leader)" },
		Width:        100,
	})

	testutil.AssertContainsAll(t, view,
		"DOCKER SWARM CLUSTER",
		"Status: Active (Leader)",
		"Cluster nodes: 5",
		"Managers: 3",
	)
}

func TestRenderSwarm_NodesTable(t *testing.T) {
	t.Parallel()

	nodes := []monitor.SwarmNode{
		{
			ID:           "node-leader-1",
			Hostname:     "manager-node-primary",
			Role:         "manager",
			State:        "ready",
			Availability: "active",
			ActiveTasks:  4,
			IsLeader:     true,
		},
		{
			ID:           "node-worker-2",
			Hostname:     "worker-long-hostname-overflow",
			Role:         "worker",
			State:        "ready",
			Availability: "", // empty availability should default to "active"
			ActiveTasks:  2,
			IsLeader:     false,
		},
	}

	view := RenderSwarm(SwarmContext{
		Swarm: monitor.SwarmSummary{
			IsActive:      true,
			NodesCount:    2,
			ManagersCount: 1,
			Nodes:         nodes,
		},
		FormatStatus: func(_ bool) string { return "Active" },
		Width:        120,
	})

	t.Run("headers and leader mark", func(t *testing.T) {
		t.Parallel()
		testutil.AssertContainsAll(t, view,
			"CLUSTER NODES:",
			"NODE ID", "HOSTNAME", "ROLE", "STATE", "AVAILABILITY", "TASKS", "LEADER",
			"node-leader-1",
			"[Leader]",
		)
	})

	t.Run("hostname truncation and empty availability fallback", func(t *testing.T) {
		t.Parallel()
		lines := strings.Split(view, "\n")
		var workerLine string
		for _, l := range lines {
			if strings.Contains(l, "node-worker-2") {
				workerLine = l
				break
			}
		}

		if workerLine == "" {
			t.Fatalf("could not find worker node line in view: %s", view)
		}
		// Hostname should be truncated to 18 chars
		if !strings.Contains(workerLine, "worker-long-hos...") {
			t.Errorf("expected truncated hostname in line, got: %q", workerLine)
		}
		// Empty availability should display "active"
		if !strings.Contains(workerLine, "active") {
			t.Errorf("expected default 'active' availability in line, got: %q", workerLine)
		}
		// Non-leader should not have [Leader]
		if strings.Contains(workerLine, "[Leader]") {
			t.Errorf("non-leader node should not have [Leader] tag, got: %q", workerLine)
		}
	})
}

func TestRenderSwarm_ServicesTableAndReplicas(t *testing.T) {
	t.Parallel()

	services := []monitor.SwarmService{
		{
			ID:              "svc-healthy",
			Name:            "web-frontend",
			Image:           "nginx:1.25-alpine",
			Mode:            "replicated",
			Replicas:        "3/3",
			RunningReplicas: 3,
			TargetReplicas:  3,
			Ports:           "80->80/tcp",
		},
		{
			ID:              "svc-degraded",
			Name:            "api-backend",
			Image:           "golang:1.22-alpine",
			Mode:            "replicated",
			Replicas:        "1/3",
			RunningReplicas: 1,
			TargetReplicas:  3,
			Ports:           "8080->8080/tcp",
		},
		{
			ID:              "svc-dead",
			Name:            "cache-redis",
			Image:           "redis:7.2",
			Mode:            "replicated",
			Replicas:        "0/2",
			RunningReplicas: 0,
			TargetReplicas:  2,
			Ports:           "6379->6379/tcp",
		},
		{
			ID:              "svc-global",
			Name:            "log-collector-daemon-long-name",
			Image:           "fluentbit:latest-release-tag",
			Mode:            "global",
			Replicas:        "5/5",
			RunningReplicas: 5,
			TargetReplicas:  0,
			Ports:           "",
		},
	}

	t.Run("cursor selection pointer on active row", func(t *testing.T) {
		t.Parallel()
		view0 := RenderSwarm(SwarmContext{
			Swarm: monitor.SwarmSummary{
				IsActive: true,
				Services: services,
			},
			CursorIdx:    0,
			FormatStatus: func(_ bool) string { return "Active" },
			Width:        120,
		})

		lines := strings.Split(view0, "\n")
		var line0, line1 string
		for _, l := range lines {
			if strings.Contains(l, "svc-healthy") {
				line0 = l
			}
			if strings.Contains(l, "svc-degraded") {
				line1 = l
			}
		}

		if !strings.Contains(line0, "► ") {
			t.Errorf("expected cursor pointer '► ' on row 0, got: %q", line0)
		}
		if strings.Contains(line1, "► ") {
			t.Errorf("did not expect cursor pointer on row 1, got: %q", line1)
		}
	})

	t.Run("replica status indicators and modes", func(t *testing.T) {
		t.Parallel()
		view := RenderSwarm(SwarmContext{
			Swarm: monitor.SwarmSummary{
				IsActive: true,
				Services: services,
			},
			CursorIdx:    1,
			FormatStatus: func(_ bool) string { return "Active" },
			Width:        120,
		})

		testutil.AssertContainsAll(t, view,
			"SWARM SERVICES:",
			"SERVICE ID", "NAME", "IMAGE", "MODE", "REPLICAS", "PORTS",
			"3/3",
			"1/3",
			"0/2",
			"5/5",
			"80->80/tcp",
		)
	})

	t.Run("truncation of service name and image", func(t *testing.T) {
		t.Parallel()
		view := RenderSwarm(SwarmContext{
			Swarm: monitor.SwarmSummary{
				IsActive: true,
				Services: services,
			},
			CursorIdx:    0,
			FormatStatus: func(_ bool) string { return "Active" },
			Width:        120,
		})

		// Name "log-collector-daemon-long-name" truncated to 18 chars
		if !strings.Contains(view, "log-collector-d...") {
			t.Errorf("expected truncated service name, got: %s", view)
		}
		// Image "fluentbit:latest-release-tag" truncated to 18 chars (15 + 3 dots)
		if !strings.Contains(view, "fluentbit:lates...") {
			t.Errorf("expected truncated service image, got: %s", view)
		}
	})
}

func TestRenderSwarm_WidthClamping(t *testing.T) {
	t.Parallel()

	swarm := monitor.SwarmSummary{
		IsActive: true,
		Nodes: []monitor.SwarmNode{
			{ID: "n1", Hostname: "host1"},
		},
		Services: []monitor.SwarmService{
			{ID: "s1", Name: "app1"},
		},
	}

	t.Run("narrow width clamps content divider to minimum 88 chars", func(t *testing.T) {
		t.Parallel()
		viewNarrow := RenderSwarm(SwarmContext{
			Swarm:        swarm,
			CursorIdx:    0,
			FormatStatus: func(_ bool) string { return "Active" },
			Width:        50,
		})

		expectedDivider := strings.Repeat("─", 88)
		if !strings.Contains(viewNarrow, expectedDivider) {
			t.Errorf("expected divider clamped to 88 chars, got: %s", viewNarrow)
		}
	})

	t.Run("wide width scales content divider", func(t *testing.T) {
		t.Parallel()
		viewWide := RenderSwarm(SwarmContext{
			Swarm:        swarm,
			CursorIdx:    0,
			FormatStatus: func(_ bool) string { return "Active" },
			Width:        140,
		})

		// contentWidth = max(140-4, 88) = 136
		expectedDivider := strings.Repeat("─", 136)
		if !strings.Contains(viewWide, expectedDivider) {
			t.Errorf("expected divider scaled to 136 chars, got: %s", viewWide)
		}
	})
}

func TestRenderSwarm_AlignmentAndWindowing(t *testing.T) {
	t.Parallel()

	nodes := []monitor.SwarmNode{
		{ID: "n1", Hostname: "mgr-1", Role: "manager", State: "ready", Availability: "active", ActiveTasks: 2, IsLeader: true},
		{ID: "n2", Hostname: "wrk-αβ", Role: "worker", State: "ready", Availability: "drain", ActiveTasks: 0},
	}
	services := []monitor.SwarmService{
		{ID: "svc-0", Name: "web-0", Image: "nginx:1", Mode: "replicated", Replicas: "1/1", RunningReplicas: 1, TargetReplicas: 1, Ports: "80->80"},
		{ID: "svc-1", Name: "api-1", Image: "go:1.22", Mode: "replicated", Replicas: "2/2", RunningReplicas: 2, TargetReplicas: 2, Ports: "8080->8080"},
		{ID: "svc-2", Name: "cache-2", Image: "redis:7", Mode: "replicated", Replicas: "0/1", RunningReplicas: 0, TargetReplicas: 1, Ports: "6379->6379"},
		{ID: "svc-3", Name: "worker-3", Image: "alpine", Mode: "replicated", Replicas: "1/2", RunningReplicas: 1, TargetReplicas: 2, Ports: "9000->9000"},
		{ID: "svc-4", Name: "cron-4", Image: "busybox", Mode: "global", Replicas: "1/1", RunningReplicas: 1, TargetReplicas: 0},
	}

	t.Run("node and service columns align visually on selected and unselected rows", func(t *testing.T) {
		t.Parallel()
		view := RenderSwarm(SwarmContext{
			Swarm: monitor.SwarmSummary{
				IsActive:      true,
				NodesCount:    2,
				ManagersCount: 1,
				Nodes:         nodes,
				Services:      services[:2],
			},
			CursorIdx:    0,
			FormatStatus: func(_ bool) string { return "Active" },
			Width:        120,
		})

		var nodeHeader, nodeWorker, svcHeader, svcSel, svcUnsel string
		for _, line := range strings.Split(components.StripANSI(view), "\n") {
			switch {
			case strings.Contains(line, "NODE ID"):
				nodeHeader = line
			case strings.Contains(line, "wrk-αβ"):
				nodeWorker = line
			case strings.Contains(line, "SERVICE ID"):
				svcHeader = line
			case strings.Contains(line, "svc-0"):
				svcSel = line
			case strings.Contains(line, "svc-1"):
				svcUnsel = line
			}
		}

		visualColOffset := func(line, needle string) int {
			idx := strings.Index(line, needle)
			if idx < 0 {
				return -1
			}
			return lipgloss.Width(line[:idx])
		}

		if visualColOffset(nodeWorker, "worker") != visualColOffset(nodeHeader, "ROLE") {
			t.Errorf("expected worker ROLE column aligned with header:\nhdr: %q\nrow: %q", nodeHeader, nodeWorker)
		}
		if visualColOffset(svcSel, "web-0") != visualColOffset(svcHeader, "NAME") ||
			visualColOffset(svcUnsel, "api-1") != visualColOffset(svcHeader, "NAME") {
			t.Errorf("expected service NAME column aligned with header:\nhdr:   %q\nsel:   %q\nunsel: %q", svcHeader, svcSel, svcUnsel)
		}
		if visualColOffset(svcSel, "80->80") != visualColOffset(svcHeader, "PORTS") ||
			visualColOffset(svcUnsel, "8080->8080") != visualColOffset(svcHeader, "PORTS") {
			t.Errorf("expected service PORTS column aligned with header:\nhdr:   %q\nsel:   %q\nunsel: %q", svcHeader, svcSel, svcUnsel)
		}
	})

	t.Run("MaxRows windows swarm services with badge and hints", func(t *testing.T) {
		t.Parallel()
		view := RenderSwarm(SwarmContext{
			Swarm: monitor.SwarmSummary{
				IsActive: true,
				Services: services,
			},
			CursorIdx:    3,
			FormatStatus: func(_ bool) string { return "Active" },
			Width:        120,
			MaxRows:      2,
		})

		testutil.AssertContainsAll(t, view, "[3-4 of 5]", "svc-2", "svc-3", "▲ 2 more above", "▼ 1 more below")
		if strings.Contains(view, "svc-0") || strings.Contains(view, "svc-4") {
			t.Errorf("did not expect off-window services in windowed swarm view:\n%s", view)
		}
	})
}
