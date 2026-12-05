package modals

import (
	"fmt"
	"strings"

	"github.com/AndreyJVM/container-ctl/internal/tui/components"
	"github.com/AndreyJVM/container-ctl/internal/tui/theme"
	"github.com/charmbracelet/lipgloss"
)

// Constants for log modal dimensions and constraints.
const (
	DefaultMaxVisibleLogs = 18
	MinLogLineWidth       = 40
	LogModalBorderMargin  = 8
)

// RenderLogs renders the interactive container/service log viewer modal with search and filter support.
func RenderLogs(lines []string, scroll int, targetName, targetID string, width int, filterOpts ...string) string {
	filterQuery := ""
	isInputActive := false
	if len(filterOpts) > 0 {
		filterQuery = strings.TrimSpace(filterOpts[0])
	}
	if len(filterOpts) > 1 && filterOpts[1] == "true" {
		isInputActive = true
	}

	return RenderLogsWithMatcher(lines, scroll, targetName, targetID, width, NewLogMatcher(filterQuery), isInputActive)
}

// CalculateVisibleRows computes modal visible row count from terminal height while preserving defaultRows when height is unset.
func CalculateVisibleRows(termHeight, defaultRows int) int {
	if defaultRows <= 0 {
		defaultRows = DefaultMaxVisibleLogs
	}
	if termHeight <= 0 {
		return defaultRows
	}
	return max(6, termHeight-16)
}

// ClampModalScroll clamps a modal scroll offset to valid bounds for the given line count and viewport height.
func ClampModalScroll(scroll, total, maxVisible int) int {
	if maxVisible <= 0 {
		maxVisible = DefaultMaxVisibleLogs
	}
	if total <= maxVisible || scroll <= 0 {
		return 0
	}
	return min(scroll, total-maxVisible)
}

// RenderLogsWithMatcher renders the log viewer modal using a precompiled LogMatcher.
func RenderLogsWithMatcher(lines []string, scroll int, targetName, targetID string, width int, lm LogMatcher, isInputActive bool) string {
	return RenderLogsWithSize(lines, scroll, targetName, targetID, width, 0, lm, isInputActive)
}

// RenderLogsWithSize renders the log viewer modal using terminal width/height and a precompiled LogMatcher.
func RenderLogsWithSize(lines []string, scroll int, targetName, targetID string, width, height int, lm LogMatcher, isInputActive bool) string {
	var s strings.Builder

	title := fmt.Sprintf("LOGS: %s (%s)", theme.BoldStyle.Render(targetName), theme.DimStyle.Render(targetID))
	s.WriteString(theme.TitleStyle.Render(title) + "\n\n")

	filterQuery := strings.TrimSpace(lm.Query)
	if lm.Match == nil {
		lm = NewLogMatcher(filterQuery)
	}
	re, isRegex := lm.Regex, lm.IsRegex
	displayLines := FilterLogsWithMatcher(lines, lm)

	if isInputActive {
		modeHint := "(regex)"
		if filterQuery != "" && !isRegex {
			modeHint = "(literal)"
		}
		s.WriteString(fmt.Sprintf("  %s %s█  %s\n\n",
			theme.BoldStyle.Render("Search:"),
			theme.YellowStyle.Render(filterQuery),
			theme.DimStyle.Render(fmt.Sprintf("%s  •  Enter: confirm  •  Esc: clear", modeHint)),
		))
	} else if filterQuery != "" {
		modeBadge := "[regex]"
		if !isRegex {
			modeBadge = "[literal]"
		}
		s.WriteString(fmt.Sprintf("  %s %s %s (%d matches)  %s\n\n",
			theme.BoldStyle.Render("Filter:"),
			theme.CyanStyle.Render(filterQuery),
			theme.DimStyle.Render(modeBadge),
			len(displayLines),
			theme.DimStyle.Render("[/] edit  •  [Esc] clear"),
		))
	}

	if len(displayLines) == 0 {
		if filterQuery != "" {
			s.WriteString(fmt.Sprintf("  %s %q\n", theme.DimStyle.Render("No log lines match filter:"), filterQuery))
			if !isInputActive {
				s.WriteString("\n  " + theme.DimStyle.Render("[/] Search  •  [Esc] Clear  •  [r] Refresh  •  [q] Close") + "\n")
			}
		} else {
			s.WriteString("  " + theme.DimStyle.Render("No logs output available for this container.") + "\n")
			if !isInputActive {
				s.WriteString("\n  " + theme.DimStyle.Render("[r] Refresh  •  [q] Close") + "\n")
			}
		}
		return theme.BoxStyle.Render(s.String())
	}

	maxVisible := CalculateVisibleRows(height, DefaultMaxVisibleLogs)
	start, end := calculateLogRange(len(displayLines), scroll, maxVisible)
	maxLineWidth := max(MinLogLineWidth, width-LogModalBorderMargin)

	for i := start; i < end; i++ {
		line := components.MaskSensitiveText(displayLines[i])
		gutter := getLogGutterStyle(line).Render("│")
		truncated := components.Truncate(line, maxLineWidth)
		highlighted := HighlightLogLine(truncated, re, filterQuery)
		s.WriteString(fmt.Sprintf(" %s %s\n", gutter, highlighted))
	}

	if filterQuery != "" {
		s.WriteString(fmt.Sprintf("\n  %s\n", theme.DimStyle.Render(fmt.Sprintf("[Lines %d-%d of %d matches (%d total)]  •  [r] Refresh  •  [y/s] Safe copy  •  [w] Export  •  [/] Search  •  [Esc] Clear", start+1, end, len(displayLines), len(lines)))))
	} else {
		s.WriteString(fmt.Sprintf("\n  %s\n", theme.DimStyle.Render(fmt.Sprintf("[Lines %d-%d of %d]  •  ↑/↓/PgUp/PgDn Scroll  •  [/] Search  •  [r] Refresh  •  [y/s] Safe copy  •  [w] Export  •  [q] Close", start+1, end, len(lines)))))
	}

	return theme.BoxStyle.Render(s.String())
}

