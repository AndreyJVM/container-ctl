package lxc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// DetectBackend checks for available Linux LXC tooling in priority order:
// incus (Incus), lxc (LXD), then lxc-ls (classic LXC utilities).
// On non-Linux hosts it returns BackendNone unless overridden in tests.
func DetectBackend() string {
	if currentGOOS() != "linux" {
		return BackendNone
	}
	if _, err := findExecutable("incus"); err == nil {
		return BackendIncus
	}
	if _, err := findExecutable("lxc"); err == nil {
		return BackendLXD
	}
	if _, err := findExecutable("lxc-ls"); err == nil {
		return BackendClassic
	}
	return BackendNone
}

// IsAvailable reports whether a Linux LXC backend CLI is available on the host.
func IsAvailable() bool {
	return DetectBackend() != BackendNone
}

// AttachCommand returns the interactive shell attach command for a container on the detected backend.
func AttachCommand(name string) string {
	if err := validateContainerName(name); err != nil {
		return ""
	}
	switch DetectBackend() {
	case BackendIncus:
		return fmt.Sprintf("incus exec %s -- sh", name)
	case BackendLXD:
		return fmt.Sprintf("lxc exec %s -- sh", name)
	case BackendClassic:
		return fmt.Sprintf("lxc-attach -n %s", name)
	default:
		return fmt.Sprintf("lxc-attach -n %s", name)
	}
}

// GetSummary queries the detected Linux LXC backend and returns status and discovered containers.
func GetSummary() Summary {
	if currentGOOS() != "linux" {
		return Summary{
			Available: false,
			Status:    StatusNotInstalled,
			Backend:   BackendNone,
			Error:     "Linux LXC monitoring is only supported on Linux hosts",
		}
	}

	backend := DetectBackend()
	if backend == BackendNone {
		return Summary{
			Available: false,
			Status:    StatusNotInstalled,
			Backend:   BackendNone,
			Error:     "no LXC runtime detected (expected incus, lxc, or lxc-ls in $PATH)",
		}
	}

	var (
		containers []Container
		err        error
		permDenied bool
	)

	switch backend {
	case BackendIncus, BackendLXD:
		containers, permDenied, err = listLXDContainers(backend)
	case BackendClassic:
		containers, permDenied, err = listClassicContainers()
	}

	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return Summary{
				Available: false,
				Status:    StatusNotInstalled,
				Backend:   backend,
				Error:     err.Error(),
			}
		}
		status := StatusError
		if permDenied {
			status = StatusPermissionDenied
		}
		return Summary{
			Available: true,
			Status:    status,
			Backend:   backend,
			Error:     err.Error(),
		}
	}

	sort.SliceStable(containers, func(i, j int) bool {
		return strings.ToLower(containers[i].Name) < strings.ToLower(containers[j].Name)
	})

	running := 0
	stopped := 0
	for _, c := range containers {
		if c.State == "running" {
			running++
		} else {
			stopped++
		}
	}

	return Summary{
		Available:         true,
		Status:            StatusAvailable,
		Backend:           backend,
		RunningContainers: running,
		StoppedContainers: stopped,
		Containers:        containers,
	}
}

type rawLXDInstance struct {
	Name         string            `json:"name"`
	Status       string            `json:"status"`
	Type         string            `json:"type"`
	Architecture string            `json:"architecture"`
	CreatedAt    string            `json:"created_at"`
	Config       map[string]string `json:"config"`
	State        *rawLXDState      `json:"state"`
}

type rawLXDState struct {
	Status  string                        `json:"status"`
	PID     int                           `json:"pid"`
	Memory  *rawLXDMemory                 `json:"memory"`
	Network map[string]rawLXDNetworkIface `json:"network"`
}

type rawLXDMemory struct {
	Usage int64 `json:"usage"`
}

type rawLXDNetworkIface struct {
	Addresses []rawLXDAddress `json:"addresses"`
}

type rawLXDAddress struct {
	Family  string `json:"family"`
	Address string `json:"address"`
	Scope   string `json:"scope"`
}

func listLXDContainers(backend string) ([]Container, bool, error) {
	cliBin := "lxc"
	if backend == BackendIncus {
		cliBin = "incus"
	}

	ctx, cancel := context.WithTimeout(context.Background(), DefaultTimeout)
	defer cancel()

	stdout, stderr, err := runCommand(ctx, cliBin, "list", "--format", "json")
	if err != nil {
		return nil, isPermissionError(err, stdout, stderr), formatCLIError("lxc list", backend, stdout, stderr, err)
	}

	containers, parseErr := parseLXDInstancesJSON(stdout, backend)
	if parseErr != nil {
		return nil, false, parseErr
	}
	return containers, false, nil
}

