package e2e

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/AndreyJVM/container-ctl/internal/clipboard"
	"github.com/AndreyJVM/container-ctl/internal/monitor"
	"github.com/AndreyJVM/container-ctl/internal/monitor/docker"
	"github.com/AndreyJVM/container-ctl/internal/tui"
)

// TestE2E_ContainerLogsAsyncWorkflow_NavigationFilterRefreshAndCopy tests the full interactive
// container logs lifecycle: async dispatch, opening modal, in-modal navigation (g, G, j, k),
// live search and filtering (/), copying filtered logs (y), clearing filter (esc),
// live logs refresh (r), copying all logs (y), and dismissing modal (q).
func TestE2E_ContainerLogsAsyncWorkflow_NavigationFilterRefreshAndCopy(t *testing.T) {
	origFinder := docker.DockerSocketFinder
	origRunner := docker.DockerCLIRunner
	defer func() {
		docker.DockerSocketFinder = origFinder
		docker.DockerCLIRunner = origRunner
	}()

	docker.DockerSocketFinder = func() string { return "" }

	var logLines []string
	for i := 1; i <= 30; i++ {
		if i%10 == 0 {
			logLines = append(logLines, fmt.Sprintf("2026-11-28 10:00:%02d [ERROR] Failed database query attempt #%d", i, i))
		} else if i%5 == 0 {
			logLines = append(logLines, fmt.Sprintf("2026-11-28 10:00:%02d [WARN] High memory consumption detected #%d", i, i))
		} else {
			logLines = append(logLines, fmt.Sprintf("2026-11-28 10:00:%02d [INFO] HTTP GET /api/v1/health 200 OK #%d", i, i))
		}
	}
	currentLogs := strings.Join(logLines, "\n")

	docker.DockerCLIRunner = func(_ context.Context, args ...string) ([]byte, error) {
		return []byte(currentLogs), nil
	}

	defer clipboard.TestLock()()
	origWriter := clipboard.GetOutputWriter()
	var clipBuf bytes.Buffer
	clipboard.SetOutputWriter(&clipBuf)
	defer func() { clipboard.SetOutputWriter(origWriter) }()

	m := sendWindowSize(createComprehensiveTestModel(), 140, 40)
	assertTab(t, m, tui.TabDocker)

	// 1. Press 'l' on container web-gateway
	m, cmd := sendKey(m, "l")
	assertToastContains(t, m, "Loading logs for web-gateway...")
	if cmd == nil {
		t.Fatalf("expected async fetchContainerLogsCmd dispatched on 'l'")
	}

	// 2. Execute async command -> opens ModalLogs
	m = drainCmd(m, cmd)
	assertModal(t, m, tui.ModalLogs)
	assertContains(t, m.LogsTargetName(), "web-gateway")

	view := m.View()
	assertContains(t, view, "LOGS")
	assertContains(t, view, "web-gateway")
	assertContains(t, view, "[ERROR]")

	// 3. Navigation inside logs modal:
	// 'g' / 'home' scrolls to the top
	m, _ = sendKey(m, "g")
	if m.LogsScroll() != 0 {
		t.Errorf("expected logsScroll 0 after 'g', got %d", m.LogsScroll())
	}

	// 'G' / 'end' scrolls to bottom
	m, _ = sendKey(m, "G")
	if m.LogsScroll() == 0 && len(m.LogsLines()) > 18 {
		t.Errorf("expected logsScroll > 0 after 'G'")
	}

	// 'k' moves up
	prevScroll := m.LogsScroll()
	m, _ = sendKey(m, "k")
	if m.LogsScroll() >= prevScroll && prevScroll > 0 {
		t.Errorf("expected logsScroll to decrease after 'k'")
	}

	// 'j' moves down
	prevScroll = m.LogsScroll()
	m, _ = sendKey(m, "j")
	if m.LogsScroll() < prevScroll {
		t.Errorf("expected logsScroll to increase after 'j'")
	}

	// 4. In-modal search and filtering with '/'
	m = sendFilterAndConfirm(m, "ERROR")
	filteredView := m.View()
	assertContains(t, filteredView, "[ERROR]")
	assertNotContains(t, filteredView, "[INFO]")

	// 5. Copy filtered logs with 'y'
	clipBuf.Reset()
	m, _ = sendKey(m, "y")
	assertToastContains(t, m, "Copied")
	if !strings.Contains(clipBuf.String(), "\x1b]52;") {
		t.Errorf("expected OSC 52 sequence in clipboard buffer")
	}

	// 6. Clear search filter with Esc
	m, _ = sendKey(m, "esc")
	assertContains(t, m.View(), "[INFO]")

	// 7. Live refresh logs with 'r'
	currentLogs += "\n2026-11-28 10:01:00 [INFO] Live log streamed after refresh"
	m, refreshCmd := sendKey(m, "r")
	assertToastContains(t, m, "Refreshing logs...")
	if refreshCmd == nil {
		t.Fatalf("expected async refresh command on 'r'")
	}

	m = drainCmd(m, refreshCmd)
	assertToastContains(t, m, "Logs refreshed")
	assertModal(t, m, tui.ModalLogs)
	assertContains(t, m.View(), "Live log streamed after refresh")

	// 8. Copy all logs with 'Y'
	clipBuf.Reset()
	m, _ = sendKey(m, "Y")
	assertToastContains(t, m, "Copied")
	expectedB64 := base64.StdEncoding.EncodeToString([]byte("Live log streamed after refresh"))
	if !strings.Contains(clipBuf.String(), expectedB64) {
		t.Errorf("expected clipboard to contain base64 string for new log line")
	}

	// 9. Close modal with 'q'
	m, _ = sendKey(m, "q")
	assertModalClosed(t, m)
}

