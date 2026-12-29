package tui

import (
	"fmt"
	"strings"

	"github.com/AndreyJVM/container-ctl/internal/monitor"
	"github.com/AndreyJVM/container-ctl/internal/tui/actions"
	"github.com/AndreyJVM/container-ctl/internal/tui/components"
	"github.com/AndreyJVM/container-ctl/internal/tui/modals"
	tea "github.com/charmbracelet/bubbletea"
)

// -----------------------------------------------------------------------------
// Top-Level Modal Input Router
// -----------------------------------------------------------------------------

func (m Model) handleModalInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.activeModal {
	case ModalComposeDown:
		return m.handleComposeDownModalInput(msg)
	case ModalRemoveContainer:
		return m.handleRemoveContainerModalInput(msg)
	case ModalRemoveImage:
		return m.handleRemoveImageModalInput(msg)
	case ModalRemoveNetwork:
		return m.handleRemoveNetworkModalInput(msg)
	case ModalRemoveVolume:
		return m.handleRemoveVolumeModalInput(msg)
	case ModalExec:
		return m.handleExecModalInput(msg)
	case ModalSwarmScale:
		return m.handleSwarmScaleModalInput(msg)
	case ModalPrune:
		return m.handlePruneModalInput(msg)
	case ModalLogs:
		return m.handleLogsModalInput(msg)
	case ModalInspect:
		return m.handleInspectModalInput(msg)
	default:
		return m, nil
	}
}

// -----------------------------------------------------------------------------
// Confirmation Modal Helpers & Handlers
// -----------------------------------------------------------------------------

func isModalCancelKey(key string) bool {
	switch key {
	case "esc", "q", "n", "N":
		return true
	default:
		return false
	}
}

func isModalConfirmKey(key string) bool {
	switch key {
	case "y", "Y":
		return true
	default:
		return false
	}
}

func (m Model) handleConfirmRemoveModal(msg tea.KeyMsg, onConfirm func(*Model) (string, tea.Cmd)) (tea.Model, tea.Cmd) {
	key := msg.String()
	if isModalCancelKey(key) {
		m.closeModal()
		return m, nil
	}
	if isModalConfirmKey(key) {
		toast, cmd := onConfirm(&m)
		m.closeModal()
		m.showToast(toast)
		return m, cmd
	}
	return m, nil
}

func (m Model) handleComposeDownModalInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	return m.handleConfirmRemoveModal(msg, func(mod *Model) (string, tea.Cmd) {
		target := mod.composeDownTarget
		return fmt.Sprintf("Downing Compose project %s (down)...", target), downComposeCmd(target, mod.dockerInfo.Containers)
	})
}

func (m Model) handleRemoveContainerModalInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	return m.handleConfirmRemoveModal(msg, func(mod *Model) (string, tea.Cmd) {
		if len(mod.removeContainerBatch) > 0 {
			batch := mod.removeContainerBatch
			mod.clearSelectedContainers()
			return fmt.Sprintf("Removing %d selected container(s)...", len(batch)), batchRemoveContainersCmd(batch)
		}
		return fmt.Sprintf("Removing container %s...", mod.removeContainerTargetName), removeContainerCmd(mod.removeContainerTargetID, mod.removeContainerTargetName)
	})
}

func (m Model) handleRemoveImageModalInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	return m.handleConfirmRemoveModal(msg, func(mod *Model) (string, tea.Cmd) {
		inUse := mod.removeImageTargetInUse
		if len(mod.removeImageBatch) > 0 {
			batch := mod.removeImageBatch
			mod.clearSelectedImages()
			return fmt.Sprintf("Removing %d selected image(s)...", len(batch)), batchRemoveImagesCmd(batch, inUse)
		}
		return fmt.Sprintf("Removing image %s...", mod.removeImageTargetName), removeImageCmd(mod.removeImageTargetID, mod.removeImageTargetName, inUse)
	})
}

func (m Model) handleRemoveNetworkModalInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	return m.handleConfirmRemoveModal(msg, func(mod *Model) (string, tea.Cmd) {
		if len(mod.removeNetworkBatch) > 0 {
			batch := mod.removeNetworkBatch
			mod.clearSelectedNetworks()
			return fmt.Sprintf("Removing %d selected network(s)...", len(batch)), batchRemoveNetworksCmd(batch)
		}
		return fmt.Sprintf("Removing network %s...", mod.removeNetworkTargetName), removeNetworkCmd(mod.removeNetworkTargetID, mod.removeNetworkTargetName)
	})
}

func (m Model) handleRemoveVolumeModalInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	return m.handleConfirmRemoveModal(msg, func(mod *Model) (string, tea.Cmd) {
		inUse := mod.removeVolumeTargetInUse
		if len(mod.removeVolumeBatch) > 0 {
			batch := mod.removeVolumeBatch
			mod.clearSelectedVolumes()
			return fmt.Sprintf("Removing %d selected volume(s)...", len(batch)), batchRemoveVolumesCmd(batch, inUse)
		}
		return fmt.Sprintf("Removing volume %s...", mod.removeVolumeTargetName), removeVolumeCmd(mod.removeVolumeTargetName, inUse)
	})
}

// -----------------------------------------------------------------------------
// Exec Modal Handlers
// -----------------------------------------------------------------------------

func (m Model) launchExecProcess(opts monitor.ExecOptions) (tea.Model, tea.Cmd) {
	targetID := m.execTargetID
	targetName := m.execTargetName
	m.closeModal()
	m.clearExecTarget()

	cmd := monitor.GetContainerExecCommandWithOptions(targetID, opts)
	return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
		return execFinishedMsg{
			containerName: targetName,
			err:           err,
		}
	})
}

func (m Model) handleExecModalInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.execIsCustomInput {
		switch msg.String() {
		case "esc":
			m.execIsCustomInput = false
			return m, nil
		case "enter":
			if strings.TrimSpace(m.execCustomCmd) == "" {
				m.execIsCustomInput = false
				return m, nil
			}
			return m.launchExecProcess(monitor.ExecOptions{
				Mode:      "custom",
				CustomCmd: m.execCustomCmd,
			})
		case "backspace":
			if len(m.execCustomCmd) > 0 {
				run := []rune(m.execCustomCmd)
				m.execCustomCmd = string(run[:len(run)-1])
			}
			return m, nil
		default:
			if msg.Type == tea.KeyRunes || msg.Type == tea.KeySpace {
				m.execCustomCmd += msg.String()
			}
			return m, nil
		}
	}

	switch msg.String() {
	case "esc", "q":
		m.closeModal()
		m.execTargetID = ""
		m.execTargetName = ""
		return m, nil
	case "up", "k":
		if m.execCursorIdx > 0 {
			m.execCursorIdx--
		} else {
			m.execCursorIdx = 6
		}
		return m, nil
	case "down", "j":
		if m.execCursorIdx < 6 {
			m.execCursorIdx++
		} else {
			m.execCursorIdx = 0
		}
		return m, nil
	case "1", "b", "B":
		return m.launchEmbeddedShell()
	case "2", "s", "S":
		return m.launchExecProcess(monitor.ExecOptions{Mode: "sh"})
	case "3", "z", "Z":
		return m.launchExecProcess(monitor.ExecOptions{Mode: "zsh"})
	case "4", "a", "A":
		return m.launchExecProcess(monitor.ExecOptions{Mode: "attach"})
	case "5", "r", "R":
		return m.launchExecProcess(monitor.ExecOptions{Mode: "root"})
	case "6", "c", "C":
		m.execIsCustomInput = true
		m.execCustomCmd = ""
		return m, nil
	case "7":
		return m.launchExecProcess(monitor.ExecOptions{Mode: "auto"})
	case "enter":
		switch m.execCursorIdx {
		case 0:
			return m.launchEmbeddedShell()
		case 1:
			return m.launchExecProcess(monitor.ExecOptions{Mode: "sh"})
		case 2:
			return m.launchExecProcess(monitor.ExecOptions{Mode: "zsh"})
		case 3:
			return m.launchExecProcess(monitor.ExecOptions{Mode: "attach"})
		case 4:
			return m.launchExecProcess(monitor.ExecOptions{Mode: "root"})
		case 5:
			m.execIsCustomInput = true
			m.execCustomCmd = ""
			return m, nil
		case 6:
			return m.launchExecProcess(monitor.ExecOptions{Mode: "auto"})
		}
	}
	return m, nil
}

