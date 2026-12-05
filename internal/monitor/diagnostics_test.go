package monitor

import (
	"strings"
	"testing"
)

func hasDiagnosticCode(findings []DiagnosticFinding, code string) (DiagnosticFinding, bool) {
	for _, f := range findings {
		if f.Code == code {
			return f, true
		}
	}
	return DiagnosticFinding{}, false
}

func TestDiagnoseContainer_OOMKilledAndExit137(t *testing.T) {
	t.Parallel()

	t.Run("OOMKilled with exit 137 produces single oom_killed finding", func(t *testing.T) {
		t.Parallel()
		c := ContainerItem{
			ID:        "c-oom",
			Name:      "oom-worker",
			State:     "exited",
			Status:    "Exited (137) 10 seconds ago",
			ExitCode:  137,
			OOMKilled: true,
		}
		findings := DiagnoseContainer(c)
		f, ok := hasDiagnosticCode(findings, "oom_killed")
		if !ok {
			t.Fatalf("expected oom_killed finding, got: %+v", findings)
		}
		if f.Severity != SeverityCritical {
			t.Errorf("expected critical severity, got %q", f.Severity)
		}
		if _, dup := hasDiagnosticCode(findings, "exit_137"); dup {
			t.Errorf("did not expect duplicate exit_137 when OOMKilled is true: %+v", findings)
		}
		if _, dup := hasDiagnosticCode(findings, "non_zero_exit"); dup {
			t.Errorf("did not expect duplicate non_zero_exit when OOMKilled is true: %+v", findings)
		}
	})

	t.Run("exit 137 without OOMKilled flag reports SIGKILL exit_137", func(t *testing.T) {
		t.Parallel()
		c := ContainerItem{
			ID:     "c-137",
			Name:   "killed-worker",
			State:  "exited",
			Status: "Exited (137) 1 minute ago",
		}
		findings := DiagnoseContainer(c)
		f, ok := hasDiagnosticCode(findings, "exit_137")
		if !ok {
			t.Fatalf("expected exit_137 finding, got: %+v", findings)
		}
		if f.Severity != SeverityCritical || !strings.Contains(f.Summary, "137") {
			t.Errorf("unexpected exit_137 finding: %+v", f)
		}
	})
}

func TestDiagnoseContainer_RestartLoops(t *testing.T) {
	t.Parallel()

	t.Run("restarting state flags restart_loop", func(t *testing.T) {
		t.Parallel()
		c := ContainerItem{
			State:        "restarting",
			Status:       "Restarting (1) 2 seconds ago",
			RestartCount: 4,
		}
		findings := DiagnoseContainer(c)
		f, ok := hasDiagnosticCode(findings, "restart_loop")
		if !ok {
			t.Fatalf("expected restart_loop finding, got: %+v", findings)
		}
		if f.Severity != SeverityCritical || !strings.Contains(f.Summary, "4 restarts") {
			t.Errorf("unexpected restart_loop finding: %+v", f)
		}
	})

	t.Run("high restart count while running flags restart_loop", func(t *testing.T) {
		t.Parallel()
		c := ContainerItem{
			State:        "running",
			Status:       "Up 10 seconds",
			RestartCount: 7,
		}
		findings := DiagnoseContainer(c)
		f, ok := hasDiagnosticCode(findings, "restart_loop")
		if !ok || f.Severity != SeverityCritical {
			t.Fatalf("expected critical restart_loop, got: %+v", findings)
		}
	})

	t.Run("moderate restart count triggers warning", func(t *testing.T) {
		t.Parallel()
		c := ContainerItem{
			State:        "running",
			Status:       "Up 5 minutes",
			RestartCount: 3,
		}
		findings := DiagnoseContainer(c)
		f, ok := hasDiagnosticCode(findings, "high_restarts")
		if !ok || f.Severity != SeverityWarning {
			t.Fatalf("expected warning high_restarts, got: %+v", findings)
		}
	})
}

