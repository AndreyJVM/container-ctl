package actions

import (
	"fmt"
	"sync"
	"time"

	"github.com/AndreyJVM/container-ctl/internal/monitor"
	tea "github.com/charmbracelet/bubbletea"
)

// TimeFormat is the standard format used for dashboard timestamps.
const TimeFormat = "15:04:05"

// Prune options constants.
const (
	PruneOptionContainers = 1
	PruneOptionImages     = 2
	PruneOptionVolumes    = 3
	PruneOptionAll        = 4
)

// FinishedMsg is returned upon completion of an async container or compose operation.
type FinishedMsg struct {
	Message string
	Err     error
	Refresh bool
}

// DataFetchedMsg delivers freshly gathered metrics and container lists across all domains.
type DataFetchedMsg struct {
	Sequence   uint64
	DockerInfo monitor.DockerSummary
	Images     []monitor.DockerImage
	Compose    []monitor.ComposeProject
	Networks   []monitor.DockerNetwork
	Volumes    []monitor.DockerVolume
	Swarm      monitor.SwarmSummary
	Lxc        monitor.LxcSummary
	ImageErr   string
	NetworkErr string
	VolumeErr  string
	Timestamp  string
}

// FetchOptions selects which optional subsystems to query during a refresh cycle.
type FetchOptions struct {
	IncludeImages   bool
	IncludeNetworks bool
	IncludeVolumes  bool
	IncludeSwarm    bool
	IncludeLxc      bool
}

// FormatFetchError converts an error into a string, returning empty string for nil.
func FormatFetchError(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// FetchAllDataWithOptions queries container subsystems concurrently according to opts.
func FetchAllDataWithOptions(opts FetchOptions) DataFetchedMsg {
	var (
		dockerInfo monitor.DockerSummary
		images     []monitor.DockerImage
		imageErr   error
		networks   []monitor.DockerNetwork
		networkErr error
		volumes    []monitor.DockerVolume
		volumeErr  error
		swarm      monitor.SwarmSummary
		lxcSummary monitor.LxcSummary
		wg         sync.WaitGroup
	)

	wg.Add(1)
	go func() {
		defer wg.Done()
		dockerInfo = monitor.GetDockerSummary()
	}()

	if opts.IncludeImages {
		wg.Add(1)
		go func() {
			defer wg.Done()
			images, imageErr = monitor.GetDockerImages()
		}()
	}

	if opts.IncludeNetworks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			networks, networkErr = monitor.GetDockerNetworks()
		}()
	}

	if opts.IncludeVolumes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			volumes, volumeErr = monitor.GetDockerVolumes()
		}()
	}

	if opts.IncludeSwarm {
		wg.Add(1)
		go func() {
			defer wg.Done()
			swarm = monitor.GetSwarmSummary()
		}()
	}

	if opts.IncludeLxc {
		wg.Add(1)
		go func() {
			defer wg.Done()
			lxcSummary = monitor.GetLxcSummary()
		}()
	}

	wg.Wait()

	return DataFetchedMsg{
		DockerInfo: dockerInfo,
		Images:     images,
		Compose:    monitor.GetComposeProjects(dockerInfo.Containers),
		Networks:   networks,
		Volumes:    monitor.EnrichVolumesWithContainers(volumes, dockerInfo.Containers),
		Swarm:      swarm,
		Lxc:        lxcSummary,
		ImageErr:   FormatFetchError(imageErr),
		NetworkErr: FormatFetchError(networkErr),
		VolumeErr:  FormatFetchError(volumeErr),
		Timestamp:  time.Now().Format(TimeFormat),
	}
}

// FetchAllDataFiltered queries Docker resources concurrently, allowing selective subsystem fetching.
func FetchAllDataFiltered(includeImages, includeNetworks, includeVolumes, includeSwarm bool) DataFetchedMsg {
	return FetchAllDataWithOptions(FetchOptions{
		IncludeImages:   includeImages,
		IncludeNetworks: includeNetworks,
		IncludeVolumes:  includeVolumes,
		IncludeSwarm:    includeSwarm,
	})
}

// FetchAllData queries all Docker and LXC resources concurrently.
func FetchAllData() DataFetchedMsg {
	return FetchAllDataWithOptions(FetchOptions{
		IncludeImages:   true,
		IncludeNetworks: true,
		IncludeVolumes:  true,
		IncludeSwarm:    true,
		IncludeLxc:      true,
	})
}

// FetchData creates a tea.Cmd to fetch all Docker and LXC data asynchronously.
func FetchData() tea.Cmd {
	return func() tea.Msg {
		return FetchAllData()
	}
}

func MakeActionCmd(action func() error, errPrefix, successMsg string) tea.Cmd {
	return func() tea.Msg {
		if err := action(); err != nil {
			return FinishedMsg{Err: fmt.Errorf("%s%w", errPrefix, err)}
		}
		return FinishedMsg{Message: successMsg, Refresh: true}
	}
}

// StartContainer returns a command to start a container.
func StartContainer(id, name string) tea.Cmd {
	return MakeActionCmd(
		func() error { return monitor.StartContainer(id) },
		"Error starting container: ",
		fmt.Sprintf("Container %s started", name),
	)
}

// StopContainer returns a command to stop a container.
func StopContainer(id, name string) tea.Cmd {
	return MakeActionCmd(
		func() error { return monitor.StopContainer(id) },
		"Error stopping container: ",
		fmt.Sprintf("Container %s stopped", name),
	)
}