// TestE2E_ContainerInspectAsyncWorkflow_NavigationAndCopy tests inspecting a container,
// verifying async retrieval, view rendering, in-modal navigation (g, G, j, k),
// copying container ID (y), and clean exit.
func TestE2E_ContainerInspectAsyncWorkflow_NavigationAndCopy(t *testing.T) {
	origFinder := docker.DockerSocketFinder
	origRunner := docker.DockerCLIRunner
	defer func() {
		docker.DockerSocketFinder = origFinder
		docker.DockerCLIRunner = origRunner
	}()

	docker.DockerSocketFinder = func() string { return "" }
	docker.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
		return []byte(`[{"Id":"c101abcdef123456","Name":"/web-gateway","State":{"Status":"running","Health":{"Status":"healthy"}},"Config":{"Image":"nginx:alpine"},"NetworkSettings":{"IPAddress":"172.17.0.2"}}]`), nil
	}

	defer clipboard.TestLock()()
	origWriter := clipboard.GetOutputWriter()
	var clipBuf bytes.Buffer
	clipboard.SetOutputWriter(&clipBuf)
	defer func() { clipboard.SetOutputWriter(origWriter) }()

	m := createComprehensiveTestModel()
	assertTab(t, m, tui.TabDocker)

	// 1. Inspect with Enter
	m, cmd := sendKey(m, "enter")
	assertToastContains(t, m, "Inspecting web-gateway...")
	if cmd == nil {
		t.Fatalf("expected async fetchContainerInspectCmd dispatched on enter")
	}

	// 2. Drain command -> opens ModalInspect
	m = drainCmd(m, cmd)
	assertModal(t, m, tui.ModalInspect)

	inspectView := m.View()
	assertContains(t, inspectView, "CONTAINER INSPECTION")
	assertContains(t, inspectView, "web-gateway")

	// 3. Test scrolling and jump navigation (g, G, pgdown, pgup)
	m, _ = sendKey(m, "down")
	m, _ = sendKey(m, "pgdown")
	m, _ = sendKey(m, "g")
	if m.InspectScroll() != 0 {
		t.Errorf("expected inspectScroll 0 after 'g', got %d", m.InspectScroll())
	}

	m, _ = sendKey(m, "G")
	m, _ = sendKey(m, "home")
	if m.InspectScroll() != 0 {
		t.Errorf("expected inspectScroll 0 after 'home', got %d", m.InspectScroll())
	}

	// 4. Copy container ID with 'y'
	clipBuf.Reset()
	m, _ = sendKey(m, "y")
	assertToastContains(t, m, "c101")
	if !strings.Contains(clipBuf.String(), "\x1b]52;") {
		t.Errorf("expected OSC 52 sequence in clipboard buffer")
	}

	// 5. Close modal with 'esc'
	m, _ = sendKey(m, "esc")
	assertModalClosed(t, m)
}

