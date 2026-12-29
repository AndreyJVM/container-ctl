package operations

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/AndreyJVM/container-ctl/internal/monitor/docker/engine"
	"github.com/AndreyJVM/container-ctl/internal/monitor/docker/types"
)

type socketInspectData struct {
	Name         string `json:"Name"`
	Created      string `json:"Created"`
	RestartCount int    `json:"RestartCount"`
	State        struct {
		Status    string `json:"Status"`
		ExitCode  int    `json:"ExitCode"`
		OOMKilled bool   `json:"OOMKilled"`
		Health    *struct {
			Status        string `json:"Status"`
			FailingStreak int    `json:"FailingStreak"`
		} `json:"Health"`
	} `json:"State"`
	Config struct {
		Image string   `json:"Image"`
		Cmd   []string `json:"Cmd"`
		Env   []string `json:"Env"`
	} `json:"Config"`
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
		IPAddress  string `json:"IPAddress"`
		Gateway    string `json:"Gateway"`
		MacAddress string `json:"MacAddress"`
		Networks   map[string]struct {
			IPAddress  string `json:"IPAddress"`
			Gateway    string `json:"Gateway"`
			MacAddress string `json:"MacAddress"`
		} `json:"Networks"`
	} `json:"NetworkSettings"`
	Mounts []struct {
		Source      string `json:"Source"`
		Destination string `json:"Destination"`
		Mode        string `json:"Mode"`
	} `json:"Mounts"`
}

type inspectHTTPError struct{ error }

