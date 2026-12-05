package modals

import (
	"strings"
	"testing"
)

func TestRenderLogs(t *testing.T) {
	// Empty logs
	emptyView := RenderLogs(nil, 0, "test-container", "c12345", 100)
	if !strings.Contains(emptyView, "test-container") || !strings.Contains(emptyView, "No logs output available") {
		t.Errorf("expected container name and no logs message, got: %s", emptyView)
	}

	// Logs with scrolling
	lines := []string{"log line 1", "log line 2", "log line 3", "log line 4"}
	view := RenderLogs(lines, 1, "test-container", "c12345", 80)
	if !strings.Contains(view, "log line 2") {
		t.Errorf("expected 'log line 2' in view, got: %s", view)
	}
	if !strings.Contains(view, "4 lines") && !strings.Contains(view, "4") {
		t.Errorf("expected total lines count in view, got: %s", view)
	}
}

func TestCalculateLogRange(t *testing.T) {
	// Zero lines
	s, e := calculateLogRange(0, 0, 18)
	if s != 0 || e != 0 {
		t.Errorf("expected 0, 0 for empty lines, got %d, %d", s, e)
	}

	// Negative scroll clamped to 0
	s, e = calculateLogRange(50, -5, 18)
	if s != 0 || e != 18 {
		t.Errorf("expected 0, 18 for negative scroll, got %d, %d", s, e)
	}

	// Scroll beyond line count clamped to max
	s, e = calculateLogRange(10, 50, 18)
	if s != 9 || e != 10 {
		t.Errorf("expected 9, 10 for excessive scroll, got %d, %d", s, e)
	}

	// Normal middle range
	s, e = calculateLogRange(100, 20, 18)
	if s != 20 || e != 38 {
		t.Errorf("expected 20, 38, got %d, %d", s, e)
	}
}

func TestGetLogGutterStyle(t *testing.T) {
	errStyle := getLogGutterStyle("2026-11-07 ERROR: connection refused")
	if errStyle.GetForeground() == nil {
		t.Errorf("expected colored style for ERROR line")
	}

	warnStyle := getLogGutterStyle("2026-11-07 [WARN] slow response detected")
	if warnStyle.GetForeground() == nil {
		t.Errorf("expected colored style for WARN line")
	}

	infoStyle := getLogGutterStyle("2026-11-07 info: server listening on port 8080")
	if infoStyle.GetForeground() == nil {
		t.Errorf("expected styled output for normal line")
	}
}

func TestRenderLogs_EdgeCases(t *testing.T) {
	lines := []string{
		"INFO started",
		"WARN slow query",
		"ERROR db down",
	}

	// Negative scroll should not panic and render safely
	negView := RenderLogs(lines, -10, "app", "id1", 60)
	if !strings.Contains(negView, "app") || !strings.Contains(negView, "INFO started") {
		t.Errorf("expected safe render with negative scroll, got: %s", negView)
	}

	// Excessive scroll should not panic
	bigScrollView := RenderLogs(lines, 100, "app", "id1", 60)
	if !strings.Contains(bigScrollView, "ERROR db down") {
		t.Errorf("expected last line on excessive scroll, got: %s", bigScrollView)
	}
}

func TestRenderLogs_Filter(t *testing.T) {
	lines := []string{
		"2026-11-20 INFO starting server on port 8080",
		"2026-11-20 ERROR failed to connect to database",
		"2026-11-20 WARN retrying in 5 seconds",
		"2026-11-20 INFO heartbeat ok",
	}

	// Filter query for ERROR
	filteredView := RenderLogs(lines, 0, "api-srv", "c999", 80, "ERROR", "false")
	if !strings.Contains(filteredView, "failed to connect to database") {
		t.Errorf("expected error line in filtered logs, got: %s", filteredView)
	}
	if strings.Contains(filteredView, "starting server") {
		t.Errorf("did not expect info line when filtered by ERROR, got: %s", filteredView)
	}
	if !strings.Contains(filteredView, "1 matches") {
		t.Errorf("expected match count in filtered logs view, got: %s", filteredView)
	}

	// Active search input
	activeSearchView := RenderLogs(lines, 0, "api-srv", "c999", 80, "WARN", "true")
	if !strings.Contains(activeSearchView, "Search:") || !strings.Contains(activeSearchView, "WARN") {
		t.Errorf("expected active search bar in view, got: %s", activeSearchView)
	}

	// No matching filter query
	noMatchView := RenderLogs(lines, 0, "api-srv", "c999", 80, "FATAL", "false")
	if !strings.Contains(noMatchView, "No log lines match filter") {
		t.Errorf("expected no log lines match message, got: %s", noMatchView)
	}

	// Regex filter query (matching error OR warn)
	regexView := RenderLogs(lines, 0, "api-srv", "c999", 80, "error|warn", "false")
	if !strings.Contains(regexView, "2 matches") {
		t.Errorf("expected 2 matches for regex 'error|warn', got: %s", regexView)
	}
	if !strings.Contains(regexView, "[regex]") {
		t.Errorf("expected [regex] badge in view, got: %s", regexView)
	}

	// Invalid regex gracefully falls back to literal search
	invalidRegexView := RenderLogs(lines, 0, "api-srv", "c999", 80, "[unclosed", "false")
	if !strings.Contains(invalidRegexView, "[literal]") {
		t.Errorf("expected [literal] fallback badge for invalid regex, got: %s", invalidRegexView)
	}

	// CountMatchingLogs
	if cnt := CountMatchingLogs(lines, "error|warn"); cnt != 2 {
		t.Errorf("expected CountMatchingLogs=2, got %d", cnt)
	}
	if cnt := CountMatchingLogs(lines, ""); cnt != len(lines) {
		t.Errorf("expected CountMatchingLogs to return all lines on empty query, got %d", cnt)
	}
}

