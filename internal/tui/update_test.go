package tui

import (
	"errors"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AndreyJVM/container-ctl/internal/monitor"
	"github.com/AndreyJVM/container-ctl/internal/testutil"
	"github.com/AndreyJVM/container-ctl/internal/tui/actions"
	"github.com/AndreyJVM/container-ctl/internal/tui/components"
	tea "github.com/charmbracelet/bubbletea"
)

func TestUpdate_MessageTypes(t *testing.T) {
	t.Parallel()

	t.Run("tickMsg reschedules tick and fetch commands", func(t *testing.T) {
		m := newFastTestModel()
		_, cmd := m.Update(tickMsg(time.Now()))
		if cmd == nil {
			t.Fatalf("expected batch cmd on tickMsg, got nil")
		}
	})

	t.Run("WindowSizeMsg updates dimensions and resizes embedded shell", func(t *testing.T) {
		m := newFastTestModel()
		res, cmd := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
		m = res.(Model)
		if cmd != nil {
			t.Errorf("expected nil cmd on window resize")
		}
		if m.width != 120 || m.height != 40 {
			t.Errorf("expected 120x40, got %dx%d", m.width, m.height)
		}

		// When embedded shell is active
		fakeShell := &fakeEmbeddedShell{}
		m.embeddedShell = fakeShell
		m.shellContainerName = "box"
		res, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
		m = res.(Model)
		if fakeShell.resizeWidth == 0 || fakeShell.resizeHeight == 0 {
			t.Errorf("expected embedded shell Resize to be called")
		}

		// When resize fails, displays toast and closes shell
		fakeShell.resizeErr = errors.New("pty resize failed")
		res, _ = m.Update(tea.WindowSizeMsg{Width: 90, Height: 25})
		m = res.(Model)
		if !strings.Contains(m.actionMessage, "pty resize failed") {
			t.Errorf("expected toast with resize error, got %q", m.actionMessage)
		}
		if m.embeddedShell != nil {
			t.Errorf("expected embedded shell closed on resize error")
		}
	})

	t.Run("actionFinishedMsg toast and refresh behavior", func(t *testing.T) {
		m := newFastTestModel()

		// Error toast
		res, cmd := m.Update(actionFinishedMsg{Err: errors.New("action failed")})
		m = res.(Model)
		if !strings.Contains(m.actionMessage, "action failed") {
			t.Errorf("expected toast with error, got: %s", m.actionMessage)
		}
		if cmd != nil {
			t.Errorf("expected nil cmd when refresh is false")
		}

		// Success toast with refresh
		res, cmd = m.Update(actionFinishedMsg{Message: "container started", Refresh: true})
		m = res.(Model)
		if !strings.Contains(m.actionMessage, "container started") {
			t.Errorf("expected toast 'container started', got: %s", m.actionMessage)
		}
		if cmd == nil {
			t.Errorf("expected fetchDataCmd on refresh: true")
		}
	})

	t.Run("actions.FinishedMsg toast and refresh behavior", func(t *testing.T) {
		m := newFastTestModel()

		// Error toast
		res, cmd := m.Update(actions.FinishedMsg{Err: errors.New("actions package error")})
		m = res.(Model)
		if !strings.Contains(m.actionMessage, "actions package error") {
			t.Errorf("expected toast with error, got: %s", m.actionMessage)
		}
		if cmd != nil {
			t.Errorf("expected nil cmd when Refresh is false")
		}

		// Success toast with refresh
		res, cmd = m.Update(actions.FinishedMsg{Message: "project stopped", Refresh: true})
		m = res.(Model)
		if !strings.Contains(m.actionMessage, "project stopped") {
			t.Errorf("expected toast 'project stopped', got: %s", m.actionMessage)
		}
		if cmd == nil {
			t.Errorf("expected fetchDataCmd on Refresh: true")
		}
	})

	t.Run("dataFetchedMsg updates model state", func(t *testing.T) {
		m := newFastTestModel()
		res, _ := m.Update(dataFetchedMsg{
			DockerInfo: monitor.DockerSummary{
				Status: "running",
				Containers: []monitor.ContainerItem{
					testutil.AContainer(testutil.WithID("c1"), testutil.WithName("api")),
				},
			},
			Images: []monitor.DockerImage{
				{ID: "img1", Repository: "api-image"},
			},
			Compose: []monitor.ComposeProject{
				{Name: "app-stack"},
			},
			Networks: []monitor.DockerNetwork{
				{ID: "n1", Name: "app-net"},
			},
			Volumes: []monitor.DockerVolume{
				{Name: "app-vol"},
			},
			Swarm: monitor.SwarmSummary{
				IsActive: true,
			},
			Timestamp: "12:00:00",
		})
		m = res.(Model)
		if len(m.dockerInfo.Containers) != 1 || m.dockerInfo.Containers[0].Name != "api" {
			t.Errorf("expected 1 container 'api' after dataFetchedMsg")
		}
		if len(m.images) != 1 || len(m.compose) != 1 || len(m.networks) != 1 || len(m.volumes) != 1 {
			t.Errorf("expected images, compose, networks, volumes populated")
		}
	})

	t.Run("actions.DataFetchedMsg updates model state", func(t *testing.T) {
		m := newFastTestModel()
		res, _ := m.Update(actions.DataFetchedMsg{
			DockerInfo: monitor.DockerSummary{
				Status: "running",
				Containers: []monitor.ContainerItem{
					testutil.AContainer(testutil.WithID("c2"), testutil.WithName("worker")),
				},
			},
			Images: []monitor.DockerImage{
				{ID: "img2", Repository: "worker-image"},
			},
			Timestamp: "12:01:00",
		})
		m = res.(Model)
		if len(m.dockerInfo.Containers) != 1 || m.dockerInfo.Containers[0].Name != "worker" {
			t.Errorf("expected 1 container 'worker' after actions.DataFetchedMsg")
		}
	})

	t.Run("unfocused embedded shell hotkeys", func(t *testing.T) {
		m := newFastTestModel()
		m.embeddedShell = &fakeEmbeddedShell{}
		m.shellFocused = false

		// Pressing 'e' focuses embedded shell
		res, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
		m = res.(Model)
		if !m.shellFocused {
			t.Errorf("expected shellFocused=true after pressing 'e'")
		}

		// Pressing ctrl+x closes embedded shell
		m.shellFocused = false
		res, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlX})
		m = res.(Model)
		if m.embeddedShell != nil {
			t.Errorf("expected embeddedShell closed after ctrl+x")
		}
	})

	t.Run("modal, filter, and help key delegation", func(t *testing.T) {
		// Active modal intercepts keys
		m := newFastTestModel()
		m.activeModal = ModalComposeDown
		m.composeDownTarget = "stack-x"
		res, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
		m = res.(Model)
		if m.activeModal != ModalNone {
			t.Errorf("expected activeModal to close on 'q', got %s", m.activeModal)
		}

		// Help modal intercepts keys
		m = newFastTestModel()
		m.showHelp = true
		res, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
		m = res.(Model)
		if m.showHelp {
			t.Errorf("expected showHelp=false after '?'")
		}

		// Search and filter mode intercepts keys
		m = newFastTestModel()
		m.isFiltering = true
		res, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
		m = res.(Model)
		if m.filterQuery != "a" {
			t.Errorf("expected filterQuery 'a', got %q", m.filterQuery)
		}
	})

	t.Run("unknown message returns model unchanged", func(t *testing.T) {
		m := newFastTestModel()
		res, cmd := m.Update("unknown string msg")
		if res == nil {
			t.Errorf("expected non-nil model on unknown message")
		}
		if cmd != nil {
			t.Errorf("expected nil cmd on unknown message")
		}
	})
}

