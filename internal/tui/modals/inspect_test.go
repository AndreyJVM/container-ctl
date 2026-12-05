package modals

import (
	"strings"
	"testing"

	"github.com/AndreyJVM/container-ctl/internal/monitor"
)

func TestRenderInspect(t *testing.T) {
	detail := monitor.ContainerDetail{
		ID:              "c123456789",
		Name:            "web-service",
		Image:           "nginx:alpine",
		State:           "running",
		Status:          "Up 3 hours",
		Health:          "healthy",
		CPUPerc:         4.5,
		MemUsageMB:      120.0,
		MemPerc:         3.2,
		Created:         "2026-11-06",
		IP:              "172.17.0.2",
		Gateway:         "172.17.0.1",
		Command:         "nginx -g daemon off;",
		Mounts:          []string{"/host/data -> /data (ro)"},
		NetRxBytes:      5 * 1024 * 1024,
		NetTxBytes:      10 * 1024 * 1024,
		BlockReadBytes:  2 * 1024 * 1024,
		BlockWriteBytes: 4 * 1024 * 1024,
		RestartPolicy:   "unless-stopped",
	}

	view := RenderInspect(detail)
	if !strings.Contains(view, "web-service") || !strings.Contains(view, "[healthy]") {
		t.Errorf("expected container name and healthy badge, got: %s", view)
	}
	if !strings.Contains(view, "172.17.0.2") || !strings.Contains(view, "/host/data") {
		t.Errorf("expected IP address and mounts in inspect view, got: %s", view)
	}
	if !strings.Contains(view, "Net I/O:") || !strings.Contains(view, "5.0 MB / 10.0 MB") {
		t.Errorf("expected Net I/O in inspect view, got: %s", view)
	}
	if !strings.Contains(view, "Block I/O:") || !strings.Contains(view, "2.0 MB / 4.0 MB") {
		t.Errorf("expected Block I/O in inspect view, got: %s", view)
	}
	if !strings.Contains(view, "unless-stopped") || !strings.Contains(view, "Restart Policy:") {
		t.Errorf("expected Restart Policy in inspect view, got: %s", view)
	}

	// Environment rendering with masked secrets
	detailWithEnv := detail
	detailWithEnv.Env = []string{
		"APP_ENV=production",
		"DB_PASSWORD=supersecret",
		"API_KEY=abcdef123456",
		"PORT=8080",
	}
	envView := RenderInspect(detailWithEnv)
	if !strings.Contains(envView, "APP_ENV=production") || !strings.Contains(envView, "PORT=8080") {
		t.Errorf("expected regular env vars rendered, got: %s", envView)
	}
	if !strings.Contains(envView, "DB_PASSWORD=******") || strings.Contains(envView, "supersecret") {
		t.Errorf("expected DB_PASSWORD to be masked, got: %s", envView)
	}
	if !strings.Contains(envView, "API_KEY=******") || strings.Contains(envView, "abcdef123456") {
		t.Errorf("expected API_KEY to be masked, got: %s", envView)
	}
}

func TestMaskEnvVar(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"PORT=8080", "PORT=8080"},
		{"DB_PASS=mysecret", "DB_PASS=******"},
		{"AUTH_TOKEN=jwt1234", "AUTH_TOKEN=******"},
		{"AWS_SECRET_ACCESS_KEY=xyz", "AWS_SECRET_ACCESS_KEY=******"},
		{"CREDENTIALS_FILE=/tmp/cred", "CREDENTIALS_FILE=******"},
		{"NO_EQUALS", "NO_EQUALS"},
	}

	for _, tt := range tests {
		actual := MaskEnvVar(tt.input)
		if actual != tt.expected {
			t.Errorf("MaskEnvVar(%q) = %q, expected %q", tt.input, actual, tt.expected)
		}
	}
}

