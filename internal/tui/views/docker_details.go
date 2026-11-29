package views

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/AndreyJVM/container-ctl/internal/monitor"
	"github.com/AndreyJVM/container-ctl/internal/tui/components"
	"github.com/AndreyJVM/container-ctl/internal/tui/theme"
	"github.com/charmbracelet/lipgloss"
)

func renderDetailRow(label, value string) string {
	var formattedLabel string
	if label == "" {
		formattedLabel = strings.Repeat(" ", detailColWidth)
	} else {
		formattedLabel = theme.BoldStyle.Render(components.PadRight(label, detailColWidth))
	}
	return fmt.Sprintf("  %s %s %s\n",
		theme.CyanStyle.Render("│"),
		formattedLabel,
		value,
	)
}

// ExtractPortURLs extracts reachable localhost HTTP/HTTPS URLs from Docker port mapping strings.
func ExtractPortURLs(portsStr string) []string {
	if strings.TrimSpace(portsStr) == "" {
		return nil
	}
	rawParts := strings.Split(portsStr, ",")
	seen := make(map[string]bool)
	var urls []string

	for _, p := range rawParts {
		tr := strings.TrimSpace(p)
		if tr == "" {
			continue
		}
		var hostPart string
		var targetPart string
		if idx := strings.Index(tr, "->"); idx != -1 {
			hostPart = tr[:idx]
			targetPart = tr[idx+2:]
		} else if idx := strings.Index(tr, " → "); idx != -1 {
			hostPart = tr[:idx]
			targetPart = tr[idx+5:]
		} else {
			continue
		}

		if strings.HasSuffix(strings.ToLower(strings.TrimSpace(targetPart)), "/udp") {
			continue
		}

		hostPart = strings.TrimSpace(hostPart)
		portStr := hostPart
		if colonIdx := strings.LastIndex(hostPart, ":"); colonIdx != -1 {
			portStr = hostPart[colonIdx+1:]
		}

		portNum, err := strconv.Atoi(portStr)
		if err != nil || portNum <= 0 || portNum > 65535 {
			continue
		}

		var u string
		if portNum == 443 {
			u = "https://localhost"
		} else if portNum == 80 {
			u = "http://localhost"
		} else {
			u = fmt.Sprintf("http://localhost:%d", portNum)
		}

		if !seen[u] {
			seen[u] = true
			urls = append(urls, u)
		}
	}
	return urls
}

// FormatPortDisplay converts a raw comma-separated ports string into clean,
// deduplicated mappings with unicode arrows (e.g. "0.0.0.0:8080 → 8080/tcp").
func FormatPortDisplay(portsStr string) []string {
	if strings.TrimSpace(portsStr) == "" {
		return nil
	}
	rawParts := strings.Split(portsStr, ",")
	seenMap := make(map[string]bool)
	var result []string

	for _, p := range rawParts {
		tr := strings.TrimSpace(p)
		if tr == "" {
			continue
		}

		clean := strings.ReplaceAll(tr, "->", " → ")

		// Deduplicate IPv6 if identical IPv4 mapping exists
		dedupKey := clean
		if strings.HasPrefix(clean, "[::]:") || strings.HasPrefix(clean, ":::") {
			suffix := strings.TrimPrefix(strings.TrimPrefix(clean, "[::]:"), ":::")
			dedupKey = "0.0.0.0:" + suffix
		}

		if seenMap[dedupKey] || seenMap[clean] {
			continue
		}
		seenMap[dedupKey] = true
		seenMap[clean] = true
		result = append(result, clean)
	}
	return result
}