func TestUpdate_ExecFinished(t *testing.T) {
	origFetch := fetchDockerData
	fetchDockerData = func() dataFetchedMsg {
		return dataFetchedMsg{
			Timestamp: "12:00:00",
		}
	}
	defer func() { fetchDockerData = origFetch }()

	m := newFastTestModel()

	// Nil error
	res, _ := m.Update(execFinishedMsg{containerName: "box", err: nil})
	m = res.(Model)
	if !strings.Contains(m.actionMessage, "Shell session in box ended") {
		t.Errorf("expected success toast, got: %s", m.actionMessage)
	}

	// Generic error
	res, _ = m.Update(execFinishedMsg{containerName: "box", err: errors.New("boom")})
	m = res.(Model)
	if !strings.Contains(m.actionMessage, "Shell error in box: boom") {
		t.Errorf("expected error toast, got: %s", m.actionMessage)
	}

	// ExitError with code 130 (SIGINT)
	exit130 := exec.Command("bash", "-c", "exit 130").Run()
	if exit130 != nil {
		res, _ = m.Update(execFinishedMsg{containerName: "box", err: exit130})
		m = res.(Model)
		if !strings.Contains(m.actionMessage, "Shell session in box ended") {
			t.Errorf("expected clean exit toast for code 130, got: %s", m.actionMessage)
		}
	}

	// ExitError with code 1
	exit1 := exec.Command("bash", "-c", "exit 1").Run()
	if exit1 != nil {
		res, _ = m.Update(execFinishedMsg{containerName: "box", err: exit1})
		m = res.(Model)
		if !strings.Contains(m.actionMessage, "ended (code 1)") {
			t.Errorf("expected code 1 toast, got: %s", m.actionMessage)
		}
	}
}

