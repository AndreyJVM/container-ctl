package views

import (
	"fmt"
	"strings"

	"github.com/AndreyJVM/container-ctl/internal/monitor"
	"github.com/AndreyJVM/container-ctl/internal/tui/theme"
)

// HeaderContext contains the application and Docker status shown above every tab.
type HeaderContext struct {
	Version               string
	LastUpdate            string
	DockerInfo            monitor.DockerSummary
	FormattedDockerStatus string
}

// RenderHeader renders the application banner and persistent Docker status.
func RenderHeader(ctx HeaderContext) string {
	verStr := ctx.Version
	if verStr == "" {
		verStr = "v0.23.2"
	}
	appLine := theme.HeaderStyle.Render("container-ctl") +
		theme.DimStyle.Render(fmt.Sprintf("  %s  ", verStr)) +
		theme.GreenStyle.Render("["+ctx.LastUpdate+"]")
	engineLabel := "Docker:"
	if ctx.DockerInfo.IsPodman {
		if ctx.DockerInfo.IsRootless {
			engineLabel = "Podman (rootless):"
		} else {
			engineLabel = "Podman:"
		}
	} else if ctx.DockerInfo.IsRootless {
		engineLabel = "Docker (rootless):"
	}

	statusLine := fmt.Sprintf("%s %s  |  %s  |  %s %d  |  %s %s",
		theme.DimStyle.Render(engineLabel), ctx.FormattedDockerStatus,
		theme.BoldStyle.Render(fmt.Sprintf("Containers: %d active, %d stopped", ctx.DockerInfo.RunningContainers, ctx.DockerInfo.StoppedContainers)),
		theme.DimStyle.Render("Images:"), ctx.DockerInfo.ImagesCount,
		theme.DimStyle.Render("Engine:"), ctx.DockerInfo.Version,
	)
	return appLine + "\n" + statusLine
}

// RenderTabs renders the tab navigation bar.
func RenderTabs(tabs []string, activeTab int, width int) string {
	var renderedTabs []string
	for i, tab := range tabs {
		tabIdx := i + 1
		if activeTab == tabIdx {
			renderedTabs = append(renderedTabs, theme.ActiveTabStyle.Render(fmt.Sprintf("[%s]", tab)))
		} else {
			renderedTabs = append(renderedTabs, theme.InactiveTabStyle.Render(fmt.Sprintf(" %s ", tab)))
		}
	}
	bar := strings.Join(renderedTabs, " ") + "\n" +
		theme.DimStyle.Render(strings.Repeat("─", max(width, 70)))
	return bar
}

// FooterContext contains parameters needed to render context-aware bottom hotkey hints.
type FooterContext struct {
	ActiveTab       int
	ActiveModal     string
	PruneConfirm    int
	IsFiltering     bool
	LogsFiltering   bool
	FilterQuery     string
	Width           int
	ShellActive     bool
	ShellFocused    bool
	ShowHelp        bool
	ExecCustomInput bool
	SwarmVisible    bool
	LxcVisible      bool
	SelectedCount   int
}

type confirmFooterSpec struct {
	action string
	danger bool
}

var confirmModalFooters = map[string]confirmFooterSpec{
	"compose_down":     {action: "Down", danger: false},
	"remove_container": {action: "Remove", danger: true},
	"remove_image":     {action: "Remove Image", danger: true},
	"remove_network":   {action: "Remove Network", danger: true},
	"remove_volume":    {action: "Remove Volume", danger: true},
}

func footerHint(keys, desc string) string {
	return theme.BoldStyle.Render("["+keys+"]") + " " + desc
}

func footerDangerHint(keys, desc string) string {
	return theme.RedStyle.Render("["+keys+"]") + " " + desc
}

func footerJoin(parts ...string) string {
	return strings.Join(parts, "  |  ")
}

func renderSearchBanner(isFiltering bool, filterQuery string, matchedCount, totalCount int) string {
	if isFiltering {
		return "  " + theme.YellowStyle.Render(fmt.Sprintf("[Search: %s█]", filterQuery)) + "  " + theme.DimStyle.Render("(Enter: apply, Esc: cancel)") + "\n\n"
	}
	if filterQuery != "" {
		total := max(totalCount, matchedCount)
		badge := theme.ActiveTabStyle.Render(fmt.Sprintf("Filter: %s", filterQuery)) + "  " +
			theme.DimStyle.Render(fmt.Sprintf("(Found: %d of %d, Esc: reset)", matchedCount, total))
		return "  " + badge + "\n\n"
	}
	return ""
}

