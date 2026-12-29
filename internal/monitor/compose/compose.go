package compose

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/AndreyJVM/container-ctl/internal/monitor/docker"
)

const (
	// Project statuses
	StatusRunning = "running"
	StatusPartial = "partial"
	StatusStopped = "stopped"

	// Localized status displays
	StatusDisplayRunning = "Running"
	StatusDisplayPartial = "Partial"
	StatusDisplayStopped = "Stopped"

	// Action names for Compose CLI commands
	ActionRestart = "restart"
	ActionStop    = "stop"
	ActionStart   = "start"
	ActionDown    = "down"

	// Tail and timeout defaults
	defaultTailLines       = 100
	minPerContainerTail    = 20
	composeLogsTimeout     = 10 * time.Second
	composeRestartTimeout  = 30 * time.Second
	emptyProjectLogsNotice = "Project service logs are empty or the services produced no output."
	logTruncationNotice    = "\n... [logs truncated at 4 MiB limit]"
	containerStateRunning  = "running"
)

type cappedBuffer struct {
	mu        sync.Mutex
	buf       bytes.Buffer
	limit     int64
	truncated bool
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.limit <= 0 {
		return c.buf.Write(p)
	}
	remaining := c.limit - int64(c.buf.Len())
	if remaining <= 0 {
		c.truncated = true
		return len(p), nil
	}
	if int64(len(p)) > remaining {
		c.buf.Write(p[:remaining])
		c.truncated = true
		return len(p), nil
	}
	return c.buf.Write(p)
}

func runBoundedCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	cmd := exec.CommandContext(ctx, name, args...)
	outBuf := &cappedBuffer{limit: docker.MaxLogReadBytes + 1}
	cmd.Stdout = outBuf
	cmd.Stderr = outBuf
	err := cmd.Run()
	return outBuf.buf.Bytes(), err
}

func composeOpAndProject(args []string) (op string, project string) {
	op = "compose command"
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "-p" && i+1 < len(args) {
			project = args[i+1]
			i++
			continue
		}
		if strings.HasPrefix(arg, "-") {
			continue
		}
		op = "compose " + arg
		break
	}
	return op, project
}

func composeFallbackTimeout(args []string) time.Duration {
	op, _ := composeOpAndProject(args)
	if op == "compose logs" {
		return composeLogsTimeout
	}
	return composeRestartTimeout
}

func capComposeLogOutput(raw string, limit int64) string {
	if limit <= 0 || int64(len(raw)) <= limit {
		return raw
	}
	return raw[:limit] + logTruncationNotice
}

var (
	composeRunnerMu      sync.RWMutex
	composeCommandRunner = runComposeCommand
)

func runCompose(ctx context.Context, args ...string) ([]byte, error) {
	composeRunnerMu.RLock()
	runner := composeCommandRunner
	composeRunnerMu.RUnlock()
	return runner(ctx, args...)
}

// SetComposeCommandRunnerForTesting sets a mock runner for Compose commands in tests.
func SetComposeCommandRunnerForTesting(fn func(ctx context.Context, args ...string) ([]byte, error)) func() {
	composeRunnerMu.Lock()
	prev := composeCommandRunner
	composeCommandRunner = fn
	composeRunnerMu.Unlock()
	return func() {
		composeRunnerMu.Lock()
		composeCommandRunner = prev
		composeRunnerMu.Unlock()
	}
}

// ComposeService represents a service container inside a Compose project.
type ComposeService struct {
	Name          string
	ContainerName string
	Image         string
	State         string
	Status        string
	Ports         string
}

// ComposeProject represents a Docker Compose stack/project with aggregated health.
type ComposeProject struct {
	Name            string
	Status          string // "running", "partial", "stopped"
	StatusDisplay   string
	TotalServices   int
	RunningServices int
	Services        []ComposeService
}

// GetComposeProjects groups containers into Docker Compose projects and computes aggregate statuses.
func GetComposeProjects(containers []docker.ContainerItem) []ComposeProject {
	projectsMap := make(map[string]*ComposeProject)

	for _, c := range containers {
		if c.ComposeProject == "" {
			continue
		}

		proj, ok := projectsMap[c.ComposeProject]
		if !ok {
			proj = &ComposeProject{
				Name: c.ComposeProject,
			}
			projectsMap[c.ComposeProject] = proj
		}

		svcName := c.ComposeService
		if svcName == "" {
			svcName = c.Name
		}

		proj.Services = append(proj.Services, ComposeService{
			Name:          svcName,
			ContainerName: c.Name,
			Image:         c.Image,
			State:         c.State,
			Status:        c.Status,
			Ports:         c.Ports,
		})
	}

	res := make([]ComposeProject, 0, len(projectsMap))
	for _, proj := range projectsMap {
		proj.TotalServices = len(proj.Services)
		running := 0
		for _, s := range proj.Services {
			if s.State == containerStateRunning {
				running++
			}
		}
		proj.RunningServices = running

		// Deterministic sort of services within each project
		slices.SortFunc(proj.Services, func(a, b ComposeService) int {
			if n := strings.Compare(a.Name, b.Name); n != 0 {
				return n
			}
			return strings.Compare(a.ContainerName, b.ContainerName)
		})

		switch {
		case running == proj.TotalServices && proj.TotalServices > 0:
			proj.Status = StatusRunning
			proj.StatusDisplay = StatusDisplayRunning
		case running > 0:
			proj.Status = StatusPartial
			proj.StatusDisplay = StatusDisplayPartial
		default:
			proj.Status = StatusStopped
			proj.StatusDisplay = StatusDisplayStopped
		}

		res = append(res, *proj)
	}

	slices.SortFunc(res, func(a, b ComposeProject) int {
		return strings.Compare(a.Name, b.Name)
	})

	return res
}

