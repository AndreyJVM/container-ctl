package e2e

import (
	"bytes"
	"context"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/AndreyJVM/container-ctl/internal/clipboard"
	"github.com/AndreyJVM/container-ctl/internal/monitor"
	"github.com/AndreyJVM/container-ctl/internal/tui"
	"github.com/AndreyJVM/container-ctl/internal/tui/actions"
)

// TestE2E_LxcTabWorkflow_InspectSanitizedCopyAndExport exercises the full LXC tab workflow:
// visibility via LxcSummary, cursor/filtering, async LXC info inspect, ANSI-free sanitized
// clipboard copy ('s'), restrictive 0o600 sanitized export ('w') under XDG_STATE_HOME,
// and async LXC lifecycle actions ('s' start/stop, 'p' restart) with mocked CLI hooks.
func TestE2E_LxcTabWorkflow_InspectSanitizedCopyAndExport(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", stateDir)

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
		if len(args) > 0 && args[0] == "info" {
			return []byte("Name: lxc-web\nStatus: RUNNING\nDescription: API_TOKEN=lxc_super_secret_42 postgres://alice:lxc_pw_99@10.44.55.66:5432/db\n"), nil, nil
		}
		return nil, nil, nil
	})()

	defer clipboard.TestLock()()
	origWriter := clipboard.GetOutputWriter()
	var clipBuf bytes.Buffer
	clipboard.SetOutputWriter(&clipBuf)
	defer func() { clipboard.SetOutputWriter(origWriter) }()

	m := tui.NewModelWithOptions(2*time.Second, int(tui.TabDocker), "v0.23.2", tui.WithShowLxc(true))
	m = sendWindowSize(m, 120, 36)

	updated, _ := m.Update(actions.DataFetchedMsg{
		DockerInfo: monitor.DockerSummary{Status: "running", Version: "27.4.0"},
		Lxc: monitor.LxcSummary{
			Available:         true,
			Status:            monitor.LxcStatusAvailable,
			Backend:           monitor.LxcBackendIncus,
			RunningContainers: 1,
			StoppedContainers: 1,
			Containers: []monitor.LxcContainer{
				{
					Name:          "lxc-web",
					State:         "running",
					Type:          "container",
					IPv4:          "10.44.55.66",
					PID:           1122,
					MemoryDisplay: "96.0 MB",
					Image:         "ubuntu/24.04",
					Backend:       monitor.LxcBackendIncus,
				},
				{
					Name:    "lxc-db",
					State:   "stopped",
					Type:    "container",
					Image:   "debian/12",
					Backend: monitor.LxcBackendIncus,
				},
			},
		},
		Timestamp: "12:00:00",
	})
	m = updated.(tui.Model)

	// Switch to TabLxc via key '6' (Swarm hidden -> LXC is slot 6)
	m, _ = sendKey(m, "6")
	assertTab(t, m, tui.TabLxc)
	assertContains(t, m.View(), "LINUX LXC CONTAINERS (2)")
	assertContains(t, m.View(), "lxc-web")

	// Filter to lxc-db, verify details, then clear filter
	m = sendFilterAndConfirm(m, "lxc-db")
	assertContains(t, m.View(), "SELECTED LXC CONTAINER: lxc-db")
	m, _ = sendKey(m, "esc")
	assertFilterQuery(t, m, "")

	// Open LXC inspect modal for lxc-web
	m, cmd := sendKey(m, "enter")
	assertToastContains(t, m, "Inspecting LXC container lxc-web...")
	m = drainCmd(m, cmd)
	assertModal(t, m, tui.ModalInspect)
	inspectView := m.View()
	assertContains(t, inspectView, "LXC INSPECTION: lxc-web")
	assertNotContains(t, inspectView, "lxc_super_secret_42")
	assertNotContains(t, inspectView, "lxc_pw_99")

	// Safe copy ('s') strips ANSI and redacts secrets/IPs
	m, _ = sendKey(m, "s")
	assertToastContains(t, m, "Copied")
	const oscPrefix = "\x1b]52;c;"
	rawClip := clipBuf.String()
	idx := strings.LastIndex(rawClip, oscPrefix)
	if idx == -1 {
		t.Fatalf("expected OSC52 sequence in clipboard buffer, got %q", rawClip)
	}
	b64Part := rawClip[idx+len(oscPrefix):]
	if end := strings.IndexAny(b64Part, "\a\x1b"); end != -1 {
		b64Part = b64Part[:end]
	}
	decodedBytes, err := base64.StdEncoding.DecodeString(b64Part)
	if err != nil {
		t.Fatalf("decode clipboard base64: %v", err)
	}
	decoded := string(decodedBytes)
	assertNotContains(t, decoded, "\x1b[")
	assertNotContains(t, decoded, "10.44.55.66")
	assertNotContains(t, decoded, "lxc_super_secret_42")
	assertContains(t, decoded, "<IP_1>")

	// Sanitized export ('w') creates a 0o600 file under XDG_STATE_HOME
	m, expCmd := sendKey(m, "w")
	if expCmd == nil {
		t.Fatalf("expected async ExportSanitized command on 'w'")
	}
	m = drainCmd(m, expCmd)
	assertToastContains(t, m, "Exported ")

	exportDir := filepath.Join(stateDir, "container-ctl", "exports")
	entries, err := os.ReadDir(exportDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected 1 exported file in %q, got %v (err=%v)", exportDir, entries, err)
	}
	exportedPath := filepath.Join(exportDir, entries[0].Name())
	info, err := os.Stat(exportedPath)
	if err != nil {
		t.Fatalf("stat exported file: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("expected exported file perm 0600, got %04o", perm)
	}
	exportedBytes, err := os.ReadFile(exportedPath)
	if err != nil {
		t.Fatalf("read exported file: %v", err)
	}
	exportedText := string(exportedBytes)
	assertNotContains(t, exportedText, "10.44.55.66")
	assertNotContains(t, exportedText, "lxc_pw_99")
	assertNotContains(t, exportedText, "\x1b[")
	assertContains(t, exportedText, "# container-ctl sanitized export")

	// Close inspect modal and execute LXC stop ('s') + restart ('p')
	m, _ = sendKey(m, "q")
	assertModalClosed(t, m)

	m, stopCmd := sendKey(m, "s")
	assertToastContains(t, m, "Stopping LXC container lxc-web...")
	m = drainCmd(m, stopCmd)

	m, restartCmd := sendKey(m, "p")
	assertToastContains(t, m, "Restarting LXC container lxc-web...")
	m = drainCmd(m, restartCmd)

	joinedCalls := strings.Join(lxcCalls, "\n")
	assertContains(t, joinedCalls, "incus info -- lxc-web")
	assertContains(t, joinedCalls, "incus stop -- lxc-web")
	assertContains(t, joinedCalls, "incus restart -- lxc-web")
}

