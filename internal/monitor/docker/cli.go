package docker

import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"strconv"
	"strings"
)

func parseCLIPsOutput(output string) []ContainerItem {
	var containers []ContainerItem
	lines := strings.Split(strings.Trim(output, "\r\n"), "\n")
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 6 {
			continue
		}
		cID := parts[0]
		cName := parts[1]
		cImg := parts[2]
		cState := parts[3]
		cStatus := parts[4]
		cPorts := parts[5]
		var cMounts []string
		if len(parts) >= 7 && parts[6] != "" {
			for _, m := range strings.Split(parts[6], ",") {
				if tr := strings.TrimSpace(m); tr != "" {
					cMounts = append(cMounts, tr)
				}
			}
		}
		var pProj, pSvc string
		if len(parts) >= 8 {
			for _, lbl := range strings.Split(parts[7], ",") {
				kv := strings.SplitN(lbl, "=", 2)
				if len(kv) == 2 {
					if kv[0] == composeProjectLabel {
						pProj = kv[1]
					} else if kv[0] == composeServiceLabel {
						pSvc = kv[1]
					}
				}
			}
		}
		var cNet, cCreated, cStarted string
		if len(parts) >= 9 {
			cNet = parts[8]
		}
		if len(parts) >= 10 {
			cCreated = parts[9]
		}
		if len(parts) >= 11 {
			cStarted = parts[10]
		}
		containers = append(containers, ContainerItem{
			ID:             cID,
			Name:           cName,
			Image:          cImg,
			State:          cState,
			Status:         cStatus,
			Health:         ParseHealthStatus(cStatus),
			Ports:          cPorts,
			Mounts:         cMounts,
			ComposeProject: pProj,
			ComposeService: pSvc,
			NetworkName:    cNet,
			Created:        cCreated,
			StartedAt:      cStarted,
		})
	}
	return containers
}

type cliInspectEntry struct {
	ID           string `json:"Id"`
	RestartCount int    `json:"RestartCount"`
	State        struct {
		ExitCode  int  `json:"ExitCode"`
		OOMKilled bool `json:"OOMKilled"`
	} `json:"State"`
	HostConfig struct {
		RestartPolicy struct {
			Name string `json:"Name"`
		} `json:"RestartPolicy"`
		Memory     int64  `json:"Memory"`
		NanoCPUs   int64  `json:"NanoCpus"`
		CPUQuota   int64  `json:"CpuQuota"`
		CpusetCPUs string `json:"CpusetCpus"`
	} `json:"HostConfig"`
	NetworkSettings struct {
		Networks map[string]struct {
			IPAddress string `json:"IPAddress"`
		} `json:"Networks"`
	} `json:"NetworkSettings"`
}

func matchContainerIndexByID(containers []ContainerItem, rawID string) int {
	trimmed := strings.TrimSpace(rawID)
	if trimmed == "" {
		return -1
	}
	shortID := trimmed
	if len(shortID) > 12 {
		shortID = shortID[:12]
	}
	for idx := range containers {
		if containers[idx].ID == trimmed || containers[idx].ID == shortID || (len(containers[idx].ID) >= 12 && containers[idx].ID[:12] == shortID) {
			return idx
		}
	}
	return -1
}

