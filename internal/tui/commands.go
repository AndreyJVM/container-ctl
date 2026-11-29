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

func makeActionCmd(action func() error, errPrefix, successMsg string) tea.Cmd {
	return actions.MakeActionCmd(action, errPrefix, successMsg)
}

func startContainerCmd(id, name string) tea.Cmd {
	return actions.StartContainer(id, name)
}

func stopContainerCmd(id, name string) tea.Cmd {
	return actions.StopContainer(id, name)
}

func restartContainerCmd(id, name string) tea.Cmd {
	return actions.RestartContainer(id, name)
}

func killContainerCmd(id, name string) tea.Cmd {
	return actions.KillContainer(id, name)
}

func removeContainerCmd(id, name string) tea.Cmd {
	return actions.RemoveContainer(id, name)
}

func batchStartContainersCmd(items []monitor.ContainerItem) tea.Cmd {
	return actions.BatchStartContainers(items)
}

func batchStopContainersCmd(items []monitor.ContainerItem) tea.Cmd {
	return actions.BatchStopContainers(items)
}

func batchRestartContainersCmd(items []monitor.ContainerItem) tea.Cmd {
	return actions.BatchRestartContainers(items)
}

func batchKillContainersCmd(items []monitor.ContainerItem) tea.Cmd {
	return actions.BatchKillContainers(items)
}

func batchRemoveContainersCmd(items []monitor.ContainerItem) tea.Cmd {
	return actions.BatchRemoveContainers(items)
}

func removeImageCmd(id, name string, force bool) tea.Cmd {
	return actions.RemoveImage(id, name, force)
}

func removeNetworkCmd(id, name string) tea.Cmd {
	return actions.RemoveNetwork(id, name)
}

func removeVolumeCmd(name string, force bool) tea.Cmd {
	return actions.RemoveVolume(name, force)
}

func batchRemoveImagesCmd(items []monitor.DockerImage, force bool) tea.Cmd {
	return actions.BatchRemoveImages(items, force)
}

func batchRemoveNetworksCmd(items []monitor.DockerNetwork) tea.Cmd {
	return actions.BatchRemoveNetworks(items)
}

func batchRemoveVolumesCmd(items []monitor.DockerVolume, force bool) tea.Cmd {
	return actions.BatchRemoveVolumes(items, force)
}

func startComposeCmd(name string, containers []monitor.ContainerItem) tea.Cmd {
	return actions.StartCompose(name, containers)
}

func stopComposeCmd(name string, containers []monitor.ContainerItem) tea.Cmd {
	return actions.StopCompose(name, containers)
}

func restartComposeCmd(name string, containers []monitor.ContainerItem) tea.Cmd {
	return actions.RestartCompose(name, containers)
}

func downComposeCmd(name string, containers []monitor.ContainerItem) tea.Cmd {
	return actions.DownCompose(name, containers)
}

func scaleSwarmServiceCmd(id, name string, replicas int) tea.Cmd {
	return actions.ScaleSwarmService(id, name, replicas)
}

func executePrune(option int) (string, error) {
	return actions.ExecutePrune(option)
}

func pruneCmd(option int) tea.Cmd {
	return actions.Prune(option)
}

func fetchDiskUsageCmd() tea.Cmd {
	return func() tea.Msg {
		usage, err := getDockerDiskUsage()
		return diskUsageFetchedMsg{usage: usage, err: err}
	}
}

func buildLogsFetchedMsg(targetName, targetID, logs string, err error, refresh bool) logsFetchedMsg {
	if err != nil {
		return logsFetchedMsg{targetName: targetName, targetID: targetID, err: err, refresh: refresh}
	}
	var lines []string
	if trimmed := strings.TrimSpace(logs); trimmed != "" {
		lines = strings.Split(trimmed, "\n")
	}
	return logsFetchedMsg{targetName: targetName, targetID: targetID, lines: lines, refresh: refresh}
}

func fetchContainerLogsCmd(id, name string, tail int, refresh bool) tea.Cmd {
	return func() tea.Msg {
		logs, err := monitor.GetContainerLogs(id, tail)
		return buildLogsFetchedMsg(name, id, logs, err, refresh)
	}
}

func fetchComposeLogsCmd(name string, containers []monitor.ContainerItem, tail int, refresh bool) tea.Cmd {
	return func() tea.Msg {
		logs, err := monitor.GetComposeProjectLogs(name, containers, tail)
		return buildLogsFetchedMsg("Compose: "+name, name, logs, err, refresh)
	}
}

func fetchSwarmLogsCmd(id, name string, tail int, refresh bool) tea.Cmd {
	return func() tea.Msg {
		logs, err := monitor.GetSwarmServiceLogs(id, tail)
		return buildLogsFetchedMsg("Swarm: "+name, id, logs, err, refresh)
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

func startLxcContainerCmd(name string) tea.Cmd {
	return actions.StartLxcContainer(name)
}

func stopLxcContainerCmd(name string) tea.Cmd {
	return actions.StopLxcContainer(name)
}

func restartLxcContainerCmd(name string) tea.Cmd {
	return actions.RestartLxcContainer(name)
}

func fetchLxcInspectCmd(c monitor.LxcContainer) tea.Cmd {
	return func() tea.Msg {
		rawInfo, err := monitor.GetLxcContainerInfo(c.Name)
		if err != nil && strings.TrimSpace(rawInfo) == "" {
			rawInfo = fmt.Sprintf("Runtime info unavailable: %v", err)
		}
		return inspectFetchedMsg{
			targetID:    c.Name,
			customTitle: fmt.Sprintf("LXC INSPECTION: %s", c.Name),
			customLines: modals.BuildLxcInspectLines(c, rawInfo),
			copyID:      c.Name,
		}
	}
}