func TestRenderInspect_Scrolling(t *testing.T) {
	detail := monitor.ContainerDetail{
		ID:     "c1234567890abcdef",
		Name:   "huge-app",
		Image:  "my-app:v1",
		State:  "running",
		Status: "Up 10 hours",
		Health: "unhealthy",
		Mounts: []string{"/m1", "/m2", "/m3"},
		Env: []string{
			"VAR1=val1", "VAR2=val2", "VAR3=val3", "VAR4=val4",
			"VAR5=val5", "VAR6=val6", "VAR7=val7", "VAR8=val8",
			"VAR9=val9", "VAR10=val10", "VAR11=val11", "VAR12=val12",
		},
	}

	lines := BuildInspectLines(detail)
	if len(lines) <= DefaultMaxVisibleInspect {
		t.Fatalf("expected more than %d lines, got %d", DefaultMaxVisibleInspect, len(lines))
	}

	// Render page 1 (scroll = 0)
	v0 := RenderInspect(detail, 0)
	if !strings.Contains(v0, "[Lines 1-18 of") || !strings.Contains(v0, "[y] Copy ID") {
		t.Errorf("expected pagination footer in v0, got: %s", v0)
	}

	// Render scrolled
	vScroll := RenderInspect(detail, 5)
	if !strings.Contains(vScroll, "[Lines 6-") {
		t.Errorf("expected scrolled lines indicator, got: %s", vScroll)
	}
}

func TestBuildInspectLines_Variants(t *testing.T) {
	// Test starting status
	startingDetail := monitor.ContainerDetail{
		ID:     "starting-c",
		Name:   "starter",
		Health: "starting",
	}
	lines := BuildInspectLines(startingDetail)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "[starting]") {
		t.Errorf("expected [starting] health badge, got: %s", joined)
	}
}

func TestSecurity_MaskSensitiveEnvVars(t *testing.T) {
	vulnerableInputs := []struct {
		name     string
		env      string
		leaksVal string
	}{
		{
			name:     "Database URL with embedded password",
			env:      "DATABASE_URL=postgres://app_user:super_secret_pw@db.internal:5432/prod_db",
			leaksVal: "super_secret_pw",
		},
		{
			name:     "Redis URL with password",
			env:      "REDIS_URL=redis://:redis_secret_123@redis:6379/0",
			leaksVal: "redis_secret_123",
		},
		{
			name:     "MongoDB URI with credentials",
			env:      "MONGO_URI=mongodb://admin:admin_secret_99@mongo:27017/admin",
			leaksVal: "admin_secret_99",
		},
		{
			name:     "RabbitMQ AMQP URI with credentials",
			env:      "AMQP_URL=amqp://guest:guest_password@rabbitmq:5672/",
			leaksVal: "guest_password",
		},
		{
			name:     "DSN string",
			env:      "DSN=host=localhost user=root password=db_pass dbname=test",
			leaksVal: "db_pass",
		},
		{
			name:     "Sentry DSN",
			env:      "SENTRY_DSN=https://pub_key:priv_token_secret@sentry.io/12345",
			leaksVal: "priv_token_secret",
		},
		{
			name:     "Signing Salt",
			env:      "COOKIE_SALT=very_secret_signing_salt_hex",
			leaksVal: "very_secret_signing_salt_hex",
		},
		{
			name:     "Webhook URL",
			env:      "SLACK_WEBHOOK_URL=https://hooks.slack.com/services/T00/B00/secret_token_12345",
			leaksVal: "secret_token_12345",
		},
		{
			name:     "JWT Secret / Signing key",
			env:      "JWT_SIGNATURE=hmac_secret_sha256_key",
			leaksVal: "hmac_secret_sha256_key",
		},
		{
			name:     "Standard PWD var",
			env:      "MY_DB_PWD=production_root_pass",
			leaksVal: "production_root_pass",
		},
	}

	for _, tt := range vulnerableInputs {
		t.Run(tt.name, func(t *testing.T) {
			masked := MaskEnvVar(tt.env)
			if strings.Contains(masked, tt.leaksVal) {
				t.Errorf("SECURITY LEAK in MaskEnvVar(%q): leaked secret %q, got output %q", tt.env, tt.leaksVal, masked)
			}
		})
	}
}