func TestRenderLogs_MasksSensitiveTokens(t *testing.T) {
	lines := []string{
		"INFO connecting to postgres://svc:secret_log_pw@db:5432/app",
		"DEBUG Authorization: Bearer jwt_secret_token_99",
	}
	out := RenderLogs(lines, 0, "api", "c1", 120)
	if strings.Contains(out, "secret_log_pw") || strings.Contains(out, "jwt_secret_token_99") {
		t.Errorf("RenderLogs leaked sensitive credential in output:\n%s", out)
	}
	if !strings.Contains(out, "postgres://svc:xxxxx@db:5432/app") || !strings.Contains(out, "Bearer ******") {
		t.Errorf("expected redacted credential placeholders in output:\n%s", out)
	}
}

func TestFilterLogsWithMatcher(t *testing.T) {
	lines := []string{
		"INFO started",
		"WARN cache miss",
		"ERROR db timeout",
	}

	if got := FilterLogsWithMatcher(nil, NewLogMatcher("ERR")); got != nil {
		t.Errorf("expected nil for empty lines, got %v", got)
	}
	if got := FilterLogsWithMatcher(lines, NewLogMatcher("   ")); len(got) != 3 {
		t.Errorf("expected all 3 lines for whitespace query, got %d", len(got))
	}
	if got := FilterLogsWithMatcher(lines, NewLogMatcher("warn|error")); len(got) != 2 {
		t.Errorf("expected 2 lines for regex query, got %d", len(got))
	}
	// Falls back cleanly if caller passes zero-Match LogMatcher with Query set.
	if got := FilterLogsWithMatcher(lines, LogMatcher{Query: "ERROR"}); len(got) != 1 || got[0] != "ERROR db timeout" {
		t.Errorf("expected fallback match for ERROR, got %v", got)
	}
}

func TestCalculateVisibleRowsAndClampModalScroll(t *testing.T) {
	t.Parallel()

	if got := CalculateVisibleRows(0, DefaultMaxVisibleLogs); got != DefaultMaxVisibleLogs {
		t.Errorf("CalculateVisibleRows(0) = %d, want %d", got, DefaultMaxVisibleLogs)
	}
	if got := CalculateVisibleRows(18, DefaultMaxVisibleLogs); got != 6 {
		t.Errorf("CalculateVisibleRows(18) = %d, want 6", got)
	}
	if got := CalculateVisibleRows(50, DefaultMaxVisibleLogs); got != 34 {
		t.Errorf("CalculateVisibleRows(50) = %d, want 34", got)
	}

	if got := ClampModalScroll(25, 30, 8); got != 22 {
		t.Errorf("ClampModalScroll(25, 30, 8) = %d, want 22", got)
	}
	if got := ClampModalScroll(5, 10, 18); got != 0 {
		t.Errorf("ClampModalScroll(5, 10, 18) = %d, want 0", got)
	}
	if got := ClampModalScroll(-3, 50, 18); got != 0 {
		t.Errorf("ClampModalScroll(-3, 50, 18) = %d, want 0", got)
	}
}

func TestRenderLogsWithSize(t *testing.T) {
	t.Parallel()

	lines := make([]string, 30)
	for i := range lines {
		lines[i] = "INFO request ok"
	}
	lines[1] = "ERROR upstream timeout"

	shortView := RenderLogsWithSize(lines, 0, "api", "c1", 80, 24, LogMatcher{}, false)
	if !strings.Contains(shortView, "[Lines 1-8 of 30]") || !strings.Contains(shortView, "[r] Refresh") {
		t.Errorf("expected 8 visible rows and refresh hint for height=24, got:\n%s", shortView)
	}

	filteredView := RenderLogsWithSize(lines, 0, "api", "c1", 80, 24, NewLogMatcher("ERROR"), false)
	if !strings.Contains(filteredView, "[Esc] Clear") || !strings.Contains(filteredView, "[Lines 1-1 of 1 matches (30 total)]") {
		t.Errorf("expected filtered footer hints with Esc Clear, got:\n%s", filteredView)
	}

	emptyView := RenderLogsWithSize(nil, 0, "api", "c1", 80, 24, LogMatcher{}, false)
	if !strings.Contains(emptyView, "[r] Refresh") || !strings.Contains(emptyView, "[q] Close") {
		t.Errorf("expected refresh and close hints on empty unfiltered logs, got:\n%s", emptyView)
	}

	zeroMatchView := RenderLogsWithSize(lines, 0, "api", "c1", 80, 24, NewLogMatcher("NO_MATCH"), false)
	if !strings.Contains(zeroMatchView, "[/] Search") || !strings.Contains(zeroMatchView, "[Esc] Clear") ||
		!strings.Contains(zeroMatchView, "[r] Refresh") || !strings.Contains(zeroMatchView, "[q] Close") {
		t.Errorf("expected search/clear/refresh/close hints on filtered zero-match logs, got:\n%s", zeroMatchView)
	}

	activeZeroMatch := RenderLogsWithSize(lines, 0, "api", "c1", 80, 24, NewLogMatcher("NO_MATCH"), true)
	if strings.Contains(activeZeroMatch, "[r] Refresh") {
		t.Errorf("did not expect non-input hints while search input is active on zero matches, got:\n%s", activeZeroMatch)
	}
}
