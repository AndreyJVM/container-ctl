package components

import (
	"strings"
	"testing"
)

func TestIsSensitiveKey(t *testing.T) {
	sensitive := []string{
		"DB_PASS", "MY_PWD", "API_SECRET", "AUTH_TOKEN", "AWS_KEY",
		"WEBHOOK_URL", "PRIVATE_CERT", "USER_PIN", "PIN", "--password", "--api-key",
	}
	for _, k := range sensitive {
		if !IsSensitiveKey(k) {
			t.Errorf("expected IsSensitiveKey(%q) = true", k)
		}
	}

	safe := []string{"PORT", "IMAGE", "DRIVER", "port_mapping", "ping_interval", "type", "env", ""}
	for _, k := range safe {
		if IsSensitiveKey(k) {
			t.Errorf("expected IsSensitiveKey(%q) = false", k)
		}
	}
}

func TestMaskSensitiveText(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		leaks    []string
		contains []string
	}{
		{
			name:     "command with flag and inline secret",
			input:    "mycli --token supersecret --api-key=abcd1234 --port=8080",
			leaks:    []string{"supersecret", "abcd1234"},
			contains: []string{"--token ******", "--api-key=******", "--port=8080"},
		},
		{
			name:     "URL credentials inside command",
			input:    "psql postgres://admin:db_pass_99@db.internal:5432/app",
			leaks:    []string{"db_pass_99"},
			contains: []string{"postgres://admin:xxxxx@db.internal:5432/app"},
		},
		{
			name:     "bearer token in text",
			input:    "Authorization: Bearer eyJhbGciOiJIUzI1NiJ9.payload.sig",
			leaks:    []string{"eyJhbGciOiJIUzI1NiJ9"},
			contains: []string{"Bearer ******"},
		},
		{
			name:     "mount option with password",
			input:    "o=username=cifsuser,password=mount_secret_pw -> /mnt/share (rw)",
			leaks:    []string{"mount_secret_pw"},
			contains: []string{"username=cifsuser", "password=******", "/mnt/share (rw)"},
		},
		{
			name:     "normal mount and prose error stay intact",
			input:    "FATAL: password authentication failed for /host/data -> /data (ro)",
			contains: []string{"FATAL: password authentication failed", "/host/data -> /data (ro)"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := MaskSensitiveText(tt.input)
			for _, leak := range tt.leaks {
				if strings.Contains(got, leak) {
					t.Errorf("leaked %q in %q", leak, got)
				}
			}
			for _, want := range tt.contains {
				if !strings.Contains(got, want) {
					t.Errorf("expected %q in %q", want, got)
				}
			}
		})
	}
}

func TestMaskJSON(t *testing.T) {
	raw := `{
  "Name": "secure-vol",
  "Driver": "local",
  "Options": {
    "o": "username=admin,password=cifs_pw_123",
    "api_token": "tok_live_98765",
    "port_mapping": "8080:80"
  },
  "Env": [
    "DB_PASS=pg_secret_42",
    "APP_ENV=prod"
  ],
  "RemoteURL": "https://user:url_pw_1@example.com/hook"
}`

	masked := MaskJSON(raw)
	for _, leak := range []string{"cifs_pw_123", "tok_live_98765", "pg_secret_42", "url_pw_1"} {
		if strings.Contains(masked, leak) {
			t.Errorf("MaskJSON leaked %q in:\n%s", leak, masked)
		}
	}
	for _, keep := range []string{`"Name": "secure-vol"`, `"Driver": "local"`, `"port_mapping": "8080:80"`, `"APP_ENV=prod"`} {
		if !strings.Contains(masked, keep) {
			t.Errorf("MaskJSON unexpectedly altered %s in:\n%s", keep, masked)
		}
	}

	// Non-JSON falls back gracefully without panicking
	fallback := MaskJSON("not-json Bearer secret_abc_123")
	if strings.Contains(fallback, "secret_abc_123") || !strings.Contains(fallback, "Bearer ******") {
		t.Errorf("unexpected fallback output: %q", fallback)
	}
}

func TestStripANSI(t *testing.T) {
	t.Parallel()

	in := "\x1b[1;32mID:\x1b[0m c123  \x1b[31mERROR\x1b[0m"
	want := "ID: c123  ERROR"
	if got := StripANSI(in); got != want {
		t.Errorf("StripANSI(%q) = %q, want %q", in, got, want)
	}
	if plain := StripANSI("no ansi here"); plain != "no ansi here" {
		t.Errorf("unexpected change to plain text: %q", plain)
	}
}