func parseLXDInstancesJSON(data []byte, backend string) ([]Container, error) {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return nil, nil
	}

	var raw []rawLXDInstance
	if err := json.Unmarshal([]byte(trimmed), &raw); err != nil {
		return nil, fmt.Errorf("failed to parse %s JSON output: %w", backend, err)
	}

	containers := make([]Container, 0, len(raw))
	for _, item := range raw {
		stateStr := item.Status
		pid := 0
		var memBytes int64
		var ipv4, ipv6 string

		if item.State != nil {
			if strings.TrimSpace(item.State.Status) != "" {
				stateStr = item.State.Status
			}
			pid = item.State.PID
			if item.State.Memory != nil && item.State.Memory.Usage > 0 {
				memBytes = item.State.Memory.Usage
			}
			ipv4, ipv6 = extractLXDAddresses(item.State.Network)
		}

		cType := strings.ToLower(strings.TrimSpace(item.Type))
		if cType == "" {
			cType = "container"
		}

		autostart := ""
		switch strings.ToLower(strings.TrimSpace(item.Config["boot.autostart"])) {
		case "true", "1", "yes":
			autostart = "yes"
		case "false", "0", "no":
			autostart = "no"
		}

		image := strings.TrimSpace(item.Config["image.description"])
		if image == "" {
			image = strings.TrimSpace(strings.TrimSpace(item.Config["image.os"]) + " " + strings.TrimSpace(item.Config["image.release"]))
		}

		createdAt := strings.TrimSpace(item.CreatedAt)
		if len(createdAt) >= 16 && strings.Contains(createdAt, "T") {
			createdAt = strings.Replace(createdAt[:16], "T", " ", 1)
		}

		containers = append(containers, Container{
			Name:          item.Name,
			State:         normalizeState(stateStr),
			Type:          cType,
			IPv4:          ipv4,
			IPv6:          ipv6,
			PID:           pid,
			MemoryBytes:   memBytes,
			MemoryDisplay: formatMemoryBytes(memBytes),
			Autostart:     autostart,
			Image:         image,
			Architecture:  strings.TrimSpace(item.Architecture),
			CreatedAt:     createdAt,
			Backend:       backend,
		})
	}
	return containers, nil
}

func extractLXDAddresses(network map[string]rawLXDNetworkIface) (ipv4, ipv6 string) {
	if len(network) == 0 {
		return "", ""
	}
	ifaceNames := make([]string, 0, len(network))
	for name := range network {
		if name == "lo" {
			continue
		}
		ifaceNames = append(ifaceNames, name)
	}
	sort.Strings(ifaceNames)

	for _, ifaceName := range ifaceNames {
		iface := network[ifaceName]
		for _, addr := range iface.Addresses {
			scope := strings.ToLower(strings.TrimSpace(addr.Scope))
			if scope == "local" || scope == "link" {
				continue
			}
			switch addr.Family {
			case "inet":
				if ipv4 == "" && strings.TrimSpace(addr.Address) != "" {
					ipv4 = strings.TrimSpace(addr.Address)
				}
			case "inet6":
				if ipv6 == "" && strings.TrimSpace(addr.Address) != "" {
					ipv6 = strings.TrimSpace(addr.Address)
				}
			}
		}
	}
	return ipv4, ipv6
}

func listClassicContainers() ([]Container, bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), DefaultTimeout)
	defer cancel()

	stdout, stderr, err := runCommand(ctx, "lxc-ls", "-1")
	if err != nil {
		return nil, isPermissionError(err, stdout, stderr), formatCLIError("lxc-ls", "", stdout, stderr, err)
	}

	names := parseClassicNameList(string(stdout))
	if len(names) == 0 {
		return nil, false, nil
	}

	containers := make([]Container, len(names))
	hasInfo := false
	if _, infoErr := findExecutable("lxc-info"); infoErr == nil {
		hasInfo = true
	}

	infoLimit := len(names)
	if infoLimit > MaxClassicInfoContainers {
		infoLimit = MaxClassicInfoContainers
	}

	if hasInfo {
		sem := make(chan struct{}, ClassicInfoConcurrency)
		var wg sync.WaitGroup
		for i := 0; i < infoLimit; i++ {
			idx := i
			name := names[idx]
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				infoCtx, infoCancel := context.WithTimeout(ctx, InfoItemTimeout)
				defer infoCancel()

				var infoOut []byte
				infoErr := infoCtx.Err()
				if infoErr == nil {
					infoOut, _, infoErr = runCommand(infoCtx, "lxc-info", "-n", name)
				}
				if infoErr != nil || len(infoOut) == 0 {
					containers[idx] = Container{
						Name:    name,
						State:   "unknown",
						Type:    "lxc",
						Backend: BackendClassic,
					}
					return
				}
				containers[idx] = parseClassicLxcInfo(name, string(infoOut))
			}()
		}
		wg.Wait()
	} else {
		infoLimit = 0
	}

	for i := infoLimit; i < len(names); i++ {
		containers[i] = Container{
			Name:    names[i],
			State:   "unknown",
			Type:    "lxc",
			Backend: BackendClassic,
		}
	}

	return containers, false, nil
}

