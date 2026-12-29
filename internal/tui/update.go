package tui

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/AndreyJVM/container-ctl/internal/tui/actions"
	"github.com/AndreyJVM/container-ctl/internal/tui/modals"
	tea "github.com/charmbracelet/bubbletea"
)

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case embeddedShellOutputMsg:
		return m.handleEmbeddedShellOutput(msg)

	case embeddedShellExitedMsg:
		return m.handleEmbeddedShellExited(msg)

	case execFinishedMsg:
		return m.handleExecFinished(msg)

	case actions.FinishedMsg:
		return m.handleActionResult(msg.Err, msg.Message, msg.Refresh)

	case actions.ExportResultMsg:
		if msg.Err != nil {
			m.showToast(fmt.Sprintf("Export error: %v", msg.Err))
		} else {
			m.showToast(fmt.Sprintf("Exported %s (%s)", msg.Path, msg.Summary))
		}
		return m, nil

	case logsFetchedMsg:
		if msg.generation != 0 && msg.generation != m.modalGeneration {
			return m, nil
		}
		if msg.refresh && (m.activeModal != ModalLogs || msg.targetID != m.logsTargetID || msg.targetName != m.logsTargetName) {
			return m, nil
		}
		return m.handleLogsFetched(msg)

	case inspectFetchedMsg:
		if msg.generation != 0 && msg.generation != m.modalGeneration {
			return m, nil
		}
		return m.handleInspectFetched(msg)

	case diskUsageFetchedMsg:
		return m.handleDiskUsageFetched(msg)

	case actions.DataFetchedMsg:
		m.applyActionsData(msg)
		if msg.Sequence != 0 && m.poll != nil && m.poll.finish(msg.Sequence) {
			return m, m.requestRefresh()
		}
		return m, nil

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.height > 0 {
			switch m.activeModal {
			case ModalLogs:
				m.logsScroll = modals.ClampModalScroll(m.logsScroll, m.countFilteredLogs(), m.modalVisibleLines())
			case ModalInspect:
				m.inspectScroll = modals.ClampModalScroll(m.inspectScroll, m.countInspectLines(), m.modalVisibleLines())
			default:
				if m.showHelp {
					totalHelp := len(modals.BuildHelpLines(m.refreshInterval, m.IsSwarmVisible(), m.IsLxcVisible()))
					m.helpScroll = modals.ClampModalScroll(m.helpScroll, totalHelp, m.modalVisibleLines())
				}
			}
		}
		if m.embeddedShell != nil {
			width, height := embeddedShellSize(m.width, m.height)
			if err := m.embeddedShell.Resize(width, height); err != nil {
				m.showToast(fmt.Sprintf("Shell error in %s: %v", m.shellContainerName, err))
				m.closeEmbeddedShell()
			}
		}
		return m, nil

	case tea.KeyMsg:
		if m.activeModal == ModalNone {
			m.modalGeneration++
		}
		if m.embeddedShell != nil && m.shellFocused {
			return m.handleEmbeddedShellKey(msg)
		}

		// Active modals intercept keyboard input.
		if m.activeModal != ModalNone {
			return m.handleModalInput(msg)
		}

		// Search and filter mode.
		if m.isFiltering && m.isFilterableTab() {
			return m.handleFilterInput(msg)
		}

		// Help modal.
		if m.showHelp {
			return m.handleHelpInput(msg)
		}

		// Unfocused embedded shell hotkeys.
		if m.embeddedShell != nil {
			switch msg.Type {
			case tea.KeyCtrlX:
				m.closeEmbeddedShell()
				return m, nil
			}
			if msg.String() == "e" || msg.String() == "E" {
				m.shellFocused = true
				return m, nil
			}
		}

		// Main input mode.
		return m.handleMainKeys(msg)

	case tickMsg:
		return m, tea.Batch(
			tickCmd(m.refreshInterval),
			m.requestRefresh(),
		)
	}
	return m, nil
}

func (m Model) handleExecFinished(msg execFinishedMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		var exitErr *exec.ExitError
		if errors.As(msg.err, &exitErr) {
			if exitErr.ExitCode() == 130 {
				m.showToast(fmt.Sprintf("Shell session in %s ended", msg.containerName))
			} else {
				m.showToast(fmt.Sprintf("Shell session in %s ended (code %d)", msg.containerName, exitErr.ExitCode()))
			}
		} else {
			m.showToast(fmt.Sprintf("Shell error in %s: %v", msg.containerName, msg.err))
		}
	} else {
		m.showToast(fmt.Sprintf("Shell session in %s ended", msg.containerName))
	}
	return m, m.requestRefresh()
}

func (m *Model) handleActionResult(err error, message string, refresh bool) (tea.Model, tea.Cmd) {
	if err != nil {
		m.showToast(err.Error())
	} else if message != "" {
		m.showToast(message)
	}
	if refresh {
		return *m, m.requestRefresh()
	}
	return *m, nil
}

func (m Model) handleLogsFetched(msg logsFetchedMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.showToast("Logs error: " + msg.err.Error())
		return m, nil
	}
	m.logsTargetName = msg.targetName
	m.logsTargetID = msg.targetID
	m.logsLines = msg.lines
	if msg.refresh {
		m.logsScroll = max(0, m.countFilteredLogs()-m.modalVisibleLines())
		m.showToast("Logs refreshed")
	} else {
		m.openModal(ModalLogs)
		m.logsScroll = max(0, m.countFilteredLogs()-m.modalVisibleLines())
	}
	return m, nil
}

func (m Model) handleInspectFetched(msg inspectFetchedMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.showToast("Inspect error: " + msg.err.Error())
		return m, nil
	}
	detail := msg.detail
	if detail.ErrorSnippet == "" && msg.targetID != "" {
		for _, c := range m.dockerInfo.Containers {
			if c.ID == msg.targetID || (len(msg.targetID) >= 12 && strings.HasPrefix(c.ID, msg.targetID[:12])) {
				if c.ErrorSnippet != "" {
					detail.ErrorSnippet = c.ErrorSnippet
				}
				break
			}
		}
	}
	m.inspectTarget = detail
	m.inspectCustomTitle = msg.customTitle
	m.inspectCustomLines = msg.customLines
	m.inspectCopyID = msg.copyID
	m.inspectScroll = 0
	m.openModal(ModalInspect)
	return m, nil
}

func (m Model) handleDiskUsageFetched(msg diskUsageFetchedMsg) (tea.Model, tea.Cmd) {
	if m.activeModal != ModalPrune {
		return m, nil
	}
	m.pruneUsageLoading = false
	m.pruneUsage = msg.usage
	if msg.err != nil {
		m.pruneUsageErr = msg.err.Error()
	} else {
		m.pruneUsageErr = ""
	}
	return m, nil
}
