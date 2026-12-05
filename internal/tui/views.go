package tui

import (
	"strings"
	"time"

	"github.com/AndreyJVM/container-ctl/internal/monitor"
	"github.com/AndreyJVM/container-ctl/internal/tui/components"
	"github.com/AndreyJVM/container-ctl/internal/tui/modals"
	"github.com/AndreyJVM/container-ctl/internal/tui/theme"
	"github.com/AndreyJVM/container-ctl/internal/tui/views"
	"github.com/charmbracelet/lipgloss"
)

// View renders the complete TUI interface for the current model state.
func (m Model) View() string {
	var b strings.Builder

	// 1. Header
	b.WriteString(views.RenderHeader(views.HeaderContext{
		Version:               m.version,
		LastUpdate:            m.lastUpdate,
		DockerInfo:            m.dockerInfo,
		FormattedDockerStatus: m.formatDockerStatus(m.dockerInfo.Status),
	}) + "\n\n")

	// 2. Tabs
	visible := m.Registry().VisibleModules(m.moduleContext())
	tabs := make([]string, len(visible))
	activeTabIdx := 1
	for i, v := range visible {
		tabs[i] = v.TabLabel
		if tabID, ok := TabIDFromModuleID(v.ID); ok && tabID == m.activeTab {
			activeTabIdx = i + 1
		}
	}
	b.WriteString(views.RenderTabs(tabs, activeTabIdx, m.width) + "\n")

	// Action message toast
	if m.actionMessage != "" && time.Now().Before(m.actionMessageExpiry) {
		toast := "[!] " + m.actionMessage
		if m.width > 0 {
			toast = components.Truncate(toast, max(16, m.width-2))
		}
		b.WriteString(theme.YellowStyle.Render(toast) + "\n\n")
	}

	// 3. Tab contents or active modal
	var content string
	switch m.activeModal {
	case ModalLogs:
		content = m.renderLogsModal()
	case ModalInspect:
		content = m.renderInspectModal()
	case ModalComposeDown:
		content = m.renderComposeDownModal()
	case ModalRemoveContainer:
		content = m.renderRemoveContainerModal()
	case ModalRemoveImage:
		content = m.renderRemoveImageModal()
	case ModalRemoveNetwork:
		content = m.renderRemoveNetworkModal()
	case ModalRemoveVolume:
		content = m.renderRemoveVolumeModal()
	case ModalExec:
		content = m.renderExecModal()
	case ModalPrune:
		content = m.renderPruneModal()
	case ModalSwarmScale:
		content = m.renderSwarmScaleModal()
	default:
		if m.showHelp {
			content = m.renderHelpBox()
		} else {
			switch m.activeTab {
			case TabDocker:
				content = m.renderDockerTab()
			case TabImages:
				content = m.renderImagesTab()
			case TabCompose:
				content = m.renderComposeTab()
			case TabNetworks:
				content = m.renderNetworksTab()
			case TabVolumes:
				content = m.renderVolumesTab()
			case TabSwarm:
				content = m.renderSwarmTab()
			case TabLxc:
				content = m.renderLxcTab()
			}
		}
	}
	if m.embeddedShell != nil && m.activeModal == ModalNone && !m.showHelp {
		content = m.renderEmbeddedShellLayout(content)
	}
	b.WriteString(content)

	// 4. Footer
	selectedCount := 0
	switch m.activeTab {
	case TabDocker:
		selectedCount = len(m.selectedContainers)
	case TabImages:
		selectedCount = len(m.selectedImages)
	case TabNetworks:
		selectedCount = len(m.selectedNetworks)
	case TabVolumes:
		selectedCount = len(m.selectedVolumes)
	}

	footer := views.RenderFooter(views.FooterContext{
		ActiveTab:       int(m.activeTab),
		ActiveModal:     string(m.activeModal),
		PruneConfirm:    m.pruneConfirm,
		IsFiltering:     m.isFiltering,
		LogsFiltering:   m.logsFiltering,
		FilterQuery:     m.filterQuery,
		Width:           m.width,
		ShellActive:     m.embeddedShell != nil,
		ShellFocused:    m.shellFocused,
		ShowHelp:        m.showHelp,
		ExecCustomInput: m.execIsCustomInput,
		SwarmVisible:    m.IsSwarmVisible(),
		LxcVisible:      m.IsLxcVisible(),
		SelectedCount:   selectedCount,
	})

	contentOutput := b.String()
	combined := contentOutput + footer
	if m.height > 0 {
		currentHeight := lipgloss.Height(combined)
		if m.height > currentHeight {
			padding := strings.Repeat("\n", m.height-currentHeight)
			return contentOutput + padding + footer
		}
	}

	return combined
}