func getContainerDetailViaSocket(sockPath, containerID string) (types.ContainerDetail, error) {
	var detail types.ContainerDetail
	detail.ID = containerID

	ctx, cancel := context.WithTimeout(context.Background(), engine.DefaultDockerTimeout)
	defer cancel()

	client := engine.SocketClientFactory(sockPath)
	endpoint := fmt.Sprintf("http://localhost/containers/%s/json", url.PathEscape(containerID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return detail, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return detail, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return detail, inspectHTTPError{engine.ReadHTTPError(resp)}
	}

	body, err := engine.ReadLimited(resp.Body, engine.MaxAPIResponseBytes)
	if err != nil {
		return detail, err
	}

	var data socketInspectData
	if err := json.Unmarshal(body, &data); err != nil {
		return detail, err
	}

	detail.Name = strings.TrimPrefix(data.Name, "/")
	detail.Image = data.Config.Image
	detail.Created = data.Created
	detail.State = data.State.Status
	detail.Status = fmt.Sprintf("%s (ExitCode: %d)", data.State.Status, data.State.ExitCode)
	detail.ExitCode = data.State.ExitCode
	detail.OOMKilled = data.State.OOMKilled
	detail.RestartCount = data.RestartCount
	detail.MemoryLimitBytes = data.HostConfig.Memory
	detail.NanoCPUs = data.HostConfig.NanoCPUs
	detail.HasCPULimit = data.HostConfig.NanoCPUs > 0 || data.HostConfig.CPUQuota > 0 || strings.TrimSpace(data.HostConfig.CpusetCPUs) != ""
	detail.LimitsKnown = true
	if data.State.Health != nil && data.State.Health.Status != "" {
		detail.Health = types.ParseHealthStatus(data.State.Health.Status)
	} else {
		detail.Health = types.ParseHealthStatus(detail.Status)
	}
	detail.RestartPolicy = data.HostConfig.RestartPolicy.Name
	detail.IP = data.NetworkSettings.IPAddress
	detail.Gateway = data.NetworkSettings.Gateway
	detail.MACAddress = data.NetworkSettings.MacAddress
	if detail.IP == "" {
		for _, net := range data.NetworkSettings.Networks {
			if net.IPAddress != "" {
				detail.IP = net.IPAddress
				if detail.Gateway == "" {
					detail.Gateway = net.Gateway
				}
				if detail.MACAddress == "" {
					detail.MACAddress = net.MacAddress
				}
				break
			}
		}
	}
	detail.Command = strings.Join(data.Config.Cmd, " ")

	for _, m := range data.Mounts {
		detail.Mounts = append(detail.Mounts, fmt.Sprintf("%s -> %s (%s)", m.Source, m.Destination, m.Mode))
	}
	detail.Env = data.Config.Env

	if detail.State == "running" {
		stats := FetchContainerStats(client, containerID)
		detail.CPUPerc = stats.CPUPerc
		detail.MemUsageMB = stats.MemUsageMB
		detail.MemPerc = stats.MemPerc
		detail.NetRxBytes = stats.NetRxBytes
		detail.NetTxBytes = stats.NetTxBytes
		detail.BlockReadBytes = stats.BlockReadBytes
		detail.BlockWriteBytes = stats.BlockWriteBytes
	}

	return detail, nil
}

func getContainerDetailViaCLI(containerID string) (types.ContainerDetail, error) {
	var detail types.ContainerDetail
	detail.ID = containerID

	ctx, cancel := context.WithTimeout(context.Background(), engine.DefaultDockerTimeout)
	defer cancel()
	out, err := engine.DockerCLIRunner(ctx, "inspect", containerID)
	if err != nil {
		return detail, fmt.Errorf("container not found: %s (%w)", containerID, err)
	}

	var raw []map[string]interface{}
	if err := json.Unmarshal(out, &raw); err != nil || len(raw) == 0 {
		return detail, fmt.Errorf("container not found: %s", containerID)
	}

	first := raw[0]
	if name, ok := first["Name"].(string); ok {
		detail.Name = strings.TrimPrefix(name, "/")
	}
	if rc, ok := jsonInt64(first["RestartCount"]); ok {
		detail.RestartCount = int(rc)
	}
	if state, ok := first["State"].(map[string]interface{}); ok {
		if status, ok := state["Status"].(string); ok {
			detail.State = status
			detail.Status = status
		}
		if ec, ok := jsonInt64(state["ExitCode"]); ok {
			detail.ExitCode = int(ec)
		}
		if oom, ok := state["OOMKilled"].(bool); ok {
			detail.OOMKilled = oom
		}
		if health, ok := state["Health"].(map[string]interface{}); ok {
			if hStatus, ok := health["Status"].(string); ok {
				detail.Health = types.ParseHealthStatus(hStatus)
			}
		}
	}
	if hostConfig, ok := first["HostConfig"].(map[string]interface{}); ok {
		if rp, ok := hostConfig["RestartPolicy"].(map[string]interface{}); ok {
			if name, ok := rp["Name"].(string); ok {
				detail.RestartPolicy = name
			}
		}
		if mem, ok := jsonInt64(hostConfig["Memory"]); ok {
			detail.MemoryLimitBytes = mem
		}
		if ncpu, ok := jsonInt64Any(hostConfig, "NanoCpus", "NanoCPUs"); ok {
			detail.NanoCPUs = ncpu
		}
		cpuQuota, _ := jsonInt64Any(hostConfig, "CpuQuota", "CPUQuota")
		cpuset, _ := jsonStringAny(hostConfig, "CpusetCpus", "CpusetCPUs")
		detail.HasCPULimit = detail.NanoCPUs > 0 || cpuQuota > 0 || strings.TrimSpace(cpuset) != ""
		detail.LimitsKnown = true
	}
	if detail.IP == "" {
		if netSettings, ok := first["NetworkSettings"].(map[string]interface{}); ok {
			if nets, ok := netSettings["Networks"].(map[string]interface{}); ok {
				for _, n := range nets {
					if nMap, ok := n.(map[string]interface{}); ok {
						if ip, ok := nMap["IPAddress"].(string); ok && ip != "" {
							detail.IP = ip
							if gw, ok := nMap["Gateway"].(string); ok && detail.Gateway == "" {
								detail.Gateway = gw
							}
							if mac, ok := nMap["MacAddress"].(string); ok && detail.MACAddress == "" {
								detail.MACAddress = mac
							}
							break
						}
					}
				}
			}
		}
	}
	if detail.Health == "" {
		detail.Health = types.ParseHealthStatus(detail.Status)
	}
	if created, ok := first["Created"].(string); ok {
		detail.Created = created
	}
	if config, ok := first["Config"].(map[string]interface{}); ok {
		if img, ok := config["Image"].(string); ok {
			detail.Image = img
		}
		if cmd, ok := config["Cmd"].([]interface{}); ok {
			var cmdParts []string
			for _, part := range cmd {
				if s, ok := part.(string); ok {
					cmdParts = append(cmdParts, s)
				}
			}
			detail.Command = strings.Join(cmdParts, " ")
		}
		if env, ok := config["Env"].([]interface{}); ok {
			for _, e := range env {
				if s, ok := e.(string); ok {
					detail.Env = append(detail.Env, s)
				}
			}
		}
	}
	if mounts, ok := first["Mounts"].([]interface{}); ok {
		for _, m := range mounts {
			if mMap, ok := m.(map[string]interface{}); ok {
				src, _ := mMap["Source"].(string)
				dst, _ := mMap["Destination"].(string)
				mode, _ := mMap["Mode"].(string)
				if src != "" && dst != "" {
					detail.Mounts = append(detail.Mounts, fmt.Sprintf("%s -> %s (%s)", src, dst, mode))
				}
			}
		}
	}
	return detail, nil
}

// GetContainerDetail returns detailed inspection data for a container.
func GetContainerDetail(containerID string) (types.ContainerDetail, error) {
	var detail types.ContainerDetail
	if strings.TrimSpace(containerID) == "" {
		return detail, fmt.Errorf("container ID cannot be empty")
	}
	detail.ID = containerID

	sockPath := engine.DockerSocketFinder()
	if sockPath != "" {
		if d, err := getContainerDetailViaSocket(sockPath, containerID); err == nil {
			return d, nil
		} else if _, ok := err.(inspectHTTPError); ok {
			return detail, fmt.Errorf("inspect %s: %w", containerID, err)
		}
	}

	return getContainerDetailViaCLI(containerID)
}

func jsonInt64(v interface{}) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case int64:
		return n, true
	case int:
		return int64(n), true
	default:
		return 0, false
	}
}

func jsonInt64Any(m map[string]interface{}, keys ...string) (int64, bool) {
	for _, k := range keys {
		if val, ok := jsonInt64(m[k]); ok {
			return val, true
		}
	}
	return 0, false
}

func jsonStringAny(m map[string]interface{}, keys ...string) (string, bool) {
	for _, k := range keys {
		if s, ok := m[k].(string); ok {
			return s, true
		}
	}
	return "", false
}
