package views

import (
	"strings"
	"testing"

	"github.com/AndreyJVM/container-ctl/internal/monitor"
	"github.com/AndreyJVM/container-ctl/internal/testutil"
)

func TestRenderDockerView(t *testing.T) {
	// Empty
	emptyView := RenderDocker(DockerContext{
		DockerInfo: monitor.DockerSummary{Status: "running"},
	})
	if !strings.Contains(emptyView, "No running containers found.") {
		t.Errorf("expected no containers running in docker view, got: %s", emptyView)
	}

	// Containers table with details panel using fixture builder
	containers := []monitor.ContainerItem{
		testutil.AContainer(
			testutil.WithID("c12345678901"),
			testutil.WithName("api-server"),
			testutil.WithImage("golang:alpine"),
			testutil.WithMetrics(12.5, 250.0, 1024.0),
			testutil.WithPorts("8080->8080/tcp"),
			testutil.WithMounts("/vol -> /app (rw)"),
			testutil.WithCompose("my-app", "api"),
			testutil.WithNetworkIO(1024*1024, 2048*1024),
			testutil.WithBlockIO(512*1024, 1536*1024),
		),
	}

	view := RenderDocker(DockerContext{
		DockerInfo:           monitor.DockerSummary{Status: "running", Containers: containers, ImagesCount: 5, Version: "27.1.0"},
		Containers:           containers,
		TotalContainersCount: 1,
		CursorIdx:            0,
		Width:                100,
	})

	testutil.AssertContainsAll(t, view,
		"api-server",
		"[healthy]",
		"8080->8080/tcp",
		"/vol -> /app (rw)",
		"my-app",
		"Net I/O:",
		"1.0 MB / 2.0 MB",
		"Block I/O:",
		"512.0 KB / 1.5 MB",
	)
}

func TestFormatContainerStatus(t *testing.T) {
	tests := []struct {
		state     string
		health    string
		rawStatus string
		expected  string
	}{
		{"running", "healthy", "Up 2 hours (healthy)", "● [healthy]"},
		{"running", "unhealthy", "Up 2 hours (unhealthy)", "▲ [unhealthy]"},
		{"running", "starting", "Up 2 minutes (health: starting)", "⏳ [starting]"},
		{"running", "", "Up 5 hours", "● running"},
		{"paused", "", "Paused", "⏸ paused"},
		{"restarting", "", "Restarting (1) 2s ago", "↻ restarting"},
		{"dead", "", "Dead", "✖ dead"},
		{"exited", "", "Exited (1) 5 seconds ago", "✖ failed (1)"},
		{"exited", "", "Exited (137) 10 seconds ago", "✖ failed (137)"},
		{"exited", "", "Exited (0) 10 minutes ago", "○ exited (0)"},
		{"exited", "", "", "○ exited"},
		{"", "", "", "○ stopped"},
	}

	for _, tc := range tests {
		var text string
		if tc.rawStatus != "" {
			text, _ = formatContainerStatus(tc.state, tc.health, tc.rawStatus)
		} else {
			text, _ = formatContainerStatus(tc.state, tc.health)
		}
		if text != tc.expected {
			t.Errorf("formatContainerStatus(%q, %q, %q) = %q, expected %q", tc.state, tc.health, tc.rawStatus, text, tc.expected)
		}
	}
}

func TestFormatContainerMetrics(t *testing.T) {
	// Stopped container
	cpu, mem := formatContainerMetrics(monitor.ContainerItem{State: "exited"})
	if cpu != "-" || mem != "-" {
		t.Errorf("expected - and - for stopped container, got %s and %s", cpu, mem)
	}

	// Running with limit (< 1024MB)
	cpu, mem = formatContainerMetrics(monitor.ContainerItem{
		State:      "running",
		CPUPerc:    15.5,
		MemUsageMB: 120.0,
		MemLimitMB: 512.0,
		MemPerc:    23.4,
	})
	if cpu != "15.5%" || mem != "120.0M" {
		t.Errorf("unexpected metrics format: %s, %s", cpu, mem)
	}

	// Running with large memory (>= 1024MB)
	_, memGigabytes := formatContainerMetrics(monitor.ContainerItem{
		State:      "running",
		MemUsageMB: 2048.0,
	})
	if memGigabytes != "2.00G" {
		t.Errorf("expected 2.00G, got: %s", memGigabytes)
	}

	// Running without limit (MemLimitMB == 0)
	_, memNoLimit := formatContainerMetrics(monitor.ContainerItem{
		State:      "running",
		MemUsageMB: 64.0,
		MemLimitMB: 0,
	})
	if memNoLimit != "64.0M" {
		t.Errorf("expected 64.0M, got: %s", memNoLimit)
	}
}

