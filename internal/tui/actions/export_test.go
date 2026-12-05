package actions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteSanitizedExport_PermissionsAndHeader(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "exports")
	path1, err := WriteSanitizedExport(dir, "web/api:1", "logs", "line 1 <IP_1>\nline 2", "redacted: 1 IP")
	if err != nil {
		t.Fatalf("WriteSanitizedExport failed: %v", err)
	}

	dirInfo, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("stat export dir: %v", err)
	}
	if perm := dirInfo.Mode().Perm(); perm != 0o700 {
		t.Errorf("expected export dir perm 0700, got %04o", perm)
	}

	fileInfo, err := os.Stat(path1)
	if err != nil {
		t.Fatalf("stat export file: %v", err)
	}
	if perm := fileInfo.Mode().Perm(); perm != 0o600 {
		t.Errorf("expected export file perm 0600, got %04o", perm)
	}

	data, err := os.ReadFile(path1)
	if err != nil {
		t.Fatalf("read export file: %v", err)
	}
	text := string(data)
	for _, want := range []string{
		"# container-ctl sanitized export",
		"# Kind: logs",
		"# Target: web/api:1",
		"# Sanitization: redacted: 1 IP",
		"line 1 <IP_1>\nline 2\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("expected %q in exported file:\n%s", want, text)
		}
	}

	// Second write in the same second must allocate a unique filename instead of clobbering
	path2, err := WriteSanitizedExport(dir, "web/api:1", "logs", "second", "no sensitive items found")
	if err != nil {
		t.Fatalf("second WriteSanitizedExport failed: %v", err)
	}
	if path2 == path1 {
		t.Errorf("expected unique filename for second export, got same %q", path2)
	}

	// Empty content error
	if _, err := WriteSanitizedExport(dir, "web", "logs", "   ", ""); err == nil {
		t.Errorf("expected error for empty export content")
	}

	// Control character path error
	if _, err := WriteSanitizedExport(dir+"\x00bad", "web", "logs", "data", ""); err == nil {
		t.Errorf("expected error for control characters in export directory")
	}
}

func TestResolveExportDir_XDGStateHome(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", stateDir)

	got, err := ResolveExportDir()
	if err != nil {
		t.Fatalf("ResolveExportDir failed: %v", err)
	}
	want := filepath.Join(stateDir, "container-ctl", "exports")
	if got != want {
		t.Errorf("ResolveExportDir() = %q, want %q", got, want)
	}
}

func TestExportSanitizedCmd(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", stateDir)

	cmd := ExportSanitized("worker", "inspect", "ID: c1\nIP: <IP_1>", "redacted: 1 IP")
	msg := cmd().(ExportResultMsg)
	if msg.Err != nil {
		t.Fatalf("unexpected export error: %v", msg.Err)
	}
	if !strings.HasPrefix(msg.Path, filepath.Join(stateDir, "container-ctl", "exports")) {
		t.Errorf("expected export under XDG_STATE_HOME, got %q", msg.Path)
	}
	if msg.Summary != "redacted: 1 IP" {
		t.Errorf("unexpected summary: %q", msg.Summary)
	}
}

func TestResolveExportDir_HomeAndFallback(t *testing.T) {
	homeDir := t.TempDir()
	t.Setenv("HOME", homeDir)

	t.Run("unset XDG_STATE_HOME falls back to HOME/.local/state/container-ctl/exports", func(t *testing.T) {
		t.Setenv("XDG_STATE_HOME", "")
		got, err := ResolveExportDir()
		if err != nil {
			t.Fatalf("ResolveExportDir failed: %v", err)
		}
		want := filepath.Join(homeDir, ".local", "state", "container-ctl", "exports")
		if got != want {
			t.Errorf("ResolveExportDir() = %q, want %q", got, want)
		}
	})

	t.Run("relative or control-char XDG_STATE_HOME falls back to HOME", func(t *testing.T) {
		for _, badXDG := range []string{"relative/state", "/tmp/bad\npath"} {
			t.Setenv("XDG_STATE_HOME", badXDG)
			got, err := ResolveExportDir()
			if err != nil {
				t.Fatalf("ResolveExportDir(%q) failed: %v", badXDG, err)
			}
			want := filepath.Join(homeDir, ".local", "state", "container-ctl", "exports")
			if got != want {
				t.Errorf("ResolveExportDir() with %q = %q, want %q", badXDG, got, want)
			}
		}
	})

	t.Run("invalid HOME falls back to local container-ctl-exports", func(t *testing.T) {
		t.Setenv("XDG_STATE_HOME", "")
		t.Setenv("HOME", "relative-home")
		got, err := ResolveExportDir()
		if err != nil {
			t.Fatalf("ResolveExportDir failed: %v", err)
		}
		if got != "container-ctl-exports" {
			t.Errorf("ResolveExportDir() = %q, want %q", got, "container-ctl-exports")
		}
	})
}

func TestWriteSanitizedExport_DirFailureAndSlugEdgeCases(t *testing.T) {
	t.Parallel()

	// File existing where export directory is expected fails cleanly
	fileAsDir := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(fileAsDir, []byte("x"), 0o600); err != nil {
		t.Fatalf("setup file failed: %v", err)
	}
	if _, err := WriteSanitizedExport(fileAsDir, "app", "logs", "payload", ""); err == nil {
		t.Errorf("expected error when export directory path is an existing file")
	}

	// sanitizeFileSlug edge cases
	if got := sanitizeFileSlug("...", "fallback", 24); got != "fallback" {
		t.Errorf("sanitizeFileSlug dots = %q, want fallback", got)
	}
	if got := sanitizeFileSlug("///", "fallback", 24); got != "fallback" {
		t.Errorf("sanitizeFileSlug punctuation = %q, want fallback", got)
	}
	if got := sanitizeFileSlug("..app..name/with/slashes", "fallback", 10); got != "app..name" {
		t.Errorf("sanitizeFileSlug leading dots + maxLen = %q, want %q", got, "app..name")
	}

	// Empty target falls back to safeTarget and strips newlines in header
	dir := filepath.Join(t.TempDir(), "exports")
	p, err := WriteSanitizedExport(dir, "line1\nline2\r", "", "ok", "")
	if err != nil {
		t.Fatalf("WriteSanitizedExport failed: %v", err)
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read exported file: %v", err)
	}
	if !strings.Contains(string(raw), "# Kind: export\n# Target: line1 line2\n") {
		t.Errorf("expected sanitized header target/kind in:\n%s", string(raw))
	}
}
