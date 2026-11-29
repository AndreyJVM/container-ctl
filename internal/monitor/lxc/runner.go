package lxc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"sync"
)

// CommandRunner executes a CLI command and returns bounded stdout, stderr, and error.
type CommandRunner func(ctx context.Context, name string, args ...string) (stdout, stderr []byte, err error)

var (
	hooksMu       sync.RWMutex
	lookPathFn    = exec.LookPath
	commandRunner = defaultBoundedRunner
	goosFn        = func() string { return runtime.GOOS }
)

type cappedBuffer struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	limit int64
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.limit <= 0 {
		return c.buf.Write(p)
	}
	remaining := c.limit - int64(c.buf.Len())
	if remaining <= 0 {
		return len(p), nil
	}
	if int64(len(p)) > remaining {
		c.buf.Write(p[:remaining])
		return len(p), nil
	}
	return c.buf.Write(p)
}

func (c *cappedBuffer) Bytes() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]byte, c.buf.Len())
	copy(out, c.buf.Bytes())
	return out
}

func defaultBoundedRunner(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), DefaultTimeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, name, args...) // #nosec G204 - discrete binary and validated args
	stdoutBuf := &cappedBuffer{limit: MaxOutputBytes}
	stderrBuf := &cappedBuffer{limit: MaxOutputBytes}
	cmd.Stdout = stdoutBuf
	cmd.Stderr = stderrBuf
	err := cmd.Run()
	return stdoutBuf.Bytes(), stderrBuf.Bytes(), err
}

func currentGOOS() string {
	hooksMu.RLock()
	fn := goosFn
	hooksMu.RUnlock()
	return fn()
}

func findExecutable(file string) (string, error) {
	hooksMu.RLock()
	fn := lookPathFn
	hooksMu.RUnlock()
	return fn(file)
}

func runCommand(ctx context.Context, name string, args ...string) ([]byte, []byte, error) {
	hooksMu.RLock()
	fn := commandRunner
	hooksMu.RUnlock()
	return fn(ctx, name, args...)
}

// SetLookPathForTesting overrides executable lookup in unit tests and returns a restore callback.
func SetLookPathForTesting(fn func(string) (string, error)) func() {
	hooksMu.Lock()
	orig := lookPathFn
	if fn == nil {
		lookPathFn = exec.LookPath
	} else {
		lookPathFn = fn
	}
	hooksMu.Unlock()
	return func() {
		hooksMu.Lock()
		lookPathFn = orig
		hooksMu.Unlock()
	}
}

// SetCommandRunnerForTesting overrides CLI execution in unit tests and returns a restore callback.
func SetCommandRunnerForTesting(fn CommandRunner) func() {
	hooksMu.Lock()
	orig := commandRunner
	if fn == nil {
		commandRunner = defaultBoundedRunner
	} else {
		commandRunner = fn
	}
	hooksMu.Unlock()
	return func() {
		hooksMu.Lock()
		commandRunner = orig
		hooksMu.Unlock()
	}
}

// SetGOOSForTesting overrides OS detection in unit tests and returns a restore callback.
func SetGOOSForTesting(fn func() string) func() {
	hooksMu.Lock()
	orig := goosFn
	if fn == nil {
		goosFn = func() string { return runtime.GOOS }
	} else {
		goosFn = fn
	}
	hooksMu.Unlock()
	return func() {
		hooksMu.Lock()
		goosFn = orig
		hooksMu.Unlock()
	}
}

func validateContainerName(name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return errors.New("container name cannot be empty")
	}
	if trimmed != name {
		return errors.New("container name cannot have leading or trailing whitespace")
	}
	if strings.HasPrefix(name, "-") {
		return fmt.Errorf("invalid container name %q: leading dash is not allowed", name)
	}
	if strings.ContainsAny(name, " \t\r\n\x00/\\") {
		return fmt.Errorf("invalid container name %q: contains forbidden characters", name)
	}
	return nil
}

func formatCLIError(op, target string, stdout, stderr []byte, err error) error {
	msg := strings.TrimSpace(string(stderr))
	if msg == "" {
		msg = strings.TrimSpace(string(stdout))
	}
	if errors.Is(err, context.DeadlineExceeded) && msg == "" {
		msg = "command timed out"
	}
	switch {
	case msg != "" && target != "" && err != nil:
		return fmt.Errorf("%s %s failed (%w): %s", op, target, err, msg)
	case msg != "" && target != "":
		return fmt.Errorf("%s %s failed: %s", op, target, msg)
	case msg != "" && err != nil:
		return fmt.Errorf("%s failed (%w): %s", op, err, msg)
	case msg != "":
		return fmt.Errorf("%s failed: %s", op, msg)
	case target != "" && err != nil:
		return fmt.Errorf("%s %s failed: %w", op, target, err)
	case err != nil:
		return fmt.Errorf("%s failed: %w", op, err)
	case target != "":
		return fmt.Errorf("%s %s failed: unknown error", op, target)
	default:
		return fmt.Errorf("%s failed: unknown error", op)
	}
}

func isPermissionError(err error, stdout, stderr []byte) bool {
	combined := strings.ToLower(strings.TrimSpace(string(stderr)) + " " + strings.TrimSpace(string(stdout)))
	if err != nil {
		combined += " " + strings.ToLower(err.Error())
	}
	for _, needle := range []string{
		"permission denied",
		"operation not permitted",
		"access denied",
		"must be root",
		"not in the incus",
		"not in the lxd",
		"not permitted",
	} {
		if strings.Contains(combined, needle) {
			return true
		}
	}
	return false
}
