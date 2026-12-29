package tui

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/AndreyJVM/container-ctl/internal/clipboard"
	"github.com/AndreyJVM/container-ctl/internal/module"
	"github.com/AndreyJVM/container-ctl/internal/monitor"
	"github.com/AndreyJVM/container-ctl/internal/tui/actions"
	"github.com/AndreyJVM/container-ctl/internal/tui/components"
	"github.com/AndreyJVM/container-ctl/internal/tui/modals"
	"github.com/AndreyJVM/container-ctl/internal/tui/shell"
	tea "github.com/charmbracelet/bubbletea"
)

// TabID represents an active tab in the dashboard.
type TabID int

const (
	// TabDocker displays Docker containers, statuses, metrics, and actions.
	TabDocker TabID = 1
	// TabImages displays Docker images, tags, sizes, and actions.
	TabImages TabID = 2
	// TabCompose displays Docker Compose projects and aggregated service statuses.
	TabCompose TabID = 3
	// TabNetworks displays Docker networks and their configuration.
	TabNetworks TabID = 4
	// TabVolumes displays Docker volumes and their usage details.
	TabVolumes TabID = 5
	// TabSwarm displays Swarm cluster nodes and services.
	TabSwarm TabID = 6
	// TabLxc displays Linux LXC, LXD, and Incus containers.
	TabLxc TabID = 7
	// TabCount represents the total number of primary tabs.
	TabCount = 7
)

// String returns the human-readable display name of the tab.
func (t TabID) String() string {
	switch t {
	case TabDocker:
		return "Containers"
	case TabImages:
		return "Images"
	case TabCompose:
		return "Compose"
	case TabNetworks:
		return "Networks"
	case TabVolumes:
		return "Volumes"
	case TabSwarm:
		return "Swarm"
	case TabLxc:
		return "LXC"
	default:
		return fmt.Sprintf("Tab(%d)", int(t))
	}
}

// IsValid reports whether the tab ID corresponds to a known dashboard tab.
func (t TabID) IsValid() bool {
	return t >= TabDocker && t <= TabLxc
}

// ModalType represents an active modal dialog.
type ModalType string

// String returns the string representation of the modal type.
func (m ModalType) String() string {
	return string(m)
}

// IsOpen reports whether an overlay modal is currently active.
func (m ModalType) IsOpen() bool {
	return m != ModalNone
}

// EmbeddedShellSession defines the interface for an active PTY shell session.
type EmbeddedShellSession interface {
	Read() ([]byte, error)
	Write(data []byte) error
	Feed(data []byte) error
	Render() string
	Resize(width, height int) error
	Wait() error
	Close() error
}

type embeddedShellSession = EmbeddedShellSession

var (
	embeddedShellMu    sync.RWMutex
	startEmbeddedShell = func(cmd *exec.Cmd, width, height int) (embeddedShellSession, error) {
		return shell.Start(cmd, width, height)
	}
)

func runStartEmbeddedShell(cmd *exec.Cmd, width, height int) (embeddedShellSession, error) {
	embeddedShellMu.RLock()
	fn := startEmbeddedShell
	embeddedShellMu.RUnlock()
	return fn(cmd, width, height)
}

// SetStartEmbeddedShellForTesting overrides the shell launcher for testing and returns a cleanup func.
func SetStartEmbeddedShellForTesting(fn func(cmd *exec.Cmd, width, height int) (EmbeddedShellSession, error)) func() {
	embeddedShellMu.Lock()
	prev := startEmbeddedShell
	startEmbeddedShell = fn
	embeddedShellMu.Unlock()
	return func() {
		embeddedShellMu.Lock()
		startEmbeddedShell = prev
		embeddedShellMu.Unlock()
	}
}

// SetBrowserOpenerForTesting overrides the browser opener hook and returns a cleanup func.
func SetBrowserOpenerForTesting(fn func(url string) bool) func() {
	browserOpenerMu.Lock()
	prev := browserOpener
	browserOpener = fn
	browserOpenerMu.Unlock()
	return func() {
		browserOpenerMu.Lock()
		browserOpener = prev
		browserOpenerMu.Unlock()
	}
}