func (m Model) renderEmbeddedShellLayout(content string) string {
	panelWidth := max(embeddedShellMinWidth, m.width)
	panelHeight := max(embeddedShellMinHeight, m.height-8)
	if m.width >= embeddedShellWideLayoutMin {
		panelWidth = m.width / 2
	}

	terminal := views.RenderEmbeddedShell(views.EmbeddedShellContext{
		ContainerName: m.shellContainerName,
		Output:        m.embeddedShell.Render(),
		Width:         panelWidth,
		Height:        panelHeight,
		Focused:       m.shellFocused,
	})
	if m.width < embeddedShellWideLayoutMin {
		return terminal
	}

	leftWidth := max(1, m.width-panelWidth-1)
	left := lipgloss.NewStyle().
		Width(leftWidth).
		MaxWidth(leftWidth).
		MaxHeight(panelHeight).
		Render(content)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, " ", terminal)
}

func (m Model) calculateTableMaxRows(detailsHeight int) int {
	if m.height <= 0 {
		return 0
	}

	overhead := 16
	if m.actionMessage != "" && time.Now().Before(m.actionMessageExpiry) {
		overhead += 2
	}
	if m.isFiltering || m.filterQuery != "" || (m.activeTab == TabDocker && m.containerSortMode > 0) {
		overhead += 2
	}
	if m.activeTab == TabImages && m.onlyUnusedImages {
		overhead += 2
	}
	if !m.hideDetails {
		overhead += detailsHeight
	}

	available := m.height - overhead
	if available < 3 {
		return 3
	}
	return available
}

func (m Model) renderDockerTab() string {
	containers := m.getFilteredContainers()
	sortNames := []string{
		"Default",
		"CPU ↓",
		"Memory ↓",
		"Name ↑",
		"Status",
	}

	return views.RenderDocker(views.DockerContext{
		DockerInfo:           m.dockerInfo,
		Containers:           containers,
		TotalContainersCount: len(m.dockerInfo.Containers),
		CursorIdx:            m.cursorIdx,
		IsFiltering:          m.isFiltering,
		FilterQuery:          m.filterQuery,
		SortMode:             m.containerSortMode,
		SortNames:            sortNames,
		Width:                m.width,
		MaxRows:              m.calculateTableMaxRows(13),
		HideDetails:          m.hideDetails,
		SelectedIDs:          m.selectedContainers,
	})
}

func (m Model) renderImagesTab() string {
	images := m.getFilteredImages()
	return views.RenderImages(views.ImagesContext{
		Images:           images,
		AllImages:        m.images,
		TotalImagesCount: len(m.images),
		CursorIdx:        m.imageCursorIdx,
		Error:            m.imageErr,
		IsFiltering:      m.isFiltering,
		FilterQuery:      m.filterQuery,
		OnlyUnused:       m.onlyUnusedImages,
		Width:            m.width,
		MaxRows:          m.calculateTableMaxRows(8),
		HideDetails:      m.hideDetails,
		SelectedIDs:      m.selectedImages,
	})
}

func (m Model) renderComposeTab() string {
	compose := m.getFilteredCompose()
	maxRows := 0
	if m.height > 0 {
		maxRows = max(1, m.calculateTableMaxRows(0)/5)
	}
	return views.RenderCompose(views.ComposeContext{
		Projects:           compose,
		TotalProjectsCount: len(m.compose),
		CursorIdx:          m.composeCursorIdx,
		FormatStatus:       m.formatComposeStatus,
		IsFiltering:        m.isFiltering,
		FilterQuery:        m.filterQuery,
		Width:              m.width,
		MaxRows:            maxRows,
	})
}

func (m Model) renderNetworksTab() string {
	networks := m.getFilteredNetworks()
	return views.RenderNetworks(views.NetworksContext{
		Networks:           networks,
		TotalNetworksCount: len(m.networks),
		CursorIdx:          m.networkCursorIdx,
		Error:              m.networkErr,
		IsFiltering:        m.isFiltering,
		FilterQuery:        m.filterQuery,
		Width:              m.width,
		MaxRows:            m.calculateTableMaxRows(8),
		HideDetails:        m.hideDetails,
		SelectedIDs:        m.selectedNetworks,
	})
}

func (m Model) renderVolumesTab() string {
	return views.RenderVolumes(views.VolumesContext{
		Volumes:           m.getFilteredVolumes(),
		TotalVolumesCount: len(m.volumes),
		CursorIdx:         m.volumeCursorIdx,
		Error:             m.volumeErr,
		IsFiltering:       m.isFiltering,
		FilterQuery:       m.filterQuery,
		Width:             m.width,
		MaxRows:           m.calculateTableMaxRows(8),
		HideDetails:       m.hideDetails,
		SelectedNames:     m.selectedVolumes,
	})
}

