package modals

import (
	"fmt"
	"strings"
	"time"

	"github.com/AndreyJVM/container-ctl/internal/tui/theme"
	"github.com/charmbracelet/lipgloss"
)

const helpKeyColumnWidth = 34

type helpItem struct {
	key  string
	desc string
}

type helpSection struct {
	title string
	items []helpItem
}

// BuildHelpLines builds formatted help lines for the given refresh interval and visible optional tabs.
func BuildHelpLines(refreshInterval time.Duration, visibleFlags ...bool) []string {
	swarmVisible := true
	if len(visibleFlags) > 0 {
		swarmVisible = visibleFlags[0]
	}
	lxcVisible := false
	if len(visibleFlags) > 1 {
		lxcVisible = visibleFlags[1]
	}

	tabKeys := "[1] - [5]"
	tabRange := "1-5"
	switch {
	case swarmVisible && lxcVisible:
		tabKeys = "[1] - [7]"
		tabRange = "1-7"
	case swarmVisible || lxcVisible:
		tabKeys = "[1] - [6]"
		tabRange = "1-6"
	}

	sections := []helpSection{
		{
			title: "NAVIGATION",
			items: []helpItem{
				{key: tabKeys, desc: fmt.Sprintf("Switch directly to Tab (%s)", tabRange)},
				{key: "[Tab] / [Shift+Tab] / [←] / [→]", desc: "Switch to next / previous tab"},
				{key: "[↑] / [↓] / [k] / [j]", desc: "Navigate items in list"},
				{key: "[Home] / [g] / [End] / [G]", desc: "Jump to start / end of list"},
				{key: "[PgUp] / [PgDown]", desc: "Scroll page up / down"},
			},
		},
		{
			title: "CONTAINER ACTIONS (Containers Tab)",
			items: []helpItem{
				{key: "[Space]", desc: "Toggle selection for batch operations (multi-select)"},
				{key: "[a] / [Ctrl+A]", desc: "Select / deselect all visible containers"},
				{key: "[/]", desc: "Filter containers by name, image, or ID"},
				{key: "[O]", desc: "Cycle container sorting (CPU, Memory, Name, Status)"},
				{key: "[L]", desc: "View container logs (regex search with [/], syntax highlighting)"},
				{key: "[Enter] / [I]", desc: "Inspect detailed container metadata, mounts & env"},
				{key: "[w]", desc: "Open port URL in browser / copy"},
				{key: "[y]", desc: "Copy docker exec cmd / ID to clipboard"},
				{key: "[E]", desc: "Interactive shell inside container (bash / sh)"},
				{key: "[S]", desc: "Start / Stop container (or selected)"},
				{key: "[P]", desc: "Restart container (or selected)"},
				{key: "[K]", desc: "Force kill container (or selected)"},
				{key: "[x]", desc: "Remove container (or selected)"},
				{key: "[V]", desc: "Toggle lower details card (Tabs 1, 2, 4, 5)"},
			},
		},
		{
			title: "IMAGE ACTIONS (Images Tab)",
			items: []helpItem{
				{key: "[u]", desc: "Toggle filter for unused / reclaimable images"},
				{key: "[y]", desc: "Copy image repository:tag to clipboard"},
				{key: "[x]", desc: "Remove image (docker rmi)"},
			},
		},
		{
			title: "COMPOSE ACTIONS (Compose Tab)",
			items: []helpItem{
				{key: "[/]", desc: "Search and filter Compose projects"},
				{key: "[U]", desc: "Start selected Compose project (up)"},
				{key: "[S]", desc: "Stop selected Compose project"},
				{key: "[P]", desc: "Restart selected Compose project"},
				{key: "[D]", desc: "Stop and remove Compose project (down)"},
				{key: "[L]", desc: "View Compose stack aggregated logs"},
				{key: "[y]", desc: "Copy Compose project name to clipboard"},
			},
		},
		{
			title: "NETWORKS & VOLUMES (Tabs 4 & 5)",
			items: []helpItem{
				{key: "[Enter] / [i]", desc: "Inspect network or volume JSON details"},
				{key: "[/]", desc: "Search and filter networks or volumes"},
				{key: "[x]", desc: "Remove selected network or volume"},
				{key: "[y]", desc: "Copy network or volume name to clipboard"},
				{key: "[C]", desc: "Prune unused networks or volumes"},
			},
		},
		{
			title: "GENERAL ACTIONS",
			items: []helpItem{
				{key: "[C]", desc: "Prune unused Docker resources (interactive menu)"},
				{key: "[R]", desc: "Force refresh all Docker metrics immediately"},
				{key: "[?]", desc: "Toggle this help window"},
				{key: "[Q] / [Ctrl+C]", desc: "Exit container-ctl"},
			},
		},
	}

	if swarmVisible {
		sections = append(sections[:len(sections)-1],
			helpSection{
				title: "SWARM ACTIONS (Swarm Tab)",
				items: []helpItem{
					{key: "[s]", desc: "Scale service replicas (interactive dialog)"},
					{key: "[+] / [-]", desc: "Quick increase / decrease service replicas (+1 / -1)"},
					{key: "[L]", desc: "View Swarm service logs"},
					{key: "[y]", desc: "Copy service name to clipboard"},
				},
			},
			sections[len(sections)-1],
		)
	}

	if lxcVisible {
		sections = append(sections[:len(sections)-1],
			helpSection{
				title: "LXC ACTIONS (LXC Tab)",
				items: []helpItem{
					{key: "[/]", desc: "Filter LXC containers by name, state, IP, or image"},
					{key: "[Enter] / [I]", desc: "Inspect LXC container details and runtime info"},
					{key: "[S]", desc: "Start / Stop selected LXC container"},
					{key: "[P]", desc: "Restart selected LXC container"},
					{key: "[y]", desc: "Copy LXC attach/exec command to clipboard"},
					{key: "[V]", desc: "Toggle lower LXC details card"},
				},
			},
			sections[len(sections)-1],
		)
	}

	var lines []string
	for _, sec := range sections {
		lines = append(lines, "  "+theme.CyanStyle.Render("• "+sec.title))
		for _, item := range sec.items {
			padCount := helpKeyColumnWidth - len([]rune(item.key))
			padding := ""
			if padCount > 0 {
				padding = strings.Repeat(" ", padCount)
			}
			lines = append(lines, fmt.Sprintf("    %s%s %s",
				theme.GreenStyle.Render(item.key),
				padding,
				item.desc,
			))
		}
		lines = append(lines, "")
	}

	lines = append(lines, fmt.Sprintf("  %s", theme.DimStyle.Render("Tip: Press [↑/↓] or [PgUp/PgDn] to scroll sections")))
	return lines
}