// -----------------------------------------------------------------------------
// Swarm Scale Modal Handler
// -----------------------------------------------------------------------------

func (m Model) handleSwarmScaleModalInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q":
		m.closeModal()
		return m, nil

	case "+", "=", "up", "k":
		if m.swarmScaleDesired < 999 {
			m.swarmScaleDesired++
		}
		m.swarmScaleTyped = true
		return m, nil

	case "-", "_", "down", "j":
		if m.swarmScaleDesired > 0 {
			m.swarmScaleDesired--
		}
		m.swarmScaleTyped = true
		return m, nil

	case "backspace":
		m.swarmScaleDesired /= 10
		m.swarmScaleTyped = true
		return m, nil

	case "0", "1", "2", "3", "4", "5", "6", "7", "8", "9":
		digit := int(msg.String()[0] - '0')
		if !m.swarmScaleTyped {
			m.swarmScaleDesired = digit
			m.swarmScaleTyped = true
		} else {
			if m.swarmScaleDesired < 100 {
				m.swarmScaleDesired = m.swarmScaleDesired*10 + digit
			}
		}
		return m, nil

	case "enter":
		targetID := m.swarmScaleTargetID
		targetName := m.swarmScaleTargetName
		desired := m.swarmScaleDesired
		m.closeModal()
		m.showToast(fmt.Sprintf("Scaling service %s to %d replicas...", targetName, desired))
		return m, scaleSwarmServiceCmd(targetID, targetName, desired)
	}
	return m, nil
}

// -----------------------------------------------------------------------------
// Viewer Modals Handlers (Logs, Inspect, Prune, Help)
// -----------------------------------------------------------------------------

func (m *Model) setLogsFilterQuery(q string) {
	m.logsFilterQuery = q
	m.logsMatcher = modals.NewLogMatcher(q)
}

func (m Model) getLogsMatcher() modals.LogMatcher {
	q := strings.TrimSpace(m.logsFilterQuery)
	if m.logsMatcher.Match != nil && m.logsMatcher.Query == q {
		return m.logsMatcher
	}
	return modals.NewLogMatcher(q)
}