// TestE2E_ModalResizeAndSanitizedLogsExport verifies terminal resize recalculates visible rows
// in Logs and Inspect modals without losing scroll bounds and sanitized log export writes 0o600 files.
func TestE2E_ModalResizeAndSanitizedLogsExport(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", stateDir)

	m := createComprehensiveTestModel()
	m = sendWindowSize(m, 120, 42)

	var lines []string
	for i := 0; i < 30; i++ {
		lines = append(lines, "2026-11-29 INFO worker peer 10.50.60.70 bearer tok_secret_abc_123456")
	}
	m.OpenModal(tui.ModalLogs)
	m.SetLogsForTesting("api-backend", "c102", lines)

	// Scroll to bottom then shrink terminal height; view must adapt cleanly
	m, _ = sendKey(m, "G")
	if m.LogsScroll() == 0 {
		t.Fatalf("expected non-zero scroll after 'G'")
	}
	m = sendWindowSize(m, 64, 22)
	resizedView := m.View()
	assertContains(t, resizedView, "api-backend")
	assertContains(t, resizedView, "[Lines ")

	// Export sanitized logs ('w') and verify file contents & permissions
	m, expCmd := sendKey(m, "w")
	if expCmd == nil {
		t.Fatalf("expected export command on 'w' in logs modal")
	}
	m = drainCmd(m, expCmd)
	assertToastContains(t, m, "Exported ")

	exportDir := filepath.Join(stateDir, "container-ctl", "exports")
	entries, err := os.ReadDir(exportDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected 1 exported log file, got %v (err=%v)", entries, err)
	}
	exportedPath := filepath.Join(exportDir, entries[0].Name())
	info, err := os.Stat(exportedPath)
	if err != nil {
		t.Fatalf("stat exported log file: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("expected exported log file perm 0600, got %04o", perm)
	}
	raw, err := os.ReadFile(exportedPath)
	if err != nil {
		t.Fatalf("read exported log file: %v", err)
	}
	assertNotContains(t, string(raw), "10.50.60.70")
	assertNotContains(t, string(raw), "tok_secret_abc_123456")
	assertContains(t, string(raw), "<IP_1>")
}