func FuzzMaskEnvVar(f *testing.F) {
	f.Add("KEY=value")
	f.Add("SECRET=mysecret")
	f.Add("DATABASE_URL=postgres://user:pass@localhost:5432/db")
	f.Add("NO_EQUALS_LINE")
	f.Add("=")
	f.Add("====")
	f.Add("A=B=C")
	f.Add("")

	f.Fuzz(func(_ *testing.T, entry string) {
		// Must never panic on arbitrary input
		_ = MaskEnvVar(entry)
	})
}

func TestBuildNetworkInspectLines(t *testing.T) {
	net := monitor.DockerNetwork{
		ID:         "net123456789",
		Name:       "production-bridge",
		Driver:     "bridge",
		Scope:      "local",
		Created:    "2026-11-23T10:00:00Z",
		Internal:   true,
		Attachable: true,
		EnableIPv6: true,
		Subnet:     "172.28.0.0/16",
		Gateway:    "172.28.0.1",
		IPRange:    "172.28.10.0/24",
		IPAMDriver: "default",
		Containers: 1,
		ContainerDetails: []monitor.NetworkContainerInfo{
			{
				ID:          "c123456",
				Name:        "web-api",
				IPv4Address: "172.28.10.2/16",
				MacAddress:  "02:42:ac:1c:0a:02",
			},
		},
		Options: map[string]string{
			"com.docker.network.bridge.name": "br-prod",
		},
		Labels: map[string]string{
			"com.docker.compose.project": "shop",
		},
	}

	rawJSON := "{\n  \"Name\": \"production-bridge\"\n}"
	lines := BuildNetworkInspectLines(net, rawJSON)
	fullText := strings.Join(lines, "\n")

	if !strings.Contains(fullText, "production-bridge") || !strings.Contains(fullText, "net123456789") {
		t.Errorf("expected network ID and name in inspect lines, got: %s", fullText)
	}
	if !strings.Contains(fullText, "172.28.0.0/16") || !strings.Contains(fullText, "172.28.0.1") || !strings.Contains(fullText, "172.28.10.0/24") {
		t.Errorf("expected IPAM configuration in inspect lines, got: %s", fullText)
	}
	if !strings.Contains(fullText, "internal (isolated") || !strings.Contains(fullText, "attachable") || !strings.Contains(fullText, "enabled") {
		t.Errorf("expected flags and IPv6 status in inspect lines, got: %s", fullText)
	}
	if !strings.Contains(fullText, "web-api") || !strings.Contains(fullText, "172.28.10.2/16") || !strings.Contains(fullText, "02:42:ac:1c:0a:02") {
		t.Errorf("expected container details in inspect lines, got: %s", fullText)
	}
	if !strings.Contains(fullText, "br-prod") || !strings.Contains(fullText, "shop") {
		t.Errorf("expected options and labels in inspect lines, got: %s", fullText)
	}
	if !strings.Contains(fullText, "── RAW DOCKER INSPECT JSON ──") {
		t.Errorf("expected raw JSON separator in inspect lines, got: %s", fullText)
	}
}