func TestSanitizeText_IndexedAndStrictModes(t *testing.T) {
	t.Parallel()

	pem := "-----BEGIN RSA PRIVATE KEY-----\nMIIEowIBAAKCAQEAtestkey\n-----END RSA PRIVATE KEY-----"
	input := strings.Join([]string{
		"Connecting to postgres://alice:super_pw_1@10.20.30.40:5432/app via /home/alice/work/cfg.yaml",
		"Retry from 10.20.30.40 -> 192.168.10.20/24 and [2001:db8::1]:8443",
		"Loopback 127.0.0.1:5432, [::1]:6379, 0.0.0.0:8080 and host.docker.internal kept",
		"Internal host db.internal and cache.prod.local",
		"Authorization: Bearer ghp_1234567890abcdef1234567890abcdef",
		"User dir /Users/bob/project username=bob",
		pem,
	}, "\n")

	// ModeIndexed with loopback preserved
	res := SanitizeText(input, DefaultAISafeOptions())
	leaks := []string{
		"super_pw_1", "10.20.30.40", "192.168.10.20", "2001:db8::1",
		"alice", "bob", "ghp_1234567890abcdef1234567890abcdef",
		"db.internal", "cache.prod.local", "MIIEowIBAAKCAQEAtestkey",
	}
	for _, leak := range leaks {
		if strings.Contains(res.Text, leak) {
			t.Errorf("ModeIndexed leaked %q in:\n%s", leak, res.Text)
		}
	}

	wants := []string{
		"<USER_1>", "<SECRET_1>", "<IP_1>:5432", "/home/<USER_1>/work/cfg.yaml",
		"<IP_2>/24", "[<IP_3>]:8443",
		"127.0.0.1:5432", "[::1]:6379", "0.0.0.0:8080", "host.docker.internal",
		"<HOST_1>", "<HOST_2>", "<PRIVATE_KEY_1>",
	}
	for _, w := range wants {
		if !strings.Contains(res.Text, w) {
			t.Errorf("ModeIndexed expected %q in:\n%s", w, res.Text)
		}
	}

	// Deterministic correlation: 10.20.30.40 appeared twice -> both should be <IP_1>
	if cnt := strings.Count(res.Text, "<IP_1>"); cnt != 2 {
		t.Errorf("expected <IP_1> twice for repeated IP, got %d in:\n%s", cnt, res.Text)
	}
	if res.TotalRedacted == 0 || !strings.HasPrefix(res.Summary(), "redacted: ") {
		t.Errorf("expected non-empty summary, got total=%d summary=%q", res.TotalRedacted, res.Summary())
	}

	// ModeStrict without loopback preservation
	strictOpts := DefaultAISafeOptions()
	strictOpts.Mode = ModeStrict
	strictOpts.PreserveLoopback = false
	strictRes := SanitizeText(input, strictOpts)
	for _, shouldRedact := range append(leaks, "127.0.0.1", "::1", "0.0.0.0", "host.docker.internal") {
		if strings.Contains(strictRes.Text, shouldRedact) {
			t.Errorf("ModeStrict leaked %q in:\n%s", shouldRedact, strictRes.Text)
		}
	}
	if !strings.Contains(strictRes.Text, "[REDACTED_KEY]") || !strings.Contains(strictRes.Text, "***:5432") {
		t.Errorf("ModeStrict expected strict markers in:\n%s", strictRes.Text)
	}
}

func TestSanitizeText_FalsePositivesAndIdempotency(t *testing.T) {
	t.Parallel()

	safeInput := "Release v0.23.1 (alt v1.2.3.4) check 1.2.3.4.5 at 12:34:56 MAC 02:42:ac:11:00:02 path /api/v1/status"
	res := SanitizeText(safeInput, DefaultAISafeOptions())
	if res.Text != safeInput {
		t.Errorf("expected safe input untouched, got:\n%q", res.Text)
	}
	if res.TotalRedacted != 0 || res.Summary() != "no sensitive items found" {
		t.Errorf("expected zero redactions, got total=%d summary=%q", res.TotalRedacted, res.Summary())
	}

	// Idempotency across both modes
	raw := "curl -H 'Authorization: Bearer tok_secret_99' http://admin:pw123@10.0.0.5:8080/home/alice/run db.internal"
	for _, mode := range []SanitizeMode{ModeIndexed, ModeStrict} {
		opts := DefaultAISafeOptions()
		opts.Mode = mode
		first := SanitizeText(raw, opts)
		if first.TotalRedacted == 0 {
			t.Fatalf("mode %v expected redactions on first pass", mode)
		}
		second := SanitizeText(first.Text, opts)
		if second.Text != first.Text || second.TotalRedacted != 0 {
			t.Errorf("mode %v not idempotent:\nfirst:  %q (%d)\nsecond: %q (%d)",
				mode, first.Text, first.TotalRedacted, second.Text, second.TotalRedacted)
		}
	}
}