func renderContainerDetailsCard(ctx *DockerContext, s *strings.Builder) {
	if ctx.CursorIdx < 0 || ctx.CursorIdx >= len(ctx.Containers) {
		return
	}

	sel := ctx.Containers[ctx.CursorIdx]
	s.WriteString("\n")
	cardWidth := max(ctx.Width-4, minCardWidth)
	title := fmt.Sprintf(" SELECTED CONTAINER DETAILS: %s (%s) ", sel.Name, sel.ID)
	topDashLen := cardWidth - lipgloss.Width(title) - 3
	if topDashLen < 2 {
		topDashLen = 2
	}
	s.WriteString("  " + theme.CyanStyle.Render("┌─") + theme.BoldStyle.Render(title) + theme.CyanStyle.Render(strings.Repeat("─", topDashLen)+"┐") + "\n")

	// 1. IP / Network
	ipDisplay := sel.IPAddress
	if ipDisplay == "" {
		if sel.NetworkName != "" {
			ipDisplay = fmt.Sprintf("%s (%s)", theme.DimStyle.Render("none"), sel.NetworkName)
		} else {
			ipDisplay = theme.DimStyle.Render("none")
		}
	} else if sel.NetworkName != "" {
		ipDisplay = fmt.Sprintf("%s  %s", theme.BoldStyle.Render(ipDisplay), theme.DimStyle.Render(fmt.Sprintf("(%s)", sel.NetworkName)))
	} else {
		ipDisplay = theme.BoldStyle.Render(ipDisplay)
	}
	s.WriteString(renderDetailRow("IP / Network:", ipDisplay))

	// 2. Uptime / Started
	uptimeDisplay := sel.Status
	if uptimeDisplay == "" {
		uptimeDisplay = sel.State
	}

	var statusStyled string
	if failed, _ := monitor.IsContainerFailed(sel.State, sel.Status); failed {
		statusStyled = theme.RedStyle.Render(uptimeDisplay)
	} else if sel.State == "running" {
		statusStyled = theme.GreenStyle.Render(uptimeDisplay)
	} else if sel.State == "paused" || sel.State == "restarting" {
		statusStyled = theme.YellowStyle.Render(uptimeDisplay)
	} else {
		statusStyled = theme.DimStyle.Render(uptimeDisplay)
	}

	if sel.Created != "" {
		uptimeDisplay = fmt.Sprintf("%s  %s %s",
			statusStyled,
			theme.DimStyle.Render("• Created:"),
			theme.DimStyle.Render(sel.Created),
		)
	} else {
		uptimeDisplay = statusStyled
	}
	s.WriteString(renderDetailRow("Uptime / Started:", uptimeDisplay))

	// 2a. Resource Gauges (CPU & Memory)
	gaugeWidth := 20
	if cardWidth < 95 {
		gaugeWidth = 14
	}

	var cpuGaugeDisplay string
	var memGaugeDisplay string
	if sel.State == "running" {
		cpuGauge := components.RenderGauge(sel.CPUPerc, gaugeWidth, true)
		cpuGaugeDisplay = fmt.Sprintf("%s  %s", cpuGauge, styleCPU(sel.CPUPerc, sel.State, fmt.Sprintf("%5.1f%%", sel.CPUPerc)))

		memGauge := components.RenderGauge(sel.MemPerc, gaugeWidth, true)
		if sel.MemLimitMB > 0 {
			memGaugeDisplay = fmt.Sprintf("%s  %s  %s",
				memGauge,
				theme.BoldStyle.Render(fmt.Sprintf("%5.1f%%", sel.MemPerc)),
				theme.DimStyle.Render(fmt.Sprintf("(%s / %s)", components.FormatMB(sel.MemUsageMB), components.FormatMB(sel.MemLimitMB))),
			)
		} else if sel.MemPerc > 0 {
			memGaugeDisplay = fmt.Sprintf("%s  %s  %s",
				memGauge,
				theme.BoldStyle.Render(components.FormatMB(sel.MemUsageMB)),
				theme.DimStyle.Render(fmt.Sprintf("(%.1f%% host)", sel.MemPerc)),
			)
		} else {
			memGaugeDisplay = fmt.Sprintf("%s  %s",
				memGauge,
				theme.BoldStyle.Render(components.FormatMB(sel.MemUsageMB)),
			)
		}
	} else {
		cpuGaugeDisplay = components.RenderGauge(0, gaugeWidth, false) + "  " + theme.DimStyle.Render("- (stopped)")
		memGaugeDisplay = components.RenderGauge(0, gaugeWidth, false) + "  " + theme.DimStyle.Render("- (stopped)")
	}
	s.WriteString(renderDetailRow("CPU Usage:", cpuGaugeDisplay))
	s.WriteString(renderDetailRow("Memory Usage:", memGaugeDisplay))

	// 3. Restart Policy
	restartDisplay := sel.RestartPolicy
	if restartDisplay == "" {
		restartDisplay = theme.DimStyle.Render("none")
	} else {
		switch strings.ToLower(restartDisplay) {
		case "always", "unless-stopped":
			restartDisplay = theme.GreenStyle.Render(restartDisplay)
		case "on-failure":
			restartDisplay = theme.YellowStyle.Render(restartDisplay)
		case "no":
			restartDisplay = theme.DimStyle.Render(restartDisplay)
		default:
			restartDisplay = theme.CyanStyle.Render(restartDisplay)
		}
	}
	if sel.RestartCount > 0 {
		unit := "restarts"
		if sel.RestartCount == 1 {
			unit = "restart"
		}
		countStr := fmt.Sprintf("(%d %s)", sel.RestartCount, unit)
		switch {
		case sel.RestartCount >= monitor.HighRestartCriticalThreshold:
			restartDisplay += "  " + theme.RedStyle.Render(countStr)
		case sel.RestartCount >= monitor.HighRestartWarningThreshold:
			restartDisplay += "  " + theme.YellowStyle.Render(countStr)
		default:
			restartDisplay += "  " + theme.DimStyle.Render(countStr)
		}
	}
	s.WriteString(renderDetailRow("Restart Policy:", restartDisplay))

	// 4. Ports & Localhost URLs
	portItems := FormatPortDisplay(sel.Ports)
	if len(portItems) == 0 {
		s.WriteString(renderDetailRow("Ports:", theme.DimStyle.Render("none")))
	} else if len(portItems) == 1 {
		s.WriteString(renderDetailRow("Ports:", theme.CyanStyle.Render(portItems[0])))
	} else {
		renderBoundedDetailRows(s, "Ports:", portItems, 3, func(port string) string {
			return theme.CyanStyle.Render("• ") + theme.CyanStyle.Render(port)
		})
	}
	urls := ExtractPortURLs(sel.Ports)
	if len(urls) > 0 {
		s.WriteString(renderDetailRow("URL:", theme.CyanStyle.Render(strings.Join(urls, ", "))))
	}

	// 5. Volumes / Mounts
	if len(sel.Mounts) == 0 {
		s.WriteString(renderDetailRow("Volumes / Mounts:", theme.DimStyle.Render("none")))
	} else {
		renderBoundedDetailRows(s, "Volumes / Mounts:", sel.Mounts, 3, func(mnt string) string {
			return theme.YellowStyle.Render("• ") + components.MaskSensitiveText(mnt)
		})
	}

	// 6. Last Error Snippet or I/O Metrics
	if sel.ErrorSnippet != "" {
		lines := strings.Split(sel.ErrorSnippet, "\n")
		for idx, line := range lines {
			label := ""
			if idx == 0 {
				label = "Last Error:"
			}
			maxLen := max(20, cardWidth-detailColWidth-8)
			sanitized := components.MaskSensitiveText(line)
			s.WriteString(renderDetailRow(label, theme.RedStyle.Render("✖ ")+theme.RedStyle.Render(components.Truncate(sanitized, maxLen))))
		}
	} else {
		if sel.State == "running" || sel.NetRxBytes > 0 || sel.NetTxBytes > 0 {
			netIODisplay := fmt.Sprintf("%s / %s  %s",
				theme.GreenStyle.Render(monitor.FormatUintBytes(sel.NetRxBytes)),
				theme.CyanStyle.Render(monitor.FormatUintBytes(sel.NetTxBytes)),
				theme.DimStyle.Render("(↓ rx / ↑ tx)"),
			)
			s.WriteString(renderDetailRow("Net I/O:", netIODisplay))
		}

		if sel.State == "running" || sel.BlockReadBytes > 0 || sel.BlockWriteBytes > 0 {
			blockIODisplay := fmt.Sprintf("%s / %s  %s",
				theme.GreenStyle.Render(monitor.FormatUintBytes(sel.BlockReadBytes)),
				theme.YellowStyle.Render(monitor.FormatUintBytes(sel.BlockWriteBytes)),
				theme.DimStyle.Render("(read / write)"),
			)
			s.WriteString(renderDetailRow("Block I/O:", blockIODisplay))
		}
	}

	// 8. Compose Info
	if sel.ComposeProject != "" {
		composeDisplay := fmt.Sprintf("%s / %s", theme.BoldStyle.Render(sel.ComposeProject), sel.ComposeService)
		s.WriteString(renderDetailRow("Compose:", composeDisplay))
	}

	// 9. Local Diagnostics (compact, bounded, secret-free)
	if findings := monitor.DiagnoseContainer(sel); len(findings) > 0 {
		maxLen := max(20, cardWidth-detailColWidth-8)
		const maxDetailDiagnostics = 2
		shown, remaining := components.BoundedSlice(findings, maxDetailDiagnostics)
		for idx, f := range shown {
			label := ""
			if idx == 0 {
				label = "Diagnostics:"
			}
			hint := ""
			if len(findings) == 1 && f.Hint != "" {
				hint = " — " + f.Hint
			}
			more := ""
			if idx == len(shown)-1 && remaining > 0 {
				more = fmt.Sprintf(" (+%d more)", remaining)
			}
			s.WriteString(renderDetailRow(label, renderDiagnosticDetailLine(f.Severity, f.Summary, hint+more, maxLen)))
		}
	}

	s.WriteString("  " + theme.CyanStyle.Render("└"+strings.Repeat("─", cardWidth-2)+"┘") + "\n")
}

