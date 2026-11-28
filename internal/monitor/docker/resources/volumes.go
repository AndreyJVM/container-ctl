package resources

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/AndreyJVM/container-ctl/internal/monitor/docker/engine"
	"github.com/AndreyJVM/container-ctl/internal/monitor/docker/types"
)

type rawSocketVolume struct {
	Name       string            `json:"Name"`
	Driver     string            `json:"Driver"`
	Scope      string            `json:"Scope"`
	Mountpoint string            `json:"Mountpoint"`
	CreatedAt  string            `json:"CreatedAt"`
	Labels     map[string]string `json:"Labels"`
	Options    map[string]string `json:"Options"`
	UsageData  *struct {
		Size     int64 `json:"Size"`
		RefCount int   `json:"RefCount"`
	} `json:"UsageData"`
}

type rawSocketVolumesResponse struct {
	Volumes []rawSocketVolume `json:"Volumes"`
}

func decodeSocketVolumes(items []rawSocketVolume) []types.DockerVolume {
	volumes := make([]types.DockerVolume, 0, len(items))
	for _, item := range items {
		size, refCount := int64(-1), -1
		if item.UsageData != nil {
			size = item.UsageData.Size
			refCount = item.UsageData.RefCount
		}
		volumes = append(volumes, types.DockerVolume{
			Name:           item.Name,
			Driver:         item.Driver,
			Scope:          item.Scope,
			Mountpoint:     item.Mountpoint,
			Size:           size,
			RefCount:       refCount,
			ComposeProject: item.Labels[types.ComposeProjectLabel],
			Created:        item.CreatedAt,
			Labels:         item.Labels,
			Options:        item.Options,
		})
	}
	return volumes
}

// GetDockerVolumes returns Docker volumes without changing daemon state.
func GetDockerVolumes() ([]types.DockerVolume, error) {
	if sockPath := engine.DockerSocketFinder(); sockPath != "" {
		// Prefer /system/df as Docker Engine computes accurate volume size and ref count there
		var dfRaw rawSocketVolumesResponse
		if err := engine.FetchDockerResourceJSON(sockPath, "/system/df", &dfRaw); err == nil && len(dfRaw.Volumes) > 0 {
			return decodeSocketVolumes(dfRaw.Volumes), nil
		}

		var raw rawSocketVolumesResponse
		if err := engine.FetchDockerResourceJSON(sockPath, "/volumes", &raw); err == nil {
			return decodeSocketVolumes(raw.Volumes), nil
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), engine.DefaultDockerTimeout)
	defer cancel()
	out, err := engine.DockerCLIRunner(ctx, "volume", "ls", "--format", "{{json .}}")
	if err != nil {
		return nil, engine.FormatCLIError("list Docker volumes", "", out, err)
	}

	rawCLI, err := decodeJSONLines[struct {
		Name       string     `json:"Name"`
		Driver     string     `json:"Driver"`
		Scope      string     `json:"Scope"`
		Mountpoint string     `json:"Mountpoint"`
		Labels     flexLabels `json:"Labels"`
	}](out)
	if err != nil {
		return nil, fmt.Errorf("failed to parse Docker volumes JSON: %w", err)
	}

	volumes := make([]types.DockerVolume, 0, len(rawCLI))
	for _, item := range rawCLI {
		volumes = append(volumes, types.DockerVolume{
			Name:           item.Name,
			Driver:         item.Driver,
			Scope:          item.Scope,
			Mountpoint:     item.Mountpoint,
			Size:           -1,
			RefCount:       -1,
			ComposeProject: item.Labels.Get(types.ComposeProjectLabel),
		})
	}
	return volumes, nil
}

// GetVolumeInspectJSON returns formatted JSON inspection for a Docker volume.
func GetVolumeInspectJSON(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("volume name cannot be empty")
	}

	if sockPath := engine.DockerSocketFinder(); sockPath != "" {
		if formatted, ok := inspectVolumeViaSocket(sockPath, name); ok {
			return formatted, nil
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), engine.DefaultDockerTimeout)
	defer cancel()
	out, err := engine.DockerCLIRunner(ctx, "volume", "inspect", name)
	if err == nil && len(out) > 0 {
		return formatIndentedJSON(out), nil
	}
	if err != nil {
		return "", fmt.Errorf("volume not found: %s (%w)", name, err)
	}
	return "", fmt.Errorf("volume not found: %s", name)
}

func inspectVolumeViaSocket(sockPath, name string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), engine.DefaultDockerTimeout)
	defer cancel()

	client := engine.SocketClientFactory(sockPath)
	endpoint := fmt.Sprintf("http://localhost/volumes/%s", url.PathEscape(name))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", false
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", false
	}
	body, err := engine.ReadLimited(resp.Body, engine.MaxAPIResponseBytes)
	if err != nil || len(body) == 0 {
		return "", false
	}
	return formatIndentedJSON(body), true
}

// RemoveDockerVolume removes a Docker volume by name.
func RemoveDockerVolume(name string, force bool) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("volume name cannot be empty")
	}

	if sockPath := engine.DockerSocketFinder(); sockPath != "" {
		if handled, err := removeDockerVolumeViaSocket(sockPath, name, force); handled {
			return err
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), engine.DefaultDockerTimeout)
	defer cancel()
	args := []string{"volume", "rm"}
	if force {
		args = append(args, "-f")
	}
	args = append(args, name)

	out, err := engine.DockerCLIRunner(ctx, args...)
	if err != nil {
		return engine.FormatCLIError("remove volume", name, out, err)
	}
	return nil
}

func removeDockerVolumeViaSocket(sockPath, name string, force bool) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), engine.DefaultDockerTimeout)
	defer cancel()

	client := engine.SocketClientFactory(sockPath)
	endpoint := fmt.Sprintf("http://localhost/volumes/%s?force=%t", url.PathEscape(name), force)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, endpoint, nil)
	if err != nil {
		return false, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK {
		return true, nil
	}
	return true, engine.ReadHTTPError(resp)
}

// MatchContainersForVolume finds container names that reference the given volume name in their mounts.
func MatchContainersForVolume(volName string, containers []types.ContainerItem) []string {
	if volName == "" {
		return nil
	}
	var matched []string
	for _, c := range containers {
		for _, mount := range c.Mounts {
			if strings.Contains(mount, volName) {
				matched = append(matched, c.Name)
				break
			}
		}
	}
	sort.Strings(matched)
	return matched
}

// MatchContainerMountsForVolume finds container mount details that reference the given volume name.
func MatchContainerMountsForVolume(volName string, containers []types.ContainerItem) []string {
	if volName == "" {
		return nil
	}
	var matched []string
	for _, c := range containers {
		for _, mount := range c.Mounts {
			if strings.Contains(mount, volName) {
				matched = append(matched, fmt.Sprintf("%s: %s", c.Name, mount))
			}
		}
	}
	sort.Strings(matched)
	return matched
}

// EnrichVolumesWithContainers populates Containers and ContainerMounts slices on volumes based on container mounts.
func EnrichVolumesWithContainers(volumes []types.DockerVolume, containers []types.ContainerItem) []types.DockerVolume {
	if len(volumes) == 0 {
		return volumes
	}
	enriched := make([]types.DockerVolume, len(volumes))
	copy(enriched, volumes)
	for i := range enriched {
		if len(enriched[i].Containers) == 0 {
			enriched[i].Containers = MatchContainersForVolume(enriched[i].Name, containers)
		}
		if len(enriched[i].ContainerMounts) == 0 {
			enriched[i].ContainerMounts = MatchContainerMountsForVolume(enriched[i].Name, containers)
		}
	}
	return enriched
}