func TestStyleCPU(t *testing.T) {
	// Stopped container returns DimStyle
	stopped := styleCPU(99.0, "exited", "  99.0%")
	if !strings.Contains(stopped, "99.0%") {
		t.Errorf("expected formatted string in output, got: %s", stopped)
	}

	// Running >= 80
	high := styleCPU(85.0, "running", "  85.0%")
	if !strings.Contains(high, "85.0%") {
		t.Errorf("expected formatted string in output, got: %s", high)
	}

	// Running >= 50
	mid := styleCPU(60.0, "running", "  60.0%")
	if !strings.Contains(mid, "60.0%") {
		t.Errorf("expected formatted string in output, got: %s", mid)
	}

	// Running normal
	low := styleCPU(20.0, "running", "  20.0%")
	if !strings.Contains(low, "20.0%") {
		t.Errorf("expected formatted string in output, got: %s", low)
	}
}

func TestStyleMem(t *testing.T) {
	// Stopped container returns DimStyle
	stopped := styleMem(100.0, 50.0, "exited", "  100.0M")
	if !strings.Contains(stopped, "100.0M") {
		t.Errorf("expected formatted string, got: %s", stopped)
	}

	// Running >= 85
	high := styleMem(900.0, 90.0, "running", "  900.0M")
	if !strings.Contains(high, "900.0M") {
		t.Errorf("expected formatted string, got: %s", high)
	}

	// Running >= 70
	warn := styleMem(750.0, 75.0, "running", "  750.0M")
	if !strings.Contains(warn, "750.0M") {
		t.Errorf("expected formatted string, got: %s", warn)
	}

	// Running normal
	normal := styleMem(200.0, 20.0, "running", "  200.0M")
	if !strings.Contains(normal, "200.0M") {
		t.Errorf("expected formatted string, got: %s", normal)
	}
}

func TestRenderDockerView_EdgeCases(t *testing.T) {
	// 1. Daemon down
	downView := RenderDocker(DockerContext{
		DockerInfo: monitor.DockerSummary{Status: "stopped"},
	})
	if !strings.Contains(downView, "Docker") {
		t.Errorf("expected daemon down notice, got: %s", downView)
	}

	// 2. Filter active with results and sorting badge
	containers := []monitor.ContainerItem{
		{ID: "c1", Name: "app", State: "running", Ports: "80:80"},
	}
	filteredView := RenderDocker(DockerContext{
		DockerInfo:           monitor.DockerSummary{Status: "running", Containers: containers},
		Containers:           containers,
		TotalContainersCount: 1,
		CursorIdx:            -1, // Edge case: invalid negative cursor should not panic
		FilterQuery:          "app",
		SortMode:             1,
		SortNames:            []string{"Default", "CPU"},
	})
	if !strings.Contains(filteredView, "Filter:") || !strings.Contains(filteredView, "Sort:") {
		t.Errorf("expected filter and sort badges, got: %s", filteredView)
	}

	// 3. Filter mode active (IsFiltering == true)
	filteringView := RenderDocker(DockerContext{
		DockerInfo:  monitor.DockerSummary{Status: "running", Containers: containers},
		Containers:  containers,
		IsFiltering: true,
		FilterQuery: "ap",
	})
	if !strings.Contains(filteringView, "[Search: ap") {
		t.Errorf("expected search prompt in filtering view, got: %s", filteringView)
	}

	// 4. No containers matched filter
	noMatchView := RenderDocker(DockerContext{
		DockerInfo:  monitor.DockerSummary{Status: "running", Containers: containers},
		Containers:  nil,
		FilterQuery: "xyz",
	})
	if !strings.Contains(noMatchView, "No containers found matching") {
		t.Errorf("expected no match notice, got: %s", noMatchView)
	}

	// 5. Cursor out of bounds should not panic
	outOfBoundsView := RenderDocker(DockerContext{
		DockerInfo: monitor.DockerSummary{Status: "running", Containers: containers},
		Containers: containers,
		CursorIdx:  999,
	})
	if !strings.Contains(outOfBoundsView, "app") {
		t.Errorf("expected container row in view, got: %s", outOfBoundsView)
	}
}

