package monitor

import (
	"fmt"
	"sort"
	"strings"
)

const (
	// HighRestartWarningThreshold is the restart count that triggers a warning finding.
	HighRestartWarningThreshold = 3
	// HighRestartCriticalThreshold is the restart count that triggers a critical restart-loop finding.
	HighRestartCriticalThreshold = 5
	// MaxDiagnosticFindings caps the number of diagnostic findings returned for a single container.
	MaxDiagnosticFindings = 6
	// MaxDiagnosticLogScanBytes caps the amount of recent log data scanned per container.
	MaxDiagnosticLogScanBytes = 64 * 1024
	// MaxDiagnosticLogLines caps the number of recent log lines inspected per container.
	MaxDiagnosticLogLines = 200
)

// DiagnosticSeverity classifies the urgency of a diagnostic finding.
type DiagnosticSeverity string

const (
	SeverityCritical DiagnosticSeverity = "critical"
	SeverityWarning  DiagnosticSeverity = "warning"
	SeverityInfo     DiagnosticSeverity = "info"
)

// DiagnosticFinding describes a deterministic, secret-free local runtime diagnostic.
type DiagnosticFinding struct {
	Code     string
	Severity DiagnosticSeverity
	Summary  string
	Hint     string
}

type diagnosticSpec struct {
	State            string
	Status           string
	Health           string
	ExitCode         int
	OOMKilled        bool
	RestartCount     int
	MemoryLimitBytes int64
	NanoCPUs         int64
	HasCPULimit      bool
	LimitsKnown      bool
	ErrorSnippet     string
}

// DiagnoseContainer evaluates a container summary item and optional recent log snippets
// to produce deterministic, bounded, secret-free diagnostic findings.
func DiagnoseContainer(c ContainerItem, recentLogs ...string) []DiagnosticFinding {
	return diagnoseSpec(diagnosticSpec{
		State:            c.State,
		Status:           c.Status,
		Health:           c.Health,
		ExitCode:         c.ExitCode,
		OOMKilled:        c.OOMKilled,
		RestartCount:     c.RestartCount,
		MemoryLimitBytes: c.MemoryLimitBytes,
		NanoCPUs:         c.NanoCPUs,
		HasCPULimit:      c.HasCPULimit,
		LimitsKnown:      c.LimitsKnown,
		ErrorSnippet:     c.ErrorSnippet,
	}, recentLogs)
}

// DiagnoseContainerDetail evaluates detailed container inspection data and optional recent logs
// to produce deterministic, bounded, secret-free diagnostic findings.
func DiagnoseContainerDetail(d ContainerDetail, recentLogs ...string) []DiagnosticFinding {
	return diagnoseSpec(diagnosticSpec{
		State:            d.State,
		Status:           d.Status,
		Health:           d.Health,
		ExitCode:         d.ExitCode,
		OOMKilled:        d.OOMKilled,
		RestartCount:     d.RestartCount,
		MemoryLimitBytes: d.MemoryLimitBytes,
		NanoCPUs:         d.NanoCPUs,
		HasCPULimit:      d.HasCPULimit,
		LimitsKnown:      d.LimitsKnown,
		ErrorSnippet:     d.ErrorSnippet,
	}, recentLogs)
}

// DiagnoseLogs inspects bounded recent log lines for high-signal startup and port-bind failure patterns.
func DiagnoseLogs(lines []string) []DiagnosticFinding {
	return diagnoseLogPatterns(lines, false)
}

