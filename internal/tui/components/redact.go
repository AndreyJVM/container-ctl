package components

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// DefaultMaxSanitizeBytes caps sanitization input size to match log read bounds (4 MiB).
const DefaultMaxSanitizeBytes = 4 * 1024 * 1024

// SanitizeMode selects how sensitive values are replaced.
type SanitizeMode int

const (
	// ModeStrict replaces sensitive values irreversibly (****** / *** / [REDACTED_KEY]).
	ModeStrict SanitizeMode = iota
	// ModeIndexed replaces unique sensitive values with deterministic placeholders (<IP_1>, <USER_1>, <SECRET_1>).
	ModeIndexed
)

// SanitizeCategory identifies the class of sanitized value for reporting.
type SanitizeCategory string

const (
	CategorySecret   SanitizeCategory = "secret"
	CategoryIP       SanitizeCategory = "ip"
	CategoryUserPath SanitizeCategory = "user_path"
	CategoryHost     SanitizeCategory = "host"
)

// SanitizeOptions configures local sensitive-data sanitization.
// Use DefaultAISafeOptions for standard external/AI log and inspect sharing.
type SanitizeOptions struct {
	Mode             SanitizeMode
	RedactSecrets    bool
	RedactIPs        bool
	RedactUserPaths  bool
	RedactHostnames  bool
	PreserveLoopback bool
	MaxBytes         int
}

// DefaultAISafeOptions returns safe defaults for sharing diagnostics or logs with external tools.
func DefaultAISafeOptions() SanitizeOptions {
	return SanitizeOptions{
		Mode:             ModeIndexed,
		RedactSecrets:    true,
		RedactIPs:        true,
		RedactUserPaths:  true,
		RedactHostnames:  true,
		PreserveLoopback: true,
		MaxBytes:         DefaultMaxSanitizeBytes,
	}
}

// SanitizeResult holds sanitized output and per-category redaction counts.
type SanitizeResult struct {
	Text          string
	Counts        map[SanitizeCategory]int
	TotalRedacted int
	Truncated     bool
}

// Summary formats a compact human-readable description of redacted categories without leaking values.
func (r SanitizeResult) Summary() string {
	if r.TotalRedacted == 0 {
		if r.Truncated {
			return "no sensitive items found, truncated"
		}
		return "no sensitive items found"
	}

	var parts []string
	appendPart := func(cat SanitizeCategory, singular, plural string) {
		n := r.Counts[cat]
		if n <= 0 {
			return
		}
		if n == 1 {
			parts = append(parts, fmt.Sprintf("1 %s", singular))
		} else {
			parts = append(parts, fmt.Sprintf("%d %s", n, plural))
		}
	}

	appendPart(CategorySecret, "secret", "secrets")
	appendPart(CategoryIP, "IP", "IPs")
	appendPart(CategoryUserPath, "user path", "user paths")
	appendPart(CategoryHost, "host", "hosts")

	summary := "redacted: " + strings.Join(parts, ", ")
	if r.Truncated {
		summary += ", truncated"
	}
	return summary
}