func renderNoFilterMatches(noun, filterQuery string) string {
	return "  " + theme.YellowStyle.Render(fmt.Sprintf("No %s found matching %q.", noun, filterQuery)) + "\n" +
		"  " + theme.DimStyle.Render("Press Esc to clear search filter.") + "\n"
}

// RenderFooter renders the bottom hotkeys guide.
func RenderFooter(ctx FooterContext) string {
	var content string

	switch {
	case ctx.ActiveModal != "":
		content = renderModalFooter(ctx.ActiveModal, ctx.PruneConfirm, ctx.LogsFiltering, ctx.ExecCustomInput)
	case ctx.ShowHelp:
		content = footerJoin(
			footerHint("↑ / ↓ / PgUp / PgDn", "Scroll"),
			footerHint("g/G", "Top/End"),
			footerHint("? / Esc / Q", "Close"),
		)
	case ctx.ShellActive:
		content = renderShellFooter(ctx.ShellFocused)
	case ctx.ActiveTab == 1:
		content = renderDockerTabFooter(ctx)
	case ctx.ActiveTab == 2:
		content = renderImagesTabFooter(ctx)
	case ctx.ActiveTab == 3:
		content = renderComposeTabFooter(ctx)
	case ctx.ActiveTab == 4 || ctx.ActiveTab == 5:
		content = renderNetVolTabFooter(ctx)
	case ctx.ActiveTab == 6:
		content = footerJoin(
			footerHint("↑ / ↓", "Select Service"),
			footerHint("s", "Scale"),
			footerHint("+ / -", "Replicas"),
			footerHint("L", "Service Logs"),
			footerHint("y", "Copy"),
			footerHint("R", "Refresh"),
			footerHint("?", "Help"),
			footerHint("Q", "Quit"),
		)
	case ctx.ActiveTab == 7:
		content = renderLxcTabFooter(ctx)
	default:
		tabRange := "1-5"
		if ctx.SwarmVisible && ctx.LxcVisible {
			tabRange = "1-7"
		} else if ctx.SwarmVisible || ctx.LxcVisible {
			tabRange = "1-6"
		}
		content = footerJoin(
			footerHint(tabRange+" / Tab / ← →", "Tabs"),
			footerHint("R", "Refresh"),
			footerHint("?", "Help"),
			footerHint("Q", "Quit"),
		)
	}

	return "\n" + theme.DimStyle.Render(strings.Repeat("─", max(ctx.Width, 70))) + "\n" +
		theme.FooterStyle.Render(content)
}

func renderModalFooter(activeModal string, pruneConfirm int, logsFiltering, execCustomInput bool) string {
	if spec, ok := confirmModalFooters[activeModal]; ok {
		confirmBtn := footerHint("Y", "Confirm ("+spec.action+")")
		if spec.danger {
			confirmBtn = footerDangerHint("Y", "Confirm ("+spec.action+")")
		}
		return footerJoin(confirmBtn, footerHint("N / Esc", "Cancel"))
	}

	switch activeModal {
	case "exec":
		if execCustomInput {
			return footerJoin(footerHint("Enter", "Execute"), footerHint("Esc", "Back"))
		}
		return footerJoin(footerHint("1-7 / Enter", "Select Action"), footerHint("Esc / Q", "Cancel"))
	case "swarm_scale":
		return footerJoin(
			footerHint("+ / - / ↑ / ↓", "Adjust"),
			footerHint("0-9", "Type"),
			footerHint("Enter", "Apply"),
			footerHint("Esc / Q", "Cancel"),
		)
	case "prune":
		if pruneConfirm > 0 {
			return footerJoin(footerHint("Y", "Confirm Prune"), footerHint("N / Esc", "Cancel"))
		}
		return footerJoin(footerHint("1-4", "Select Action"), footerHint("Esc / Q", "Close"))
	case "logs":
		if logsFiltering {
			return renderFilterInputFooter()
		}
		return footerJoin(
			footerHint("/", "Search"),
			footerHint("r", "Refresh"),
			theme.BoldStyle.Render("[y]")+"/"+theme.BoldStyle.Render("[s]")+" Safe Copy",
			footerHint("w", "Export"),
			footerHint("g/G", "Top/End"),
			footerHint("↑ / ↓ / PgUp / PgDn", "Scroll"),
			footerHint("Esc / Q", "Close"),
		)
	default:
		return footerJoin(
			footerHint("y", "Copy ID"),
			footerHint("s", "Safe Copy"),
			footerHint("w", "Export"),
			footerHint("g/G", "Top/End"),
			footerHint("↑ / ↓ / PgUp / PgDn", "Scroll"),
			footerHint("Esc / Q", "Close"),
		)
	}
}

