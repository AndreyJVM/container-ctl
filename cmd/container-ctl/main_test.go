package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestParseFlags_Defaults(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cfg, err := parseFlags([]string{}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.interval != defaultInterval {
		t.Errorf("expected interval %v, got %v", defaultInterval, cfg.interval)
	}
	if cfg.initialTab != defaultTab {
		t.Errorf("expected initialTab %d, got %d", defaultTab, cfg.initialTab)
	}
	if cfg.showVersion {
		t.Errorf("expected showVersion to be false")
	}
}

func TestParseFlags_CustomValues(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		wantInterval time.Duration
		wantTab      int
	}{
		{
			name:         "short flags numeric",
			args:         []string{"-i", "1s", "-t", "4"},
			wantInterval: 1 * time.Second,
			wantTab:      4,
		},
		{
			name:         "long flags numeric",
			args:         []string{"--interval", "500ms", "--tab", "2"},
			wantInterval: 500 * time.Millisecond,
			wantTab:      2,
		},
		{
			name:         "named tab docker",
			args:         []string{"-t", "docker"},
			wantInterval: defaultInterval,
			wantTab:      1,
		},
		{
			name:         "named tab images",
			args:         []string{"-t", "images"},
			wantInterval: defaultInterval,
			wantTab:      2,
		},
		{
			name:         "named tab compose",
			args:         []string{"--tab", "compose"},
			wantInterval: defaultInterval,
			wantTab:      3,
		},
		{
			name:         "named tab swarm",
			args:         []string{"-t", "swarm"},
			wantInterval: defaultInterval,
			wantTab:      6,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			cfg, err := parseFlags(tt.args, &stdout, &stderr)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cfg.interval != tt.wantInterval {
				t.Errorf("expected interval %v, got %v", defaultInterval, cfg.interval)
			}
			if cfg.initialTab != tt.wantTab {
				t.Errorf("expected initialTab %d, got %d", tt.wantTab, cfg.initialTab)
			}
		})
	}
}