func TestBuildVolumeInspectLines(t *testing.T) {
	vol := monitor.DockerVolume{
		Name:            "db_backup",
		Driver:          "local",
		Scope:           "local",
		Created:         "2026-11-20T08:00:00Z",
		Mountpoint:      "/var/lib/docker/volumes/db_backup/_data",
		Size:            104857600, // 100 MB
		RefCount:        2,
		Containers:      []string{"postgres", "backup-cron"},
		ContainerMounts: []string{"postgres: db_backup -> /var/lib/postgresql/data (rw)", "backup-cron: db_backup -> /backup (ro)"},
		Options: map[string]string{
			"type": "none",
		},
		Labels: map[string]string{
			"env": "prod",
		},
	}

	rawJSON := "{\n  \"Name\": \"db_backup\"\n}"
	lines := BuildVolumeInspectLines(vol, rawJSON)
	fullText := strings.Join(lines, "\n")

	if !strings.Contains(fullText, "db_backup") || !strings.Contains(fullText, "local") {
		t.Errorf("expected volume name and driver in inspect lines, got: %s", fullText)
	}
	if !strings.Contains(fullText, "/var/lib/docker/volumes/db_backup/_data") {
		t.Errorf("expected mountpoint in inspect lines, got: %s", fullText)
	}
	if !strings.Contains(fullText, "100.0 MB") || !strings.Contains(fullText, "in-use") {
		t.Errorf("expected size and in-use status in inspect lines, got: %s", fullText)
	}
	if !strings.Contains(fullText, "postgres: db_backup -> /var/lib/postgresql/data (rw)") {
		t.Errorf("expected container mounts in inspect lines, got: %s", fullText)
	}
	if !strings.Contains(fullText, "type: none") || !strings.Contains(fullText, "env: prod") {
		t.Errorf("expected options and labels in inspect lines, got: %s", fullText)
	}
	if !strings.Contains(fullText, "── RAW DOCKER INSPECT JSON ──") {
		t.Errorf("expected raw JSON separator in inspect lines, got: %s", fullText)
	}
}

func TestBuildNetworkInspectLines_Minimal(t *testing.T) {
	net := monitor.DockerNetwork{
		ID:     "net-minimal",
		Name:   "minimal-net",
		Driver: "bridge",
		Scope:  "local",
		// Empty created, subnet, gateway, iprange, ipamdriver
		Internal:   false,
		Attachable: false,
		Ingress:    true,
		EnableIPv6: false,
		Containers: 0,
		ConnectedContainers: []string{
			"simple-container",
		},
	}

	lines := BuildNetworkInspectLines(net, "")
	fullText := strings.Join(lines, "\n")

	if !strings.Contains(fullText, "external (access enabled)") {
		t.Errorf("expected external flag in: %s", fullText)
	}
	if !strings.Contains(fullText, "ingress") {
		t.Errorf("expected ingress flag in: %s", fullText)
	}
	if !strings.Contains(fullText, "disabled") {
		t.Errorf("expected disabled IPv6 in: %s", fullText)
	}
	if !strings.Contains(fullText, "simple-container") {
		t.Errorf("expected connected container in: %s", fullText)
	}
	if strings.Contains(fullText, "── RAW DOCKER INSPECT JSON ──") {
		t.Errorf("expected no raw JSON separator when empty, got: %s", fullText)
	}
}

func TestBuildVolumeInspectLines_Minimal(t *testing.T) {
	vol := monitor.DockerVolume{
		Name:       "unused_volume",
		Driver:     "local",
		Scope:      "local",
		Mountpoint: "/mnt/vol",
		Size:       -1,
		RefCount:   0,
	}

	lines := BuildVolumeInspectLines(vol, "")
	fullText := strings.Join(lines, "\n")

	if !strings.Contains(fullText, "unused (reclaimable)") {
		t.Errorf("expected unused reclaimable status in: %s", fullText)
	}
	if !strings.Contains(fullText, "Not mounted by any container") {
		t.Errorf("expected not mounted message in: %s", fullText)
	}
}

