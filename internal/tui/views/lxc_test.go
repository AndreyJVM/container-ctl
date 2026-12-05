package views

import (
	"strings"
	"testing"

	"github.com/AndreyJVM/container-ctl/internal/monitor"
	"github.com/AndreyJVM/container-ctl/internal/testutil"
)

func TestRenderLxc_StatesAndDetails(t *testing.T) {
	t.Parallel()

	t.Run("not installed state shows supported CLIs", func(t *testing.T) {
		t.Parallel()
		out := RenderLxc(LxcContext{
			Summary: monitor.LxcSummary{
				Available: false,
				Status:    monitor.LxcStatusNotInstalled,
				Error:     "no LXC runtime detected",
			},
			Width: 100,
		})
		testutil.AssertContainsAll(t, out, "LINUX LXC CONTAINERS (0)", "not detected", "incus", "lxc-ls")
	})

	t.Run("permission denied state shows group hint", func(t *testing.T) {
		t.Parallel()
		out := RenderLxc(LxcContext{
			Summary: monitor.LxcSummary{
				Available: true,
				Status:    monitor.LxcStatusPermissionDenied,
				Backend:   monitor.LxcBackendIncus,
				Error:     "permission denied",
			},
			Width: 100,
		})
		testutil.AssertContainsAll(t, out, "[incus]", "Permission denied", "incus-admin/lxd")
	})

	t.Run("error state shows error message", func(t *testing.T) {
		t.Parallel()
		out := RenderLxc(LxcContext{
			Summary: monitor.LxcSummary{
				Available: true,
				Status:    monitor.LxcStatusError,
				Backend:   monitor.LxcBackendLXD,
				Error:     "daemon connection failed",
			},
			Width: 100,
		})
		testutil.AssertContainsAll(t, out, "[lxd]", "daemon connection failed")
	})
}

func TestRenderLxc_TableAndFiltering(t *testing.T) {
	t.Parallel()

	containers := []monitor.LxcContainer{
		{
			Name:          "web-01",
			State:         "running",
			Type:          "container",
			IPv4:          "10.0.3.10",
			IPv6:          "fd42::10",
			PID:           1234,
			MemoryDisplay: "128.0 MB",
			Autostart:     "yes",
			Image:         "ubuntu/24.04",
			Architecture:  "x86_64",
			CreatedAt:     "2026-11-29",
			Backend:       "incus",
		},
		{
			Name:    "db-01",
			State:   "stopped",
			Type:    "virtual-machine",
			Backend: "incus",
		},
	}

	out := RenderLxc(LxcContext{
		Summary: monitor.LxcSummary{
			Available:         true,
			Status:            monitor.LxcStatusAvailable,
			Backend:           monitor.LxcBackendIncus,
			RunningContainers: 1,
			StoppedContainers: 1,
			Containers:        containers,
		},
		Containers: containers,
		TotalCount: 2,
		CursorIdx:  0,
		Width:      110,
		MaxRows:    1,
	})
	testutil.AssertContainsAll(t, out,
		"LINUX LXC CONTAINERS (2)",
		"[incus]",
		"1 running",
		"1 stopped",
		"[1-1 of 2]",
		"web-01",
		"10.0.3.10",
		"128.0 MB",
		"more below",
		"SELECTED LXC CONTAINER: web-01",
		"ubuntu/24.04",
	)

	// Hidden details & active filter empty state
	filteredEmpty := RenderLxc(LxcContext{
		Summary: monitor.LxcSummary{
			Available: true,
			Status:    monitor.LxcStatusAvailable,
			Backend:   monitor.LxcBackendClassic,
		},
		TotalCount:  2,
		FilterQuery: "nomatch",
		HideDetails: true,
		Width:       0,
	})
	testutil.AssertContainsAll(t, filteredEmpty, "Filter: nomatch", "Found: 0 of 2", "No LXC containers found matching")
	if strings.Contains(filteredEmpty, "SELECTED LXC CONTAINER") {
		t.Errorf("did not expect details card when HideDetails=true")
	}

	// Empty list without filter
	emptyNoFilter := RenderLxc(LxcContext{
		Summary: monitor.LxcSummary{
			Available: true,
			Status:    monitor.LxcStatusAvailable,
			Backend:   monitor.LxcBackendIncus,
		},
		Width: 90,
	})
	testutil.AssertContainsAll(t, emptyNoFilter, "No LXC containers found.")

	// Error state with empty error message uses "unknown error"
	errUnknown := RenderLxc(LxcContext{
		Summary: monitor.LxcSummary{
			Available: true,
			Status:    monitor.LxcStatusError,
			Backend:   monitor.LxcBackendLXD,
		},
		Width: 90,
	})
	testutil.AssertContainsAll(t, errUnknown, "unknown error")

	// Scrolled windowing ("more above") + remaining states + secret masking in Image field
	many := []monitor.LxcContainer{
		{Name: "c1", State: "frozen", Backend: "incus"},
		{Name: "c2", State: "starting", Backend: "incus"},
		{Name: "c3", State: "stopping", Backend: "incus"},
		{Name: "c4", State: "error", Backend: "incus", Image: "https://user:secret_img_pw@repo.internal/img"},
	}
	scrolled := RenderLxc(LxcContext{
		Summary: monitor.LxcSummary{
			Available: true,
			Status:    monitor.LxcStatusAvailable,
			Backend:   monitor.LxcBackendIncus,
		},
		Containers: many,
		TotalCount: len(many),
		CursorIdx:  3,
		Width:      100,
		MaxRows:    2,
	})
	testutil.AssertContainsAll(t, scrolled, "more above", "SELECTED LXC CONTAINER: c4")
	if strings.Contains(scrolled, "secret_img_pw") {
		t.Errorf("RenderLxc leaked secret in Image field:\n%s", scrolled)
	}
}