// TestE2E_ComposeLogsAsyncWorkflow_LiveRefreshAndCopy tests viewing and refreshing Compose logs.
func TestE2E_ComposeLogsAsyncWorkflow_LiveRefreshAndCopy(t *testing.T) {
	cleanupRunner := monitor.SetComposeCommandRunnerForTesting(func(_ context.Context, _ ...string) ([]byte, error) {
		return []byte("gateway | [INFO] Gateway init\napi | [INFO] Database connected\ngateway | [WARN] High latency"), nil
	})
	defer cleanupRunner()

	defer clipboard.TestLock()()
	origWriter := clipboard.GetOutputWriter()
	var clipBuf bytes.Buffer
	clipboard.SetOutputWriter(&clipBuf)
	defer func() { clipboard.SetOutputWriter(origWriter) }()

	m := sendWindowSize(createComprehensiveTestModel(), 140, 40)

	// 1. Switch to Compose tab (3)
	m, _ = sendKey(m, "3")
	assertTab(t, m, tui.TabCompose)

	// 2. Press 'l' -> async command
	m, cmd := sendKey(m, "l")
	assertToastContains(t, m, "Loading logs for microservices-stack...")
	if cmd == nil {
		t.Fatalf("expected async fetchComposeLogsCmd dispatched on 'l'")
	}

	m = drainCmd(m, cmd)
	assertModal(t, m, tui.ModalLogs)
	assertContains(t, m.LogsTargetName(), "Compose: microservices-stack")
	assertContains(t, m.View(), "Gateway init")

	// 3. Live refresh Compose logs with 'r'
	m, refreshCmd := sendKey(m, "r")
	assertToastContains(t, m, "Refreshing logs...")
	m = drainCmd(m, refreshCmd)
	assertToastContains(t, m, "Logs refreshed")
	assertModal(t, m, tui.ModalLogs)

	// 4. Copy logs with 'y'
	clipBuf.Reset()
	m, _ = sendKey(m, "y")
	assertToastContains(t, m, "Copied")

	// 5. Close with 'esc'
	m, _ = sendKey(m, "esc")
	assertModalClosed(t, m)
}