// RenderHelp renders the categorized and aligned keyboard shortcuts help dialog box.
func RenderHelp(refreshInterval time.Duration, visibleFlags ...bool) string {
	return RenderHelpWithSize(refreshInterval, 0, 0, 0, visibleFlags...)
}

// RenderHelpWithSize renders the help dialog box with scrolling and viewport adaptation for terminal dimensions.
func RenderHelpWithSize(refreshInterval time.Duration, scroll, width, height int, visibleFlags ...bool) string {
	var s strings.Builder
	s.WriteString(theme.TitleStyle.Render("HOTKEYS: HELP & KEYBOARD SHORTCUTS") + "\n")
	s.WriteString(fmt.Sprintf("  Auto-refresh interval: %s\n\n", theme.YellowStyle.Render(refreshInterval.String())))

	lines := BuildHelpLines(refreshInterval, visibleFlags...)

	maxLineWidth := 0
	if width > 0 {
		maxLineWidth = max(MinLogLineWidth, width-LogModalBorderMargin)
	}
	formatLine := func(l string) string {
		if maxLineWidth > 0 && lipgloss.Width(l) > maxLineWidth {
			return lipgloss.NewStyle().MaxWidth(maxLineWidth).Render(l)
		}
		return l
	}

	maxVisible := len(lines)
	if height > 0 {
		maxVisible = CalculateVisibleRows(height, DefaultMaxVisibleLogs)
	}
	if maxVisible <= 0 {
		maxVisible = 1
	}

	if len(lines) <= maxVisible {
		for _, l := range lines {
			s.WriteString(formatLine(l) + "\n")
		}
		s.WriteString(fmt.Sprintf("\n  %s\n", theme.DimStyle.Render("[? / Esc / Q] Close")))
	} else {
		start, end := calculateLogRange(len(lines), scroll, maxVisible)
		for i := start; i < end; i++ {
			s.WriteString(formatLine(lines[i]) + "\n")
		}
		s.WriteString(fmt.Sprintf("\n  %s\n", theme.DimStyle.Render(fmt.Sprintf("[Lines %d-%d of %d]  •  ↑/↓/PgUp/PgDn Scroll  •  [? / Esc / Q] Close", start+1, end, len(lines)))))
	}

	return theme.BoxStyle.Render(s.String())
}
