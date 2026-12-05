package views

import (
	"fmt"
	"strings"

	"github.com/AndreyJVM/container-ctl/internal/monitor"
	"github.com/AndreyJVM/container-ctl/internal/tui/components"
	"github.com/AndreyJVM/container-ctl/internal/tui/theme"
)

// ComposeContext contains data needed to render the Compose Stacks tab.
type ComposeContext struct {
	Projects           []monitor.ComposeProject
	TotalProjectsCount int
	CursorIdx          int
	FormatStatus       func(status, display string) string
	IsFiltering        bool
	FilterQuery        string
	Width              int
	MaxRows            int
}

// RenderCompose renders the Compose Stacks tab.
func RenderCompose(ctx ComposeContext) string {
	var s strings.Builder

	count := len(ctx.Projects)
	if ctx.TotalProjectsCount > 0 {
		count = ctx.TotalProjectsCount
	}

	start, end := 0, len(ctx.Projects)
	summaryLine := theme.TitleStyle.Render(fmt.Sprintf("DOCKER COMPOSE PROJECTS (%d)", count))
	if ctx.MaxRows > 0 && len(ctx.Projects) > ctx.MaxRows {
		start, end = components.CalculateTableWindow(len(ctx.Projects), ctx.CursorIdx, ctx.MaxRows)
		if badge := components.FormatWindowBadge(start, end, len(ctx.Projects)); badge != "" {
			summaryLine += "   " + theme.CyanStyle.Render(badge)
		}
	}
	s.WriteString(summaryLine + "\n\n")

	s.WriteString(renderSearchBanner(ctx.IsFiltering, ctx.FilterQuery, len(ctx.Projects), ctx.TotalProjectsCount))

	if len(ctx.Projects) == 0 {
		if ctx.FilterQuery != "" {
			s.WriteString(renderNoFilterMatches("Compose projects", ctx.FilterQuery))
		} else {
			s.WriteString("  " + theme.DimStyle.Render("No Docker Compose projects detected (missing com.docker.compose.project labels).") + "\n")
		}
		return s.String()
	}

	contentWidth := max(ctx.Width-4, 65)

	for i := start; i < end; i++ {
		p := ctx.Projects[i]
		prefix := "  "
		statusDisp := ctx.FormatStatus(p.Status, p.StatusDisplay)
		headerTitle := fmt.Sprintf("┌─ %s  [%s]  (Services up: %d/%d)",
			p.Name, statusDisp, p.RunningServices, p.TotalServices,
		)
		if i == ctx.CursorIdx {
			prefix = theme.GreenStyle.Render("► ")
			s.WriteString(fmt.Sprintf("%s%s\n", prefix, theme.SelectedRowStyle.Render(headerTitle)))
		} else {
			headerText := fmt.Sprintf("┌─ %s  [%s]  (Services up: %d/%d)",
				theme.BoldStyle.Render(p.Name), statusDisp, p.RunningServices, p.TotalServices,
			)
			s.WriteString(fmt.Sprintf("%s%s\n", prefix, headerText))
		}
		for _, svc := range p.Services {
			namePlain := padRightVisual(components.Truncate(svc.Name, 16), 16)
			stateText := "○ " + svc.State
			stateStyle := theme.DimStyle
			if svc.State == "running" {
				stateText = "● running"
				stateStyle = theme.GreenStyle
			}
			statePadded := padRightVisual(components.Truncate(stateText, 20), 20)
			imgPadded := padRightVisual(components.Truncate(svc.Image, 20), 22)
			portsLen := max(10, contentWidth-66)
			cleanPorts := CleanTablePorts(svc.Ports)
			portsTrunc := components.Truncate(cleanPorts, portsLen)
			s.WriteString(fmt.Sprintf("│   • %s %s %s %s\n",
				theme.BoldStyle.Render(namePlain), stateStyle.Render(statePadded), imgPadded, portsTrunc,
			))
		}
		s.WriteString("└" + strings.Repeat("─", contentWidth) + "\n\n")
	}

	if start > 0 || end < len(ctx.Projects) {
		var hints []string
		if start > 0 {
			hints = append(hints, fmt.Sprintf("▲ %d more above", start))
		}
		if end < len(ctx.Projects) {
			hints = append(hints, fmt.Sprintf("▼ %d more below", len(ctx.Projects)-end))
		}
		s.WriteString("  " + theme.DimStyle.Render(strings.Join(hints, "  │  ")) + "\n")
	}

	return s.String()
}