func parseClassicNameList(output string) []string {
	lines := strings.Split(output, "\n")
	seen := make(map[string]struct{}, len(lines))
	var names []string
	for _, raw := range lines {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		if validateContainerName(name) != nil {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	return names
}

func parseClassicLxcInfo(name, output string) Container {
	c := Container{
		Name:    name,
		State:   "unknown",
		Type:    "lxc",
		Backend: BackendClassic,
	}
	for _, rawLine := range strings.Split(output, "\n") {
		key, val, ok := strings.Cut(rawLine, ":")
		if !ok {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(key))
		v := strings.TrimSpace(val)
		if v == "" {
			continue
		}
		switch k {
		case "state":
			c.State = normalizeState(v)
		case "pid":
			if pid, err := strconv.Atoi(v); err == nil && pid > 0 {
				c.PID = pid
			}
		case "ip":
			if strings.Contains(v, ":") {
				if c.IPv6 == "" {
					c.IPv6 = v
				}
			} else if c.IPv4 == "" {
				c.IPv4 = v
			}
		case "memory use":
			c.MemoryDisplay = v
		}
	}
	return c
}

// GetContainerInfo returns detailed CLI inspection text for a named LXC container.
func GetContainerInfo(name string) (string, error) {
	if err := validateContainerName(name); err != nil {
		return "", err
	}
	if currentGOOS() != "linux" {
		return "", errors.New("Linux LXC operations are only supported on Linux hosts")
	}

	backend := DetectBackend()
	if backend == BackendNone {
		return "", errors.New("no LXC runtime detected in $PATH")
	}

	ctx, cancel := context.WithTimeout(context.Background(), DefaultTimeout)
	defer cancel()

	var (
		stdout, stderr []byte
		err            error
	)
	switch backend {
	case BackendIncus:
		stdout, stderr, err = runCommand(ctx, "incus", "info", "--", name)
	case BackendLXD:
		stdout, stderr, err = runCommand(ctx, "lxc", "info", "--", name)
	case BackendClassic:
		stdout, stderr, err = runCommand(ctx, "lxc-info", "-n", name)
	}
	if err != nil {
		return "", formatCLIError("lxc info", name, stdout, stderr, err)
	}
	return strings.TrimSpace(string(stdout)), nil
}

// StartContainer starts an LXC container by name using the detected Linux LXC backend.
func StartContainer(name string) error {
	return runLifecycleAction("start", name)
}

// StopContainer stops a running LXC container by name using the detected Linux LXC backend.
func StopContainer(name string) error {
	return runLifecycleAction("stop", name)
}

// RestartContainer restarts an LXC container by name using the detected Linux LXC backend.
func RestartContainer(name string) error {
	return runLifecycleAction("restart", name)
}

func runLifecycleAction(action, name string) error {
	if err := validateContainerName(name); err != nil {
		return err
	}
	if currentGOOS() != "linux" {
		return errors.New("Linux LXC operations are only supported on Linux hosts")
	}

	backend := DetectBackend()
	if backend == BackendNone {
		return errors.New("no LXC runtime detected in $PATH")
	}

	ctx, cancel := context.WithTimeout(context.Background(), ActionTimeout)
	defer cancel()

	var (
		bin  string
		args []string
	)
	switch backend {
	case BackendIncus:
		bin = "incus"
		args = []string{action, "--", name}
	case BackendLXD:
		bin = "lxc"
		args = []string{action, "--", name}
	case BackendClassic:
		switch action {
		case "start":
			bin = "lxc-start"
			args = []string{"-n", name, "-d"}
		case "stop":
			bin = "lxc-stop"
			args = []string{"-n", name}
		case "restart":
			bin = "lxc-stop"
			args = []string{"-n", name, "-r"}
		default:
			return fmt.Errorf("unsupported LXC action %q", action)
		}
	default:
		return fmt.Errorf("unsupported LXC backend %q", backend)
	}

	stdout, stderr, err := runCommand(ctx, bin, args...)
	if err != nil {
		return formatCLIError("lxc "+action, name, stdout, stderr, err)
	}
	return nil
}

func normalizeState(state string) string {
	s := strings.ToLower(strings.TrimSpace(state))
	if s == "" {
		return "unknown"
	}
	return s
}

func formatMemoryBytes(b int64) string {
	if b <= 0 {
		return ""
	}
	const unit = 1024.0
	val := float64(b)
	switch {
	case val >= unit*unit*unit:
		return fmt.Sprintf("%.1f GB", val/(unit*unit*unit))
	case val >= unit*unit:
		return fmt.Sprintf("%.1f MB", val/(unit*unit))
	case val >= unit:
		return fmt.Sprintf("%.1f KB", val/unit)
	default:
		return fmt.Sprintf("%d B", b)
	}
}
