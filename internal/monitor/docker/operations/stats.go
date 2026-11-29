package operations

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/AndreyJVM/container-ctl/internal/monitor/docker/engine"
	"github.com/AndreyJVM/container-ctl/internal/monitor/docker/types"
)

const containerStatsTimeout = 2 * time.Second

// CalculateContainerStats calculates CPU, memory, network, and block I/O metrics from raw stats.
func CalculateContainerStats(s types.ContainerStatsRaw) types.ContainerStats {
	var stats types.ContainerStats
	const mebiByte = 1024 * 1024

	// Calculate CPU usage as a percentage.
	cpuDelta := float64(s.CPUStats.CPUUsage.TotalUsage) - float64(s.PreCPUStats.CPUUsage.TotalUsage)
	systemDelta := float64(s.CPUStats.SystemCPUUsage) - float64(s.PreCPUStats.SystemCPUUsage)
	onlineCPUs := s.CPUStats.OnlineCPUs
	if onlineCPUs <= 0 {
		onlineCPUs = 1
	}

	if systemDelta > 0 && cpuDelta > 0 {
		stats.CPUPerc = (cpuDelta / systemDelta) * float64(onlineCPUs) * 100.0
	}

	// Calculate memory usage.
	memUsage := s.MemoryStats.Usage
	if s.MemoryStats.Stats.TotalInactiveFile > 0 && memUsage > s.MemoryStats.Stats.TotalInactiveFile {
		memUsage -= s.MemoryStats.Stats.TotalInactiveFile
	} else if s.MemoryStats.Stats.InactiveFile > 0 && memUsage > s.MemoryStats.Stats.InactiveFile {
		memUsage -= s.MemoryStats.Stats.InactiveFile
	}

	stats.MemUsageMB = float64(memUsage) / mebiByte
	stats.MemLimitMB = float64(s.MemoryStats.Limit) / mebiByte
	if s.MemoryStats.Limit > 0 {
		stats.MemPerc = (float64(memUsage) / float64(s.MemoryStats.Limit)) * 100.0
	}

	// Calculate network I/O.
	if len(s.Networks) > 0 {
		for _, net := range s.Networks {
			stats.NetRxBytes += net.RxBytes
			stats.NetTxBytes += net.TxBytes
		}
	} else {
		stats.NetRxBytes = s.Network.RxBytes
		stats.NetTxBytes = s.Network.TxBytes
	}

	// Calculate block I/O.
	for _, bio := range s.BlkioStats.IOServiceBytesRecursive {
		switch strings.ToLower(bio.Op) {
		case "read":
			stats.BlockReadBytes += bio.Value
		case "write":
			stats.BlockWriteBytes += bio.Value
		}
	}

	return stats
}

// FetchContainerStats retrieves container performance statistics through the socket.
func FetchContainerStats(client *http.Client, containerID string) types.ContainerStats {
	ctx, cancel := context.WithTimeout(context.Background(), containerStatsTimeout)
	defer cancel()

	endpoint := fmt.Sprintf("http://localhost/containers/%s/stats?stream=false&one-shot=true", url.PathEscape(containerID))
	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return types.ContainerStats{}
	}
	resp, err := client.Do(req)
	if err != nil {
		return types.ContainerStats{}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return types.ContainerStats{}
	}

	var s types.ContainerStatsRaw
	if err := json.NewDecoder(io.LimitReader(resp.Body, engine.MaxAPIResponseBytes)).Decode(&s); err != nil {
		return types.ContainerStats{}
	}

	return CalculateContainerStats(s)
}

// ContainerInspectMeta holds lightweight runtime metadata extracted from container inspect JSON.
type ContainerInspectMeta struct {
	RestartPolicy    string
	StartedAt        string
	RestartCount     int
	ExitCode         int
	OOMKilled        bool
	MemoryLimitBytes int64
	NanoCPUs         int64
	HasCPULimit      bool
	LimitsKnown      bool
}

// FetchContainerInspect reads a compact set of container metadata through the socket.
func FetchContainerInspect(client *http.Client, containerID string) (restartPolicy, startedAt string) {
	meta := FetchContainerInspectMeta(client, containerID)
	return meta.RestartPolicy, meta.StartedAt
}

// FetchContainerInspectMeta reads compact runtime, limit, and restart metadata through the socket.
func FetchContainerInspectMeta(client *http.Client, containerID string) ContainerInspectMeta {
	ctx, cancel := context.WithTimeout(context.Background(), containerStatsTimeout)
	defer cancel()

	endpoint := fmt.Sprintf("http://localhost/containers/%s/json", url.PathEscape(containerID))
	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return ContainerInspectMeta{}
	}

	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		return ContainerInspectMeta{}
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	var data struct {
		RestartCount int `json:"RestartCount"`
		HostConfig   struct {
			RestartPolicy struct {
				Name string `json:"Name"`
			} `json:"RestartPolicy"`
			Memory     int64  `json:"Memory"`
			NanoCPUs   int64  `json:"NanoCpus"`
			CPUQuota   int64  `json:"CpuQuota"`
			CpusetCPUs string `json:"CpusetCpus"`
		} `json:"HostConfig"`
		State struct {
			StartedAt string `json:"StartedAt"`
			ExitCode  int    `json:"ExitCode"`
			OOMKilled bool   `json:"OOMKilled"`
		} `json:"State"`
	}

	if json.NewDecoder(io.LimitReader(resp.Body, engine.MaxAPIResponseBytes)).Decode(&data) == nil {
		started := data.State.StartedAt
		if t, err := time.Parse(time.RFC3339Nano, started); err == nil && !t.IsZero() {
			started = t.Local().Format("2006-01-02 15:04:05")
		}
		hasCPULimit := data.HostConfig.NanoCPUs > 0 || data.HostConfig.CPUQuota > 0 || strings.TrimSpace(data.HostConfig.CpusetCPUs) != ""
		return ContainerInspectMeta{
			RestartPolicy:    data.HostConfig.RestartPolicy.Name,
			StartedAt:        started,
			RestartCount:     data.RestartCount,
			ExitCode:         data.State.ExitCode,
			OOMKilled:        data.State.OOMKilled,
			MemoryLimitBytes: data.HostConfig.Memory,
			NanoCPUs:         data.HostConfig.NanoCPUs,
			HasCPULimit:      hasCPULimit,
			LimitsKnown:      true,
		}
	}
	return ContainerInspectMeta{}
}

// GetContainerStats retrieves metrics for a single container.
func GetContainerStats(containerID string) (types.ContainerStats, error) {
	if strings.TrimSpace(containerID) == "" {
		return types.ContainerStats{}, fmt.Errorf("container ID cannot be empty")
	}

	sockPath := engine.DockerSocketFinder()
	if sockPath != "" {
		client := engine.SocketClientFactory(sockPath)
		return FetchContainerStats(client, containerID), nil
	}

	return types.ContainerStats{}, fmt.Errorf("Docker socket unavailable for stats")
}
