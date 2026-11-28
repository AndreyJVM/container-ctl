package tui

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/AndreyJVM/container-ctl/internal/monitor"
	"github.com/AndreyJVM/container-ctl/internal/tui/actions"
	"github.com/AndreyJVM/container-ctl/internal/tui/modals"
	tea "github.com/charmbracelet/bubbletea"
)

// TimeFormat is the standard format used for dashboard timestamps.
const TimeFormat = actions.TimeFormat

// Prune options constants.
const (
	PruneOptionContainers = actions.PruneOptionContainers
	PruneOptionImages     = actions.PruneOptionImages
	PruneOptionVolumes    = actions.PruneOptionVolumes
	PruneOptionAll        = actions.PruneOptionAll
)

func fetchAllData() dataFetchedMsg {
	return actions.FetchAllData()
}

func fetchDataCmd() tea.Cmd {
	return func() tea.Msg {
		return fetchAllData()
	}
}

func wrapAction(cmd tea.Cmd) tea.Cmd {
	return cmd
}

func makeActionCmd(action func() error, errPrefix, successMsg string) tea.Cmd {
	return actions.MakeActionCmd(action, errPrefix, successMsg)
}

func startContainerCmd(id, name string) tea.Cmd {
	return wrapAction(actions.StartContainer(id, name))
}

func stopContainerCmd(id, name string) tea.Cmd {
	return wrapAction(actions.StopContainer(id, name))
}

func restartContainerCmd(id, name string) tea.Cmd {
	return wrapAction(actions.RestartContainer(id, name))
}

func killContainerCmd(id, name string) tea.Cmd {
	return wrapAction(actions.KillContainer(id, name))
}

func removeContainerCmd(id, name string) tea.Cmd {
	return wrapAction(actions.RemoveContainer(id, name))
}

func batchStartContainersCmd(items []monitor.ContainerItem) tea.Cmd {
	return wrapAction(actions.BatchStartContainers(items))
}

func batchStopContainersCmd(items []monitor.ContainerItem) tea.Cmd {
	return wrapAction(actions.BatchStopContainers(items))
}

func batchRestartContainersCmd(items []monitor.ContainerItem) tea.Cmd {
	return wrapAction(actions.BatchRestartContainers(items))
}

func batchKillContainersCmd(items []monitor.ContainerItem) tea.Cmd {
	return wrapAction(actions.BatchKillContainers(items))
}

func batchRemoveContainersCmd(items []monitor.ContainerItem) tea.Cmd {
	return wrapAction(actions.BatchRemoveContainers(items))
}

func removeImageCmd(id, name string, force bool) tea.Cmd {
	return wrapAction(actions.RemoveImage(id, name, force))
}

func removeNetworkCmd(id, name string) tea.Cmd {
	return wrapAction(actions.RemoveNetwork(id, name))
}

func removeVolumeCmd(name string, force bool) tea.Cmd {
	return wrapAction(actions.RemoveVolume(name, force))
}

func batchRemoveImagesCmd(items []monitor.DockerImage, force bool) tea.Cmd {
	return wrapAction(actions.BatchRemoveImages(items, force))
}

func batchRemoveNetworksCmd(items []monitor.DockerNetwork) tea.Cmd {
	return wrapAction(actions.BatchRemoveNetworks(items))
}

func batchRemoveVolumesCmd(items []monitor.DockerVolume, force bool) tea.Cmd {
	return wrapAction(actions.BatchRemoveVolumes(items, force))
}

func startComposeCmd(name string, containers []monitor.ContainerItem) tea.Cmd {
	return wrapAction(actions.StartCompose(name, containers))
}

func stopComposeCmd(name string, containers []monitor.ContainerItem) tea.Cmd {
	return wrapAction(actions.StopCompose(name, containers))
}

func restartComposeCmd(name string, containers []monitor.ContainerItem) tea.Cmd {
	return wrapAction(actions.RestartCompose(name, containers))
}

func downComposeCmd(name string, containers []monitor.ContainerItem) tea.Cmd {
	return wrapAction(actions.DownCompose(name, containers))
}