func TestDiagnoseContainer_NonZeroExitCodes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		state        string
		status       string
		exitCode     int
		wantCode     string
		wantSubstr   string
		wantSeverity DiagnosticSeverity
	}{
		{"generic exit 1", "exited", "Exited (1) 2 minutes ago", 1, "non_zero_exit", "code (1)", SeverityCritical},
		{"not executable 126", "exited", "Exited (126)", 126, "non_zero_exit", "not executable", SeverityCritical},
		{"not found 127", "exited", "Exited (127)", 127, "non_zero_exit", "command not found", SeverityCritical},
		{"sigsegv 139", "exited", "Exited (139)", 139, "non_zero_exit", "SIGSEGV", SeverityCritical},
		{"sigterm 143", "exited", "Exited (143)", 143, "non_zero_exit", "SIGTERM", SeverityWarning},
		{"dead state", "dead", "Dead", 0, "container_dead", "dead state", SeverityCritical},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			findings := DiagnoseContainer(ContainerItem{
				State:    tc.state,
				Status:   tc.status,
				ExitCode: tc.exitCode,
			})
			f, ok := hasDiagnosticCode(findings, tc.wantCode)
			if !ok {
				t.Fatalf("expected %q finding, got: %+v", tc.wantCode, findings)
			}
			if f.Severity != tc.wantSeverity {
				t.Errorf("expected severity %q, got %q", tc.wantSeverity, f.Severity)
			}
			if !strings.Contains(f.Summary, tc.wantSubstr) {
				t.Errorf("expected summary containing %q, got %q", tc.wantSubstr, f.Summary)
			}
		})
	}

	// Clean exit 0 produces no findings
	clean := DiagnoseContainer(ContainerItem{State: "exited", Status: "Exited (0) 5 minutes ago", ExitCode: 0})
	if len(clean) != 0 {
		t.Errorf("expected no findings for clean exit 0, got: %+v", clean)
	}
}

func TestDiagnoseContainer_Unhealthy(t *testing.T) {
	t.Parallel()

	c := ContainerItem{
		State:  "running",
		Status: "Up 15 minutes (unhealthy)",
		Health: HealthStatusUnhealthy,
	}
	findings := DiagnoseContainer(c)
	f, ok := hasDiagnosticCode(findings, "unhealthy")
	if !ok || f.Severity != SeverityCritical {
		t.Fatalf("expected critical unhealthy finding, got: %+v", findings)
	}
}

func TestDiagnoseContainer_MissingResourceLimits(t *testing.T) {
	t.Parallel()

	t.Run("missing both memory and CPU limits", func(t *testing.T) {
		t.Parallel()
		findings := DiagnoseContainer(ContainerItem{
			State:       "running",
			Status:      "Up 1 hour",
			LimitsKnown: true,
		})
		f, ok := hasDiagnosticCode(findings, "missing_resource_limits")
		if !ok || f.Severity != SeverityWarning {
			t.Fatalf("expected warning missing_resource_limits, got: %+v", findings)
		}
	})

	t.Run("missing memory limit only", func(t *testing.T) {
		t.Parallel()
		findings := DiagnoseContainer(ContainerItem{
			State:       "running",
			Status:      "Up 1 hour",
			NanoCPUs:    1_000_000_000,
			HasCPULimit: true,
			LimitsKnown: true,
		})
		f, ok := hasDiagnosticCode(findings, "missing_memory_limit")
		if !ok || f.Severity != SeverityWarning {
			t.Fatalf("expected warning missing_memory_limit, got: %+v", findings)
		}
	})

	t.Run("missing CPU limit only", func(t *testing.T) {
		t.Parallel()
		findings := DiagnoseContainer(ContainerItem{
			State:            "running",
			Status:           "Up 1 hour",
			MemoryLimitBytes: 512 * 1024 * 1024,
			LimitsKnown:      true,
		})
		f, ok := hasDiagnosticCode(findings, "missing_cpu_limit")
		if !ok || f.Severity != SeverityInfo {
			t.Fatalf("expected info missing_cpu_limit, got: %+v", findings)
		}
	})

	t.Run("stopped container does not warn about missing limits", func(t *testing.T) {
		t.Parallel()
		findings := DiagnoseContainer(ContainerItem{
			State:       "exited",
			Status:      "Exited (0)",
			LimitsKnown: true,
		})
		if len(findings) != 0 {
			t.Errorf("expected no findings for stopped container, got: %+v", findings)
		}
	})

	t.Run("unknown limits do not false-positive", func(t *testing.T) {
		t.Parallel()
		findings := DiagnoseContainer(ContainerItem{
			State:  "running",
			Status: "Up 1 hour",
			Health: HealthStatusHealthy,
		})
		if len(findings) != 0 {
			t.Errorf("expected no findings when LimitsKnown is false, got: %+v", findings)
		}
	})
}