func renderBoundedDetailRows(s *strings.Builder, label string, items []string, limit int, formatItem func(string) string) {
	shown, remaining := components.BoundedSlice(items, limit)
	for idx, item := range shown {
		rowLabel := ""
		if idx == 0 {
			rowLabel = label
		}
		s.WriteString(renderDetailRow(rowLabel, formatItem(item)))
	}
	if remaining > 0 {
		s.WriteString(renderDetailRow("", theme.DimStyle.Render(fmt.Sprintf("... (+%d more)", remaining))))
	}
}

func renderDiagnosticDetailLine(sev monitor.DiagnosticSeverity, summary, suffix string, maxLen int) string {
	styledSummary := styleDiagnosticSummary(sev, components.Truncate(summary, maxLen))
	if suffix == "" {
		return styledSummary
	}
	summaryRunes := len([]rune(summary))
	if summaryRunes >= maxLen-4 {
		return styledSummary
	}
	truncatedSuffix := components.Truncate(suffix, maxLen-summaryRunes)
	return styleDiagnosticSummary(sev, summary) + theme.DimStyle.Render(truncatedSuffix)
}

func styleDiagnosticSummary(sev monitor.DiagnosticSeverity, text string) string {
	switch sev {
	case monitor.SeverityCritical:
		return theme.RedStyle.Render("▲ " + text)
	case monitor.SeverityWarning:
		return theme.YellowStyle.Render("! " + text)
	default:
		return theme.CyanStyle.Render("• " + text)
	}
}