// filterContainersByProject filters containers belonging to the specified Compose project.
func filterContainersByProject(containers []docker.ContainerItem, projectName string) []docker.ContainerItem {
	projectName = strings.TrimSpace(projectName)
	if projectName == "" {
		return nil
	}
	var res []docker.ContainerItem
	for _, c := range containers {
		if c.ComposeProject == projectName {
			res = append(res, c)
		}
	}
	return res
}

// runComposeCommand executes a Docker Compose CLI command with fallback to standalone docker-compose.
func runComposeCommand(ctx context.Context, args ...string) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	op, project := composeOpAndProject(args)

	if _, err := docker.ExecLookPath("docker"); err == nil {
		// Select an available Compose implementation before sending any
		// lifecycle command. Never retry a partially completed mutation.
		if op != "compose logs" {
			if _, probeErr := runBoundedCommand(ctx, "docker", "compose", "version"); probeErr != nil {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				if _, lookupErr := docker.ExecLookPath("docker-compose"); lookupErr == nil {
					out, runErr := runBoundedCommand(ctx, "docker-compose", args...)
					if runErr != nil {
						return out, docker.FormatCLIError(op, project, out, runErr)
					}
					return out, nil
				}
				return nil, fmt.Errorf("Compose unavailable (%v): %w", probeErr, exec.ErrNotFound)
			}
		}
		out, cErr := runBoundedCommand(ctx, "docker", append([]string{"compose"}, args...)...)
		if cErr == nil {
			return out, nil
		}
		// Only retry reads. A failed lifecycle command may already have affected services.
		if op != "compose logs" {
			return out, docker.FormatCLIError(op, project, out, cErr)
		}
		if ctx.Err() == nil {
			if _, dcErr := docker.ExecLookPath("docker-compose"); dcErr == nil {
				fbCtx, fbCancel := context.WithTimeout(context.Background(), composeFallbackTimeout(args))
				defer fbCancel()
				dcOut, errDC := runBoundedCommand(fbCtx, "docker-compose", args...)
				if errDC == nil {
					return dcOut, nil
				}
				return dcOut, docker.FormatCLIError(op, project, dcOut, errDC)
			}
		}
		return out, docker.FormatCLIError(op, project, out, cErr)
	}

	if _, dcErr := docker.ExecLookPath("docker-compose"); dcErr == nil {
		dcOut, errDC := runBoundedCommand(ctx, "docker-compose", args...)
		if errDC == nil {
			return dcOut, nil
		}
		return dcOut, docker.FormatCLIError(op, project, dcOut, errDC)
	}

	return nil, exec.ErrNotFound
}