func calculateLogRange(totalLines, scroll, maxVisible int) (int, int) {
	if totalLines <= 0 {
		return 0, 0
	}
	start := scroll
	if start < 0 {
		start = 0
	}
	if start >= totalLines {
		start = totalLines - 1
	}
	end := start + maxVisible
	if end > totalLines {
		end = totalLines
	}
	return start, end
}

func getLogGutterStyle(line string) lipgloss.Style {
	lower := strings.ToLower(line)
	if strings.Contains(lower, "err") || strings.Contains(lower, "fail") || strings.Contains(lower, "fatal") || strings.Contains(lower, "crit") {
		return theme.RedStyle
	}
	if strings.Contains(lower, "warn") {
		return theme.YellowStyle
	}
	return theme.DimStyle
}

// FilterLogsWithMatcher returns log lines matching a precompiled LogMatcher.
// When the query is empty or whitespace-only, it returns lines unchanged.
func FilterLogsWithMatcher(lines []string, lm LogMatcher) []string {
	if len(lines) == 0 || strings.TrimSpace(lm.Query) == "" {
		return lines
	}
	matcher := lm.Match
	if matcher == nil {
		matcher = NewLogMatcher(lm.Query).Match
	}
	var filtered []string
	for _, l := range lines {
		if matcher(l) {
			filtered = append(filtered, l)
		}
	}
	return filtered
}

// CountMatchingLogs returns the number of log lines that match the search query (supporting regex).
func CountMatchingLogs(lines []string, query string) int {
	if strings.TrimSpace(query) == "" {
		return len(lines)
	}
	return CountMatchingLogsWithMatcher(lines, NewLogMatcher(query))
}

// CountMatchingLogsWithMatcher returns the number of log lines matching a precompiled LogMatcher.
func CountMatchingLogsWithMatcher(lines []string, lm LogMatcher) int {
	if strings.TrimSpace(lm.Query) == "" {
		return len(lines)
	}
	matcher := lm.Match
	if matcher == nil {
		matcher = NewLogMatcher(lm.Query).Match
	}
	cnt := 0
	for _, l := range lines {
		if matcher(l) {
			cnt++
		}
	}
	return cnt
}