func TestSecurity_InspectSanitizesCommandMountsAndRawJSON(t *testing.T) {
	detail := monitor.ContainerDetail{
		ID:      "sec123",
		Name:    "secret-worker",
		Image:   "worker:1",
		State:   "running",
		Status:  "Up 1m",
		Command: "worker --token super_cmd_tok psql postgres://app:pg_pass_99@db:5432/prod",
		Mounts:  []string{"o=username=user,password=mnt_secret_77 -> /mnt/data (rw)"},
	}
	cOut := strings.Join(BuildInspectLines(detail), "\n")
	for _, leak := range []string{"super_cmd_tok", "pg_pass_99", "mnt_secret_77"} {
		if strings.Contains(cOut, leak) {
			t.Errorf("BuildInspectLines leaked %q in:\n%s", leak, cOut)
		}
	}

	net := monitor.DockerNetwork{
		ID:      "n1",
		Name:    "sec-net",
		Driver:  "overlay",
		Scope:   "swarm",
		Options: map[string]string{"encryption_key": "net_enc_secret", "bridge_name": "br0"},
		Labels:  map[string]string{"auth_token": "lbl_secret_tok"},
	}
	netJSON := `{"Name":"sec-net","Options":{"encryption_key":"net_enc_secret"}}`
	nOut := strings.Join(BuildNetworkInspectLines(net, netJSON), "\n")
	for _, leak := range []string{"net_enc_secret", "lbl_secret_tok"} {
		if strings.Contains(nOut, leak) {
			t.Errorf("BuildNetworkInspectLines leaked %q in:\n%s", leak, nOut)
		}
	}
	if !strings.Contains(nOut, "br0") {
		t.Errorf("expected non-sensitive option preserved, got:\n%s", nOut)
	}

	vol := monitor.DockerVolume{
		Name:            "sec-vol",
		Driver:          "local",
		Scope:           "local",
		Mountpoint:      "/mnt/sec",
		ContainerMounts: []string{"worker: o=password=vol_mnt_pw -> /data (rw)"},
		Options:         map[string]string{"o": "username=admin,password=vol_opt_pw"},
		Labels:          map[string]string{"secret_id": "vol_lbl_sec"},
	}
	volJSON := `{"Name":"sec-vol","Options":{"o":"username=admin,password=vol_json_pw"}}`
	vOut := strings.Join(BuildVolumeInspectLines(vol, volJSON), "\n")
	for _, leak := range []string{"vol_mnt_pw", "vol_opt_pw", "vol_lbl_sec", "vol_json_pw"} {
		if strings.Contains(vOut, leak) {
			t.Errorf("BuildVolumeInspectLines leaked %q in:\n%s", leak, vOut)
		}
	}
}

func TestRenderInspect_DiagnosticsAndLimits(t *testing.T) {
	t.Run("healthy container with limits omits diagnostics section", func(t *testing.T) {
		d := monitor.ContainerDetail{
			ID:               "c-ok",
			Name:             "healthy-svc",
			State:            "running",
			Status:           "Up 2 hours (healthy)",
			Health:           "healthy",
			MemoryLimitBytes: 512 * 1024 * 1024,
			NanoCPUs:         1_000_000_000,
			HasCPULimit:      true,
			LimitsKnown:      true,
		}
		lines := BuildInspectLines(d)
		joined := strings.Join(lines, "\n")
		if strings.Contains(joined, "Diagnostics:") {
			t.Errorf("did not expect Diagnostics section for healthy container:\n%s", joined)
		}
		if !strings.Contains(joined, "Memory Limit:") || !strings.Contains(joined, "512.0 MB") || !strings.Contains(joined, "1.00 cores") {
			t.Errorf("expected Memory Limit and CPU Limit lines:\n%s", joined)
		}
	})

	t.Run("unhealthy OOMKilled container with port conflict renders diagnostics", func(t *testing.T) {
		d := monitor.ContainerDetail{
			ID:           "c-bad",
			Name:         "broken-svc",
			State:        "exited",
			Status:       "exited (ExitCode: 137)",
			Health:       "unhealthy",
			ExitCode:     137,
			OOMKilled:    true,
			RestartCount: 4,
			LimitsKnown:  true,
			ErrorSnippet: "listen tcp :8080: bind: address already in use",
		}
		view := RenderInspect(d)
		for _, want := range []string{
			"Restarts: 4",
			"Memory Limit:",
			"unlimited",
			"Diagnostics:",
			"(",
			"[CRIT]",
			"OOMKilled",
			"Port bind failure",
		} {
			if !strings.Contains(view, want) {
				t.Errorf("expected inspect view to contain %q, got:\n%s", want, view)
			}
		}
	})
}