func renderShellFooter(focused bool) string {
	if focused {
		return footerJoin(
			footerHint("Ctrl+X", "Close terminal"),
			footerHint("Ctrl+]", "Return to container-ctl"),
			footerHint("Ctrl+D", "Exit shell"),
		)
	}
	return footerJoin(
		footerHint("E", "Focus terminal"),
		footerHint("Ctrl+X", "Close terminal"),
		footerHint("Q", "Quit"),
	)
}

func renderFilterInputFooter() string {
	return footerJoin(footerHint("Enter", "Apply Filter"), footerHint("Esc", "Cancel"))
}

func renderBatchSelectionPrefix() []string {
	return []string{
		footerHint("Space", "Toggle"),
		footerHint("A", "Select All"),
		footerHint("Esc", "Clear"),
	}
}

func renderDockerTabFooter(ctx FooterContext) string {
	if ctx.IsFiltering {
		return renderFilterInputFooter()
	}
	if ctx.SelectedCount > 0 {
		row1 := footerJoin(append(renderBatchSelectionPrefix(),
			footerHint("S", fmt.Sprintf("Start/Stop (%d)", ctx.SelectedCount)),
			footerHint("P", fmt.Sprintf("Restart (%d)", ctx.SelectedCount)),
		)...)
		row2 := footerJoin(
			footerHint("K", fmt.Sprintf("Kill (%d)", ctx.SelectedCount)),
			footerHint("x", fmt.Sprintf("Remove (%d)", ctx.SelectedCount)),
			footerHint("?", "Help"),
			footerHint("Q", "Quit"),
		)
		return row1 + "\n" + row2
	}
	if ctx.Width >= 160 && ctx.FilterQuery == "" {
		return footerJoin(
			footerHint("↑ / ↓", "Select"),
			footerHint("/", "Search"),
			footerHint("O", "Sort"),
			footerHint("V", "Details"),
			footerHint("Enter/I", "Info"),
			footerHint("L", "Logs"),
			footerHint("E", "Shell"),
			footerHint("S", "Start/Stop"),
			footerHint("P", "Restart"),
			footerHint("w", "Web"),
			footerHint("y", "Copy"),
			footerHint("K", "Kill"),
			footerHint("x", "Remove"),
			footerHint("C", "Prune"),
			footerHint("R", "Refresh"),
			footerHint("?", "Help"),
			footerHint("Q", "Quit"),
		)
	}

	if ctx.Width > 0 && ctx.Width < 95 && ctx.FilterQuery == "" {
		row1 := footerJoin(
			footerHint("↑ / ↓", "Select"),
			footerHint("Enter/I", "Info"),
			footerHint("L", "Logs"),
			footerHint("E", "Shell"),
			footerHint("S", "Start/Stop"),
			footerHint("K", "Kill"),
			footerHint("x", "Remove"),
		)
		row2 := footerJoin(
			footerHint("/", "Search"),
			footerHint("O", "Sort"),
			footerHint("V", "Details"),
			footerHint("P", "Restart"),
			footerHint("w", "Web"),
			footerHint("y", "Copy"),
			footerHint("C", "Prune"),
			footerHint("R", "Refresh"),
			footerHint("?", "Help"),
			footerHint("Q", "Quit"),
		)
		return row1 + "\n" + row2
	}

	row1Items := []string{footerHint("↑ / ↓", "Select")}
	row2Items := []string{}
	if ctx.FilterQuery != "" {
		row1Items = append(row1Items, footerHint("Esc", "Clear Filter"))
	} else {
		row2Items = append(row2Items, footerHint("/", "Search"))
	}
	row1Items = append(row1Items,
		footerHint("Enter/I", "Info"),
		footerHint("L", "Logs"),
		footerHint("E", "Shell"),
		footerHint("S", "Start/Stop"),
		footerHint("P", "Restart"),
		footerHint("K", "Kill"),
		footerHint("x", "Remove"),
	)
	row2Items = append(row2Items,
		footerHint("O", "Sort"),
		footerHint("V", "Details"),
		footerHint("w", "Web"),
		footerHint("y", "Copy"),
		footerHint("C", "Prune"),
		footerHint("R", "Refresh"),
		footerHint("?", "Help"),
		footerHint("Q", "Quit"),
	)
	return footerJoin(row1Items...) + "\n" + footerJoin(row2Items...)
}