// SetBrowserCommandStarterForTesting overrides the OS command starter used by defaultBrowserOpener.
func SetBrowserCommandStarterForTesting(fn func(name string, args ...string) error) func() {
	browserOpenerMu.Lock()
	prev := browserCommandStarter
	browserCommandStarter = fn
	browserOpenerMu.Unlock()
	return func() {
		browserOpenerMu.Lock()
		browserCommandStarter = prev
		browserOpenerMu.Unlock()
	}
}

const (
	// ModalNone indicates no modal is active.
	ModalNone ModalType = ""
	// ModalLogs displays container or service logs.
	ModalLogs ModalType = "logs"
	// ModalInspect displays detailed container inspection data.
	ModalInspect ModalType = "inspect"
	// ModalComposeDown displays confirmation for docker compose down.
	ModalComposeDown ModalType = "compose_down"
	// ModalPrune displays Docker system prune options and confirmations.
	ModalPrune ModalType = "prune"
	// ModalRemoveContainer displays confirmation for removing a container.
	ModalRemoveContainer ModalType = "remove_container"
	// ModalRemoveImage displays confirmation for removing a Docker image.
	ModalRemoveImage ModalType = "remove_image"
	// ModalRemoveNetwork displays confirmation for removing a Docker network.
	ModalRemoveNetwork ModalType = "remove_network"
	// ModalRemoveVolume displays confirmation for removing a Docker volume.
	ModalRemoveVolume ModalType = "remove_volume"
	// ModalExec displays the interactive container shell launcher.
	ModalExec ModalType = "exec"
	// ModalSwarmScale displays interactive service replica scaling.
	ModalSwarmScale ModalType = "swarm_scale"
)

const (
	SortDefault = iota
	SortCPU
	SortMem
	SortName
	SortStatus
	sortModeCount
)