func TestUpdate_LogsAndInspectFetched(t *testing.T) {
	t.Parallel()

	t.Run("logsFetchedMsg success opens ModalLogs", func(t *testing.T) {
		m := newFastTestModel()
		lines := []string{"line 1", "line 2", "line 3"}
		msg := logsFetchedMsg{
			targetName: "my-app",
			targetID:   "c123",
			lines:      lines,
			refresh:    false,
		}
		res, cmd := m.Update(msg)
		m = res.(Model)
		if cmd != nil {
			t.Errorf("expected nil cmd on logsFetchedMsg")
		}
		if m.activeModal != ModalLogs {
			t.Errorf("expected activeModal %s, got %s", ModalLogs, m.activeModal)
		}
		if m.logsTargetName != "my-app" || m.logsTargetID != "c123" {
			t.Errorf("target info mismatch: %s / %s", m.logsTargetName, m.logsTargetID)
		}
		if len(m.logsLines) != 3 {
			t.Errorf("expected 3 lines, got %d", len(m.logsLines))
		}
	})

	t.Run("logsFetchedMsg refresh updates lines without changing modal", func(t *testing.T) {
		m := newFastTestModel()
		m.activeModal = ModalLogs
		m.logsTargetName = "my-app"
		m.logsTargetID = "c123"
		m.logsLines = []string{"old line"}

		msg := logsFetchedMsg{
			targetName: "my-app",
			targetID:   "c123",
			lines:      []string{"new line 1", "new line 2"},
			refresh:    true,
		}
		res, _ := m.Update(msg)
		m = res.(Model)
		if m.activeModal != ModalLogs {
			t.Errorf("expected activeModal to remain %s", ModalLogs)
		}
		if len(m.logsLines) != 2 {
			t.Errorf("expected 2 lines, got %d", len(m.logsLines))
		}
		if !strings.Contains(m.actionMessage, "Logs refreshed") {
			t.Errorf("expected 'Logs refreshed' toast, got %q", m.actionMessage)
		}
	})

	t.Run("logsFetchedMsg error displays toast", func(t *testing.T) {
		m := newFastTestModel()
		msg := logsFetchedMsg{
			targetName: "my-app",
			targetID:   "c123",
			err:        errors.New("failed to connect to daemon"),
		}
		res, _ := m.Update(msg)
		m = res.(Model)
		if m.activeModal == ModalLogs {
			t.Errorf("expected ModalLogs not to open on error")
		}
		if !strings.Contains(m.actionMessage, "Logs error: failed to connect to daemon") {
			t.Errorf("expected error toast, got %q", m.actionMessage)
		}
	})

	t.Run("inspectFetchedMsg container detail opens ModalInspect", func(t *testing.T) {
		m := newFastTestModel()
		detail := monitor.ContainerDetail{
			ID:    "cid456",
			Name:  "web-service",
			Image: "nginx:alpine",
		}
		msg := inspectFetchedMsg{
			targetID: "cid456",
			detail:   detail,
			copyID:   "cid456",
		}
		res, cmd := m.Update(msg)
		m = res.(Model)
		if cmd != nil {
			t.Errorf("expected nil cmd on inspectFetchedMsg")
		}
		if m.activeModal != ModalInspect {
			t.Errorf("expected activeModal %s, got %s", ModalInspect, m.activeModal)
		}
		if m.inspectTarget.ID != "cid456" || m.inspectCopyID != "cid456" {
			t.Errorf("inspect container detail mismatch: %+v", m.inspectTarget)
		}
	})

	t.Run("inspectFetchedMsg custom lines opens ModalInspect", func(t *testing.T) {
		m := newFastTestModel()
		msg := inspectFetchedMsg{
			targetID:    "net-xyz",
			customTitle: "NETWORK INSPECTION: bridge-net",
			customLines: []string{"Name: bridge-net", "Driver: bridge"},
			copyID:      "net-xyz",
		}
		res, _ := m.Update(msg)
		m = res.(Model)
		if m.activeModal != ModalInspect {
			t.Errorf("expected activeModal %s, got %s", ModalInspect, m.activeModal)
		}
		if m.inspectCustomTitle != "NETWORK INSPECTION: bridge-net" {
			t.Errorf("expected custom title, got %q", m.inspectCustomTitle)
		}
		if len(m.inspectCustomLines) != 2 {
			t.Errorf("expected 2 custom lines, got %d", len(m.inspectCustomLines))
		}
	})

	t.Run("inspectFetchedMsg error displays toast", func(t *testing.T) {
		m := newFastTestModel()
		msg := inspectFetchedMsg{
			targetID: "net-xyz",
			err:      errors.New("network inspect not found"),
		}
		res, _ := m.Update(msg)
		m = res.(Model)
		if m.activeModal == ModalInspect {
			t.Errorf("expected ModalInspect not to open on error")
		}
		if !strings.Contains(m.actionMessage, "Inspect error: network inspect not found") {
			t.Errorf("expected error toast, got %q", m.actionMessage)
		}
	})
}