func renderImagesTabFooter(ctx FooterContext) string {
	if ctx.IsFiltering {
		return renderFilterInputFooter()
	}
	if ctx.SelectedCount > 0 {
		return footerJoin(append(renderBatchSelectionPrefix(),
			footerHint("x", fmt.Sprintf("Remove (%d)", ctx.SelectedCount)),
			footerHint("?", "Help"),
			footerHint("Q", "Quit"),
		)...)
	}
	items := []string{footerHint("↑ / ↓", "Select")}
	if ctx.FilterQuery != "" {
		items = append(items, footerHint("Esc", "Reset Filter"))
	} else {
		items = append(items, footerHint("/", "Search"), footerHint("u", "Filter Unused"))
	}
	items = append(items,
		footerHint("V", "Details"),
		footerHint("y", "Copy"),
		footerHint("x", "Remove"),
		footerHint("C", "Prune"),
		footerHint("R", "Refresh"),
		footerHint("?", "Help"),
		footerHint("Q", "Quit"),
	)
	return footerJoin(items...)
}

func renderComposeTabFooter(ctx FooterContext) string {
	if ctx.IsFiltering {
		return renderFilterInputFooter()
	}
	searchOrReset := footerHint("/", "Search")
	if ctx.FilterQuery != "" {
		searchOrReset = footerHint("Esc", "Reset Filter")
	}
	return footerJoin(
		footerHint("↑ / ↓", "Select Stack"),
		searchOrReset,
		footerHint("L", "Logs"),
		footerHint("S", "Stop"),
		footerHint("U", "Start"),
		footerHint("P", "Restart"),
		footerHint("D", "Down"),
		footerHint("y", "Copy"),
		footerHint("C", "Prune"),
		footerHint("R", "Refresh"),
		footerHint("?", "Help"),
		footerHint("Q", "Quit"),
	)
}

func renderNetVolTabFooter(ctx FooterContext) string {
	if ctx.IsFiltering {
		return renderFilterInputFooter()
	}
	if ctx.SelectedCount > 0 {
		return footerJoin(append(renderBatchSelectionPrefix(),
			footerHint("x", fmt.Sprintf("Remove (%d)", ctx.SelectedCount)),
			footerHint("?", "Help"),
			footerHint("Q", "Quit"),
		)...)
	}
	searchOrReset := footerHint("/", "Search")
	if ctx.FilterQuery != "" {
		searchOrReset = footerHint("Esc", "Reset Filter")
	}
	return footerJoin(
		footerHint("↑ / ↓", "Select"),
		footerHint("Enter/I", "Inspect"),
		searchOrReset,
		footerHint("V", "Details"),
		footerHint("y", "Copy"),
		footerHint("x", "Remove"),
		footerHint("C", "Prune"),
		footerHint("R", "Refresh"),
		footerHint("?", "Help"),
		footerHint("Q", "Quit"),
	)
}

func renderLxcTabFooter(ctx FooterContext) string {
	if ctx.IsFiltering {
		return renderFilterInputFooter()
	}
	searchOrReset := footerHint("/", "Search")
	if ctx.FilterQuery != "" {
		searchOrReset = footerHint("Esc", "Reset Filter")
	}
	return footerJoin(
		footerHint("↑ / ↓", "Select"),
		footerHint("Enter/I", "Inspect"),
		searchOrReset,
		footerHint("S", "Start/Stop"),
		footerHint("P", "Restart"),
		footerHint("V", "Details"),
		footerHint("y", "Copy"),
		footerHint("R", "Refresh"),
		footerHint("?", "Help"),
		footerHint("Q", "Quit"),
	)
}