// TestE2E_SwarmLogsAsyncWorkflow_LiveRefreshAndCopy tests viewing and refreshing Swarm service logs.
func TestE2E_SwarmLogsAsyncWorkflow_LiveRefreshAndCopy(t *testing.T) {
	origFinder := docker.DockerSocketFinder
	origRunner := docker.DockerCLIRunner
	defer func() {
		docker.DockerSocketFinder = origFinder
		docker.DockerCLIRunner = origRunner
	}()

	docker.DockerSocketFinder = func() string { return "" }
	docker.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
		return []byte("2026-11-28T10:00:00Z [INFO] Service web-proxy ready on node-1\n2026-11-28T10:00:01Z [INFO] TLS certificates validated"), nil
	}

	defer clipboard.TestLock()()
	origWriter := clipboard.GetOutputWriter()
	var clipBuf bytes.Buffer
	clipboard.SetOutputWriter(&clipBuf)
	defer func() { clipboard.SetOutputWriter(origWriter) }()

	m := sendWindowSize(createComprehensiveTestModel(), 140, 40)

	// 1. Switch to Swarm tab (6)
	m, _ = sendKey(m, "6")
	assertTab(t, m, tui.TabSwarm)

	// 2. Press 'l' -> async command
	m, cmd := sendKey(m, "l")
	assertToastContains(t, m, "Loading logs for web-proxy...")
	if cmd == nil {
		t.Fatalf("expected async fetchSwarmLogsCmd dispatched on 'l'")
	}

	m = drainCmd(m, cmd)
	assertModal(t, m, tui.ModalLogs)
	assertContains(t, m.LogsTargetName(), "Swarm: web-proxy")
	assertContains(t, m.View(), "TLS certificates validated")

	// 3. Live refresh Swarm service logs with 'r'
	m, refreshCmd := sendKey(m, "r")
	assertToastContains(t, m, "Refreshing logs...")
	m = drainCmd(m, refreshCmd)
	assertToastContains(t, m, "Logs refreshed")
	assertModal(t, m, tui.ModalLogs)

	// 4. Copy Swarm service name on main view vs logs in modal
	clipBuf.Reset()
	m, _ = sendKey(m, "y")
	assertToastContains(t, m, "Copied")

	// 5. Close with 'esc'
	m, _ = sendKey(m, "esc")
	assertModalClosed(t, m)
}

// TestE2E_NetworkAndVolumeInspectAsyncWorkflow_CopyAndNavigation verifies inspecting
// networks and volumes, jumping navigation, and copying inspection IDs.
func TestE2E_NetworkAndVolumeInspectAsyncWorkflow_CopyAndNavigation(t *testing.T) {
	defer clipboard.TestLock()()
	origWriter := clipboard.GetOutputWriter()
	var clipBuf bytes.Buffer
	clipboard.SetOutputWriter(&clipBuf)
	defer func() { clipboard.SetOutputWriter(origWriter) }()

	m := createComprehensiveTestModel()

	// --- 1. Networks Tab (4) ---
	m, _ = sendKey(m, "4")
	assertTab(t, m, tui.TabNetworks)

	// Inspect with 'enter'
	m, netCmd := sendKey(m, "enter")
	assertToastContains(t, m, "Inspecting network frontend-bridge...")
	m = drainCmd(m, netCmd)
	assertModal(t, m, tui.ModalInspect)

	assertContains(t, m.InspectCustomTitle(), "NETWORK INSPECTION: frontend-bridge")
	assertContains(t, m.View(), "frontend-bridge")

	// Navigation with g / G
	m, _ = sendKey(m, "G")
	m, _ = sendKey(m, "g")
	if m.InspectScroll() != 0 {
		t.Errorf("expected inspectScroll 0 after 'g'")
	}

	// Copy network ID
	clipBuf.Reset()
	m, _ = sendKey(m, "y")
	assertToastContains(t, m, "net1")

	// Close inspect modal with 'q'
	m, _ = sendKey(m, "q")
	assertModalClosed(t, m)

	// --- 2. Volumes Tab (5) ---
	m, _ = sendKey(m, "5")
	assertTab(t, m, tui.TabVolumes)

	// Inspect with 'i'
	m, volCmd := sendKey(m, "i")
	assertToastContains(t, m, "Inspecting volume pg_data...")
	m = drainCmd(m, volCmd)
	assertModal(t, m, tui.ModalInspect)

	assertContains(t, m.InspectCustomTitle(), "VOLUME INSPECTION: pg_data")
	assertContains(t, m.View(), "pg_data")

	// Copy volume name
	clipBuf.Reset()
	m, _ = sendKey(m, "y")
	assertToastContains(t, m, "pg_data")

	// Close inspect modal with 'esc'
	m, _ = sendKey(m, "esc")
	assertModalClosed(t, m)
}

