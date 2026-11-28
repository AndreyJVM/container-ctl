package actions

import (
	"fmt"
	"strings"

	"github.com/AndreyJVM/container-ctl/internal/monitor"
	tea "github.com/charmbracelet/bubbletea"
)

var (
	startContainerFunc   = monitor.StartContainer
	stopContainerFunc    = monitor.StopContainer
	restartContainerFunc = monitor.RestartContainer
	killContainerFunc    = monitor.KillContainer
	removeContainerFunc  = monitor.RemoveContainer
	removeImageFunc      = monitor.RemoveDockerImage
	removeNetworkFunc    = monitor.RemoveDockerNetwork
	removeVolumeFunc     = monitor.RemoveDockerVolume
)

func runBatch[T any](
	items []T,
	emptyMsg string,
	nounPlural string,
	pastVerb string,
	errVerb string,
	shouldProcess func(T) bool,
	nameFn func(T) string,
	actionFn func(T) error,
) tea.Cmd {
	return func() tea.Msg {
		if len(items) == 0 {
			return FinishedMsg{Message: emptyMsg}
		}
		var errs []string
		done := 0
		for _, item := range items {
			if shouldProcess != nil && !shouldProcess(item) {
				continue
			}
			if err := actionFn(item); err != nil {
				errs = append(errs, fmt.Sprintf("%s: %v", nameFn(item), err))
			} else {
				done++
			}
		}
		if len(errs) > 0 {
			return FinishedMsg{
				Message: fmt.Sprintf("%s %d %s, %d failed", pastVerb, done, nounPlural, len(errs)),
				Err:     fmt.Errorf("%s errors: %s", errVerb, strings.Join(errs, "; ")),
				Refresh: true,
			}
		}
		return FinishedMsg{
			Message: fmt.Sprintf("%s %d %s successfully", pastVerb, done, nounPlural),
			Refresh: true,
		}
	}
}

func isRunningContainer(c monitor.ContainerItem) bool    { return c.State == "running" }
func isNotRunningContainer(c monitor.ContainerItem) bool { return c.State != "running" }
func containerName(c monitor.ContainerItem) string       { return c.Name }

// BatchStartContainers starts all specified containers that are not currently running.
func BatchStartContainers(items []monitor.ContainerItem) tea.Cmd {
	return runBatch(items, "No containers selected", "container(s)", "Started", "start",
		isNotRunningContainer, containerName, func(c monitor.ContainerItem) error {
			return startContainerFunc(c.ID)
		})
}

// BatchStopContainers stops all specified containers that are currently running.
func BatchStopContainers(items []monitor.ContainerItem) tea.Cmd {
	return runBatch(items, "No containers selected", "container(s)", "Stopped", "stop",
		isRunningContainer, containerName, func(c monitor.ContainerItem) error {
			return stopContainerFunc(c.ID)
		})
}

// BatchRestartContainers restarts all specified containers.
func BatchRestartContainers(items []monitor.ContainerItem) tea.Cmd {
	return runBatch(items, "No containers selected", "container(s)", "Restarted", "restart",
		nil, containerName, func(c monitor.ContainerItem) error {
			return restartContainerFunc(c.ID)
		})
}

// BatchKillContainers force-kills all specified running containers with SIGKILL.
func BatchKillContainers(items []monitor.ContainerItem) tea.Cmd {
	return runBatch(items, "No containers selected", "container(s)", "Force-killed", "kill",
		isRunningContainer, containerName, func(c monitor.ContainerItem) error {
			return killContainerFunc(c.ID)
		})
}

// BatchRemoveContainers removes all specified containers.
func BatchRemoveContainers(items []monitor.ContainerItem) tea.Cmd {
	return runBatch(items, "No containers selected", "container(s)", "Removed", "remove",
		nil, containerName, func(c monitor.ContainerItem) error {
			return removeContainerFunc(c.ID)
		})
}

// BatchRemoveImages removes all specified Docker images.
func BatchRemoveImages(items []monitor.DockerImage, force bool) tea.Cmd {
	return runBatch(items, "No images selected", "image(s)", "Removed", "remove",
		nil,
		func(img monitor.DockerImage) string {
			if img.Repository == "" || img.Repository == "<none>" {
				return img.ID
			}
			return img.Repository
		},
		func(img monitor.DockerImage) error {
			return removeImageFunc(img.ID, force)
		})
}

// BatchRemoveNetworks removes all specified Docker networks.
func BatchRemoveNetworks(items []monitor.DockerNetwork) tea.Cmd {
	return runBatch(items, "No networks selected", "network(s)", "Removed", "remove",
		nil,
		func(net monitor.DockerNetwork) string { return net.Name },
		func(net monitor.DockerNetwork) error { return removeNetworkFunc(net.ID) })
}

// BatchRemoveVolumes removes all specified Docker volumes.
func BatchRemoveVolumes(items []monitor.DockerVolume, force bool) tea.Cmd {
	return runBatch(items, "No volumes selected", "volume(s)", "Removed", "remove",
		nil,
		func(vol monitor.DockerVolume) string { return vol.Name },
		func(vol monitor.DockerVolume) error { return removeVolumeFunc(vol.Name, force) })
}