func TestCommands_AsyncFetch(t *testing.T) {
	t.Parallel()

	t.Run("fetchContainerLogsCmd executes and returns logsFetchedMsg", func(t *testing.T) {
		cmd := fetchContainerLogsCmd("mock-container", "mock-name", 50, false)
		if cmd == nil {
			t.Fatalf("expected non-nil cmd")
		}
		msg := cmd()
		logMsg, ok := msg.(logsFetchedMsg)
		if !ok {
			t.Fatalf("expected logsFetchedMsg, got %T", msg)
		}
		if logMsg.targetName != "mock-name" || logMsg.targetID != "mock-container" {
			t.Errorf("target mismatch: %s / %s", logMsg.targetName, logMsg.targetID)
		}
	})

	t.Run("fetchComposeLogsCmd executes and returns logsFetchedMsg", func(t *testing.T) {
		cmd := fetchComposeLogsCmd("test-proj", nil, 100, true)
		if cmd == nil {
			t.Fatalf("expected non-nil cmd")
		}
		msg := cmd()
		logMsg, ok := msg.(logsFetchedMsg)
		if !ok {
			t.Fatalf("expected logsFetchedMsg, got %T", msg)
		}
		if logMsg.targetName != "Compose: test-proj" || !logMsg.refresh {
			t.Errorf("unexpected compose logMsg: %+v", logMsg)
		}
	})

	t.Run("fetchSwarmLogsCmd executes and returns logsFetchedMsg", func(t *testing.T) {
		cmd := fetchSwarmLogsCmd("svc-1", "my-svc", 50, false)
		if cmd == nil {
			t.Fatalf("expected non-nil cmd")
		}
		msg := cmd()
		logMsg, ok := msg.(logsFetchedMsg)
		if !ok {
			t.Fatalf("expected logsFetchedMsg, got %T", msg)
		}
		if logMsg.targetName != "Swarm: my-svc" || logMsg.targetID != "svc-1" {
			t.Errorf("unexpected swarm logMsg: %+v", logMsg)
		}
	})

	t.Run("fetchContainerInspectCmd executes and returns inspectFetchedMsg", func(t *testing.T) {
		cmd := fetchContainerInspectCmd("cid-inspect-test")
		if cmd == nil {
			t.Fatalf("expected non-nil cmd")
		}
		msg := cmd()
		inspMsg, ok := msg.(inspectFetchedMsg)
		if !ok {
			t.Fatalf("expected inspectFetchedMsg, got %T", msg)
		}
		if inspMsg.targetID != "cid-inspect-test" {
			t.Errorf("targetID mismatch, got %s", inspMsg.targetID)
		}
	})

	t.Run("fetchNetworkInspectCmd executes and returns inspectFetchedMsg", func(t *testing.T) {
		net := monitor.DockerNetwork{ID: "n123", Name: "app-net", Driver: "bridge"}
		cmd := fetchNetworkInspectCmd(net)
		if cmd == nil {
			t.Fatalf("expected non-nil cmd")
		}
		msg := cmd()
		inspMsg, ok := msg.(inspectFetchedMsg)
		if !ok {
			t.Fatalf("expected inspectFetchedMsg, got %T", msg)
		}
		if !strings.Contains(inspMsg.customTitle, "app-net") {
			t.Errorf("expected title to contain 'app-net', got %s", inspMsg.customTitle)
		}
		if inspMsg.copyID != "n123" {
			t.Errorf("expected copyID n123, got %s", inspMsg.copyID)
		}
	})

	t.Run("fetchVolumeInspectCmd executes and returns inspectFetchedMsg", func(t *testing.T) {
		vol := monitor.DockerVolume{Name: "data-vol", Driver: "local"}
		cmd := fetchVolumeInspectCmd(vol)
		if cmd == nil {
			t.Fatalf("expected non-nil cmd")
		}
		msg := cmd()
		inspMsg, ok := msg.(inspectFetchedMsg)
		if !ok {
			t.Fatalf("expected inspectFetchedMsg, got %T", msg)
		}
		if !strings.Contains(inspMsg.customTitle, "data-vol") {
			t.Errorf("expected title to contain 'data-vol', got %s", inspMsg.customTitle)
		}
		if inspMsg.copyID != "data-vol" {
			t.Errorf("expected copyID data-vol, got %s", inspMsg.copyID)
		}
	})
}