// TestE2E_ViewerModals_ErrorHandlingAndEmptyCopyWorkflow verifies graceful error handling
// when log or inspect commands fail, and feedback when trying to copy empty/non-matching logs.
func TestE2E_ViewerModals_ErrorHandlingAndEmptyCopyWorkflow(t *testing.T) {
	origFinder := docker.DockerSocketFinder
	origRunner := docker.DockerCLIRunner
	defer func() {
		docker.DockerSocketFinder = origFinder
		docker.DockerCLIRunner = origRunner
	}()

	docker.DockerSocketFinder = func() string { return "" }
	docker.DockerCLIRunner = func(_ context.Context, _ ...string) ([]byte, error) {
		return nil, errors.New("daemon connection refused")
	}

	m := createComprehensiveTestModel()

	// 1. Logs error does not open modal and shows error toast
	m, cmd := sendKey(m, "l")
	m = drainCmd(m, cmd)
	assertModalClosed(t, m)
	assertToastContains(t, m, "Logs error: daemon connection refused")

	// 2. Inspect error does not open modal and shows error toast
	m, cmd = sendKey(m, "enter")
	m = drainCmd(m, cmd)
	assertModalClosed(t, m)
	assertToastContains(t, m, "Inspect error: container not found")

	// 3. Open modal with empty logs and attempt to copy -> shows toast
	m.OpenModal(tui.ModalLogs)
	m.SetLogsForTesting("empty-container", "c999", nil)
	assertModal(t, m, tui.ModalLogs)

	m, _ = sendKey(m, "y")
	assertToastContains(t, m, "No logs to copy")

	// 4. Search with 0 matches and attempt to copy -> shows toast
	m.SetLogsForTesting("box", "c999", []string{"line a", "line b"})
	m = sendFilterAndConfirm(m, "NON_EXISTENT_PATTERN")
	m, _ = sendKey(m, "y")
	assertToastContains(t, m, "No matching logs to copy")

	m, _ = sendKey(m, "esc")
	m, _ = sendKey(m, "esc")
	assertModalClosed(t, m)
}

// TestE2E_ImagesBatchOperationsAndRemovalWorkflow tests selecting multiple images,
// toggling select all ('a'), opening batch removal confirmation modal, and confirming.
func TestE2E_ImagesBatchOperationsAndRemovalWorkflow(t *testing.T) {
	t.Parallel()

	m := createComprehensiveTestModel()

	// Switch to Images tab (2)
	m, _ = sendKey(m, "2")
	assertTab(t, m, tui.TabImages)
	assertSelectedImagesCount(t, m, 0)

	// 1. Select first image with Space (moves cursor to index 1)
	m, _ = sendKey(m, "space")
	assertSelectedImagesCount(t, m, 1)

	// 2. Select second image with Space
	m, _ = sendKey(m, "space")
	assertSelectedImagesCount(t, m, 2)

	// 3. Clear selection with Esc
	m, _ = sendKey(m, "esc")
	assertSelectedImagesCount(t, m, 0)

	// 4. Select all images with 'a'
	m, _ = sendKey(m, "a")
	assertSelectedImagesCount(t, m, 3)

	// 5. Open Batch Remove Modal with 'd'
	m, _ = sendKey(m, "d")
	assertModal(t, m, tui.ModalRemoveImage)
	assertContains(t, m.View(), "CONFIRM REMOVAL OF 3 IMAGES")

	// 6. Cancel removal with 'n'
	m, _ = sendKey(m, "n")
	assertModalClosed(t, m)
	assertSelectedImagesCount(t, m, 3)

	// 7. Open Batch Remove Modal again and confirm with 'y'
	m, _ = sendKey(m, "d")
	m, batchCmd := sendKey(m, "y")
	assertModalClosed(t, m)
	assertSelectedImagesCount(t, m, 0)
	if batchCmd == nil {
		t.Fatalf("expected batchRemoveImagesCmd dispatched upon confirmation")
	}
	assertToastContains(t, m, "Removing 3 selected image(s)...")
}