func TestParseFlags_EnvVariables(t *testing.T) {
	origInterval := os.Getenv("DOCKPULSE_INTERVAL")
	origTab := os.Getenv("DOCKPULSE_TAB")
	defer func() {
		os.Setenv("DOCKPULSE_INTERVAL", origInterval)
		os.Setenv("DOCKPULSE_TAB", origTab)
	}()

	os.Setenv("DOCKPULSE_INTERVAL", "3s")
	os.Setenv("DOCKPULSE_TAB", "compose")

	var stdout, stderr bytes.Buffer
	cfg, err := parseFlags([]string{}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.interval != 3*time.Second {
		t.Errorf("expected interval from env 3s, got %v", cfg.interval)
	}
	if cfg.initialTab != 3 {
		t.Errorf("expected tab from env 3 (compose), got %d", cfg.initialTab)
	}
	if cfg.showSwarm {
		t.Errorf("expected showSwarm to be false by default")
	}

	// CLI flags must override env variables
	cfgOverridden, err := parseFlags([]string{"-i", "500ms", "-t", "swarm"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfgOverridden.interval != 500*time.Millisecond {
		t.Errorf("expected overridden interval 500ms, got %v", cfgOverridden.interval)
	}
	if cfgOverridden.initialTab != 6 {
		t.Errorf("expected overridden tab 6 (swarm), got %d", cfgOverridden.initialTab)
	}
	if !cfgOverridden.showSwarm {
		t.Errorf("expected showSwarm to be true when initial tab is swarm")
	}

	// Test DOCKPULSE_SHOW_SWARM env
	origShowSwarm := os.Getenv("DOCKPULSE_SHOW_SWARM")
	defer os.Setenv("DOCKPULSE_SHOW_SWARM", origShowSwarm)
	os.Setenv("DOCKPULSE_SHOW_SWARM", "true")

	cfgSwarmEnv, err := parseFlags([]string{}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfgSwarmEnv.showSwarm {
		t.Errorf("expected showSwarm=true from DOCKPULSE_SHOW_SWARM env")
	}
}

func TestParseTab(t *testing.T) {
	tests := []struct {
		input   string
		want    int
		wantErr bool
	}{
		{"1", 1, false},
		{"docker", 1, false},
		{"2", 2, false},
		{"images", 2, false},
		{"image", 2, false},
		{"3", 3, false},
		{"compose", 3, false},
		{"4", 4, false},
		{"networks", 4, false},
		{"5", 5, false},
		{"volumes", 5, false},
		{"6", 6, false},
		{"swarm", 6, false},
		{"7", 7, false},
		{"lxc", 7, false},
		{"host", 0, true},
		{"8", 0, true},
		{"unknown", 0, true},
		{"", 0, true},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := parseTab(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("parseTab(%q) error = %v, wantErr = %v", tt.input, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("parseTab(%q) = %d, want = %d", tt.input, got, tt.want)
			}
		})
	}
}

func TestParseTabUsesDockerFocusedTabs(t *testing.T) {
	tests := []struct {
		input string
		want  int
	}{
		{input: "1", want: 1},
		{input: "docker", want: 1},
		{input: "2", want: 2},
		{input: "images", want: 2},
		{input: "3", want: 3},
		{input: "compose", want: 3},
		{input: "4", want: 4},
		{input: "networks", want: 4},
		{input: "5", want: 5},
		{input: "volumes", want: 5},
		{input: "6", want: 6},
		{input: "swarm", want: 6},
		{input: "7", want: 7},
		{input: "lxc", want: 7},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := parseTab(tt.input)
			if err != nil {
				t.Fatalf("parseTab(%q) returned an error: %v", tt.input, err)
			}
			if got != tt.want {
				t.Fatalf("parseTab(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}

	if _, err := parseTab("host"); err == nil {
		t.Fatal("expected the removed host tab name to be rejected")
	}
	if _, err := parseTab("8"); err == nil {
		t.Fatal("expected tab 8 to be rejected")
	}
}

func TestParseTabSupportsDockerResources(t *testing.T) {
	tests := []struct {
		input string
		want  int
	}{
		{input: "images", want: 2},
		{input: "networks", want: 4},
		{input: "5", want: 5},
		{input: "volumes", want: 5},
		{input: "6", want: 6},
		{input: "swarm", want: 6},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := parseTab(tt.input)
			if err != nil {
				t.Fatalf("parseTab(%q) returned an error: %v", tt.input, err)
			}
			if got != tt.want {
				t.Fatalf("parseTab(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}

func TestParseFlags_PositionalArgsError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := parseFlags([]string{"extra-arg"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected error for positional arguments, got nil")
	}
	if !strings.Contains(err.Error(), "unknown positional arguments") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestParseFlags_RejectsLanguageFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := parseFlags([]string{"--lang", "fr"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected the removed --lang flag to be rejected")
	}
	if !strings.Contains(err.Error(), "flag provided but not defined: -lang") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateConfig(t *testing.T) {
	tests := []struct {
		name    string
		cfg     config
		wantErr bool
	}{
		{
			name:    "valid defaults",
			cfg:     config{interval: 2 * time.Second, initialTab: 1},
			wantErr: false,
		},
		{
			name:    "valid boundary values",
			cfg:     config{interval: 100 * time.Millisecond, initialTab: 7},
			wantErr: false,
		},
		{
			name:    "interval too small",
			cfg:     config{interval: 50 * time.Millisecond, initialTab: 1},
			wantErr: true,
		},
		{
			name:    "interval negative",
			cfg:     config{interval: -1 * time.Second, initialTab: 1},
			wantErr: true,
		},
		{
			name:    "tab too low",
			cfg:     config{interval: 1 * time.Second, initialTab: 0},
			wantErr: true,
		},
		{
			name:    "tab too high",
			cfg:     config{interval: 1 * time.Second, initialTab: 8},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateConfig(&tt.cfg)
			if (err != nil) != tt.wantErr {
				t.Errorf("validateConfig() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}

	if err := validateConfig(nil); err == nil {
		t.Error("expected error for validateConfig(nil), got nil")
	}
}

func TestRun_Help(t *testing.T) {
	for _, flag := range []string{"-h", "--help"} {
		var stdout, stderr bytes.Buffer
		err := run([]string{flag}, &stdout, &stderr)
		if err != nil {
			t.Fatalf("expected nil error for %s, got: %v", flag, err)
		}
		output := stdout.String()
		if !strings.Contains(output, "container-ctl") || !strings.Contains(output, "Usage:") {
			t.Errorf("expected usage info in stdout for %s, got: %s", flag, output)
		}
	}
}

func TestRun_Version(t *testing.T) {
	for _, flag := range []string{"-v", "--version"} {
		var stdout, stderr bytes.Buffer
		err := run([]string{flag}, &stdout, &stderr)
		if err != nil {
			t.Fatalf("expected nil error for %s, got: %v", flag, err)
		}
		output := stdout.String()
		if !strings.Contains(output, "container-ctl") || !strings.Contains(output, version) {
			t.Errorf("expected version info in stdout for %s, got: %s", flag, output)
		}
	}
}

func TestRun_Version_WithCorruptedConfig(t *testing.T) {
	badConfigFile, err := os.CreateTemp("", "bad-config-*.yaml")
	if err != nil {
		t.Fatalf("temp file error: %v", err)
	}
	defer os.Remove(badConfigFile.Name())
	badConfigFile.WriteString("invalid: [yaml: broken: {{")
	badConfigFile.Close()

	var stdout, stderr bytes.Buffer
	err = run([]string{"-c", badConfigFile.Name(), "-v"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("expected version check to succeed despite broken config file, got: %v", err)
	}
	if !strings.Contains(stdout.String(), version) {
		t.Errorf("expected version %q in stdout, got: %s", version, stdout.String())
	}
}

func TestRun_ValidationFailure(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := run([]string{"--tab", "99"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected error for invalid tab, got nil")
	}
	if !strings.Contains(err.Error(), "invalid initial tab") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestRun_TerminalCheck(t *testing.T) {
	origIsTerminal := isTerminal
	defer func() { isTerminal = origIsTerminal }()

	// Non-terminal check.
	isTerminal = func(_ uintptr) bool {
		return false
	}

	var stdout, stderr bytes.Buffer
	err := run([]string{}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected error when running outside of interactive terminal, got nil")
	}
	if !strings.Contains(err.Error(), "requires an interactive terminal (TTY)") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestRun_ProgramExecution(t *testing.T) {
	origRunProgram := runProgram
	origIsTerminal := isTerminal
	defer func() {
		runProgram = origRunProgram
		isTerminal = origIsTerminal
	}()

	isTerminal = func(_ uintptr) bool {
		return true
	}

	var executed bool
	runProgram = func(_ tea.Model) error {
		executed = true
		return nil
	}

	var stdout, stderr bytes.Buffer
	err := run([]string{"-i", "1s", "-t", "2"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !executed {
		t.Error("expected runProgram to be called")
	}

	// Test program error propagation
	expectedErr := errors.New("tui failed")
	runProgram = func(_ tea.Model) error {
		return expectedErr
	}

	err = run([]string{}, &stdout, &stderr)
	if !errors.Is(err, expectedErr) {
		t.Errorf("expected error %v, got %v", expectedErr, err)
	}
}

func TestRun_PrintConfig(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := run([]string{"--print-config"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	out := stdout.String()
	if !strings.Contains(out, "interval:") || !strings.Contains(out, "initial_tab:") {
		t.Errorf("expected config output in stdout, got: %s", out)
	}
}

func TestRun_InitConfig(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "container-ctl-main-init-*")
	if err != nil {
		t.Fatalf("temp dir error: %v", err)
	}
	defer os.RemoveAll(tempDir)

	target := filepath.Join(tempDir, "config.yaml")

	var stdout, stderr bytes.Buffer
	err = run([]string{"--config", target, "--init-config"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("unexpected error initializing config: %v", err)
	}

	if !strings.Contains(stdout.String(), "Configuration file initialized at:") {
		t.Errorf("expected success message, got: %s", stdout.String())
	}

	if _, err := os.Stat(target); err != nil {
		t.Errorf("expected config file to exist at %s, got error: %v", target, err)
	}

	// Repeat without --force should fail
	stdout.Reset()
	stderr.Reset()
	err = run([]string{"--config", target, "--init-config"}, &stdout, &stderr)
	if err == nil {
		t.Fatalf("expected error when initializing over existing config without --force, got success")
	}

	// Repeat with --force should succeed
	stdout.Reset()
	stderr.Reset()
	err = run([]string{"--config", target, "--init-config", "--force"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("unexpected error initializing with --force: %v", err)
	}

	// Repeat with -f should succeed
	stdout.Reset()
	stderr.Reset()
	err = run([]string{"-c", target, "--init-config", "-f"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("unexpected error initializing with -f: %v", err)
	}
}

func TestParseFlags_ConfigFileAndOverrides(t *testing.T) {
	yamlContent := `
interval: 4s
initial_tab: compose
show_swarm: false
docker:
  socket_path: /from-file.sock
ui:
  only_unused_images: true
  default_sort: mem
`
	tmpFile, err := os.CreateTemp("", "container-ctl-main-*.yaml")
	if err != nil {
		t.Fatalf("temp file error: %v", err)
	}
	defer os.Remove(tmpFile.Name())
	tmpFile.WriteString(yamlContent)
	tmpFile.Close()

	var stdout, stderr bytes.Buffer
	// Test config file values loaded
	cfg, err := parseFlags([]string{"-c", tmpFile.Name()}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}

	if cfg.interval != 4*time.Second {
		t.Errorf("expected interval 4s from file, got %v", cfg.interval)
	}
	if cfg.initialTab != 3 {
		t.Errorf("expected tab 3 from file, got %d", cfg.initialTab)
	}
	if cfg.appConfig.Docker.SocketPath != "/from-file.sock" {
		t.Errorf("expected socket path /from-file.sock, got %s", cfg.appConfig.Docker.SocketPath)
	}
	if !cfg.appConfig.UI.OnlyUnusedImages {
		t.Errorf("expected only_unused_images true from file")
	}
	if cfg.appConfig.UI.DefaultSort != "mem" {
		t.Errorf("expected default_sort mem from file, got %s", cfg.appConfig.UI.DefaultSort)
	}

	// Test CLI flags override config file
	cfgOverridden, err := parseFlags([]string{"-c", tmpFile.Name(), "-i", "1s", "-t", "volumes"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if cfgOverridden.interval != 1*time.Second {
		t.Errorf("expected overridden interval 1s, got %v", cfgOverridden.interval)
	}
	if cfgOverridden.initialTab != 5 {
		t.Errorf("expected overridden tab 5, got %d", cfgOverridden.initialTab)
	}
}

func TestMain_Success(t *testing.T) {
	origArgs := os.Args
	defer func() { os.Args = origArgs }()

	os.Args = []string{"container-ctl", "--version"}
	main()
}

func TestMain_Error(t *testing.T) {
	origArgs := os.Args
	origExit := osExit
	defer func() {
		os.Args = origArgs
		osExit = origExit
	}()

	var exitCode int
	osExit = func(code int) {
		exitCode = code
	}

	os.Args = []string{"container-ctl", "--invalid-unknown-flag"}
	main()

	if exitCode != 1 {
		t.Errorf("expected exit code 1 on error, got %d", exitCode)
	}
}

func TestRun_InteractiveSession_Success(t *testing.T) {
	yamlContent := `
interval: 2s
initial_tab: 2
show_swarm: true
docker:
  socket_path: /custom-test.sock
ui:
  only_unused_images: true
  default_sort: cpu
modules:
  docker:
    enabled: true
`
	tmpFile, err := os.CreateTemp("", "container-ctl-run-*.yaml")
	if err != nil {
		t.Fatalf("temp file error: %v", err)
	}
	defer os.Remove(tmpFile.Name())
	_, _ = tmpFile.WriteString(yamlContent)
	_ = tmpFile.Close()

	origIsTerm := isTerminal
	origRunProg := runProgram
	defer func() {
		isTerminal = origIsTerm
		runProgram = origRunProg
	}()

	isTerminal = func(_ uintptr) bool { return true }
	programCalled := false
	runProgram = func(model tea.Model) error {
		programCalled = true
		if model == nil {
			t.Errorf("expected non-nil model passed to runProgram")
		}
		return nil
	}

	var stdout, stderr bytes.Buffer
	err = run([]string{"-c", tmpFile.Name(), "--show-swarm"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("unexpected error running interactive session: %v", err)
	}
	if !programCalled {
		t.Errorf("expected runProgram to be called")
	}
}

func TestRun_PrintConfig_CWDWarning(t *testing.T) {
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd error: %v", err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	origHome := os.Getenv("HOME")
	origXDG := os.Getenv("XDG_CONFIG_HOME")
	origEnvCfg := os.Getenv("DOCKPULSE_CONFIG")
	defer func() {
		_ = os.Setenv("HOME", origHome)
		_ = os.Setenv("XDG_CONFIG_HOME", origXDG)
		_ = os.Setenv("DOCKPULSE_CONFIG", origEnvCfg)
	}()

	tmpHome := t.TempDir()
	tmpWork := t.TempDir()
	_ = os.Setenv("HOME", tmpHome)
	_ = os.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpHome, ".config"))
	_ = os.Unsetenv("DOCKPULSE_CONFIG")

	cwdFile := filepath.Join(tmpWork, "container-ctl.yaml")
	if err := os.WriteFile(cwdFile, []byte("interval: 3s\n"), 0600); err != nil {
		t.Fatalf("write cwd file: %v", err)
	}
	if err := os.Chdir(tmpWork); err != nil {
		t.Fatalf("chdir error: %v", err)
	}

	var stdout, stderr bytes.Buffer
	if err := run([]string{"--print-config"}, &stdout, &stderr); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := stdout.String()
	if !strings.Contains(out, "# Warning: auto-loaded config from current directory (container-ctl.yaml)") {
		t.Errorf("expected CWD auto-load warning in --print-config output, got:\n%s", out)
	}
}
