package views

import (
	"fmt"
	"strings"

	"github.com/AndreyJVM/container-ctl/internal/monitor"
	"github.com/AndreyJVM/container-ctl/internal/tui/components"
	"github.com/AndreyJVM/container-ctl/internal/tui/theme"
	"github.com/charmbracelet/lipgloss"
)

// LxcContext contains data needed to render the Linux LXC tab.
type LxcContext struct {
	Summary     monitor.LxcSummary
	Containers  []monitor.LxcContainer
	TotalCount  int
	CursorIdx   int
	IsFiltering bool
	FilterQuery string
	Width       int
	MaxRows     int
	HideDetails bool
}

// RenderLxc renders Linux LXC/LXD/Incus containers and selected container details.
func RenderLxc(ctx LxcContext) string {
	var s strings.Builder

	total := len(ctx.Containers)
	if ctx.TotalCount > 0 {
		total = ctx.TotalCount
	}

	headerText := fmt.Sprintf("LINUX LXC CONTAINERS (%d)", total)
	summaryLine := theme.TitleStyle.Render(headerText)
	if ctx.Summary.Backend != "" {
		summaryLine += "   " + theme.CyanStyle.Render("["+ctx.Summary.Backend+"]")
	}
	if ctx.Summary.Available && ctx.Summary.Status == monitor.LxcStatusAvailable {
		summaryLine += "   " + theme.DimStyle.Render(fmt.Sprintf("● %d running • %d stopped", ctx.Summary.RunningContainers, ctx.Summary.StoppedContainers))
	}
	if ctx.MaxRows > 0 && len(ctx.Containers) > ctx.MaxRows {
		start, end := components.CalculateTableWindow(len(ctx.Containers), ctx.CursorIdx, ctx.MaxRows)
		if badge := components.FormatWindowBadge(start, end, len(ctx.Containers)); badge != "" {
			summaryLine += "   " + theme.CyanStyle.Render(badge)
		}
	}
	s.WriteString(summaryLine + "\n\n")

	switch ctx.Summary.Status {
	case "", monitor.LxcStatusNotInstalled:
		if !ctx.Summary.Available && len(ctx.Containers) == 0 {
			s.WriteString("  " + theme.YellowStyle.Render("Linux LXC runtime is not detected on this host.") + "\n")
			if ctx.Summary.Error != "" {
				s.WriteString("  " + theme.DimStyle.Render(ctx.Summary.Error) + "\n")
			}
			s.WriteString("  " + theme.DimStyle.Render("Supported Linux CLIs: incus, lxc (LXD), or lxc-ls / lxc-start / lxc-stop (classic LXC).") + "\n")
			return s.String()
		}
	case monitor.LxcStatusPermissionDenied:
		s.WriteString("  " + theme.YellowStyle.Render("Permission denied accessing Linux LXC runtime.") + "\n")
		if ctx.Summary.Error != "" {
			s.WriteString("  " + theme.DimStyle.Render(ctx.Summary.Error) + "\n")
		}
		s.WriteString("  " + theme.DimStyle.Render("Ensure your user belongs to the incus-admin/lxd group or has sufficient privileges.") + "\n")
		return s.String()
	case monitor.LxcStatusError:
		msg := ctx.Summary.Error
		if msg == "" {
			msg = "unknown error"
		}
		s.WriteString("  " + theme.YellowStyle.Render(fmt.Sprintf("LXC containers are unavailable: %s", msg)) + "\n")
		return s.String()
	}

	if ctx.IsFiltering {
		s.WriteString("  " + theme.YellowStyle.Render(fmt.Sprintf("[Search: %s█]", ctx.FilterQuery)) + "  " + theme.DimStyle.Render("(Enter: apply, Esc: cancel)") + "\n\n")
	} else if ctx.FilterQuery != "" {
		badge := theme.ActiveTabStyle.Render(fmt.Sprintf("Filter: %s", ctx.FilterQuery)) + "  " +
			theme.DimStyle.Render(fmt.Sprintf("(Found: %d of %d, Esc: reset)", len(ctx.Containers), ctx.TotalCount))
		s.WriteString("  " + badge + "\n\n")
	}

	if len(ctx.Containers) == 0 {
		if ctx.FilterQuery != "" {
			s.WriteString("  " + theme.YellowStyle.Render(fmt.Sprintf("No LXC containers found matching %q.", ctx.FilterQuery)) + "\n")
			s.WriteString("  " + theme.DimStyle.Render("Press Esc to clear search filter.") + "\n")
		} else {
			s.WriteString("  " + theme.DimStyle.Render("No LXC containers found.") + "\n")
		}
		return s.String()
	}

	contentWidth := max(ctx.Width-4, 72)
	extraSpace := max(0, contentWidth-72)
	nameWidth := 20 + (extraSpace * 4 / 10)
	typeWidth := 11
	stateWidth := 11
	ipv4Width := 16 + (extraSpace * 3 / 10)
	pidWidth := 8
	memWidth := max(10, contentWidth-(nameWidth+stateWidth+typeWidth+ipv4Width+pidWidth+10))

	s.WriteString(fmt.Sprintf("  %-*s  %-*s  %-*s  %-*s  %*s  %*s\n",
		nameWidth, "NAME",
		stateWidth, "STATE",
		typeWidth, "TYPE",
		ipv4Width, "IPV4",
		pidWidth, "PID",
		memWidth, "MEMORY",
	))
	s.WriteString("  " + theme.DimStyle.Render(strings.Repeat("─", contentWidth)) + "\n")

	start, end := 0, len(ctx.Containers)
	if ctx.MaxRows > 0 && len(ctx.Containers) > ctx.MaxRows {
		start, end = components.CalculateTableWindow(len(ctx.Containers), ctx.CursorIdx, ctx.MaxRows)
	}

	for index := start; index < end; index++ {
		c := ctx.Containers[index]
		nameCol := padRightVisual(components.Truncate(c.Name, nameWidth), nameWidth)
		stateText := valueOrDash(c.State)
		stateCol := padRightVisual(components.Truncate(stateText, stateWidth), stateWidth)
		cType := valueOrDash(c.Type)
		typeCol := padRightVisual(components.Truncate(cType, typeWidth), typeWidth)
		ipv4Col := padRightVisual(components.Truncate(valueOrDash(c.IPv4), ipv4Width), ipv4Width)
		pidStr := "-"
		if c.PID > 0 {
			pidStr = fmt.Sprintf("%d", c.PID)
		}
		pidCol := padLeftVisual(pidStr, pidWidth)
		memStr := valueOrDash(c.MemoryDisplay)
		memCol := padLeftVisual(components.Truncate(memStr, memWidth), memWidth)

		prefix := "  "
		if index == ctx.CursorIdx {
			prefix = theme.GreenStyle.Render("► ")
			plainRow := fmt.Sprintf("%-*s  %-*s  %-*s  %-*s  %*s  %*s",
				nameWidth, nameCol,
				stateWidth, stateCol,
				typeWidth, typeCol,
				ipv4Width, ipv4Col,
				pidWidth, pidCol,
				memWidth, memCol,
			)
			s.WriteString(prefix + theme.SelectedRowStyle.Render(plainRow) + "\n")
			continue
		}

		stateStyled := styleLxcState(c.State, stateCol)
		row := fmt.Sprintf("%s  %s  %s  %s  %s  %s",
			theme.BoldStyle.Render(nameCol),
			stateStyled,
			theme.DimStyle.Render(typeCol),
			ipv4Col,
			theme.DimStyle.Render(pidCol),
			theme.DimStyle.Render(memCol),
		)
		s.WriteString(prefix + row + "\n")
	}

	if start > 0 || end < len(ctx.Containers) {
		var hints []string
		if start > 0 {
			hints = append(hints, fmt.Sprintf("▲ %d more above", start))
		}
		if end < len(ctx.Containers) {
			hints = append(hints, fmt.Sprintf("▼ %d more below", len(ctx.Containers)-end))
		}
		s.WriteString("  " + theme.DimStyle.Render(strings.Join(hints, "  │  ")) + "\n")
	}

	if !ctx.HideDetails && ctx.CursorIdx >= 0 && ctx.CursorIdx < len(ctx.Containers) {
		c := ctx.Containers[ctx.CursorIdx]
		s.WriteString("\n")

		cardWidth := contentWidth
		title := fmt.Sprintf(" SELECTED LXC CONTAINER: %s ", c.Name)
		topDashLen := cardWidth - lipgloss.Width(title) - 3
		if topDashLen < 2 {
			topDashLen = 2
		}
		s.WriteString("  " + theme.CyanStyle.Render("┌─") + theme.BoldStyle.Render(title) + theme.CyanStyle.Render(strings.Repeat("─", topDashLen)+"┐") + "\n")

		pidText := "-"
		if c.PID > 0 {
			pidText = fmt.Sprintf("%d", c.PID)
		}
		s.WriteString(renderDetailRow("State / Backend:", fmt.Sprintf("%s  •  Backend: %s  •  Type: %s", styleLxcState(c.State, valueOrDash(c.State)), valueOrDash(c.Backend), valueOrDash(c.Type))))
		s.WriteString(renderDetailRow("Network:", fmt.Sprintf("IPv4: %s  •  IPv6: %s", valueOrDash(c.IPv4), valueOrDash(c.IPv6))))
		s.WriteString(renderDetailRow("Runtime:", fmt.Sprintf("PID: %s  •  Memory: %s  •  Autostart: %s", pidText, valueOrDash(c.MemoryDisplay), valueOrDash(c.Autostart))))
		s.WriteString(renderDetailRow("Image / Arch:", fmt.Sprintf("%s  •  Arch: %s  •  Created: %s", components.MaskSensitiveText(valueOrDash(c.Image)), valueOrDash(c.Architecture), valueOrDash(c.CreatedAt))))

		s.WriteString("  " + theme.CyanStyle.Render("└"+strings.Repeat("─", cardWidth-2)+"┘") + "\n")
	}

	return s.String()
}

func styleLxcState(state, padded string) string {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "running":
		return theme.GreenStyle.Render(padded)
	case "frozen", "starting", "stopping":
		return theme.YellowStyle.Render(padded)
	case "error":
		return theme.RedStyle.Render(padded)
	default:
		return theme.DimStyle.Render(padded)
	}
}
