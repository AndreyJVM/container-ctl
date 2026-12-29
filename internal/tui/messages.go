package tui

import (
	"time"

	"github.com/AndreyJVM/container-ctl/internal/monitor"
	"github.com/AndreyJVM/container-ctl/internal/tui/actions"
)

// tickMsg signals a periodic refresh timer tick.
type tickMsg time.Time

// execFinishedMsg is returned when an interactive container exec/attach session ends.
type execFinishedMsg struct {
	containerName string
	err           error
}

// NewExecFinishedMsg constructs an execFinishedMsg for testing.
func NewExecFinishedMsg(containerName string, err error) any {
	return execFinishedMsg{containerName: containerName, err: err}
}

type embeddedShellOutputMsg struct {
	session embeddedShellSession
	data    []byte
	err     error
}

// NewEmbeddedShellOutputMsg constructs an embeddedShellOutputMsg for tests.
func NewEmbeddedShellOutputMsg(session EmbeddedShellSession, data []byte, err error) any {
	return embeddedShellOutputMsg{session: session, data: data, err: err}
}

type embeddedShellExitedMsg struct {
	session embeddedShellSession
	err     error
}

// NewEmbeddedShellExitedMsg constructs an embeddedShellExitedMsg for tests.
func NewEmbeddedShellExitedMsg(session EmbeddedShellSession, err error) any {
	return embeddedShellExitedMsg{session: session, err: err}
}

// dataFetchedMsg delivers freshly gathered metrics and container lists across all domains.
type dataFetchedMsg = actions.DataFetchedMsg

// actionFinishedMsg is returned upon completion of an async container or compose operation.
type actionFinishedMsg = actions.FinishedMsg

// exportResultMsg is returned upon completion of an async sanitized file export.
type exportResultMsg = actions.ExportResultMsg

// logsFetchedMsg is dispatched asynchronously when container or service logs are retrieved.
type logsFetchedMsg struct {
	generation uint64
	targetName string
	targetID   string
	lines      []string
	err        error
	refresh    bool
}

// NewLogsFetchedMsg constructs a logsFetchedMsg for testing.
func NewLogsFetchedMsg(name, id string, lines []string, err error, refresh bool) any {
	return logsFetchedMsg{targetName: name, targetID: id, lines: lines, err: err, refresh: refresh}
}

// inspectFetchedMsg is dispatched asynchronously when container, network, or volume details are retrieved.
type inspectFetchedMsg struct {
	generation  uint64
	targetID    string
	detail      monitor.ContainerDetail
	customTitle string
	customLines []string
	copyID      string
	err         error
}

// NewInspectFetchedMsg constructs an inspectFetchedMsg for testing.
func NewInspectFetchedMsg(targetID string, detail monitor.ContainerDetail, customTitle string, customLines []string, copyID string, err error) any {
	return inspectFetchedMsg{
		targetID:    targetID,
		detail:      detail,
		customTitle: customTitle,
		customLines: customLines,
		copyID:      copyID,
		err:         err,
	}
}

// diskUsageFetchedMsg is dispatched asynchronously when Docker disk usage is retrieved for the prune modal.
type diskUsageFetchedMsg struct {
	usage monitor.DockerDiskUsage
	err   error
}