func TestCleanTablePorts(t *testing.T) {
	cases := []struct {
		input    string
		expected string
	}{
		{"", "-"},
		{"   ", "-"},
		{"80/tcp", "80/tcp"},
		{"0.0.0.0:8080->8080/tcp", "8080->8080/tcp"},
		{"0.0.0.0:8080->8080/tcp, [::]:8080->8080/tcp", "8080->8080/tcp"},
		{"0.0.0.0:8080->8080/tcp, :::8080->8080/tcp", "8080->8080/tcp"},
		{"0.0.0.0:80->80/tcp, 0.0.0.0:443->443/tcp", "80->80/tcp, 443->443/tcp"},
		{"127.0.0.1:5432->5432/tcp", "127.0.0.1:5432->5432/tcp"},
		{"0.0.0.0:80->80/tcp, , 0.0.0.0:443->443/tcp", "80->80/tcp, 443->443/tcp"},
		{"0.0.0.0:8080->8080/tcp, 0.0.0.0:8080->8080/tcp", "8080->8080/tcp"},
	}

	for _, c := range cases {
		got := CleanTablePorts(c.input)
		if got != c.expected {
			t.Errorf("CleanTablePorts(%q) = %q, expected %q", c.input, got, c.expected)
		}
	}
}

func TestComputeContainerTableLayout(t *testing.T) {
	widths := []int{76, 80, 96, 120, 160}
	for _, w := range widths {
		layout := computeContainerTableLayout(w)
		total := 2 + layout.idWidth + 2 + layout.nameWidth + 2 + layout.imageWidth + 2 + layout.statusWidth + 2 + layout.cpuWidth + 2 + layout.memWidth + 2 + layout.portsWidth
		if total != layout.contentWidth {
			t.Errorf("width %d: expected sum of columns (%d) to equal contentWidth (%d)", w, total, layout.contentWidth)
		}
		if layout.portsWidth <= 0 {
			t.Errorf("width %d: portsWidth should be positive, got %d", w, layout.portsWidth)
		}
	}
}

func TestComputeContainerTableLayout_ContentAware(t *testing.T) {
	shortContainers := []monitor.ContainerItem{
		testutil.AContainer(testutil.WithName("web"), testutil.WithPorts("8080->80/tcp, 8443->443/tcp")),
		testutil.AContainer(testutil.WithName("api"), testutil.WithPorts("3000->3000/tcp")),
	}

	layoutShort := computeContainerTableLayout(120, shortContainers...)
	if layoutShort.nameWidth > 12 {
		t.Errorf("expected compact nameWidth for short container names, got %d", layoutShort.nameWidth)
	}
	if layoutShort.portsWidth < 35 {
		t.Errorf("expected generous portsWidth for short container names, got %d", layoutShort.portsWidth)
	}

	longContainers := []monitor.ContainerItem{
		testutil.AContainer(testutil.WithName("my-long-production-service-backend-v1")),
	}
	layoutLong := computeContainerTableLayout(140, longContainers...)
	if layoutLong.nameWidth < 25 {
		t.Errorf("expected expanded nameWidth for long container name, got %d", layoutLong.nameWidth)
	}
}