func scaleSwarmServiceCmd(id, name string, replicas int) tea.Cmd {
	return wrapAction(actions.ScaleSwarmService(id, name, replicas))
}

func executePrune(option int) (string, error) {
	return actions.ExecutePrune(option)
}

func pruneCmd(option int) tea.Cmd {
	return wrapAction(actions.Prune(option))
}

func fetchContainerLogsCmd(id, name string, tail int, refresh bool) tea.Cmd {
	return func() tea.Msg {
		logs, err := monitor.GetContainerLogs(id, tail)
		if err != nil {
			return logsFetchedMsg{targetName: name, targetID: id, err: err, refresh: refresh}
		}
		var lines []string
		if trimmed := strings.TrimSpace(logs); trimmed != "" {
			lines = strings.Split(trimmed, "\n")
		}
		return logsFetchedMsg{targetName: name, targetID: id, lines: lines, refresh: refresh}
	}
}

func fetchComposeLogsCmd(name string, containers []monitor.ContainerItem, tail int, refresh bool) tea.Cmd {
	return func() tea.Msg {
		logs, err := monitor.GetComposeProjectLogs(name, containers, tail)
		targetName := "Compose: " + name
		if err != nil {
			return logsFetchedMsg{targetName: targetName, targetID: name, err: err, refresh: refresh}
		}
		var lines []string
		if trimmed := strings.TrimSpace(logs); trimmed != "" {
			lines = strings.Split(trimmed, "\n")
		}
		return logsFetchedMsg{targetName: targetName, targetID: name, lines: lines, refresh: refresh}
	}
}

func fetchSwarmLogsCmd(id, name string, tail int, refresh bool) tea.Cmd {
	return func() tea.Msg {
		logs, err := monitor.GetSwarmServiceLogs(id, tail)
		targetName := "Swarm: " + name
		if err != nil {
			return logsFetchedMsg{targetName: targetName, targetID: id, err: err, refresh: refresh}
		}
		var lines []string
		if trimmed := strings.TrimSpace(logs); trimmed != "" {
			lines = strings.Split(trimmed, "\n")
		}
		return logsFetchedMsg{targetName: targetName, targetID: id, lines: lines, refresh: refresh}
	}
}

func fetchContainerInspectCmd(id string) tea.Cmd {
	return func() tea.Msg {
		detail, err := monitor.GetContainerDetail(id)
		if err != nil {
			return inspectFetchedMsg{targetID: id, err: err}
		}
		return inspectFetchedMsg{
			targetID: id,
			detail:   detail,
			copyID:   id,
		}
	}
}

func fetchNetworkInspectCmd(net monitor.DockerNetwork) tea.Cmd {
	return func() tea.Msg {
		inspectStr, _ := monitor.GetNetworkInspectJSON(net.ID)
		if strings.TrimSpace(inspectStr) == "" {
			if b, mErr := json.MarshalIndent(net, "", "  "); mErr == nil {
				inspectStr = string(b)
			}
		}
		copyID := net.ID
		if copyID == "" {
			copyID = net.Name
		}
		return inspectFetchedMsg{
			targetID:    net.ID,
			customTitle: fmt.Sprintf("NETWORK INSPECTION: %s", net.Name),
			customLines: modals.BuildNetworkInspectLines(net, inspectStr),
			copyID:      copyID,
		}
	}
}

func fetchVolumeInspectCmd(vol monitor.DockerVolume) tea.Cmd {
	return func() tea.Msg {
		inspectStr, _ := monitor.GetVolumeInspectJSON(vol.Name)
		if strings.TrimSpace(inspectStr) == "" {
			if b, mErr := json.MarshalIndent(vol, "", "  "); mErr == nil {
				inspectStr = string(b)
			}
		}
		return inspectFetchedMsg{
			targetID:    vol.Name,
			customTitle: fmt.Sprintf("VOLUME INSPECTION: %s", vol.Name),
			customLines: modals.BuildVolumeInspectLines(vol, inspectStr),
			copyID:      vol.Name,
		}
	}
}
