package components

import (
	"bytes"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
)

var (
	urlWithUserInfoRe = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://[^\s"'` + "`" + `<>]+@[^\s"'` + "`" + `<>]+`)
	bearerAuthRe      = regexp.MustCompile(`(?i)\b(bearer|basic)\s+([^\s"',;]+)`)
	inlineKVRe        = regexp.MustCompile(`(^|[\s,;='"(\[])(--?[A-Za-z0-9_.-]+|[A-Za-z_][A-Za-z0-9_.-]{2,})=("[^"]*"|'[^']*'|[^\s,;'"\])]+)`)
	flagPairRe        = regexp.MustCompile(`(^|\s)(--[A-Za-z0-9][A-Za-z0-9_.-]*)\s+("[^"]*"|'[^']*'|[^\s"';]+)`)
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