func (m Model) handleLogsModalInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.logsFiltering {
		switch msg.Type {
		case tea.KeyEsc, tea.KeyEnter:
			if msg.Type == tea.KeyEsc {
				m.setLogsFilterQuery("")
			}
			m.logsFiltering = false
			m.logsScroll = 0
			return m, nil
		case tea.KeyBackspace:
			if len(m.logsFilterQuery) > 0 {
				runes := []rune(m.logsFilterQuery)
				m.setLogsFilterQuery(string(runes[:len(runes)-1]))
				m.logsScroll = 0
			}
			return m, nil
		case tea.KeyRunes, tea.KeySpace:
			m.setLogsFilterQuery(m.logsFilterQuery + msg.String())
			m.logsScroll = 0
			return m, nil
		}
		return m, nil
	}

	switch msg.String() {
	case "/":
		m.logsFiltering = true
		return m, nil

	case "esc":
		if m.logsFilterQuery != "" {
			m.setLogsFilterQuery("")
			m.logsScroll = 0
			return m, nil
		}
		m.closeModal()
		return m, nil

	case "q":
		m.closeModal()
		return m, nil

	case "up", "k", "down", "j", "pgup", "pgdown", "g", "home", "G", "end":
		if nextScroll, handled := applyModalScrollKey(msg.String(), m.logsScroll, m.countFilteredLogs(), m.modalVisibleLines()); handled {
			m.logsScroll = nextScroll
			return m, nil
		}

	case "y", "Y", "s", "S":
		linesToCopy := m.filteredLogLines()
		if len(linesToCopy) == 0 {
			if strings.TrimSpace(m.logsFilterQuery) != "" {
				m.showToast("No matching logs to copy")
			} else {
				m.showToast("No logs to copy")
			}
			return m, nil
		}
		sanitizedLines, res := sanitizePlainLines(linesToCopy)
		m.copySanitizedToClipboard("log", len(sanitizedLines), res)
		return m, nil

	case "w", "W":
		linesToExport := m.filteredLogLines()
		if len(linesToExport) == 0 {
			if strings.TrimSpace(m.logsFilterQuery) != "" {
				m.showToast("No matching logs to export")
			} else {
				m.showToast("No logs to export")
			}
			return m, nil
		}
		_, res := sanitizePlainLines(linesToExport)
		safeTarget := sanitizeExportTarget(m.logsTargetName, m.logsTargetID, "logs")
		m.showToast("Exporting sanitized logs...")
		return m, actions.ExportSanitized(safeTarget, "logs", res.Text, res.Summary())

	case "r", "R":
		if m.logsTargetID == "" {
			return m, nil
		}
		m.showToast("Refreshing logs...")
		if strings.HasPrefix(m.logsTargetName, "Compose: ") {
			return m.requestModal(fetchComposeLogsCmd(m.logsTargetID, m.dockerInfo.Containers, 150, true))
		} else if strings.HasPrefix(m.logsTargetName, "Swarm: ") {
			return m.requestModal(fetchSwarmLogsCmd(m.logsTargetID, strings.TrimPrefix(m.logsTargetName, "Swarm: "), 150, true))
		} else {
			return m.requestModal(fetchContainerLogsCmd(m.logsTargetID, m.logsTargetName, 120, true))
		}
	}
	return m, nil
}

func applyModalScrollKey(key string, scroll, total, maxVisible int) (int, bool) {
	if maxVisible <= 0 {
		maxVisible = modals.DefaultMaxVisibleLogs
	}
	tailReserve := min(10, maxVisible)
	maxDown := max(0, total-tailReserve)
	maxBottom := max(0, total-maxVisible)

	switch key {
	case "up", "k":
		if scroll > 0 {
			return scroll - 1, true
		}
		return scroll, true
	case "down", "j":
		if scroll < maxDown {
			return scroll + 1, true
		}
		return scroll, true
	case "pgup":
		return max(0, scroll-10), true
	case "pgdown":
		return min(maxDown, scroll+10), true
	case "g", "home":
		return 0, true
	case "G", "end":
		return maxBottom, true
	default:
		return scroll, false
	}
}

func sanitizePlainLines(lines []string) ([]string, components.SanitizeResult) {
	if len(lines) == 0 {
		return nil, components.SanitizeResult{Counts: make(map[components.SanitizeCategory]int)}
	}
	plainLines := make([]string, len(lines))
	for i, line := range lines {
		plainLines[i] = components.StripANSI(line)
	}
	return components.SanitizeLines(plainLines, components.DefaultAISafeOptions())
}

func sanitizeExportTarget(fallbacks ...string) string {
	opts := components.DefaultAISafeOptions()
	for _, raw := range fallbacks {
		plain := strings.TrimSpace(components.StripANSI(raw))
		if plain == "" {
			continue
		}
		if safe := components.SanitizeText(plain, opts).Text; safe != "" {
			return safe
		}
		return plain
	}
	return ""
}

func (m Model) filteredLogLines() []string {
	if len(m.logsLines) == 0 {
		return nil
	}
	return modals.FilterLogsWithMatcher(m.logsLines, m.getLogsMatcher())
}