func diagnoseSpec(spec diagnosticSpec, recentLogs []string) []DiagnosticFinding {
	var findings []DiagnosticFinding
	seenCodes := make(map[string]bool)
	add := func(f DiagnosticFinding) {
		if seenCodes[f.Code] {
			return
		}
		seenCodes[f.Code] = true
		findings = append(findings, f)
	}

	state := strings.ToLower(strings.TrimSpace(spec.State))
	hasParsedCode, parsedCode := ParseExitCode(spec.Status)
	exitCode := spec.ExitCode
	hasExitCode := exitCode != 0
	if !hasExitCode && hasParsedCode {
		exitCode = parsedCode
		hasExitCode = true
	}

	// 1. OOMKilled / SIGKILL exit 137
	oomDetected := spec.OOMKilled
	if spec.OOMKilled {
		summary := "OOMKilled (out of memory)"
		if exitCode == 137 {
			summary = "OOMKilled (exit 137)"
		}
		add(DiagnosticFinding{
			Code:     "oom_killed",
			Severity: SeverityCritical,
			Summary:  summary,
			Hint:     "Increase container memory limit or reduce memory footprint",
		})
	} else if state != "running" && hasExitCode && exitCode == 137 {
		add(DiagnosticFinding{
			Code:     "exit_137",
			Severity: SeverityCritical,
			Summary:  "Killed by SIGKILL (exit 137, possible OOM)",
			Hint:     "Check host memory pressure or container stop grace timeout",
		})
	}

	// 2. Dead state or non-zero exit code (excluding 137 already handled above)
	if state == "dead" {
		add(DiagnosticFinding{
			Code:     "container_dead",
			Severity: SeverityCritical,
			Summary:  "Container is in dead state",
			Hint:     "Inspect daemon logs and recreate the container",
		})
	} else if state != "running" && hasExitCode && exitCode != 0 && exitCode != 137 {
		add(exitCodeFinding(exitCode))
	}

	// 3. Restart loops and elevated restart counts
	if state == "restarting" {
		summary := "Container is in a restart loop"
		if spec.RestartCount > 0 {
			summary = fmt.Sprintf("Restart loop active (%d restarts)", spec.RestartCount)
		}
		add(DiagnosticFinding{
			Code:     "restart_loop",
			Severity: SeverityCritical,
			Summary:  summary,
			Hint:     "Inspect recent container logs to diagnose crash cause",
		})
	} else if spec.RestartCount >= HighRestartCriticalThreshold {
		add(DiagnosticFinding{
			Code:     "restart_loop",
			Severity: SeverityCritical,
			Summary:  fmt.Sprintf("High restart count (%d restarts)", spec.RestartCount),
			Hint:     "Investigate repeated crashes in container logs",
		})
	} else if spec.RestartCount >= HighRestartWarningThreshold {
		add(DiagnosticFinding{
			Code:     "high_restarts",
			Severity: SeverityWarning,
			Summary:  fmt.Sprintf("Repeated restarts (%d)", spec.RestartCount),
			Hint:     "Review recent logs for transient startup or runtime failures",
		})
	}

	// 4. Healthcheck failure
	health := spec.Health
	if health == "" {
		health = ParseHealthStatus(spec.Status)
	}
	if strings.EqualFold(health, HealthStatusUnhealthy) {
		add(DiagnosticFinding{
			Code:     "unhealthy",
			Severity: SeverityCritical,
			Summary:  "Healthcheck failing (unhealthy)",
			Hint:     "Check HEALTHCHECK command, ports, and service readiness",
		})
	}

	// 5. Missing resource limits on running containers when HostConfig limits were inspected
	if state == "running" && spec.LimitsKnown {
		missingMem := spec.MemoryLimitBytes <= 0
		missingCPU := !spec.HasCPULimit && spec.NanoCPUs <= 0
		switch {
		case missingMem && missingCPU:
			add(DiagnosticFinding{
				Code:     "missing_resource_limits",
				Severity: SeverityWarning,
				Summary:  "No memory or CPU limits configured",
				Hint:     "Set memory and CPU limits to protect host stability",
			})
		case missingMem:
			add(DiagnosticFinding{
				Code:     "missing_memory_limit",
				Severity: SeverityWarning,
				Summary:  "No memory limit configured",
				Hint:     "Set a memory limit to prevent host-wide OOM",
			})
		case missingCPU:
			add(DiagnosticFinding{
				Code:     "missing_cpu_limit",
				Severity: SeverityInfo,
				Summary:  "No CPU limit configured",
				Hint:     "Consider setting CPU limits for noisy-neighbor isolation",
			})
		}
	}

	// 6. Common port-bind and startup failure patterns in recent logs
	var logLines []string
	if strings.TrimSpace(spec.ErrorSnippet) != "" {
		logLines = append(logLines, strings.Split(spec.ErrorSnippet, "\n")...)
	}
	for _, entry := range recentLogs {
		if strings.TrimSpace(entry) == "" {
			continue
		}
		logLines = append(logLines, strings.Split(entry, "\n")...)
	}
	for _, f := range diagnoseLogPatterns(logLines, oomDetected) {
		add(f)
	}

	sort.SliceStable(findings, func(i, j int) bool {
		return severityRank(findings[i].Severity) < severityRank(findings[j].Severity)
	})
	if len(findings) > MaxDiagnosticFindings {
		findings = findings[:MaxDiagnosticFindings]
	}
	return findings
}

func exitCodeFinding(code int) DiagnosticFinding {
	switch code {
	case 126:
		return DiagnosticFinding{
			Code:     "non_zero_exit",
			Severity: SeverityCritical,
			Summary:  "Exited (126): command not executable",
			Hint:     "Check entrypoint file permissions and executable bit",
		}
	case 127:
		return DiagnosticFinding{
			Code:     "non_zero_exit",
			Severity: SeverityCritical,
			Summary:  "Exited (127): command not found",
			Hint:     "Verify image ENTRYPOINT/CMD binary path",
		}
	case 139:
		return DiagnosticFinding{
			Code:     "non_zero_exit",
			Severity: SeverityCritical,
			Summary:  "Exited (139): segmentation fault (SIGSEGV)",
			Hint:     "Inspect native crash or architecture/ABI mismatch",
		}
	case 143:
		return DiagnosticFinding{
			Code:     "non_zero_exit",
			Severity: SeverityWarning,
			Summary:  "Exited (143): terminated by SIGTERM",
			Hint:     "Process exited after receiving SIGTERM",
		}
	default:
		return DiagnosticFinding{
			Code:     "non_zero_exit",
			Severity: SeverityCritical,
			Summary:  fmt.Sprintf("Exited with non-zero code (%d)", code),
			Hint:     "Review recent logs and entrypoint configuration",
		}
	}
}