func TestUpdate_DiskUsageFetched(t *testing.T) {
	t.Parallel()

	t.Run("updates pruneUsage and clears loading while ModalPrune is open", func(t *testing.T) {
		m := newFastTestModel()
		m.activeModal = ModalPrune
		m.pruneUsageLoading = true

		res, cmd := m.Update(diskUsageFetchedMsg{
			usage: monitor.DockerDiskUsage{TotalSize: 4096, TotalRecl: 1024},
		})
		updated := res.(Model)
		if cmd != nil {
			t.Errorf("expected nil cmd on diskUsageFetchedMsg")
		}
		if updated.pruneUsageLoading {
			t.Errorf("expected pruneUsageLoading=false after fetch completes")
		}
		if updated.pruneUsage.TotalSize != 4096 || updated.pruneUsage.TotalRecl != 1024 {
			t.Errorf("unexpected pruneUsage: %+v", updated.pruneUsage)
		}
		if updated.pruneUsageErr != "" {
			t.Errorf("expected empty pruneUsageErr, got %q", updated.pruneUsageErr)
		}
	})

	t.Run("records error when fetch fails while ModalPrune is open", func(t *testing.T) {
		m := newFastTestModel()
		m.activeModal = ModalPrune
		m.pruneUsageLoading = true

		res, _ := m.Update(diskUsageFetchedMsg{err: errors.New("socket timeout")})
		updated := res.(Model)
		if updated.pruneUsageLoading {
			t.Errorf("expected pruneUsageLoading=false after error")
		}
		if updated.pruneUsageErr != "socket timeout" {
			t.Errorf("expected pruneUsageErr 'socket timeout', got %q", updated.pruneUsageErr)
		}
	})

	t.Run("ignores stale diskUsageFetchedMsg when ModalPrune is closed", func(t *testing.T) {
		m := newFastTestModel()
		m.activeModal = ModalNone

		res, _ := m.Update(diskUsageFetchedMsg{
			usage: monitor.DockerDiskUsage{TotalSize: 9999},
		})
		updated := res.(Model)
		if updated.pruneUsage.TotalSize != 0 {
			t.Errorf("expected stale diskUsageFetchedMsg to be ignored, got TotalSize=%d", updated.pruneUsage.TotalSize)
		}
	})
}