func TestRenderDockerView_WideWithGauges(t *testing.T) {
	containers := []monitor.ContainerItem{
		testutil.AContainer(
			testutil.WithID("c12345678901"),
			testutil.WithName("api-service"),
			testutil.WithImage("golang:alpine"),
			testutil.WithMetrics(45.5, 300.0, 1024.0),
			testutil.WithPorts("8080->8080/tcp"),
		),
		testutil.AContainer(
			testutil.WithID("cstopped0001"),
			testutil.WithName("worker-idle"),
			testutil.WithImage("alpine:latest"),
			testutil.WithState("exited", "Exited (0)"),
		),
	}

	// 1. Wide view (width 140, layout.showGauges == true)
	viewWide := RenderDocker(DockerContext{
		DockerInfo:           monitor.DockerSummary{Status: "running", Containers: containers},
		Containers:           containers,
		TotalContainersCount: 2,
		CursorIdx:            0,
		Width:                140,
	})

	testutil.AssertContainsAll(t, viewWide,
		"api-service",
		"worker-idle",
		"45.5%",
		"300.0M",
		"CPU Usage:",
		"Memory Usage:",
	)

	// 2. Cursor on stopped container
	viewStoppedSelected := RenderDocker(DockerContext{
		DockerInfo:           monitor.DockerSummary{Status: "running", Containers: containers},
		Containers:           containers,
		TotalContainersCount: 2,
		CursorIdx:            1,
		Width:                140,
	})

	testutil.AssertContainsAll(t, viewStoppedSelected,
		"- (stopped)",
		"CPU Usage:",
		"Memory Usage:",
	)
}

func TestRenderDockerView_HideDetails(t *testing.T) {
	containers := []monitor.ContainerItem{
		testutil.AContainer(
			testutil.WithID("c12345678901"),
			testutil.WithName("api-server"),
			testutil.WithImage("golang:alpine"),
		),
	}

	// 1. Details visible (HideDetails == false)
	viewWithDetails := RenderDocker(DockerContext{
		DockerInfo:           monitor.DockerSummary{Status: "running", Containers: containers},
		Containers:           containers,
		TotalContainersCount: 1,
		CursorIdx:            0,
		Width:                100,
		HideDetails:          false,
	})
	if !strings.Contains(viewWithDetails, "SELECTED CONTAINER DETAILS") {
		t.Errorf("expected details card with SELECTED CONTAINER DETAILS when HideDetails is false")
	}

	// 2. Details hidden (HideDetails == true)
	viewWithoutDetails := RenderDocker(DockerContext{
		DockerInfo:           monitor.DockerSummary{Status: "running", Containers: containers},
		Containers:           containers,
		TotalContainersCount: 1,
		CursorIdx:            0,
		Width:                100,
		HideDetails:          true,
	})
	if strings.Contains(viewWithoutDetails, "SELECTED CONTAINER DETAILS") {
		t.Errorf("expected details card to be hidden when HideDetails is true")
	}
	if !strings.Contains(viewWithoutDetails, "api-server") {
		t.Errorf("expected container row to still be rendered when HideDetails is true")
	}
}

func TestVisualPadding(t *testing.T) {
	// padRightVisual
	if got := padRightVisual("hello", 0); got != "" {
		t.Errorf("expected empty string for width 0, got %q", got)
	}
	if got := padRightVisual("hello", -5); got != "" {
		t.Errorf("expected empty string for negative width, got %q", got)
	}
	if got := padRightVisual("hello", 5); got != "hello" {
		t.Errorf("expected unchanged string when width == len, got %q", got)
	}
	if got := padRightVisual("hello", 3); got != "hello" {
		t.Errorf("expected unchanged string when width < len, got %q", got)
	}
	if got := padRightVisual("hi", 5); got != "hi   " {
		t.Errorf("expected padded string, got %q", got)
	}

	// padLeftVisual
	if got := padLeftVisual("hello", 0); got != "" {
		t.Errorf("expected empty string for width 0, got %q", got)
	}
	if got := padLeftVisual("hello", -5); got != "" {
		t.Errorf("expected empty string for negative width, got %q", got)
	}
	if got := padLeftVisual("hello", 5); got != "hello" {
		t.Errorf("expected unchanged string when width == len, got %q", got)
	}
	if got := padLeftVisual("hello", 3); got != "hello" {
		t.Errorf("expected unchanged string when width < len, got %q", got)
	}
	if got := padLeftVisual("hi", 5); got != "   hi" {
		t.Errorf("expected padded string, got %q", got)
	}
}

