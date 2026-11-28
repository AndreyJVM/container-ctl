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