func formatContainerStatus(state, health string, rawStatus ...string) (string, lipgloss.Style) {
	status := ""
	if len(rawStatus) > 0 {
		status = rawStatus[0]
	}

	if state == "running" {
		switch health {
		case "healthy":
			return "● [healthy]", theme.GreenStyle
		case "unhealthy":
			return "▲ [unhealthy]", theme.RedStyle
		case "starting":
			return "⏳ [starting]", theme.YellowStyle
		default:
			return "● running", theme.GreenStyle
		}
	} else if state == "paused" {
		return "⏸ paused", theme.YellowStyle
	} else if state == "restarting" {
		return "↻ restarting", theme.YellowStyle
	} else if state == "dead" {
		return "✖ dead", theme.RedStyle
	}

	if failed, code := monitor.IsContainerFailed(state, status); failed {
		if code != -1 {
			return fmt.Sprintf("✖ failed (%d)", code), theme.RedStyle
		}
		return "✖ failed", theme.RedStyle
	}

	if hasCode, code := monitor.ParseExitCode(status); hasCode && code == 0 {
		return "○ exited (0)", theme.DimStyle
	}

	if state == "" {
		state = "stopped"
	}
	return "○ " + state, theme.DimStyle
}

func styleCPU(val float64, state, paddedStr string) string {
	if state != "running" {
		return theme.DimStyle.Render(paddedStr)
	}
	if val >= 80 {
		return theme.RedStyle.Render(paddedStr)
	} else if val >= 50 {
		return theme.YellowStyle.Render(paddedStr)
	}
	return theme.GreenStyle.Render(paddedStr)
}