func (m Model) renderSwarmTab() string {
	maxRows := 0
	if m.height > 0 {
		nodesOverhead := 2
		if len(m.swarm.Nodes) > 0 {
			nodesOverhead = len(m.swarm.Nodes) + 6
		}
		maxRows = m.calculateTableMaxRows(nodesOverhead)
	}
	return views.RenderSwarm(views.SwarmContext{
		Swarm:        m.swarm,
		CursorIdx:    m.swarmCursorIdx,
		FormatStatus: m.formatSwarmStatus,
		Width:        m.width,
		MaxRows:      maxRows,
	})
}

func (m Model) renderLxcTab() string {
	return views.RenderLxc(views.LxcContext{
		Summary:     m.lxc,
		Containers:  m.getFilteredLxc(),
		TotalCount:  len(m.lxc.Containers),
		CursorIdx:   m.lxcCursorIdx,
		IsFiltering: m.isFiltering,
		FilterQuery: m.filterQuery,
		Width:       m.width,
		MaxRows:     m.calculateTableMaxRows(7),
		HideDetails: m.hideDetails,
	})
}

func (m Model) renderLogsModal() string {
	return modals.RenderLogsWithSize(m.logsLines, m.logsScroll, m.logsTargetName, m.logsTargetID, m.width, m.height, m.getLogsMatcher(), m.logsFiltering)
}

func (m Model) renderInspectModal() string {
	if len(m.inspectCustomLines) > 0 {
		return modals.RenderInspectLinesWithSize(m.inspectCustomTitle, m.inspectCustomLines, m.inspectScroll, m.width, m.height)
	}
	return modals.RenderInspectWithSize(m.inspectTarget, m.inspectScroll, m.width, m.height)
}

func (m Model) resourceSnapshot() monitor.ResourceSnapshot {
	return monitor.ResourceSnapshot{
		Containers: m.dockerInfo.Containers,
		Images:     m.images,
		Networks:   m.networks,
		Volumes:    m.volumes,
		Compose:    m.compose,
		Swarm:      m.swarm,
	}
}

func (m Model) renderPruneModal() string {
	var impact monitor.DependencySummary
	if m.pruneConfirm > 0 {
		impact = monitor.AnalyzePruneImpact(m.pruneConfirm, m.pruneUsage, m.resourceSnapshot())
	}
	return modals.RenderPruneWithImpact(m.pruneUsage, m.pruneUsageErr, m.pruneConfirm, m.pruneUsageLoading, impact)
}

func (m Model) renderComposeDownModal() string {
	impact := monitor.AnalyzeComposeDownImpact(m.composeDownTarget, m.resourceSnapshot())
	return modals.RenderComposeDownWithImpact(m.composeDownTarget, impact)
}

func (m Model) renderRemoveContainerModal() string {
	snap := m.resourceSnapshot()
	if len(m.removeContainerBatch) > 0 {
		impact := monitor.AnalyzeContainerBatchImpact(m.removeContainerBatch, snap, "remove")
		return modals.RenderRemoveContainerBatchWithImpact(m.removeContainerBatch, impact)
	}
	target := monitor.ContainerItem{
		ID:   m.removeContainerTargetID,
		Name: m.removeContainerTargetName,
	}
	for _, c := range m.dockerInfo.Containers {
		if (m.removeContainerTargetID != "" && c.ID == m.removeContainerTargetID) || (m.removeContainerTargetName != "" && c.Name == m.removeContainerTargetName) {
			target = c
			break
		}
	}
	impact := monitor.AnalyzeContainerImpact(target, snap, "remove")
	return modals.RenderRemoveContainerWithImpact(m.removeContainerTargetName, m.removeContainerTargetID, impact)
}

func (m Model) renderRemoveImageModal() string {
	snap := m.resourceSnapshot()
	if len(m.removeImageBatch) > 0 {
		impact := monitor.AnalyzeImageBatchRemoval(m.removeImageBatch, snap)
		return modals.RenderRemoveImageBatchWithImpact(m.removeImageBatch, m.removeImageTargetInUse, impact)
	}
	target := monitor.DockerImage{
		ID:         m.removeImageTargetID,
		Repository: m.removeImageTargetName,
		InUse:      m.removeImageTargetInUse,
	}
	if colon := strings.LastIndexByte(m.removeImageTargetName, ':'); colon > strings.LastIndexByte(m.removeImageTargetName, '/') {
		target.Repository = m.removeImageTargetName[:colon]
		target.Tag = m.removeImageTargetName[colon+1:]
		target.AllTags = []string{m.removeImageTargetName}
	}
	for _, img := range m.images {
		if m.removeImageTargetID != "" && img.ID == m.removeImageTargetID {
			target = img
			break
		}
	}
	impact := monitor.AnalyzeImageRemoval(target, snap)
	return modals.RenderRemoveImageWithImpact(m.removeImageTargetName, m.removeImageTargetID, m.removeImageTargetInUse, impact)
}