func TestSanitizeText_BoundedMaxBytes(t *testing.T) {
	t.Parallel()

	opts := DefaultAISafeOptions()
	opts.MaxBytes = 32
	in := "token=mysecretvalue1234567890 and ip=10.1.2.3 beyond limit"
	res := SanitizeText(in, opts)
	if !res.Truncated {
		t.Errorf("expected Truncated=true when input exceeds MaxBytes")
	}
	if !strings.Contains(res.Text, "[truncated before sanitization]") {
		t.Errorf("expected truncation marker in %q", res.Text)
	}
	if !strings.Contains(res.Summary(), "truncated") {
		t.Errorf("expected truncated in summary, got %q", res.Summary())
	}
}

func TestSanitizeLines_CorrelatesAndBounds(t *testing.T) {
	t.Parallel()

	lines := []string{
		"line 1: connect 10.9.8.7 /home/deploy/a",
		"line 2: retry 10.9.8.7 user=deploy",
		"line 3: bearer secret_xyz_1234",
	}
	out, res := SanitizeLines(lines, DefaultAISafeOptions())
	if len(out) != 3 {
		t.Fatalf("expected 3 sanitized lines, got %d", len(out))
	}
	if !strings.Contains(out[0], "<IP_1>") || !strings.Contains(out[1], "<IP_1>") {
		t.Errorf("expected IP correlation across lines, got: %v", out)
	}
	if !strings.Contains(out[0], "<USER_1>") || !strings.Contains(out[1], "<USER_1>") {
		t.Errorf("expected user correlation across lines, got: %v", out)
	}
	if res.Counts[CategoryIP] != 2 || res.Counts[CategoryUserPath] != 2 || res.Counts[CategorySecret] != 1 {
		t.Errorf("unexpected counts: %+v", res.Counts)
	}

	// Empty slice
	emptyOut, emptyRes := SanitizeLines(nil, DefaultAISafeOptions())
	if len(emptyOut) != 0 || emptyRes.TotalRedacted != 0 {
		t.Errorf("expected empty result for nil lines, got %v %+v", emptyOut, emptyRes)
	}

	// Bounded lines
	opts := DefaultAISafeOptions()
	opts.MaxBytes = 40
	boundedOut, boundedRes := SanitizeLines(lines, opts)
	if !boundedRes.Truncated || len(boundedOut) >= len(lines)+1 {
		t.Errorf("expected bounded truncation, got truncated=%v len=%d", boundedRes.Truncated, len(boundedOut))
	}
}

func TestSanitizeJSON(t *testing.T) {
	t.Parallel()

	raw := `{
  "HostIP": "192.168.50.10",
  "Env": ["API_TOKEN=tok_live_987", "HOME_DIR=/home/devuser/app"],
  "Endpoint": "https://devuser:url_pw@192.168.50.10:9000/api",
  "PrivateKey": "secret_json_val"
}`
	res := SanitizeJSON(raw, DefaultAISafeOptions())
	for _, leak := range []string{"192.168.50.10", "tok_live_987", "devuser", "url_pw", "secret_json_val"} {
		if strings.Contains(res.Text, leak) {
			t.Errorf("SanitizeJSON leaked %q in:\n%s", leak, res.Text)
		}
	}
	if strings.Contains(res.Text, `\u003c`) {
		t.Errorf("expected unescaped placeholders in JSON, got:\n%s", res.Text)
	}
	if !strings.Contains(res.Text, "<IP_1>") || !strings.Contains(res.Text, "<USER_1>") {
		t.Errorf("expected indexed placeholders in JSON:\n%s", res.Text)
	}

	// Fallback on non-JSON
	fb := SanitizeJSON("plain 10.2.3.4", DefaultAISafeOptions())
	if fb.Text != "plain <IP_1>" {
		t.Errorf("expected fallback sanitization, got %q", fb.Text)
	}
}

func FuzzSanitizeText(f *testing.F) {
	f.Add("Authorization: Bearer ghp_1234567890abcdef1234567890abcdef 10.0.0.1 /home/alice/app")
	f.Add("postgres://user:pass@192.168.1.1:5432/db [2001:db8::1]:8443 db.internal")
	f.Add("v0.23.1 127.0.0.1 1.2.3.4.5")
	f.Add("01::0.internal")
	f.Add("[1::00:0.internal")
	f.Add("")

	f.Fuzz(func(t *testing.T, input string) {
		for _, mode := range []SanitizeMode{ModeIndexed, ModeStrict} {
			opts := DefaultAISafeOptions()
			opts.Mode = mode
			first := SanitizeText(input, opts)
			if !first.Truncated {
				second := SanitizeText(first.Text, opts)
				if !second.Truncated && second.TotalRedacted != 0 {
					t.Fatalf("mode %v not idempotent on %q -> %q (%d extra redactions)",
						mode, input, first.Text, second.TotalRedacted)
				}
			}
		}
	})
}