func TestDiagnoseContainer_LogPatternsAndSecretSafety(t *testing.T) {
	t.Parallel()

	t.Run("port conflict and secret-free output", func(t *testing.T) {
		t.Parallel()
		c := ContainerItem{
			State:        "exited",
			Status:       "Exited (1) 2 seconds ago",
			ErrorSnippet: "connect postgres://svc:super_secret_pw@10.20.30.40:5432/prod\nlisten tcp :8080: bind: address already in use",
		}
		findings := DiagnoseContainer(c)
		f, ok := hasDiagnosticCode(findings, "port_conflict")
		if !ok || f.Severity != SeverityCritical {
			t.Fatalf("expected critical port_conflict finding, got: %+v", findings)
		}
		for _, item := range findings {
			combined := item.Summary + " " + item.Hint
			if strings.Contains(combined, "super_secret_pw") || strings.Contains(combined, "10.20.30.40") || strings.Contains(combined, "postgres://") {
				t.Errorf("diagnostic leaked sensitive text: %+v", item)
			}
		}
	})

	t.Run("privileged port bind permission denied maps to port_conflict", func(t *testing.T) {
		t.Parallel()
		findings := DiagnoseLogs([]string{"listen tcp :80: bind: permission denied"})
		if _, ok := hasDiagnosticCode(findings, "port_conflict"); !ok {
			t.Fatalf("expected port_conflict, got: %+v", findings)
		}
		if _, dup := hasDiagnosticCode(findings, "startup_permission_error"); dup {
			t.Errorf("did not expect duplicate startup_permission_error for bind error: %+v", findings)
		}
	})

	t.Run("startup crash, connection refused, and log OOM patterns", func(t *testing.T) {
		t.Parallel()
		findings := DiagnoseLogs([]string{
			"dial tcp 172.17.0.3:5432: connect: connection refused",
			"panic: runtime error: nil pointer dereference",
			"Cannot allocate memory while initializing worker",
		})
		if _, ok := hasDiagnosticCode(findings, "startup_error"); !ok {
			t.Errorf("expected startup_error, got: %+v", findings)
		}
		if _, ok := hasDiagnosticCode(findings, "log_oom"); !ok {
			t.Errorf("expected log_oom, got: %+v", findings)
		}
	})

	t.Run("connection refused alone produces warning", func(t *testing.T) {
		t.Parallel()
		findings := DiagnoseLogs([]string{"error connecting upstream: ECONNREFUSED"})
		f, ok := hasDiagnosticCode(findings, "connection_refused")
		if !ok || f.Severity != SeverityWarning {
			t.Fatalf("expected warning connection_refused, got: %+v", findings)
		}
	})

	t.Run("healthy logs produce zero findings", func(t *testing.T) {
		t.Parallel()
		findings := DiagnoseLogs([]string{
			"Listening on 0.0.0.0:8080",
			"Database pool ready",
			"GET /health 200 OK",
		})
		if len(findings) != 0 {
			t.Errorf("expected zero findings for healthy logs, got: %+v", findings)
		}
	})

	t.Run("bounded scanning on oversized logs", func(t *testing.T) {
		t.Parallel()
		bigLines := make([]string, 350)
		for i := range bigLines {
			bigLines[i] = strings.Repeat("ok ", 200)
		}
		bigLines[349] = "bind: address already in use"
		findings := DiagnoseLogs(bigLines)
		if _, ok := hasDiagnosticCode(findings, "port_conflict"); !ok {
			t.Fatalf("expected recent line to be scanned in bounded tail window, got: %+v", findings)
		}
	})
}