var (
	urlWithUserInfoRe   = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://[^\s"'` + "`" + `<>]+@[^\s"'` + "`" + `<>]+`)
	bearerAuthRe        = regexp.MustCompile(`(?i)\b(bearer|basic)\s+([^\s"',;]+)`)
	inlineKVRe          = regexp.MustCompile(`(^|[\s,;='"(\[])(--?[A-Za-z0-9_.-]+|[A-Za-z_][A-Za-z0-9_.-]{2,})=("[^"]*"|'[^']*'|[^\s,;'"\])]+)`)
	flagPairRe          = regexp.MustCompile(`(^|\s)(--[A-Za-z0-9][A-Za-z0-9_.-]*)\s+("[^"]*"|'[^']*'|[^\s"';]+)`)
	pemPrivateKeyRe     = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----(?:.*?-----END [A-Z0-9 ]*PRIVATE KEY-----|$)`)
	knownSecretTokenRe  = regexp.MustCompile(`\b(?:github_pat_[A-Za-z0-9_]{20,}|gh[pousr]_[A-Za-z0-9_]{16,}|glpat-[A-Za-z0-9_-]{16,}|xox[baprs]-[A-Za-z0-9-]{10,}|AKIA[0-9A-Z]{16}|sk-[A-Za-z0-9_-]{16,}|eyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,})\b`)
	userHomePathRe      = regexp.MustCompile(`(/(?:home|Users)/)([A-Za-z0-9._-]+)`)
	ipCandidateRe       = regexp.MustCompile(`\[([0-9A-Fa-f:%._-]+)\](?::([0-9]{1,5}))?(?:/([0-9]{1,3}))?|(?:[0-9]{1,3}\.){3}[0-9]{1,3}(?::[0-9]{1,5}|/[0-9]{1,2})?|[0-9A-Fa-f:]*:[0-9A-Fa-f:]*:[0-9A-Fa-f:.%]*(?:/[0-9]{1,3})?`)
	internalHostnameRe  = regexp.MustCompile(`\b(?:[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?\.)+(?:internal|local|lan|corp|home\.arpa)\b`)
	indexedTokenExactRe = regexp.MustCompile(`^<(?:SECRET|IP|USER|HOST|PRIVATE_KEY)_[0-9]+>$`)
)

// IsSensitiveKey reports whether an environment variable, flag, or config/JSON key
// typically holds credentials, tokens, keys, or secrets.
func IsSensitiveKey(key string) bool {
	upperKey := strings.ToUpper(strings.TrimLeft(strings.TrimSpace(key), "-"))
	if upperKey == "" {
		return false
	}
	for _, needle := range []string{
		"PASS",
		"PWD",
		"SECRET",
		"TOKEN",
		"KEY",
		"AUTH",
		"CREDENTIAL",
		"SALT",
		"SIGNATURE",
		"CERT",
		"PRIVATE",
		"WEBHOOK",
		"DSN",
		"BEARER",
	} {
		if strings.Contains(upperKey, needle) {
			return true
		}
	}
	return hasWordToken(upperKey, "PIN")
}

func hasWordToken(upperKey, token string) bool {
	if upperKey == token {
		return true
	}
	parts := strings.FieldsFunc(upperKey, func(r rune) bool {
		return (r < 'A' || r > 'Z') && (r < '0' || r > '9')
	})
	for _, p := range parts {
		if p == token {
			return true
		}
	}
	return false
}

// RedactURLCredentials redacts embedded userinfo passwords/tokens inside URLs found in text.
func RedactURLCredentials(s string) string {
	if !strings.Contains(s, "://") || !strings.Contains(s, "@") {
		return s
	}
	return urlWithUserInfoRe.ReplaceAllStringFunc(s, func(rawURL string) string {
		trimmed := strings.TrimRight(rawURL, ".,;:)]}")
		suffix := rawURL[len(trimmed):]
		u, err := url.Parse(trimmed)
		if err != nil || u.User == nil {
			return rawURL
		}
		if _, hasPass := u.User.Password(); !hasPass {
			u.User = url.User("xxxxx")
		}
		return u.Redacted() + suffix
	})
}

// MaskSensitiveText obscures secrets embedded in commands, mount options, error snippets,
// and free-form metadata (URLs with credentials, Bearer/Basic headers, sensitive key=value,
// and sensitive --flag value pairs) while leaving normal text and paths intact.
func MaskSensitiveText(s string) string {
	if s == "" {
		return s
	}

	out := RedactURLCredentials(s)
	out = bearerAuthRe.ReplaceAllString(out, "$1 ******")
	out = inlineKVRe.ReplaceAllStringFunc(out, func(match string) string {
		sub := inlineKVRe.FindStringSubmatch(match)
		if len(sub) != 4 {
			return match
		}
		prefix, key, val := sub[1], sub[2], sub[3]
		if !IsSensitiveKey(key) {
			if strings.Contains(val, "=") {
				return prefix + key + "=" + MaskSensitiveText(val)
			}
			return match
		}
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			q := val[:1]
			return prefix + key + "=" + q + "******" + q
		}
		return prefix + key + "=******"
	})
	out = flagPairRe.ReplaceAllStringFunc(out, func(match string) string {
		sub := flagPairRe.FindStringSubmatch(match)
		if len(sub) != 4 {
			return match
		}
		prefix, flagName, val := sub[1], sub[2], sub[3]
		if strings.HasPrefix(val, "-") || !IsSensitiveKey(flagName) {
			return match
		}
		return prefix + flagName + " ******"
	})
	return out
}

// MaskJSON parses raw JSON when valid, masks sensitive keys and embedded string secrets
// recursively, and re-serializes it with indentation. Invalid JSON falls back to
// line-based MaskSensitiveText sanitization.
func MaskJSON(rawJSON string) string {
	trimmed := strings.TrimSpace(rawJSON)
	if trimmed == "" {
		return ""
	}

	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.UseNumber()
	var parsed any
	if err := dec.Decode(&parsed); err != nil {
		return MaskSensitiveText(trimmed)
	}
	var extra any
	if err := dec.Decode(&extra); err == nil {
		return MaskSensitiveText(trimmed)
	}

	masked := maskJSONValue(parsed)
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(masked); err != nil {
		return MaskSensitiveText(trimmed)
	}
	return strings.TrimRight(buf.String(), "\n")
}

func maskJSONValue(v any) any {
	switch val := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, child := range val {
			if IsSensitiveKey(k) {
				if s, ok := child.(string); ok {
					if s == "" {
						out[k] = ""
					} else {
						out[k] = "******"
					}
					continue
				}
				if child != nil {
					out[k] = "******"
					continue
				}
			}
			out[k] = maskJSONValue(child)
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = maskJSONValue(item)
		}
		return out
	case string:
		return MaskSensitiveText(val)
	default:
		return v
	}
}

// SanitizeText applies bounded, idempotent sanitization to free-form text according to opts.
func SanitizeText(input string, opts SanitizeOptions) SanitizeResult {
	s := newSanitizer(opts)
	bounded, truncated := s.boundString(input)
	out := s.sanitizeString(bounded)
	return s.result(out, truncated)
}

// SanitizeLines sanitizes a slice of lines using a shared placeholder table so identical
// IPs, usernames, hosts, and secrets correlate across lines.
func SanitizeLines(lines []string, opts SanitizeOptions) ([]string, SanitizeResult) {
	s := newSanitizer(opts)
	if len(lines) == 0 {
		return nil, s.result("", false)
	}

	maxBytes := s.maxBytes()
	usedBytes := 0
	truncated := false
	sanitized := make([]string, 0, len(lines))

	for i, line := range lines {
		need := len(line)
		if i > 0 {
			need++ // newline separator
		}
		if usedBytes+need > maxBytes {
			remaining := maxBytes - usedBytes
			if i > 0 && remaining > 0 {
				remaining--
			}
			if remaining > 0 {
				cut := truncateUTF8(line, remaining)
				sanitized = append(sanitized, s.sanitizeString(cut))
			}
			sanitized = append(sanitized, "... [truncated before sanitization]")
			truncated = true
			break
		}
		usedBytes += need
		sanitized = append(sanitized, s.sanitizeString(line))
	}

	return sanitized, s.result(strings.Join(sanitized, "\n"), truncated)
}

// SanitizeJSON parses raw JSON when valid, sanitizes sensitive keys and string values
// recursively using opts, and re-serializes it cleanly. Invalid JSON falls back to SanitizeText.
func SanitizeJSON(rawJSON string, opts SanitizeOptions) SanitizeResult {
	trimmed := strings.TrimSpace(rawJSON)
	if trimmed == "" {
		return SanitizeResult{Counts: make(map[SanitizeCategory]int)}
	}

	s := newSanitizer(opts)
	bounded, truncated := s.boundString(trimmed)
	if truncated {
		out := s.sanitizeString(bounded)
		return s.result(out, true)
	}

	dec := json.NewDecoder(strings.NewReader(bounded))
	dec.UseNumber()
	var parsed any
	if err := dec.Decode(&parsed); err != nil {
		out := s.sanitizeString(bounded)
		return s.result(out, false)
	}
	var extra any
	if err := dec.Decode(&extra); err == nil {
		out := s.sanitizeString(bounded)
		return s.result(out, false)
	}

	sanitizedVal := s.sanitizeJSONValue(parsed)
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(sanitizedVal); err != nil {
		out := s.sanitizeString(bounded)
		return s.result(out, false)
	}
	return s.result(strings.TrimRight(buf.String(), "\n"), false)
}

type sanitizer struct {
	opts      SanitizeOptions
	counts    map[SanitizeCategory]int
	total     int
	nextIdx   map[SanitizeCategory]int
	maps      map[SanitizeCategory]map[string]string
	pemIdx    int
	pemValues map[string]string
}

func newSanitizer(opts SanitizeOptions) *sanitizer {
	return &sanitizer{
		opts:      opts,
		counts:    make(map[SanitizeCategory]int),
		nextIdx:   make(map[SanitizeCategory]int),
		maps:      make(map[SanitizeCategory]map[string]string),
		pemValues: make(map[string]string),
	}
}

func (s *sanitizer) maxBytes() int {
	if s.opts.MaxBytes <= 0 {
		return DefaultMaxSanitizeBytes
	}
	return s.opts.MaxBytes
}

func (s *sanitizer) boundString(input string) (string, bool) {
	limit := s.maxBytes()
	if len(input) <= limit {
		return input, false
	}
	return truncateUTF8(input, limit) + "\n... [truncated before sanitization]", true
}

func truncateUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

func (s *sanitizer) result(text string, truncated bool) SanitizeResult {
	countsCopy := make(map[SanitizeCategory]int, len(s.counts))
	for k, v := range s.counts {
		countsCopy[k] = v
	}
	return SanitizeResult{
		Text:          text,
		Counts:        countsCopy,
		TotalRedacted: s.total,
		Truncated:     truncated,
	}
}

func (s *sanitizer) placeholder(cat SanitizeCategory, raw, indexedPrefix, strictVal string) string {
	if raw == "" || isExistingPlaceholder(raw) {
		return raw
	}
	s.counts[cat]++
	s.total++
	if s.opts.Mode == ModeStrict {
		return strictVal
	}
	m, ok := s.maps[cat]
	if !ok {
		m = make(map[string]string)
		s.maps[cat] = m
	}
	if tok, exists := m[raw]; exists {
		return tok
	}
	s.nextIdx[cat]++
	tok := fmt.Sprintf("<%s_%d>", indexedPrefix, s.nextIdx[cat])
	m[raw] = tok
	return tok
}

func (s *sanitizer) pemPlaceholder(raw string) string {
	if isExistingPlaceholder(raw) {
		return raw
	}
	s.counts[CategorySecret]++
	s.total++
	if s.opts.Mode == ModeStrict {
		return "[REDACTED_KEY]"
	}
	if tok, ok := s.pemValues[raw]; ok {
		return tok
	}
	s.pemIdx++
	tok := fmt.Sprintf("<PRIVATE_KEY_%d>", s.pemIdx)
	s.pemValues[raw] = tok
	return tok
}

func isExistingPlaceholder(val string) bool {
	trimmed := strings.TrimSpace(val)
	switch trimmed {
	case "", "******", "xxxxx", "***", "[REDACTED]", "[REDACTED_KEY]":
		return true
	}
	return indexedTokenExactRe.MatchString(trimmed)
}

func (s *sanitizer) sanitizeString(input string) string {
	if input == "" {
		return input
	}

	out := input
	if s.opts.RedactSecrets {
		out = s.redactSecrets(out)
	} else if s.opts.RedactUserPaths {
		out = s.redactURLUsersOnly(out)
	}
	if s.opts.RedactUserPaths {
		out = s.redactUserPaths(out)
	}
	if s.opts.RedactIPs {
		out = s.redactIPs(out)
	}
	if s.opts.RedactHostnames {
		out = s.redactHostnames(out)
	}
	return out
}

func (s *sanitizer) redactSecrets(input string) string {
	out := input

	if strings.Contains(out, "PRIVATE KEY-----") {
		out = pemPrivateKeyRe.ReplaceAllStringFunc(out, s.pemPlaceholder)
	}

	out = knownSecretTokenRe.ReplaceAllStringFunc(out, func(tok string) string {
		return s.placeholder(CategorySecret, tok, "SECRET", "******")
	})

	if strings.Contains(out, "://") && strings.Contains(out, "@") {
		out = urlWithUserInfoRe.ReplaceAllStringFunc(out, s.redactURLMatch)
	}

	out = bearerAuthRe.ReplaceAllStringFunc(out, func(match string) string {
		sub := bearerAuthRe.FindStringSubmatch(match)
		if len(sub) != 3 {
			return match
		}
		scheme, tok := sub[1], sub[2]
		if isExistingPlaceholder(tok) {
			return match
		}
		return scheme + " " + s.placeholder(CategorySecret, tok, "SECRET", "******")
	})

	out = inlineKVRe.ReplaceAllStringFunc(out, s.redactInlineKV)
	out = flagPairRe.ReplaceAllStringFunc(out, s.redactFlagPair)

	return out
}

func (s *sanitizer) redactURLUsersOnly(input string) string {
	if !strings.Contains(input, "://") || !strings.Contains(input, "@") {
		return input
	}
	return urlWithUserInfoRe.ReplaceAllStringFunc(input, s.redactURLMatch)
}

func (s *sanitizer) redactURLMatch(rawURL string) string {
	trimmed := strings.TrimRight(rawURL, ".,;:)]}")
	suffix := rawURL[len(trimmed):]

	sep := strings.Index(trimmed, "://")
	if sep < 0 {
		return rawURL
	}
	rest := trimmed[sep+3:]
	authEnd := len(rest)
	for i := 0; i < len(rest); i++ {
		if rest[i] == '/' || rest[i] == '?' || rest[i] == '#' {
			authEnd = i
			break
		}
	}
	authority := rest[:authEnd]
	at := strings.LastIndex(authority, "@")
	if at < 0 {
		return rawURL
	}
	userinfo := authority[:at]
	afterAt := rest[at+1:]

	if colon := strings.IndexByte(userinfo, ':'); colon >= 0 {
		user := userinfo[:colon]
		pass := userinfo[colon+1:]
		if s.opts.RedactUserPaths && user != "" && !isExistingPlaceholder(user) {
			user = s.placeholder(CategoryUserPath, user, "USER", "***")
		}
		if s.opts.RedactSecrets && pass != "" && !isExistingPlaceholder(pass) {
			if s.opts.Mode == ModeStrict {
				s.counts[CategorySecret]++
				s.total++
				pass = "xxxxx"
			} else {
				pass = s.placeholder(CategorySecret, pass, "SECRET", "xxxxx")
			}
		}
		return trimmed[:sep+3] + user + ":" + pass + "@" + afterAt + suffix
	}

	// Token-only userinfo (e.g., https://<token>@example.com)
	if s.opts.RedactSecrets && !isExistingPlaceholder(userinfo) {
		tok := s.placeholder(CategorySecret, userinfo, "SECRET", "xxxxx")
		return trimmed[:sep+3] + tok + "@" + afterAt + suffix
	}
	if s.opts.RedactUserPaths && !isExistingPlaceholder(userinfo) {
		user := s.placeholder(CategoryUserPath, userinfo, "USER", "***")
		return trimmed[:sep+3] + user + "@" + afterAt + suffix
	}
	return rawURL
}

func (s *sanitizer) redactInlineKV(match string) string {
	sub := inlineKVRe.FindStringSubmatch(match)
	if len(sub) != 4 {
		return match
	}
	prefix, key, val := sub[1], sub[2], sub[3]
	unquoted, quote := unwrapQuotes(val)

	if IsSensitiveKey(key) {
		if isExistingPlaceholder(unquoted) {
			return match
		}
		repl := s.placeholder(CategorySecret, unquoted, "SECRET", "******")
		return prefix + key + "=" + quote + repl + quote
	}

	if strings.Contains(val, "=") {
		inner := s.redactNestedKV(val)
		if inner != val {
			return prefix + key + "=" + inner
		}
	}

	if s.opts.RedactUserPaths && isUsernameKey(key) && unquoted != "" && !isExistingPlaceholder(unquoted) {
		repl := s.placeholder(CategoryUserPath, unquoted, "USER", "***")
		return prefix + key + "=" + quote + repl + quote
	}

	return match
}

func (s *sanitizer) redactNestedKV(val string) string {
	out := val
	if s.opts.RedactSecrets {
		out = inlineKVRe.ReplaceAllStringFunc(out, s.redactInlineKV)
	}
	return out
}

func (s *sanitizer) redactFlagPair(match string) string {
	sub := flagPairRe.FindStringSubmatch(match)
	if len(sub) != 4 {
		return match
	}
	prefix, flagName, val := sub[1], sub[2], sub[3]
	unquoted, quote := unwrapQuotes(val)
	if strings.HasPrefix(unquoted, "-") {
		return match
	}
	if IsSensitiveKey(flagName) {
		if isExistingPlaceholder(unquoted) {
			return match
		}
		repl := s.placeholder(CategorySecret, unquoted, "SECRET", "******")
		return prefix + flagName + " " + quote + repl + quote
	}
	if s.opts.RedactUserPaths && isUsernameKey(flagName) && unquoted != "" && !isExistingPlaceholder(unquoted) {
		repl := s.placeholder(CategoryUserPath, unquoted, "USER", "***")
		return prefix + flagName + " " + quote + repl + quote
	}
	return match
}

func unwrapQuotes(val string) (string, string) {
	if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
		return val[1 : len(val)-1], val[:1]
	}
	return val, ""
}

func isUsernameKey(key string) bool {
	upper := strings.ToUpper(strings.TrimLeft(strings.TrimSpace(key), "-"))
	return upper == "USER" || upper == "USERNAME" || upper == "LOGIN_USER"
}

func (s *sanitizer) redactUserPaths(input string) string {
	out := input
	if strings.Contains(out, "/home/") || strings.Contains(out, "/Users/") {
		out = userHomePathRe.ReplaceAllStringFunc(out, func(match string) string {
			sub := userHomePathRe.FindStringSubmatch(match)
			if len(sub) != 3 {
				return match
			}
			prefix, username := sub[1], sub[2]
			if isExistingPlaceholder(username) {
				return match
			}
			return prefix + s.placeholder(CategoryUserPath, username, "USER", "***")
		})
	}
	if !s.opts.RedactSecrets {
		out = inlineKVRe.ReplaceAllStringFunc(out, func(match string) string {
			sub := inlineKVRe.FindStringSubmatch(match)
			if len(sub) != 4 {
				return match
			}
			prefix, key, val := sub[1], sub[2], sub[3]
			unquoted, quote := unwrapQuotes(val)
			if isUsernameKey(key) && unquoted != "" && !isExistingPlaceholder(unquoted) {
				repl := s.placeholder(CategoryUserPath, unquoted, "USER", "***")
				return prefix + key + "=" + quote + repl + quote
			}
			return match
		})
	}
	return out
}

func (s *sanitizer) redactIPs(input string) string {
	indices := ipCandidateRe.FindAllStringIndex(input, -1)
	if len(indices) == 0 {
		return input
	}

	var b strings.Builder
	b.Grow(len(input))
	last := 0

	for _, span := range indices {
		start, end := span[0], span[1]
		if start < last {
			continue
		}
		candidate := input[start:end]
		trimmedColon := false
		if strings.HasSuffix(candidate, ":") && !strings.HasSuffix(candidate, "::") {
			end--
			candidate = input[start:end]
			trimmedColon = true
		}
		if !validIPCandidateBoundaries(input, start, end, candidate, trimmedColon) {
			continue
		}
		replaced, ok := s.formatRedactedIP(candidate)
		if !ok {
			continue
		}
		b.WriteString(input[last:start])
		b.WriteString(replaced)
		last = end
	}

	if last == 0 {
		return input
	}
	b.WriteString(input[last:])
	return b.String()
}

func validIPCandidateBoundaries(input string, start, end int, candidate string, trimmedColon bool) bool {
	if start > 0 {
		prev := input[start-1]
		if isASCIIAlnum(prev) || prev == '_' || prev == '.' || prev == '>' || prev == '*' {
			return false
		}
		if prev == ':' && !strings.HasPrefix(candidate, "[") && strings.Contains(candidate, ":") {
			return false
		}
	}
	if end < len(input) {
		next := input[end]
		if isASCIIAlnum(next) || next == '_' || next == '<' || next == '*' {
			return false
		}
		if next == ':' {
			if end+1 < len(input) {
				afterColon := input[end+1]
				if isASCIIAlnum(afterColon) || afterColon == ':' || afterColon == '<' || afterColon == '*' || (trimmedColon && afterColon != ' ' && afterColon != '\t' && afterColon != '\n' && afterColon != '\r') {
					return false
				}
			}
		}
		if next == '.' && end+1 < len(input) && isASCIIAlnum(input[end+1]) {
			return false
		}
	}
	return true
}

func isASCIIAlnum(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

func (s *sanitizer) formatRedactedIP(candidate string) (string, bool) {
	if strings.HasPrefix(candidate, "[") {
		closeIdx := strings.IndexByte(candidate, ']')
		if closeIdx <= 1 {
			return "", false
		}
		addrStr := candidate[1:closeIdx]
		suffix := candidate[closeIdx+1:]
		addr, err := netip.ParseAddr(addrStr)
		if err != nil {
			return "", false
		}
		if s.opts.PreserveLoopback && isLoopbackOrUnspecified(addr) {
			return candidate, false
		}
		canon := addr.Unmap().String()
		repl := s.placeholder(CategoryIP, canon, "IP", "***")
		return "[" + repl + "]" + suffix, true
	}

	if slash := strings.IndexByte(candidate, '/'); slash >= 0 {
		prefix, err := netip.ParsePrefix(candidate)
		if err != nil {
			return "", false
		}
		addr := prefix.Addr()
		if s.opts.PreserveLoopback && isLoopbackOrUnspecified(addr) {
			return candidate, false
		}
		canon := addr.Unmap().String()
		repl := s.placeholder(CategoryIP, canon, "IP", "***")
		return repl + candidate[slash:], true
	}

	if ap, err := netip.ParseAddrPort(candidate); err == nil {
		addr := ap.Addr()
		if s.opts.PreserveLoopback && isLoopbackOrUnspecified(addr) {
			return candidate, false
		}
		canon := addr.Unmap().String()
		repl := s.placeholder(CategoryIP, canon, "IP", "***")
		colon := strings.LastIndexByte(candidate, ':')
		return repl + candidate[colon:], true
	}

	addr, err := netip.ParseAddr(candidate)
	if err != nil {
		return "", false
	}
	if s.opts.PreserveLoopback && isLoopbackOrUnspecified(addr) {
		return candidate, false
	}
	canon := addr.Unmap().String()
	return s.placeholder(CategoryIP, canon, "IP", "***"), true
}

func isLoopbackOrUnspecified(addr netip.Addr) bool {
	unmapped := addr.Unmap()
	return unmapped.IsLoopback() || unmapped.IsUnspecified()
}

func (s *sanitizer) redactHostnames(input string) string {
	return internalHostnameRe.ReplaceAllStringFunc(input, func(host string) string {
		if s.opts.PreserveLoopback && strings.EqualFold(host, "host.docker.internal") {
			return host
		}
		if isExistingPlaceholder(host) {
			return host
		}
		return s.placeholder(CategoryHost, strings.ToLower(host), "HOST", "***")
	})
}

func (s *sanitizer) sanitizeJSONValue(v any) any {
	switch val := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, child := range val {
			if s.opts.RedactSecrets && IsSensitiveKey(k) {
				if str, ok := child.(string); ok {
					if str == "" {
						out[k] = ""
					} else if isExistingPlaceholder(str) {
						out[k] = str
					} else {
						out[k] = s.placeholder(CategorySecret, str, "SECRET", "******")
					}
					continue
				}
				if child != nil {
					out[k] = s.placeholder(CategorySecret, fmt.Sprintf("%v", child), "SECRET", "******")
					continue
				}
			}
			out[k] = s.sanitizeJSONValue(child)
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = s.sanitizeJSONValue(item)
		}
		return out
	case string:
		return s.sanitizeString(val)
	default:
		return v
	}
}