func enrichContainersWithCLIInspect(containers []ContainerItem) {
	if len(containers) == 0 {
		return
	}
	inspectCtx, inspectCancel := context.WithTimeout(context.Background(), defaultDockerTimeout)
	defer inspectCancel()
	inspectArgs := []string{"inspect", "--format", "{{json .}}"}
	for _, c := range containers {
		inspectArgs = append(inspectArgs, c.ID)
	}
	insOut, insErr := DockerCLIRunner(inspectCtx, inspectArgs...)
	if insErr != nil {
		return
	}
	for _, line := range strings.Split(strings.TrimSpace(string(insOut)), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "{") {
			var entry cliInspectEntry
			if err := json.Unmarshal([]byte(trimmed), &entry); err != nil {
				continue
			}
			idx := matchContainerIndexByID(containers, entry.ID)
			if idx < 0 {
				continue
			}
			containers[idx].RestartPolicy = entry.HostConfig.RestartPolicy.Name
			containers[idx].RestartCount = entry.RestartCount
			containers[idx].ExitCode = entry.State.ExitCode
			containers[idx].OOMKilled = entry.State.OOMKilled
			containers[idx].MemoryLimitBytes = entry.HostConfig.Memory
			containers[idx].NanoCPUs = entry.HostConfig.NanoCPUs
			containers[idx].HasCPULimit = entry.HostConfig.NanoCPUs > 0 || entry.HostConfig.CPUQuota > 0 || strings.TrimSpace(entry.HostConfig.CpusetCPUs) != ""
			containers[idx].LimitsKnown = true

			if containers[idx].IPAddress == "" && len(entry.NetworkSettings.Networks) > 0 {
				netNames := make([]string, 0, len(entry.NetworkSettings.Networks))
				for n := range entry.NetworkSettings.Networks {
					netNames = append(netNames, n)
				}
				sort.Strings(netNames)
				var ips []string
				for _, n := range netNames {
					if ip := strings.TrimSpace(entry.NetworkSettings.Networks[n].IPAddress); ip != "" {
						ips = append(ips, ip)
					}
				}
				if len(ips) > 0 {
					containers[idx].IPAddress = strings.Join(ips, ", ")
				}
			}
			continue
		}

		f := strings.Split(trimmed, "|")
		if len(f) >= 3 {
			idx := matchContainerIndexByID(containers, f[0])
			if idx < 0 {
				continue
			}
			rPolicy := strings.TrimSpace(f[1])
			ips := strings.Fields(f[2])
			containers[idx].RestartPolicy = rPolicy
			if len(ips) > 0 && containers[idx].IPAddress == "" {
				containers[idx].IPAddress = strings.Join(ips, ", ")
			}
		}
	}
	for idx := range containers {
		failed, _ := IsContainerFailed(containers[idx].State, containers[idx].Status)
		if failed || containers[idx].State == "restarting" || containers[idx].Health == HealthStatusUnhealthy || containers[idx].OOMKilled {
			if logs, err := GetContainerLogs(containers[idx].ID, 3); err == nil && logs != "" {
				containers[idx].ErrorSnippet = CleanLogSnippet(logs, 3)
			}
		}
	}
}

func fetchDockerSummaryViaCLI(summary *DockerSummary) {
	if summary.Status != DockerStatusRunning {
		ctx, cancel := context.WithTimeout(context.Background(), defaultDockerTimeout)
		defer cancel()
		out, err := DockerCLIRunner(ctx, "info", "--format", "{{.Containers}} {{.ContainersRunning}} {{.ContainersStopped}} {{.Images}} {{.ServerVersion}}")
		if err == nil {
			parts := strings.Fields(string(out))
			if len(parts) >= 5 {
				summary.Status = DockerStatusRunning
				summary.StatusDisplay = DockerStatusDisplayRunning
				if val, convErr := strconv.Atoi(parts[0]); convErr == nil {
					summary.TotalContainers = val
				}
				if val, convErr := strconv.Atoi(parts[1]); convErr == nil {
					summary.RunningContainers = val
				}
				if val, convErr := strconv.Atoi(parts[2]); convErr == nil {
					summary.StoppedContainers = val
				}
				if val, convErr := strconv.Atoi(parts[3]); convErr == nil {
					summary.ImagesCount = val
				}
				summary.Version = parts[4]
			}
		}
	}

	if summary.Status == DockerStatusRunning {
		if GetContainerCLI() == "podman" || strings.Contains(strings.ToLower(summary.Version), "podman") {
			summary.IsPodman = true
			if os.Getuid() != 0 {
				summary.IsRootless = true
			}
		}
		if len(summary.Containers) == 0 {
			psCtx, psCancel := context.WithTimeout(context.Background(), defaultDockerTimeout)
			defer psCancel()
			psOut, psErr := DockerCLIRunner(psCtx, "ps", "-a", "--format", "{{.ID}}\t{{.Names}}\t{{.Image}}\t{{.State}}\t{{.Status}}\t{{.Ports}}\t{{.Mounts}}\t{{.Labels}}\t{{.Networks}}\t{{.CreatedAt}}\t{{.RunningFor}}")
			if psErr == nil {
				summary.Containers = parseCLIPsOutput(string(psOut))
			}
			if len(summary.Containers) > 0 {
				enrichContainersWithCLIInspect(summary.Containers)
			}
		}
	}
}