// RestartContainer returns a command to restart a container.
func RestartContainer(id, name string) tea.Cmd {
	return MakeActionCmd(
		func() error { return monitor.RestartContainer(id) },
		"Error restarting container: ",
		fmt.Sprintf("Container %s restarted successfully", name),
	)
}

// KillContainer returns a command to force-kill a container with SIGKILL.
func KillContainer(id, name string) tea.Cmd {
	return MakeActionCmd(
		func() error { return monitor.KillContainer(id) },
		"Error killing container: ",
		fmt.Sprintf("Container %s force-killed successfully", name),
	)
}

// RemoveContainer returns a command to remove a container.
func RemoveContainer(id, name string) tea.Cmd {
	return MakeActionCmd(
		func() error { return monitor.RemoveContainer(id) },
		"Error removing container: ",
		fmt.Sprintf("Container %s removed successfully", name),
	)
}

// RemoveImage returns a command to remove a Docker image.
func RemoveImage(id, name string, force bool) tea.Cmd {
	return MakeActionCmd(
		func() error { return monitor.RemoveDockerImage(id, force) },
		"Error removing image: ",
		fmt.Sprintf("Image %s removed successfully", name),
	)
}

// RemoveNetwork returns a command to remove a Docker network.
func RemoveNetwork(id, name string) tea.Cmd {
	return MakeActionCmd(
		func() error { return monitor.RemoveDockerNetwork(id) },
		"Error removing network: ",
		fmt.Sprintf("Network %s removed successfully", name),
	)
}

// RemoveVolume returns a command to remove a Docker volume.
func RemoveVolume(name string, force bool) tea.Cmd {
	return MakeActionCmd(
		func() error { return monitor.RemoveDockerVolume(name, force) },
		"Error removing volume: ",
		fmt.Sprintf("Volume %s removed successfully", name),
	)
}

// StartCompose returns a command to start a Compose project.
func StartCompose(name string, containers []monitor.ContainerItem) tea.Cmd {
	return MakeActionCmd(
		func() error { return monitor.StartComposeProject(name, containers) },
		"Error starting project: ",
		fmt.Sprintf("Project %s started successfully", name),
	)
}

// StopCompose returns a command to stop a Compose project.
func StopCompose(name string, containers []monitor.ContainerItem) tea.Cmd {
	return MakeActionCmd(
		func() error { return monitor.StopComposeProject(name, containers) },
		"Error stopping project: ",
		fmt.Sprintf("Project %s stopped successfully", name),
	)
}

// RestartCompose returns a command to restart a Compose project.
func RestartCompose(name string, containers []monitor.ContainerItem) tea.Cmd {
	return MakeActionCmd(
		func() error { return monitor.RestartComposeProject(name, containers) },
		"Error restarting project: ",
		fmt.Sprintf("Project %s restarted successfully", name),
	)
}

// DownCompose returns a command to tear down a Compose project.
func DownCompose(name string, containers []monitor.ContainerItem) tea.Cmd {
	return MakeActionCmd(
		func() error { return monitor.DownComposeProject(name, containers) },
		"Error downing project: ",
		fmt.Sprintf("Project %s downed successfully", name),
	)
}

// ScaleSwarmService returns a command to scale a Swarm service.
func ScaleSwarmService(id, name string, replicas int) tea.Cmd {
	return MakeActionCmd(
		func() error { return monitor.ScaleSwarmService(id, replicas) },
		"Error scaling service: ",
		fmt.Sprintf("Service %s scaled to %d replicas", name, replicas),
	)
}

// StartLxcContainer returns a command to start an LXC container.
func StartLxcContainer(name string) tea.Cmd {
	return MakeActionCmd(
		func() error { return monitor.StartLxcContainer(name) },
		"Error starting LXC container: ",
		fmt.Sprintf("LXC container %s started", name),
	)
}

// StopLxcContainer returns a command to stop an LXC container.
func StopLxcContainer(name string) tea.Cmd {
	return MakeActionCmd(
		func() error { return monitor.StopLxcContainer(name) },
		"Error stopping LXC container: ",
		fmt.Sprintf("LXC container %s stopped", name),
	)
}

// RestartLxcContainer returns a command to restart an LXC container.
func RestartLxcContainer(name string) tea.Cmd {
	return MakeActionCmd(
		func() error { return monitor.RestartLxcContainer(name) },
		"Error restarting LXC container: ",
		fmt.Sprintf("LXC container %s restarted successfully", name),
	)
}

// ExecutePrune runs the specified prune operation.
func ExecutePrune(option int) (string, error) {
	switch option {
	case PruneOptionContainers:
		return monitor.PruneContainers()
	case PruneOptionImages:
		return monitor.PruneImages()
	case PruneOptionVolumes:
		return monitor.PruneVolumes()
	case PruneOptionAll:
		return monitor.PruneAll()
	default:
		return "", fmt.Errorf("unknown prune option: %d", option)
	}
}

// Prune returns a command to prune unused Docker resources.
func Prune(option int) tea.Cmd {
	return func() tea.Msg {
		res, err := ExecutePrune(option)
		if err != nil {
			return FinishedMsg{Err: fmt.Errorf("Prune error: %w", err)}
		}
		return FinishedMsg{Message: res, Refresh: true}
	}
}