func (m Model) sanitizedInspectPayload() (string, int, components.SanitizeResult) {
	var rawLines []string
	if len(m.inspectCustomLines) > 0 {
		rawLines = m.inspectCustomLines
	} else if m.inspectTarget.ID != "" || m.inspectTarget.Name != "" {
		rawLines = modals.BuildInspectLines(m.inspectTarget)
	}
	if len(rawLines) == 0 {
		return "", 0, components.SanitizeResult{Counts: make(map[components.SanitizeCategory]int)}
	}

	sanitizedLines, res := sanitizePlainLines(rawLines)

	targetName := m.inspectTarget.Name
	if targetName == "" {
		if _, after, ok := strings.Cut(m.inspectCustomTitle, ": "); ok {
			targetName = strings.TrimSpace(after)
		}
	}
	safeTarget := sanitizeExportTarget(targetName, m.inspectCopyID, m.inspectCustomTitle, "inspect")
	return safeTarget, len(sanitizedLines), res
}

func (m Model) handleInspectModalInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q":
		m.closeModal()
		return m, nil

	case "up", "k", "down", "j", "pgup", "pgdown", "g", "home", "G", "end":
		if nextScroll, handled := applyModalScrollKey(msg.String(), m.inspectScroll, m.countInspectLines(), m.modalVisibleLines()); handled {
			m.inspectScroll = nextScroll
			return m, nil
		}

	case "y", "Y":
		targetToCopy := m.inspectCopyID
		if targetToCopy == "" {
			targetToCopy = m.inspectTarget.ID
		}
		if targetToCopy == "" {
			targetToCopy = m.inspectTarget.Name
		}
		if targetToCopy != "" {
			m.copyToClipboard(targetToCopy)
		} else {
			m.showToast("No target ID available to copy")
		}
		return m, nil

	case "s", "S":
		_, lineCount, res := m.sanitizedInspectPayload()
		if lineCount == 0 {
			m.showToast("Nothing to copy")
			return m, nil
		}
		m.copySanitizedToClipboard("inspect", lineCount, res)
		return m, nil

	case "w", "W":
		target, lineCount, res := m.sanitizedInspectPayload()
		if lineCount == 0 {
			m.showToast("Nothing to export")
			return m, nil
		}
		m.showToast("Exporting sanitized inspect...")
		return m, actions.ExportSanitized(target, "inspect", res.Text, res.Summary())
	}
	return m, nil
}

func (m Model) handlePruneModalInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q":
		m.closeModal()
		return m, nil

	case "esc":
		if m.pruneConfirm > 0 {
			m.pruneConfirm = 0
		} else {
			m.closeModal()
		}
		return m, nil

	case "1", "2", "3", "4":
		if m.pruneConfirm == 0 {
			m.pruneConfirm = int(msg.String()[0] - '0')
		}
		return m, nil

	case "y", "Y":
		if m.pruneConfirm > 0 {
			opt := m.pruneConfirm
			m.closeModal()
			m.showToast("Pruning Docker resources...")
			return m, pruneCmd(opt)
		}
		return m, nil

	case "n", "N":
		if m.pruneConfirm > 0 {
			m.pruneConfirm = 0
		}
		return m, nil
	}
	return m, nil
}

func (m Model) handleHelpInput(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "esc", "?":
		m.showHelp = false
		m.helpScroll = 0
		return m, nil
	case "up", "k", "down", "j", "pgup", "pgdown", "g", "home", "G", "end":
		total := len(modals.BuildHelpLines(m.refreshInterval, m.IsSwarmVisible(), m.IsLxcVisible()))
		if nextScroll, handled := applyModalScrollKey(msg.String(), m.helpScroll, total, m.modalVisibleLines()); handled {
			m.helpScroll = nextScroll
			return m, nil
		}
	}
	return m, nil
}

func (m Model) countInspectLines() int {
	if len(m.inspectCustomLines) > 0 {
		return len(m.inspectCustomLines)
	}
	return len(modals.BuildInspectLines(m.inspectTarget))
}

func (m Model) countFilteredLogs() int {
	return modals.CountMatchingLogsWithMatcher(m.logsLines, m.getLogsMatcher())
}