func tickCmd(d time.Duration) tea.Cmd {
	if d <= 0 {
		d = 2 * time.Second
	}
	return tea.Tick(d, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

// CommonState holds general application lifecycle and window dimensions.
type CommonState struct {
	version             string
	activeTab           TabID
	refreshInterval     time.Duration
	showHelp            bool
	helpScroll          int
	width               int
	height              int
	actionMessage       string
	actionMessageExpiry time.Time
	registry            *module.Registry
}

// NavState holds cursor positions, scroll offsets, sorting, and search filter queries per tab.
type NavState struct {
	cursorIdx          int
	imageCursorIdx     int
	composeCursorIdx   int
	networkCursorIdx   int
	volumeCursorIdx    int
	swarmCursorIdx     int
	lxcCursorIdx       int
	containerSortMode  int
	isFiltering        bool
	filterQuery        string
	showSwarm          bool
	showLxc            bool
	hideDetails        bool
	onlyUnusedImages   bool
	selectedContainers map[string]struct{}
	selectedImages     map[string]struct{}
	selectedNetworks   map[string]struct{}
	selectedVolumes    map[string]struct{}
}

// ShellState holds the embedded PTY shell terminal session.
type ShellState struct {
	embeddedShell      embeddedShellSession
	shellFocused       bool
	shellContainerName string
}

// ModalState holds state for active overlays and confirmation dialogs.
type ModalState struct {
	activeModal ModalType

	// Exec modal
	execTargetID      string
	execTargetName    string
	execCursorIdx     int
	execIsCustomInput bool
	execCustomCmd     string

	// Logs modal
	logsTargetName  string
	logsTargetID    string
	logsLines       []string
	logsScroll      int
	logsFilterQuery string
	logsMatcher     modals.LogMatcher
	logsFiltering   bool

	// Inspect modal
	inspectTarget      monitor.ContainerDetail
	inspectCustomTitle string
	inspectCustomLines []string
	inspectCopyID      string
	inspectScroll      int

	// Compose down modal
	composeDownTarget string

	// Remove container modal
	removeContainerTargetID   string
	removeContainerTargetName string
	removeContainerBatch      []monitor.ContainerItem

	// Remove image modal
	removeImageTargetID    string
	removeImageTargetName  string
	removeImageTargetInUse bool
	removeImageBatch       []monitor.DockerImage

	// Remove network modal
	removeNetworkTargetID        string
	removeNetworkTargetName      string
	removeNetworkContainersCount int
	removeNetworkBatch           []monitor.DockerNetwork

	// Remove volume modal
	removeVolumeTargetName  string
	removeVolumeTargetInUse bool
	removeVolumeBatch       []monitor.DockerVolume

	// Prune modal
	pruneUsage        monitor.DockerDiskUsage
	pruneUsageErr     string
	pruneUsageLoading bool
	pruneConfirm      int // 0 - menu, 1 - containers, 2 - images, 3 - volumes, 4 - all

	// Swarm scaling modal
	swarmScaleTargetID   string
	swarmScaleTargetName string
	swarmScaleCurrent    int
	swarmScaleDesired    int
	swarmScaleTyped      bool
}

// DataState holds cached domain data fetched asynchronously from the Docker daemon.
type DataState struct {
	dockerInfo monitor.DockerSummary
	images     []monitor.DockerImage
	compose    []monitor.ComposeProject
	networks   []monitor.DockerNetwork
	volumes    []monitor.DockerVolume
	swarm      monitor.SwarmSummary
	lxc        monitor.LxcSummary
	imageErr   string
	networkErr string
	volumeErr  string
	lastUpdate string
}

// Model contains the complete TUI application state composed of dedicated state domains.
type Model struct {
	poll            *pollGate
	lastSequence    uint64
	modalGeneration uint64
	CommonState
	NavState
	ShellState
	ModalState
	DataState
}

// SetRegistry configures the module registry for the TUI model.
func (m *Model) SetRegistry(r *module.Registry) {
	if r != nil {
		m.registry = r
	}
}

// Registry returns the active module registry, initializing a default if nil.
func (m *Model) Registry() *module.Registry {
	if m.registry == nil {
		m.registry = module.DefaultRegistry()
	}
	return m.registry
}

func (m Model) moduleContext() module.Context {
	return module.Context{
		ShowSwarm:      m.showSwarm,
		IsSwarmActive:  m.swarm.IsActive,
		ShowLxc:        m.showLxc,
		IsLxcAvailable: m.lxc.Available,
	}
}

// ModelOption configures a TUI Model instance during construction.
type ModelOption func(*Model)

// WithShowSwarm sets whether the Swarm tab should be forced to be visible.
func WithShowSwarm(show bool) ModelOption {
	return func(m *Model) {
		m.showSwarm = show
	}
}

// WithShowLxc sets whether the LXC tab should be forced to be visible.
func WithShowLxc(show bool) ModelOption {
	return func(m *Model) {
		m.showLxc = show
	}
}

// WithRegistry sets a custom module registry for the dashboard.
func WithRegistry(r *module.Registry) ModelOption {
	return func(m *Model) {
		m.SetRegistry(r)
	}
}

// WithOnlyUnusedImages configures the initial image filtering to show only unused images.
func WithOnlyUnusedImages(val bool) ModelOption {
	return func(m *Model) {
		m.onlyUnusedImages = val
	}
}

// WithSortMode sets the initial container sort mode.
func WithSortMode(mode int) ModelOption {
	return func(m *Model) {
		m.containerSortMode = mode
	}
}

// WithHideDetails sets whether the lower details pane should be hidden initially.
func WithHideDetails(hide bool) ModelOption {
	return func(m *Model) {
		m.hideDetails = hide
	}
}

// NewModelWithOptions creates a TUI model with a refresh interval, initial tab, version, and optional functional options.
// Startup is completely non-blocking: data is fetched asynchronously via Bubble Tea's Init() command.
func NewModelWithOptions(refreshInterval time.Duration, initialTab int, version string, opts ...ModelOption) Model {
	tab := TabID(initialTab)
	if tab < TabDocker || tab > TabCount {
		tab = TabDocker
	}
	if refreshInterval <= 0 {
		refreshInterval = 2 * time.Second
	}
	var m Model
	m.poll = &pollGate{}
	m.version = version
	m.activeTab = tab
	m.refreshInterval = refreshInterval
	m.showSwarm = tab == TabSwarm
	m.showLxc = tab == TabLxc
	m.selectedContainers = make(map[string]struct{})
	m.selectedImages = make(map[string]struct{})
	m.selectedNetworks = make(map[string]struct{})
	m.selectedVolumes = make(map[string]struct{})
	m.registry = module.DefaultRegistry()

	for _, opt := range opts {
		if opt != nil {
			opt(&m)
		}
	}

	return m
}

// NewModel creates a TUI model with a refresh interval and initial tab.
// Preserves backward compatibility while delegating to non-blocking NewModelWithOptions.
func NewModel(refreshInterval time.Duration, initialTab int, version string, showSwarm ...bool) Model {
	var opts []ModelOption
	if len(showSwarm) > 0 && showSwarm[0] {
		opts = append(opts, WithShowSwarm(true))
	}
	return NewModelWithOptions(refreshInterval, initialTab, version, opts...)
}

func (m *Model) applyActionsData(d actions.DataFetchedMsg) {
	if d.Sequence != 0 {
		if d.Sequence <= m.lastSequence {
			return
		}
		m.lastSequence = d.Sequence
	}
	m.dockerInfo = d.DockerInfo
	m.images = d.Images
	m.compose = d.Compose
	m.networks = d.Networks
	m.volumes = d.Volumes
	m.swarm = d.Swarm
	m.lxc = d.Lxc
	m.imageErr = d.ImageErr
	m.networkErr = d.NetworkErr
	m.volumeErr = d.VolumeErr
	m.lastUpdate = d.Timestamp

	m.clampCursor()
	m.pruneSelections()

	if m.registry != nil {
		currID, hasID := ModuleIDFromTabID(m.activeTab)
		if hasID && !m.registry.IsModuleVisible(currID, m.moduleContext()) {
			visible := m.registry.VisibleModules(m.moduleContext())
			if len(visible) > 0 {
				if tabID, ok := TabIDFromModuleID(visible[0].ID); ok {
					m.activeTab = tabID
					m.isFiltering = false
				}
			}
			switch currID {
			case module.IDSwarm:
				m.showToast("Host is not part of an active Swarm cluster.")
			case module.IDLxc:
				m.showToast("Linux LXC runtime is not available on this host.")
			}
		}
	} else {
		if !m.IsSwarmVisible() && m.activeTab == TabSwarm {
			m.activeTab = TabDocker
			m.isFiltering = false
			m.showToast("Host is not part of an active Swarm cluster.")
		} else if !m.IsLxcVisible() && m.activeTab == TabLxc {
			m.activeTab = TabDocker
			m.isFiltering = false
			m.showToast("Linux LXC runtime is not available on this host.")
		}
	}
}

func (m *Model) applyFetchedData(d dataFetchedMsg) {
	m.applyActionsData(d)
}

var fetchDockerData = fetchAllData

func shouldProbe(reg *module.Registry, id module.ID) bool {
	if reg == nil {
		return false
	}
	if _, ok := reg.GetModule(id); !ok {
		return false
	}
	cfg := reg.GetModuleConfig(id)
	return cfg.Enabled == nil || *cfg.Enabled
}

func (m Model) buildFetchOptions(reg *module.Registry, ctx module.Context) actions.FetchOptions {
	return actions.FetchOptions{
		IncludeImages:   reg.IsModuleVisible(module.IDImages, ctx),
		IncludeNetworks: reg.IsModuleVisible(module.IDNetworks, ctx),
		IncludeVolumes:  reg.IsModuleVisible(module.IDVolumes, ctx),
		IncludeSwarm:    shouldProbe(reg, module.IDSwarm),
		IncludeLxc:      shouldProbe(reg, module.IDLxc),
	}
}

func (m *Model) fetchAllData() {
	if m.registry != nil {
		opts := m.buildFetchOptions(m.registry, m.moduleContext())
		m.applyActionsData(actions.FetchAllDataWithOptions(opts))
		return
	}
	m.applyFetchedData(fetchDockerData())
}

// FetchDataCmd returns a tea.Cmd that queries Docker and LXC resources for only the active and visible modules.
func (m Model) FetchDataCmd() tea.Cmd {
	opts := m.buildFetchOptions(m.Registry(), m.moduleContext())

	return func() tea.Msg {
		return actions.FetchAllDataWithOptions(opts)
	}
}

// Init starts the periodic ticker and asynchronously triggers the initial data fetch.
func (m Model) Init() tea.Cmd {
	return tea.Batch(
		tickCmd(m.refreshInterval),
		m.requestRefresh(),
	)
}

func (m *Model) showToast(msg string) {
	m.actionMessage = msg
	m.actionMessageExpiry = time.Now().Add(4 * time.Second)
}

// ShowToast displays an ephemeral notification message in the dashboard.
func (m *Model) ShowToast(msg string) {
	m.showToast(msg)
}

func (m *Model) copyToClipboard(text string) {
	if err := clipboard.Write(text); err != nil {
		if errors.Is(err, clipboard.ErrTextTooLarge) {
			m.showToast("Clipboard limit (100 KB) exceeded — press [w] to export to file")
			return
		}
		m.showToast(fmt.Sprintf("Clipboard error: %v", err))
		return
	}
	if strings.Contains(text, "\n") {
		lineCount := strings.Count(text, "\n") + 1
		m.showToast(fmt.Sprintf("Copied %d lines to clipboard", lineCount))
		return
	}
	if len(text) > 120 {
		m.showToast(fmt.Sprintf("Copied %d chars to clipboard", len(text)))
		return
	}
	m.showToast(fmt.Sprintf("Copied to clipboard: %s", text))
}

func (m *Model) copySanitizedToClipboard(kind string, lineCount int, res components.SanitizeResult) {
	if err := clipboard.Write(res.Text); err != nil {
		if errors.Is(err, clipboard.ErrTextTooLarge) {
			m.showToast(fmt.Sprintf("Clipboard limit (100 KB) exceeded (%s) — press [w] to export to file", res.Summary()))
			return
		}
		m.showToast(fmt.Sprintf("Clipboard error: %v", err))
		return
	}
	m.showToast(fmt.Sprintf("Copied %d sanitized %s line(s) (%s)", lineCount, kind, res.Summary()))
}

// CopyToClipboard writes text to the system clipboard and notifies the user via a toast.
func (m *Model) CopyToClipboard(text string) {
	m.copyToClipboard(text)
}

func formatFetchError(err error) string {
	return actions.FormatFetchError(err)
}

// openModal activates the specified modal dialog.
func (m *Model) openModal(modal ModalType) {
	m.modalGeneration++
	m.activeModal = modal
	if modal == ModalLogs {
		m.logsFiltering = false
		m.logsFilterQuery = ""
		m.logsMatcher = modals.LogMatcher{}
	}
	if modal == ModalInspect {
		m.inspectScroll = 0
	}
}

// closeModal dismisses the active modal dialog and cleans ephemeral input state and allocations.
func (m *Model) closeModal() {
	m.modalGeneration++
	m.activeModal = ModalNone
	m.execIsCustomInput = false
	m.execCustomCmd = ""
	m.execTargetID = ""
	m.execTargetName = ""
	m.execCursorIdx = 0

	m.logsFiltering = false
	m.logsFilterQuery = ""
	m.logsMatcher = modals.LogMatcher{}
	m.logsTargetName = ""
	m.logsTargetID = ""
	m.logsLines = nil
	m.logsScroll = 0

	m.inspectTarget = monitor.ContainerDetail{}
	m.inspectCustomTitle = ""
	m.inspectCustomLines = nil
	m.inspectCopyID = ""
	m.inspectScroll = 0

	m.composeDownTarget = ""

	m.removeContainerTargetID = ""
	m.removeContainerTargetName = ""
	m.removeContainerBatch = nil

	m.removeImageTargetID = ""
	m.removeImageTargetName = ""
	m.removeImageTargetInUse = false
	m.removeImageBatch = nil

	m.removeNetworkTargetID = ""
	m.removeNetworkTargetName = ""
	m.removeNetworkContainersCount = 0
	m.removeNetworkBatch = nil

	m.removeVolumeTargetName = ""
	m.removeVolumeTargetInUse = false
	m.removeVolumeBatch = nil

	m.pruneUsage = monitor.DockerDiskUsage{}
	m.pruneUsageErr = ""
	m.pruneUsageLoading = false
	m.pruneConfirm = 0

	m.swarmScaleTargetID = ""
	m.swarmScaleTargetName = ""
	m.swarmScaleCurrent = 0
	m.swarmScaleDesired = 0
	m.swarmScaleTyped = false
}

// OpenModal activates the specified modal dialog.
func (m *Model) OpenModal(modal ModalType) {
	m.openModal(modal)
}

// CloseModal dismisses the active modal dialog.
func (m *Model) CloseModal() {
	m.closeModal()
}

// IsModalOpen reports whether an overlay modal dialog is currently active.
func (m Model) IsModalOpen() bool {
	return m.activeModal.IsOpen()
}

// IsHelpOpen reports whether the help overlay window is currently active.
func (m Model) IsHelpOpen() bool {
	return m.showHelp
}

// ActiveModal returns the current active modal dialog.
func (m Model) ActiveModal() ModalType {
	return m.activeModal
}

// ActiveTab returns the current active tab.
func (m Model) ActiveTab() TabID {
	return m.activeTab
}

// SetTab switches the active tab.
func (m *Model) SetTab(tab TabID) {
	m.setTab(tab)
}

// SetLogsForTesting sets logs content on the model for testing purposes.
func (m *Model) SetLogsForTesting(targetName, targetID string, lines []string) {
	m.logsTargetName = targetName
	m.logsTargetID = targetID
	m.logsLines = lines
}

// SetInspectForTesting sets inspect target on the model for testing purposes.
func (m *Model) SetInspectForTesting(detail monitor.ContainerDetail) {
	m.inspectTarget = detail
}

// SetCursorForTesting sets cursor indices across tabs for testing purposes.
func (m *Model) SetCursorForTesting(idx int) {
	m.cursorIdx = idx
	m.imageCursorIdx = idx
	m.composeCursorIdx = idx
	m.networkCursorIdx = idx
	m.volumeCursorIdx = idx
	m.swarmCursorIdx = idx
	m.lxcCursorIdx = idx
}

// ToggleDetails toggles visibility of the lower details card.
func (m *Model) ToggleDetails() {
	m.hideDetails = !m.hideDetails
}

// SetHideDetails explicitly sets visibility of the lower details card.
func (m *Model) SetHideDetails(hide bool) {
	m.hideDetails = hide
}

// LogsScroll returns current vertical scroll offset in logs modal.
func (m Model) LogsScroll() int {
	return m.logsScroll
}

// InspectScroll returns current vertical scroll offset in inspect modal.
func (m Model) InspectScroll() int {
	return m.inspectScroll
}

// LogsLines returns the slice of log lines loaded in logs modal.
func (m Model) LogsLines() []string {
	return m.logsLines
}

// LogsTargetName returns the display target name for logs modal.
func (m Model) LogsTargetName() string {
	return m.logsTargetName
}

// InspectCopyID returns the ID to copy in inspect modal.
func (m Model) InspectCopyID() string {
	return m.inspectCopyID
}

// InspectCustomTitle returns the custom title set in inspect modal.
func (m Model) InspectCustomTitle() string {
	return m.inspectCustomTitle
}

func (m Model) modalVisibleLines() int {
	return modals.CalculateVisibleRows(m.height, modals.DefaultMaxVisibleLogs)
}