func TestRenderDocker_VirtualScrollingWindow(t *testing.T) {
	t.Parallel()

	// Generate 60 containers
	containers := make([]monitor.ContainerItem, 60)
	for i := 0; i < 60; i++ {
		containers[i] = testutil.AContainer(
			testutil.WithID(formatTestID(i)),
			testutil.WithName(formatTestName(i)),
		)
	}

	t.Run("top of list shows first window and down hint", func(t *testing.T) {
		t.Parallel()
		view := RenderDocker(DockerContext{
			DockerInfo: monitor.DockerSummary{Status: "running", Containers: containers},
			Containers: containers,
			CursorIdx:  0,
			MaxRows:    10,
			Width:      100,
		})

		testutil.AssertContainsAll(t, view, "[1-10 of 60]")
		testutil.AssertContainsAll(t, view, "container-00")
		testutil.AssertContainsAll(t, view, "container-09")
		testutil.AssertNotContains(t, view, "container-10")
		testutil.AssertContainsAll(t, view, "▼ 50 more below")
		testutil.AssertNotContains(t, view, "more above")
	})

	t.Run("middle of list shows both hints", func(t *testing.T) {
		t.Parallel()
		view := RenderDocker(DockerContext{
			DockerInfo: monitor.DockerSummary{Status: "running", Containers: containers},
			Containers: containers,
			CursorIdx:  30,
			MaxRows:    10,
			Width:      100,
		})

		testutil.AssertContainsAll(t, view, "container-30")
		testutil.AssertContainsAll(t, view, "more above")
		testutil.AssertContainsAll(t, view, "more below")
	})

	t.Run("bottom of list shows last window and up hint", func(t *testing.T) {
		t.Parallel()
		view := RenderDocker(DockerContext{
			DockerInfo: monitor.DockerSummary{Status: "running", Containers: containers},
			Containers: containers,
			CursorIdx:  59,
			MaxRows:    10,
			Width:      100,
		})

		testutil.AssertContainsAll(t, view, "[51-60 of 60]")
		testutil.AssertContainsAll(t, view, "container-59")
		testutil.AssertNotContains(t, view, "container-40")
		testutil.AssertContainsAll(t, view, "▲ 50 more above")
		testutil.AssertNotContains(t, view, "more below")
	})

	t.Run("zero max rows disables windowing", func(t *testing.T) {
		t.Parallel()
		view := RenderDocker(DockerContext{
			DockerInfo: monitor.DockerSummary{Status: "running", Containers: containers},
			Containers: containers,
			CursorIdx:  0,
			MaxRows:    0,
			Width:      100,
		})

		testutil.AssertNotContains(t, view, "of 60]")
		testutil.AssertContainsAll(t, view, "container-00")
		testutil.AssertContainsAll(t, view, "container-59")
		testutil.AssertNotContains(t, view, "more below")
	})
}

func formatTestID(i int) string {
	return strings.Repeat("a", 10) + string(rune('0'+i/10)) + string(rune('0'+i%10))
}

func formatTestName(i int) string {
	return "container-" + string(rune('0'+i/10)) + string(rune('0'+i%10))
}

func TestRenderDocker_MultiSelectRendering(t *testing.T) {
	t.Parallel()

	c1 := testutil.AContainer(testutil.WithID("c1"), testutil.WithName("frontend"))
	c2 := testutil.AContainer(testutil.WithID("c2"), testutil.WithName("backend"))
	c3 := testutil.AContainer(testutil.WithID("c3"), testutil.WithName("database"))
	containers := []monitor.ContainerItem{c1, c2, c3}

	view := RenderDocker(DockerContext{
		DockerInfo:  monitor.DockerSummary{Status: "running", Containers: containers},
		Containers:  containers,
		CursorIdx:   0, // Cursor on c1
		SelectedIDs: map[string]struct{}{"c1": {}, "c2": {}},
		Width:       100,
	})

	testutil.AssertContainsAll(t, view, "● 2 selected")
	testutil.AssertContainsAll(t, view, "►●")
	testutil.AssertContainsAll(t, view, "frontend")
	testutil.AssertContainsAll(t, view, "backend")
	testutil.AssertContainsAll(t, view, "database")
}
