package actions

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// ExportResultMsg is returned upon completion of an async sanitized file export.
type ExportResultMsg struct {
	Path    string
	Summary string
	Err     error
}

// ResolveExportDir returns the validated directory for sanitized exports:
// $XDG_STATE_HOME/container-ctl/exports, ~/.local/state/container-ctl/exports, or ./container-ctl-exports.
func ResolveExportDir() (string, error) {
	if xdgState := strings.TrimSpace(os.Getenv("XDG_STATE_HOME")); xdgState != "" {
		if err := validateExportBaseDir(xdgState, true); err == nil {
			return filepath.Join(filepath.Clean(xdgState), "container-ctl", "exports"), nil
		}
	}

	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		if err := validateExportBaseDir(home, true); err == nil {
			return filepath.Join(filepath.Clean(home), ".local", "state", "container-ctl", "exports"), nil
		}
	}

	return filepath.Clean("container-ctl-exports"), nil
}

func validateExportBaseDir(p string, requireAbs bool) error {
	if strings.ContainsAny(p, "\r\n\x00") {
		return errors.New("export path contains control characters")
	}
	cleaned := filepath.Clean(p)
	if requireAbs && !filepath.IsAbs(cleaned) {
		return errors.New("export base path must be absolute")
	}
	return nil
}

// WriteSanitizedExport writes a sanitized payload with a metadata header into dirOverride
// (or ResolveExportDir when empty) using restrictive 0o700 dir / 0o600 file permissions.
func WriteSanitizedExport(dirOverride, targetName, kind, content, summary string) (string, error) {
	if strings.TrimSpace(content) == "" {
		return "", errors.New("nothing to export")
	}

	var dir string
	if strings.TrimSpace(dirOverride) != "" {
		if err := validateExportBaseDir(dirOverride, false); err != nil {
			return "", err
		}
		dir = filepath.Clean(dirOverride)
	} else {
		var err error
		dir, err = ResolveExportDir()
		if err != nil {
			return "", err
		}
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create export directory: %w", err)
	}

	safeKind := sanitizeFileSlug(kind, "export", 24)
	safeTarget := sanitizeFileSlug(targetName, "target", 48)
	now := time.Now().UTC()
	baseName := fmt.Sprintf("%s-%s-%s", safeKind, safeTarget, now.Format("20060102-150405"))

	headerTarget := strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(targetName), "\r", " "), "\n", " ")
	if headerTarget == "" {
		headerTarget = safeTarget
	}
	if strings.TrimSpace(summary) == "" {
		summary = "no sensitive items found"
	}

	var doc strings.Builder
	doc.WriteString("# container-ctl sanitized export\n")
	doc.WriteString(fmt.Sprintf("# Kind: %s\n", safeKind))
	doc.WriteString(fmt.Sprintf("# Target: %s\n", headerTarget))
	doc.WriteString(fmt.Sprintf("# Generated: %s\n", now.Format(time.RFC3339)))
	doc.WriteString(fmt.Sprintf("# Sanitization: %s\n\n", summary))
	doc.WriteString(content)
	if !strings.HasSuffix(content, "\n") {
		doc.WriteByte('\n')
	}

	payload := []byte(doc.String())

	for attempt := 0; attempt < 100; attempt++ {
		name := baseName + ".txt"
		if attempt > 0 {
			name = fmt.Sprintf("%s-%d.txt", baseName, attempt)
		}
		fullPath := filepath.Clean(filepath.Join(dir, name))
		// #nosec G304 -- fullPath is constructed from validated export dir and sanitized alphanumeric slug.
		f, err := os.OpenFile(fullPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			if errors.Is(err, os.ErrExist) {
				continue
			}
			return "", fmt.Errorf("create export file: %w", err)
		}

		_, writeErr := f.Write(payload)
		closeErr := f.Close()
		if writeErr != nil {
			return "", fmt.Errorf("write export file: %w", writeErr)
		}
		if closeErr != nil {
			return "", fmt.Errorf("close export file: %w", closeErr)
		}
		return fullPath, nil
	}

	return "", errors.New("could not allocate unique export filename")
}

// ExportSanitized creates an async tea.Cmd that writes a sanitized payload to disk with 0o600 permissions.
func ExportSanitized(targetName, kind, content, summary string) tea.Cmd {
	return func() tea.Msg {
		path, err := WriteSanitizedExport("", targetName, kind, content, summary)
		return ExportResultMsg{
			Path:    path,
			Summary: summary,
			Err:     err,
		}
	}
}

func sanitizeFileSlug(raw, fallback string, maxLen int) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.TrimSpace(raw) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '.':
			if r == '.' && b.Len() == 0 {
				continue
			}
			b.WriteRune(r)
			lastDash = false
		case !lastDash && b.Len() > 0:
			b.WriteByte('-')
			lastDash = true
		}
		if maxLen > 0 && b.Len() >= maxLen {
			break
		}
	}
	slug := strings.Trim(b.String(), "-.")
	if slug == "" || slug == "." || slug == ".." {
		return fallback
	}
	return slug
}