func TestDiagnoseContainer_HealthyAndDetailParity(t *testing.T) {
	t.Parallel()

	healthyItem := ContainerItem{
		ID:               "healthy123456",
		Name:             "api",
		State:            "running",
		Status:           "Up 3 hours (healthy)",
		Health:           HealthStatusHealthy,
		MemoryLimitBytes: 512 * 1024 * 1024,
		NanoCPUs:         1_000_000_000,
		HasCPULimit:      true,
		LimitsKnown:      true,
	}
	if findings := DiagnoseContainer(healthyItem); len(findings) != 0 {
		t.Errorf("expected no findings for healthy container, got: %+v", findings)
	}

	detail := ContainerDetail{
		ID:           "c-detail",
		Name:         "api",
		State:        "running",
		Status:       "Up 1 minute (unhealthy)",
		Health:       HealthStatusUnhealthy,
		RestartCount: 6,
		LimitsKnown:  true,
		ErrorSnippet: "listen tcp :8080: bind: address already in use",
	}
	findings := DiagnoseContainerDetail(detail)
	for _, code := range []string{"unhealthy", "restart_loop", "missing_resource_limits", "port_conflict"} {
		if _, ok := hasDiagnosticCode(findings, code); !ok {
			t.Errorf("expected finding %q in DiagnoseContainerDetail, got: %+v", code, findings)
		}
	}
	if findings[0].Severity != SeverityCritical {
		t.Errorf("expected critical findings sorted before warnings, got first: %+v", findings[0])
	}
}

func TestDiagnoseContainer_AdditionalBranchesAndCaps(t *testing.T) {
	t.Parallel()

	t.Run("OOMKilled without exit 137 uses generic OOM summary", func(t *testing.T) {
		t.Parallel()
		findings := DiagnoseContainer(ContainerItem{
			State:     "exited",
			ExitCode:  1,
			OOMKilled: true,
		})
		f, ok := hasDiagnosticCode(findings, "oom_killed")
		if !ok || f.Summary != "OOMKilled (out of memory)" {
			t.Fatalf("unexpected OOM summary: %+v", findings)
		}
	})

	t.Run("restarting state with zero count uses generic summary", func(t *testing.T) {
		t.Parallel()
		findings := DiagnoseContainer(ContainerItem{
			State:        "restarting",
			RestartCount: 0,
		})
		f, ok := hasDiagnosticCode(findings, "restart_loop")
		if !ok || f.Summary != "Container is in a restart loop" {
			t.Fatalf("unexpected restart_loop summary: %+v", findings)
		}
	})

	t.Run("health parsed from status when Health field is empty", func(t *testing.T) {
		t.Parallel()
		findings := DiagnoseContainer(ContainerItem{
			State:  "running",
			Status: "Up 5m (unhealthy)",
		})
		if _, ok := hasDiagnosticCode(findings, "unhealthy"); !ok {
			t.Fatalf("expected unhealthy parsed from Status, got: %+v", findings)
		}
	})

	t.Run("startup crash variations and nil logs", func(t *testing.T) {
		t.Parallel()
		if got := DiagnoseLogs(nil); got != nil {
			t.Fatalf("expected nil for empty logs, got %+v", got)
		}
		for _, line := range []string{
			"fatal error: runtime: out of memory",
			"exec /usr/local/bin/app: exec format error",
			"entrypoint error: /app/run: no such file or directory",
			"permission denied reading /var/run/app.sock",
		} {
			f := DiagnoseLogs([]string{"   ", line})
			if len(f) == 0 {
				t.Errorf("expected finding for %q", line)
			}
		}
	})

	t.Run("findings capped at MaxDiagnosticFindings and sorted with info last", func(t *testing.T) {
		t.Parallel()
		findings := DiagnoseContainer(ContainerItem{
			State:            "running",
			Health:           HealthStatusUnhealthy,
			RestartCount:     6,
			MemoryLimitBytes: 512 * 1024 * 1024,
			LimitsKnown:      true,
		},
			"bind: address already in use",
			"java.lang.OutOfMemoryError: Java heap space",
			"operation not permitted on /data",
			"panic: startup boom",
		)
		if len(findings) != MaxDiagnosticFindings {
			t.Fatalf("expected %d findings cap, got %d: %+v", MaxDiagnosticFindings, len(findings), findings)
		}
		for i := 1; i < len(findings); i++ {
			if severityRank(findings[i-1].Severity) > severityRank(findings[i].Severity) {
				t.Errorf("findings not sorted by severity: %+v", findings)
			}
		}
	})

	t.Run("byte scan budget truncates very long lines safely", func(t *testing.T) {
		t.Parallel()
		huge := strings.Repeat("x", MaxDiagnosticLogScanBytes+128) + " bind: address already in use"
		findings := DiagnoseLogs([]string{"should not be reached", huge})
		if _, ok := hasDiagnosticCode(findings, "port_conflict"); !ok {
			t.Errorf("expected port_conflict in tail of oversized line, got: %+v", findings)
		}
	})
}
