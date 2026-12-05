package modals

import (
	"strings"
	"testing"
	"time"
)

func TestRenderHelp(t *testing.T) {
	// Default (Swarm visible)
	view := RenderHelp(2 * time.Second)
	if !strings.Contains(view, "HELP & KEYBOARD SHORTCUTS") || !strings.Contains(view, "[K]") || !strings.Contains(view, "[x]") {
		t.Errorf("expected help title and shortcut keys [K] and [x], got: %s", view)
	}
	if !strings.Contains(view, "NAVIGATION") || !strings.Contains(view, "CONTAINER ACTIONS") {
		t.Errorf("expected section titles in help view, got: %s", view)
	}
	if !strings.Contains(view, "SWARM ACTIONS") || !strings.Contains(view, "Scale service replicas") {
		t.Errorf("expected SWARM ACTIONS section in help view when swarm is visible, got: %s", view)
	}

	// Swarm hidden
	viewNoSwarm := RenderHelp(2*time.Second, false)
	if strings.Contains(viewNoSwarm, "SWARM ACTIONS") {
		t.Errorf("expected SWARM ACTIONS absent when swarm is hidden, got: %s", viewNoSwarm)
	}
	if strings.Contains(viewNoSwarm, "LXC ACTIONS") {
		t.Errorf("expected LXC ACTIONS absent when lxc is hidden, got: %s", viewNoSwarm)
	}

	// Swarm and LXC visible
	viewWithLxc := RenderHelp(2*time.Second, true, true)
	if !strings.Contains(viewWithLxc, "LXC ACTIONS (LXC Tab)") || !strings.Contains(viewWithLxc, "[1] - [7]") {
		t.Errorf("expected LXC ACTIONS and [1] - [7] range when swarm and lxc are visible, got: %s", viewWithLxc)
	}
}

func TestBuildHelpLinesAndRenderHelpWithSize(t *testing.T) {
	t.Parallel()

	lines := BuildHelpLines(3*time.Second, true, true)
	if len(lines) < 30 {
		t.Fatalf("expected populated help lines slice, got %d lines", len(lines))
	}

	// Short viewport (height=24 -> maxVisible=8) windows help lines while keeping Auto-refresh header visible
	shortView := RenderHelpWithSize(3*time.Second, 0, 80, 24, true, true)
	if !strings.Contains(shortView, "Auto-refresh interval: 3s") {
		t.Errorf("expected Auto-refresh interval in header at scroll=0, got:\n%s", shortView)
	}
	if !strings.Contains(shortView, "[Lines 1-8 of ") {
		t.Errorf("expected windowed line range [Lines 1-8 of ...] for height=24, got:\n%s", shortView)
	}

	// Scrolled near bottom exposes full GENERAL ACTIONS description at width=100
	scrolledView := RenderHelpWithSize(3*time.Second, len(lines)-8, 100, 24, true, true)
	if !strings.Contains(scrolledView, "GENERAL ACTIONS") || !strings.Contains(scrolledView, "Prune unused Docker resources") {
		t.Errorf("expected GENERAL ACTIONS visible when scrolled to bottom, got:\n%s", scrolledView)
	}

	// Narrow width=60 clamps long lines safely without panics
	narrowView := RenderHelpWithSize(3*time.Second, len(lines)-8, 60, 24, true, true)
	if !strings.Contains(narrowView, "GENERAL ACTIONS") || !strings.Contains(narrowView, "[C]") {
		t.Errorf("expected GENERAL ACTIONS header and [C] key on narrow scrolled view, got:\n%s", narrowView)
	}
}