func (m Model) renderRemoveNetworkModal() string {
	snap := m.resourceSnapshot()
	if len(m.removeNetworkBatch) > 0 {
		impact := monitor.AnalyzeNetworkBatchRemoval(m.removeNetworkBatch, snap)
		return modals.RenderRemoveNetworkBatchWithImpact(m.removeNetworkBatch, m.removeNetworkContainersCount, impact)
	}
	target := monitor.DockerNetwork{
		ID:         m.removeNetworkTargetID,
		Name:       m.removeNetworkTargetName,
		Containers: m.removeNetworkContainersCount,
	}
	for _, net := range m.networks {
		if (m.removeNetworkTargetID != "" && net.ID == m.removeNetworkTargetID) || (m.removeNetworkTargetName != "" && net.Name == m.removeNetworkTargetName) {
			target = net
			break
		}
	}
	impact := monitor.AnalyzeNetworkRemoval(target, snap)
	return modals.RenderRemoveNetworkWithImpact(m.removeNetworkTargetName, m.removeNetworkTargetID, m.removeNetworkContainersCount, impact)
}

func (m Model) renderRemoveVolumeModal() string {
	snap := m.resourceSnapshot()
	if len(m.removeVolumeBatch) > 0 {
		impact := monitor.AnalyzeVolumeBatchRemoval(m.removeVolumeBatch, snap)
		return modals.RenderRemoveVolumeBatchWithImpact(m.removeVolumeBatch, m.removeVolumeTargetInUse, impact)
	}
	refCount := 0
	if m.removeVolumeTargetInUse {
		refCount = 1
	}
	target := monitor.DockerVolume{
		Name:     m.removeVolumeTargetName,
		RefCount: refCount,
	}
	for _, vol := range m.volumes {
		if vol.Name == m.removeVolumeTargetName {
			target = vol
			break
		}
	}
	impact := monitor.AnalyzeVolumeRemoval(target, snap)
	return modals.RenderRemoveVolumeWithImpact(m.removeVolumeTargetName, m.removeVolumeTargetInUse, impact)
}

func (m Model) renderExecModal() string {
	return modals.RenderExec(modals.ExecModalContext{
		ContainerName: m.execTargetName,
		ContainerID:   m.execTargetID,
		CursorIdx:     m.execCursorIdx,
		IsCustomInput: m.execIsCustomInput,
		CustomCmd:     m.execCustomCmd,
	})
}

func (m Model) renderSwarmScaleModal() string {
	return modals.RenderSwarmScale(m.swarmScaleTargetName, m.swarmScaleTargetID, m.swarmScaleCurrent, m.swarmScaleDesired)
}

func (m Model) renderHelpBox() string {
	return modals.RenderHelpWithSize(m.refreshInterval, m.helpScroll, m.width, m.height, m.IsSwarmVisible(), m.IsLxcVisible())
}

// -----------------------------------------------------------------------------
// Status Formatters
// -----------------------------------------------------------------------------

func (m Model) formatDockerStatus(status string) string {
	switch status {
	case monitor.DockerStatusRunning:
		return "Running"
	case monitor.DockerStatusStopped:
		return "Stopped"
	case monitor.DockerStatusNotInstalled:
		return "Not Installed"
	default:
		switch m.dockerInfo.StatusDisplay {
		case monitor.DockerStatusDisplayRunning, "running":
			return "Running"
		case monitor.DockerStatusDisplayStopped, "stopped":
			return "Stopped"
		case monitor.DockerStatusDisplayNotInstalled, "not_installed":
			return "Not Installed"
		default:
			if m.dockerInfo.StatusDisplay != "" {
				return m.dockerInfo.StatusDisplay
			}
			if status == "" {
				return "Stopped"
			}
			return status
		}
	}
}

func (m Model) formatComposeStatus(status, statusDisplay string) string {
	switch status {
	case monitor.StatusRunning:
		return "Running"
	case monitor.StatusPartial:
		return "Partial"
	case monitor.StatusStopped:
		return "Stopped"
	default:
		switch statusDisplay {
		case monitor.StatusDisplayRunning, "running":
			return "Running"
		case monitor.StatusDisplayPartial, "partial":
			return "Partial"
		case monitor.StatusDisplayStopped, "stopped":
			return "Stopped"
		default:
			if statusDisplay != "" {
				return statusDisplay
			}
			if status == "" {
				return "Stopped"
			}
			return status
		}
	}
}

func (m Model) formatSwarmStatus(isActive bool) string {
	if isActive {
		return "Active"
	}
	return "Inactive"
}
