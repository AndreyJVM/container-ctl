package components

import (
	"fmt"
	"regexp"
	"strings"
)

var ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

// StripANSI removes ANSI CSI escape sequences (colors/styles) from rendered text.
func StripANSI(s string) string {
	if !strings.Contains(s, "\x1b[") {
		return s
	}
	return ansiEscapeRe.ReplaceAllString(s, "")
}

// Truncate truncates a string to maxLen runes, appending ellipsis if truncated.
func Truncate(str string, maxLen int) string {
	if maxLen <= 0 {
		return ""
	}
	runes := []rune(str)
	if len(runes) <= maxLen {
		return str
	}
	if maxLen <= 3 {
		return string(runes[:maxLen])
	}
	return string(runes[:maxLen-3]) + "..."
}

// BoundedSlice returns up to limit items and the number of omitted trailing items.
func BoundedSlice[T any](items []T, limit int) (shown []T, remaining int) {
	if len(items) == 0 || limit <= 0 {
		return nil, len(items)
	}
	if len(items) <= limit {
		return items, 0
	}
	return items[:limit], len(items) - limit
}

// FormatBoundedList joins up to limit items with ", " and appends ", ... (+N more)" when truncated.
func FormatBoundedList(items []string, limit int) string {
	shown, remaining := BoundedSlice(items, limit)
	if len(shown) == 0 {
		return ""
	}
	if remaining == 0 {
		return strings.Join(shown, ", ")
	}
	return fmt.Sprintf("%s, ... (+%d more)", strings.Join(shown, ", "), remaining)
}

// PadRight pads string with spaces on the right up to width runes.
func PadRight(s string, width int) string {
	if width <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) >= width {
		return string(r[:width])
	}
	return s + strings.Repeat(" ", width-len(r))
}

// PadLeft pads string with spaces on the left up to width runes.
func PadLeft(s string, width int) string {
	if width <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) >= width {
		return string(r[:width])
	}
	return strings.Repeat(" ", width-len(r)) + s
}