func TestUpdate_InspectFetchedPropagatesErrorSnippet(t *testing.T) {
	t.Parallel()

	m := newFastTestModel()
	m.width = 120
	m.height = 40
	m.dockerInfo.Containers = []monitor.ContainerItem{
		{
			ID:           "abc123456789",
			Name:         "api",
			ErrorSnippet: "listen tcp :8080: bind: address already in use",
		},
	}

	res, cmd := m.Update(inspectFetchedMsg{
		targetID: "abc123456789",
		detail: monitor.ContainerDetail{
			ID:     "abc123456789",
			Name:   "api",
			State:  "exited",
			Status: "exited (ExitCode: 1)",
		},
	})
	updated := res.(Model)
	if cmd != nil {
		t.Errorf("expected nil cmd on inspectFetchedMsg")
	}
	if updated.activeModal != ModalInspect {
		t.Fatalf("expected ModalInspect open, got %v", updated.activeModal)
	}
	view := updated.View()
	if !strings.Contains(view, "Diagnostics:") || !strings.Contains(view, "Port bind failure") {
		t.Errorf("expected port conflict diagnostic in rendered inspect modal, got:\n%s", view)
	}
}

func TestUpdate_WindowSizeClampsModalScrollAndLogsRefresh(t *testing.T) {
	t.Parallel()

	t.Run("WindowSizeMsg clamps logsScroll and inspectScroll when viewport grows", func(t *testing.T) {
		t.Parallel()
		m := newFastTestModel()
		m.activeModal = ModalLogs
		m.logsLines = make([]string, 30)
		for i := range m.logsLines {
			m.logsLines[i] = "INFO ok"
		}
		m.logsScroll = 25

		res, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 45}) // maxVisible = 29 -> max scroll = 1
		updated := res.(Model)
		if updated.logsScroll != 1 {
			t.Errorf("expected logsScroll clamped to 1 at height=45, got %d", updated.logsScroll)
		}

		updated.activeModal = ModalInspect
		updated.inspectCustomLines = make([]string, 30)
		for i := range updated.inspectCustomLines {
			updated.inspectCustomLines[i] = "inspect row"
		}
		updated.inspectScroll = 20

		res, _ = updated.Update(tea.WindowSizeMsg{Width: 100, Height: 50}) // maxVisible = 34 -> max scroll = 0
		updated = res.(Model)
		if updated.inspectScroll != 0 {
			t.Errorf("expected inspectScroll clamped to 0 at height=50, got %d", updated.inspectScroll)
		}
	})

	t.Run("logsFetchedMsg positions scroll using modalVisibleLines and preserves filter on refresh", func(t *testing.T) {
		t.Parallel()
		m := newFastTestModel()
		m.width = 100
		m.height = 40 // maxVisible = 24

		lines := make([]string, 50)
		for i := range lines {
			lines[i] = "INFO ok"
		}

		res, _ := m.Update(logsFetchedMsg{
			targetName: "api",
			targetID:   "c1",
			lines:      lines,
			refresh:    false,
		})
		updated := res.(Model)
		if updated.activeModal != ModalLogs {
			t.Fatalf("expected ModalLogs open")
		}
		if updated.logsScroll != 26 { // 50 - 24
			t.Errorf("expected logsScroll=26 for height=40, got %d", updated.logsScroll)
		}

		// Apply filter then refresh
		updated.setLogsFilterQuery("ERROR")
		lines[0] = "ERROR boom"
		res, _ = updated.Update(logsFetchedMsg{
			targetName: "api",
			targetID:   "c1",
			lines:      lines,
			refresh:    true,
		})
		updated = res.(Model)
		if updated.logsFilterQuery != "ERROR" {
			t.Errorf("expected logsFilterQuery preserved on refresh, got %q", updated.logsFilterQuery)
		}
		if updated.logsScroll != 0 {
			t.Errorf("expected filtered refresh scroll=0 when only 1 line matches, got %d", updated.logsScroll)
		}
		if updated.actionMessage != "Logs refreshed" {
			t.Errorf("expected 'Logs refreshed' toast, got %q", updated.actionMessage)
		}
	})
}

