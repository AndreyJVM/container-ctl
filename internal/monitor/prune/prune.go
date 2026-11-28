package prune

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/AndreyJVM/container-ctl/internal/monitor/docker"
)

const (
	pruneTimeout              = 30 * time.Second
	totalReclaimedSpacePrefix = "Total reclaimed space:"
)

type pruneResourceConfig struct {
	socketPath     string
	cliResource    string
	label          string
	parseSocketRes func(r io.Reader) (count int, reclaimed int64, ok bool)
}

func executePruneResource(cfg pruneResourceConfig) (string, error) {
	sockPath := docker.DockerSocketFinder()
	if sockPath != "" {
		client := docker.SocketClientFactory(sockPath)
		ctx, cancel := context.WithTimeout(context.Background(), pruneTimeout)
		defer cancel()

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://localhost/"+cfg.socketPath, nil)
		if err == nil {
			resp, doErr := client.Do(req)
			if doErr == nil {
				defer resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					if count, reclaimed, ok := cfg.parseSocketRes(io.LimitReader(resp.Body, docker.MaxAPIResponseBytes)); ok {
						return fmt.Sprintf("Deleted %s: %d, reclaimed: %s", cfg.label, count, docker.FormatBytes(reclaimed)), nil
					}
				}
			}
		}
	}

	// CLI fallback
	ctx, cancel := context.WithTimeout(context.Background(), pruneTimeout)
	defer cancel()
	out, err := docker.DockerCLIRunner(ctx, cfg.cliResource, "prune", "-f")
	if err != nil {
		return "", docker.FormatCLIError("prune "+cfg.label, "", out, err)
	}
	return formatPruneCLIOutput(string(out), cfg.label), nil
}

// PruneContainers removes all stopped containers.
func PruneContainers() (string, error) {
	return executePruneResource(pruneResourceConfig{
		socketPath:  "containers/prune",
		cliResource: "container",
		label:       "containers",
		parseSocketRes: func(r io.Reader) (int, int64, bool) {
			var res struct {
				ContainersDeleted []string `json:"ContainersDeleted"`
				SpaceReclaimed    int64    `json:"SpaceReclaimed"`
			}
			if json.NewDecoder(r).Decode(&res) == nil {
				return len(res.ContainersDeleted), res.SpaceReclaimed, true
			}
			return 0, 0, false
		},
	})
}

// PruneImages removes dangling Docker images.
func PruneImages() (string, error) {
	return executePruneResource(pruneResourceConfig{
		socketPath:  "images/prune",
		cliResource: "image",
		label:       "images",
		parseSocketRes: func(r io.Reader) (int, int64, bool) {
			var res struct {
				ImagesDeleted  []map[string]interface{} `json:"ImagesDeleted"`
				SpaceReclaimed int64                    `json:"SpaceReclaimed"`
			}
			if json.NewDecoder(r).Decode(&res) == nil {
				return len(res.ImagesDeleted), res.SpaceReclaimed, true
			}
			return 0, 0, false
		},
	})
}

// PruneVolumes removes unused Docker volumes.
func PruneVolumes() (string, error) {
	return executePruneResource(pruneResourceConfig{
		socketPath:  "volumes/prune",
		cliResource: "volume",
		label:       "volumes",
		parseSocketRes: func(r io.Reader) (int, int64, bool) {
			var res struct {
				VolumesDeleted []string `json:"VolumesDeleted"`
				SpaceReclaimed int64    `json:"SpaceReclaimed"`
			}
			if json.NewDecoder(r).Decode(&res) == nil {
				return len(res.VolumesDeleted), res.SpaceReclaimed, true
			}
			return 0, 0, false
		},
	})
}

func pruneBuildCacheSocket(sockPath string) string {
	client := docker.SocketClientFactory(sockPath)
	ctx, cancel := context.WithTimeout(context.Background(), pruneTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://localhost/build/prune", nil)
	if err != nil {
		return ""
	}
	resp, doErr := client.Do(req)
	if doErr != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}

	var res struct {
		CachesDeleted  []string `json:"CachesDeleted"`
		SpaceReclaimed int64    `json:"SpaceReclaimed"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, docker.MaxAPIResponseBytes)).Decode(&res) == nil && len(res.CachesDeleted) > 0 {
		return fmt.Sprintf("Build cache: %d entries (%s)", len(res.CachesDeleted), docker.FormatBytes(res.SpaceReclaimed))
	}
	return ""
}

// PruneAll performs cleanup of unused containers, images, volumes, and build cache.
func PruneAll() (string, error) {
	sockPath := docker.DockerSocketFinder()
	if sockPath != "" {
		var details []string

		// 1. Containers
		if res, err := PruneContainers(); err == nil {
			details = append(details, res)
		}
		// 2. Images
		if res, err := PruneImages(); err == nil {
			details = append(details, res)
		}
		// 3. Volumes
		if res, err := PruneVolumes(); err == nil {
			details = append(details, res)
		}
		// 4. Build Cache
		if bcRes := pruneBuildCacheSocket(sockPath); bcRes != "" {
			details = append(details, bcRes)
		}

		if len(details) > 0 {
			return strings.Join(details, " | "), nil
		}
	}

	// CLI fallback
	ctx, cancel := context.WithTimeout(context.Background(), pruneTimeout)
	defer cancel()
	out, err := docker.DockerCLIRunner(ctx, "system", "prune", "-f", "--volumes")
	if err != nil {
		return "", docker.FormatCLIError("prune system", "", out, err)
	}
	return formatPruneCLIOutput(string(out), "resources"), nil
}

func formatPruneCLIOutput(out string, label string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for _, l := range lines {
		if strings.Contains(l, totalReclaimedSpacePrefix) {
			space := strings.TrimPrefix(l, totalReclaimedSpacePrefix)
			return fmt.Sprintf("Pruned %s. Reclaimed:%s", label, space)
		}
	}
	return fmt.Sprintf("Pruned %s successfully", label)
}