func TestBuildLxcInspectLines(t *testing.T) {
	c := monitor.LxcContainer{
		Name:          "app-lxc",
		State:         "running",
		Type:          "container",
		IPv4:          "10.0.3.15",
		IPv6:          "fd42::15",
		PID:           4321,
		MemoryDisplay: "256.0 MB",
		Autostart:     "yes",
		Image:         "ubuntu/24.04",
		Architecture:  "x86_64",
		CreatedAt:     "2026-11-29",
		Backend:       "incus",
	}
	raw := "Name: app-lxc\nDescription: API_TOKEN=super_lxc_secret_999\n"
	lines := BuildLxcInspectLines(c, raw)
	joined := strings.Join(lines, "\n")

	for _, want := range []string{"app-lxc", "incus", "running", "10.0.3.15", "256.0 MB", "ubuntu/24.04", "LXC INFO OUTPUT"} {
		if !strings.Contains(joined, want) {
			t.Errorf("expected %q in BuildLxcInspectLines output:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "super_lxc_secret_999") {
		t.Errorf("expected sensitive token masked in BuildLxcInspectLines output:\n%s", joined)
	}
}

func TestRenderInspectWithSize_ResizeAndWideANSI(t *testing.T) {
	t.Parallel()

	lines := make([]string, 20)
	for i := range lines {
		lines[i] = "detail line"
	}
	lines[0] = "\x1b[32mKEY:\x1b[0m " + strings.Repeat("A", 140)

	shortView := RenderInspectLinesWithSize("NETWORK INSPECTION: app-net", lines, 0, 50, 22)
	if !strings.Contains(shortView, "[Lines 1-6 of 20]") || !strings.Contains(shortView, "[Esc / Q] Close") {
		t.Errorf("expected 6 visible inspect rows and close hint for height=22, got:\n%s", shortView)
	}
	if strings.Contains(shortView, strings.Repeat("A", 80)) {
		t.Errorf("expected long inspect line constrained for width=50, got:\n%s", shortView)
	}

	fewView := RenderInspectLinesWithSize("VOLUME INSPECTION: vol-1", lines[:4], 0, 100, 30)
	if !strings.Contains(fewView, "[y] Copy ID") || !strings.Contains(fewView, "[w] Export") {
		t.Errorf("expected action hint line even when all inspect lines fit, got:\n%s", fewView)
	}
}

func TestRenderInspectLines_And_LxcStateVariants(t *testing.T) {
	t.Parallel()

	// RenderInspectLines directly with default scroll and explicit scroll
	longLines := make([]string, 25)
	for i := range longLines {
		longLines[i] = "inspect row"
	}
	v0 := RenderInspectLines("CUSTOM INSPECT", longLines)
	if !strings.Contains(v0, "CUSTOM INSPECT") || !strings.Contains(v0, "[Lines 1-") {
		t.Errorf("unexpected RenderInspectLines(0) output:\n%s", v0)
	}
	vScrolled := RenderInspectLines("CUSTOM INSPECT", longLines, 4)
	if !strings.Contains(vScrolled, "[Lines 5-") {
		t.Errorf("unexpected RenderInspectLines(4) output:\n%s", vScrolled)
	}

	// BuildLxcInspectLines with empty Backend/Type and different states
	for _, state := range []string{"frozen", "stopping", "starting", "error", "stopped"} {
		lines := BuildLxcInspectLines(monitor.LxcContainer{
			Name:  "ct-" + state,
			State: state,
			IPv6:  "fd00::1",
			Image: "alpine/3.20",
		}, "")
		joined := strings.Join(lines, "\n")
		if !strings.Contains(joined, "Backend:") || !strings.Contains(joined, "lxc") || !strings.Contains(joined, "container") || !strings.Contains(joined, state) {
			t.Errorf("unexpected BuildLxcInspectLines output for state %q:\n%s", state, joined)
		}
	}

	// maskKeyValueDisplay empty sensitive value and MaskEnvVar embedded PASSWORD=
	if got := maskKeyValueDisplay("API_TOKEN", ""); got != "" {
		t.Errorf("expected empty sensitive value preserved, got %q", got)
	}
	if got := MaskEnvVar("CONN_STR=host=db;PASSWORD=inline_secret"); got != "CONN_STR=******" {
		t.Errorf("expected MaskEnvVar PASSWORD= to mask entire connection string, got %q", got)
	}
}