// GetComposeProjectLogs retrieves aggregated logs for all services in a Compose project.
func GetComposeProjectLogs(projectName string, containers []docker.ContainerItem, tailLines int) (string, error) {
	projectName = strings.TrimSpace(projectName)
	if projectName == "" {
		return "", fmt.Errorf("compose project name cannot be empty")
	}
	if tailLines <= 0 {
		tailLines = defaultTailLines
	}

	// 1. Attempt via Docker Compose CLI
	var cliErr error
	ctx, cancel := context.WithTimeout(context.Background(), composeLogsTimeout)
	defer cancel()
	out, err := runCompose(ctx, "-p", projectName, "logs", "--tail", strconv.Itoa(tailLines))
	if err == nil && len(strings.TrimSpace(string(out))) > 0 {
		return capComposeLogOutput(string(out), docker.MaxLogReadBytes), nil
	}
	cliErr = err

	// 2. Fallback: fetch logs concurrently across identified project containers
	projectContainers := filterContainersByProject(containers, projectName)
	if len(projectContainers) == 0 {
		if cliErr != nil {
			return "", fmt.Errorf("containers for project %q were not found (%w)", projectName, cliErr)
		}
		return "", fmt.Errorf("containers for project %q were not found", projectName)
	}

	perContainerTail := tailLines / len(projectContainers)
	if perContainerTail < minPerContainerTail {
		perContainerTail = minPerContainerTail
	}

	type containerLogEntry struct {
		name string
		logs string
		err  error
	}

	// Keep only one small ordered batch in memory, regardless of project size.
	var sb strings.Builder
	var firstErr error
	failed := 0
	truncated := false
batches:
	for group := range slices.Chunk(projectContainers, composeConcurrency) {
		entries := make([]containerLogEntry, len(group))
		var wg sync.WaitGroup
		for i, c := range group {
			wg.Go(func() {
				logs, e := docker.GetContainerLogs(c.ID, perContainerTail)
				entries[i] = containerLogEntry{c.Name, logs, e}
			})
		}
		wg.Wait()
		for _, entry := range entries {
			if entry.err != nil {
				failed++
				if firstErr == nil {
					firstErr = fmt.Errorf("%s: %w", entry.name, entry.err)
				}
				continue
			}
			text := strings.TrimSpace(entry.logs)
			if text == "" {
				continue
			}
			for line := range strings.SplitSeq(text, "\n") {
				if int64(sb.Len()+len(entry.name)+len(line)+4) > docker.MaxLogReadBytes {
					truncated = true
					break batches
				}
				sb.WriteString(entry.name)
				sb.WriteString(" | ")
				sb.WriteString(line)
				sb.WriteByte('\n')
			}
		}
	}
	if failed == len(projectContainers) {
		return "", fmt.Errorf("logs unavailable for %s (%d sources): %w", projectName, failed, firstErr)
	}
	if truncated {
		sb.WriteString(strings.TrimPrefix(logTruncationNotice, "\n"))
	}
	if failed > 0 {
		fmt.Fprintf(&sb, "\n[logs unavailable from %d source(s)]", failed)
	}
	if sb.Len() == 0 {
		return emptyProjectLogsNotice, nil
	}
	return sb.String(), nil
}

const composeConcurrency = 4

// executeComposeProjectAction executes a project-level lifecycle action via CLI with fallback to per-container handler.
func executeComposeProjectAction(projectName, actionName string, containers []docker.ContainerItem, fallbackFn func(id string) error) error {
	projectName = strings.TrimSpace(projectName)
	projectContainers := filterContainersByProject(containers, projectName)
	if len(projectContainers) == 0 {
		return fmt.Errorf("no containers found for project %q", projectName)
	}

	// 1. Attempt via Docker Compose CLI
	ctx, cancel := context.WithTimeout(context.Background(), composeRestartTimeout)
	defer cancel()
	_, err := runCompose(ctx, "-p", projectName, actionName)
	if err == nil || !errors.Is(err, exec.ErrNotFound) {
		return err
	}
	if actionName == ActionDown {
		return fmt.Errorf("compose down requires Compose to remove project networks: %w", err)
	}

	// 2. Fallback: execute action concurrently for each container in the project
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []string
	)
	slots := make(chan struct{}, composeConcurrency)
	for _, c := range projectContainers {
		slots <- struct{}{}
		wg.Add(1)
		go func(cnt docker.ContainerItem) {
			defer wg.Done()
			defer func() { <-slots }()
			if err := fallbackFn(cnt.ID); err != nil {
				mu.Lock()
				errs = append(errs, fmt.Sprintf("%s: %v", cnt.Name, err))
				mu.Unlock()
			}
		}(c)
	}
	wg.Wait()

	if len(errs) > 0 {
		slices.Sort(errs)
		var actionTitle string
		switch actionName {
		case ActionRestart:
			actionTitle = "restart"
		case ActionStop:
			actionTitle = "stop"
		case ActionStart:
			actionTitle = "start"
		case ActionDown:
			actionTitle = "down"
		default:
			actionTitle = actionName
		}
		return fmt.Errorf("%s errors: %s", actionTitle, strings.Join(errs, "; "))
	}
	return nil
}

// RestartComposeProject restarts all containers in a Compose project.
func RestartComposeProject(projectName string, containers []docker.ContainerItem) error {
	return executeComposeProjectAction(projectName, ActionRestart, containers, docker.RestartContainer)
}

// StopComposeProject stops all containers in a Compose project.
func StopComposeProject(projectName string, containers []docker.ContainerItem) error {
	return executeComposeProjectAction(projectName, ActionStop, containers, docker.StopContainer)
}

// StartComposeProject starts all containers in a Compose project.
func StartComposeProject(projectName string, containers []docker.ContainerItem) error {
	return executeComposeProjectAction(projectName, ActionStart, containers, docker.StartContainer)
}

// DownComposeProject requires Compose for complete network and container teardown.
func DownComposeProject(projectName string, containers []docker.ContainerItem) error {
	return executeComposeProjectAction(projectName, ActionDown, containers, nil)
}