func TestUpdate_ConcurrentFetchAndSanitizeRace(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	exportDir := t.TempDir()

	m := newFastTestModel()
	m.width = 120
	m.height = 40
	m.showLxc = true

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			msg := m.FetchDataCmd()()
			if _, ok := msg.(actions.DataFetchedMsg); !ok {
				t.Errorf("goroutine %d: expected actions.DataFetchedMsg, got %T", idx, msg)
			}

			lines := []string{
				"INFO connecting to 10.20.30.40 via /home/deploy/cfg.yaml",
				"Authorization: Bearer tok_secret_abc_1234",
			}
			_, res := components.SanitizeLines(lines, components.DefaultAISafeOptions())
			path, err := actions.WriteSanitizedExport(exportDir, "api-svc", "logs", res.Text, res.Summary())
			if err != nil {
				t.Errorf("goroutine %d: WriteSanitizedExport failed: %v", idx, err)
				return
			}
			if path == "" {
				t.Errorf("goroutine %d: expected non-empty export path", idx)
			}
		}(i)
	}
	wg.Wait()
}

func TestUpdate_TabFallbackClearsFiltering(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name      string
		startTab  TabID
		forceFlag func(*Model)
	}{
		{
			name:     "swarm becomes unavailable",
			startTab: TabSwarm,
		},
		{
			name:     "lxc becomes unavailable",
			startTab: TabLxc,
		},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := newFastTestModel()
			m.activeTab = tc.startTab
			m.isFiltering = true
			m.filterQuery = "web"

			m.applyActionsData(actions.DataFetchedMsg{
				Swarm: monitor.SwarmSummary{IsActive: false},
				Lxc:   monitor.LxcSummary{Available: false},
			})

			if m.activeTab != TabDocker {
				t.Errorf("expected activeTab fallback to TabDocker, got %d", m.activeTab)
			}
			if m.isFiltering {
				t.Errorf("expected m.isFiltering reset to false on tab fallback")
			}
		})
	}
}