func diagnoseLogPatterns(lines []string, alreadyOOM bool) []DiagnosticFinding {
	if len(lines) == 0 {
		return nil
	}
	if len(lines) > MaxDiagnosticLogLines {
		lines = lines[len(lines)-MaxDiagnosticLogLines:]
	}

	var (
		hasPortConflict bool
		hasLogOOM       bool
		hasPermError    bool
		hasConnRefused  bool
		hasStartupCrash bool
	)

	scannedBytes := 0
	for i := len(lines) - 1; i >= 0; i-- {
		if scannedBytes >= MaxDiagnosticLogScanBytes {
			break
		}
		line := lines[i]
		remaining := MaxDiagnosticLogScanBytes - scannedBytes
		if len(line) > remaining {
			line = line[len(line)-remaining:]
		}
		scannedBytes += len(line)

		lower := strings.ToLower(strings.TrimSpace(line))
		if lower == "" {
			continue
		}

		if isPortBindError(lower) {
			hasPortConflict = true
			continue
		}
		if !alreadyOOM && isLogOOMError(lower) {
			hasLogOOM = true
		}
		if isPermissionError(lower) {
			hasPermError = true
		}
		if strings.Contains(lower, "connection refused") || strings.Contains(lower, "econnrefused") {
			hasConnRefused = true
		}
		if isStartupCrashError(lower) {
			hasStartupCrash = true
		}
	}

	var findings []DiagnosticFinding
	if hasPortConflict {
		findings = append(findings, DiagnosticFinding{
			Code:     "port_conflict",
			Severity: SeverityCritical,
			Summary:  "Port bind failure / address already in use",
			Hint:     "Check conflicting host ports or privileged port (<1024) permissions",
		})
	}
	if hasLogOOM {
		findings = append(findings, DiagnosticFinding{
			Code:     "log_oom",
			Severity: SeverityCritical,
			Summary:  "Out-of-memory error detected in logs",
			Hint:     "Increase container memory limit or tune runtime heap size",
		})
	}
	if hasPermError {
		findings = append(findings, DiagnosticFinding{
			Code:     "startup_permission_error",
			Severity: SeverityCritical,
			Summary:  "Permission denied error in recent logs",
			Hint:     "Check mounted volume ownership, UID/GID, or capabilities",
		})
	}
	if hasStartupCrash {
		findings = append(findings, DiagnosticFinding{
			Code:     "startup_error",
			Severity: SeverityCritical,
			Summary:  "Startup crash or exec failure in logs",
			Hint:     "Open full logs [L] to inspect stack trace or entrypoint error",
		})
	} else if hasConnRefused {
		findings = append(findings, DiagnosticFinding{
			Code:     "connection_refused",
			Severity: SeverityWarning,
			Summary:  "Connection refused in recent logs",
			Hint:     "Verify upstream service readiness, network, and target port",
		})
	}
	return findings
}

func isPortBindError(lower string) bool {
	if strings.Contains(lower, "address already in use") ||
		strings.Contains(lower, "eaddrinuse") ||
		strings.Contains(lower, "port is already allocated") ||
		strings.Contains(lower, "failed to bind") ||
		strings.Contains(lower, "could not bind") ||
		strings.Contains(lower, "error binding") ||
		strings.Contains(lower, "cannot assign requested address") {
		return true
	}
	if (strings.Contains(lower, "bind:") || strings.Contains(lower, "listen")) &&
		(strings.Contains(lower, "permission denied") || strings.Contains(lower, "eacces")) {
		return true
	}
	return false
}

func isLogOOMError(lower string) bool {
	return strings.Contains(lower, "out of memory") ||
		strings.Contains(lower, "cannot allocate memory") ||
		strings.Contains(lower, "java.lang.outofmemoryerror") ||
		strings.Contains(lower, "oom-killer") ||
		strings.Contains(lower, "oom killer")
}

func isPermissionError(lower string) bool {
	return strings.Contains(lower, "permission denied") ||
		strings.Contains(lower, "operation not permitted") ||
		strings.Contains(lower, "eperm")
}

func isStartupCrashError(lower string) bool {
	if strings.Contains(lower, "panic:") ||
		strings.Contains(lower, "fatal error:") ||
		strings.Contains(lower, "segmentation fault") ||
		strings.Contains(lower, "exec format error") ||
		strings.Contains(lower, "exec user process caused") {
		return true
	}
	if strings.Contains(lower, "no such file or directory") &&
		(strings.Contains(lower, "exec") || strings.Contains(lower, "entrypoint") || strings.Contains(lower, "error") || strings.Contains(lower, "fatal") || strings.Contains(lower, "failed")) {
		return true
	}
	return false
}

func severityRank(sev DiagnosticSeverity) int {
	switch sev {
	case SeverityCritical:
		return 0
	case SeverityWarning:
		return 1
	default:
		return 2
	}
}
