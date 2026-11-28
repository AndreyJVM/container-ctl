package resources

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/AndreyJVM/container-ctl/internal/monitor/docker/engine"
	"github.com/AndreyJVM/container-ctl/internal/monitor/docker/types"
)

// GetDockerImages returns Docker images without changing daemon state.
func GetDockerImages() ([]types.DockerImage, error) {
	if sockPath := engine.DockerSocketFinder(); sockPath != "" {
		var raw []struct {
			ID          string            `json:"Id"`
			RepoTags    []string          `json:"RepoTags"`
			RepoDigests []string          `json:"RepoDigests"`
			Created     int64             `json:"Created"`
			Size        int64             `json:"Size"`
			Containers  int               `json:"Containers"`
			Labels      map[string]string `json:"Labels"`
		}
		if err := engine.FetchDockerResourceJSON(sockPath, "/images/json", &raw); err == nil {
			images := make([]types.DockerImage, 0, len(raw))
			for _, item := range raw {
				repo, tag, dangling := parseRepoTags(item.RepoTags)
				digest := "-"
				if len(item.RepoDigests) > 0 {
					digest = cleanImageDigest(item.RepoDigests[0])
				}
				createdStr := ""
				if item.Created > 0 {
					createdStr = time.Unix(item.Created, 0).Format("2006-01-02 15:04")
				}
				images = append(images, types.DockerImage{
					ID:         cleanImageID(item.ID),
					FullID:     item.ID,
					Repository: repo,
					Tag:        tag,
					AllTags:    item.RepoTags,
					Size:       item.Size,
					Created:    createdStr,
					Containers: item.Containers,
					Digest:     digest,
					InUse:      item.Containers > 0,
					Dangling:   dangling,
				})
			}
			sortDockerImages(images)
			return images, nil
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), engine.DefaultDockerTimeout)
	defer cancel()
	out, err := engine.DockerCLIRunner(ctx, "image", "ls", "-a", "--no-trunc", "--format", "{{json .}}")
	if err != nil {
		return nil, engine.FormatCLIError("list Docker images", "", out, err)
	}

	rawCLI, err := decodeJSONLines[struct {
		ID         string   `json:"ID"`
		Repository string   `json:"Repository"`
		Tag        string   `json:"Tag"`
		Size       flexSize `json:"Size"`
		CreatedAt  string   `json:"CreatedAt"`
		Digest     string   `json:"Digest"`
	}](out)
	if err != nil {
		return nil, fmt.Errorf("failed to parse Docker images JSON: %w", err)
	}

	images := make([]types.DockerImage, 0, len(rawCLI))
	for _, item := range rawCLI {
		repo := item.Repository
		tag := item.Tag
		dangling := repo == "<none>" && tag == "<none>"

		images = append(images, types.DockerImage{
			ID:         cleanImageID(item.ID),
			FullID:     item.ID,
			Repository: repo,
			Tag:        tag,
			AllTags:    []string{fmt.Sprintf("%s:%s", repo, tag)},
			Size:       int64(item.Size),
			Created:    formatCLICreatedAt(item.CreatedAt),
			Containers: -1,
			Digest:     cleanImageDigest(item.Digest),
			InUse:      false,
			Dangling:   dangling,
		})
	}
	sortDockerImages(images)
	return images, nil
}

// RemoveDockerImage removes a Docker image by ID or name, with optional force.
func RemoveDockerImage(imageID string, force bool) error {
	if strings.TrimSpace(imageID) == "" {
		return fmt.Errorf("image ID cannot be empty")
	}

	if sockPath := engine.DockerSocketFinder(); sockPath != "" {
		if handled, err := removeDockerImageViaSocket(sockPath, imageID, force); handled {
			return err
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	args := []string{"rmi"}
	if force {
		args = append(args, "-f")
	}
	args = append(args, imageID)
	out, err := engine.DockerCLIRunner(ctx, args...)
	if err != nil {
		return engine.FormatCLIError("remove image", imageID, out, err)
	}
	return nil
}

func removeDockerImageViaSocket(sockPath, imageID string, force bool) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client := engine.SocketClientFactory(sockPath)
	endpoint := fmt.Sprintf("http://localhost/images/%s?force=%t", url.PathEscape(imageID), force)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, endpoint, nil)
	if err != nil {
		return false, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNoContent {
		return true, nil
	}
	return true, engine.ReadHTTPError(resp)
}

func parseRepoTags(tags []string) (repo, tag string, dangling bool) {
	if len(tags) == 0 || (len(tags) == 1 && tags[0] == "<none>:<none>") {
		return "<none>", "<none>", true
	}
	first := tags[0]
	idx := strings.LastIndex(first, ":")
	slashIdx := strings.LastIndex(first, "/")
	var baseTag string
	if idx == -1 || idx < slashIdx {
		repo = first
		baseTag = "<none>"
	} else {
		repo = first[:idx]
		baseTag = first[idx+1:]
	}
	if len(tags) > 1 {
		tag = fmt.Sprintf("%s (+%d)", baseTag, len(tags)-1)
	} else {
		tag = baseTag
	}
	return repo, tag, false
}

func cleanImageID(id string) string {
	id = strings.TrimSpace(id)
	id = strings.TrimPrefix(id, "sha256:")
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

func cleanImageDigest(digest string) string {
	digest = strings.TrimSpace(digest)
	if digest == "" || digest == "<none>" {
		return "-"
	}
	if strings.Contains(digest, "@") {
		parts := strings.SplitN(digest, "@", 2)
		digest = parts[1]
	}
	digest = strings.TrimPrefix(digest, "sha256:")
	if len(digest) > 12 {
		return digest[:12]
	}
	return digest
}

func formatCLICreatedAt(created string) string {
	created = strings.TrimSpace(created)
	if len(created) >= 16 {
		return created[:16]
	}
	return created
}

func parseSizeToBytes(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" || s == "-" {
		return -1
	}
	unit := int64(1)
	upper := strings.ToUpper(s)
	var numStr string
	switch {
	case strings.HasSuffix(upper, "TB") || strings.HasSuffix(upper, "TIB"):
		unit = 1024 * 1024 * 1024 * 1024
		numStr = strings.TrimSuffix(strings.TrimSuffix(upper, "TIB"), "TB")
	case strings.HasSuffix(upper, "GB") || strings.HasSuffix(upper, "GIB"):
		unit = 1024 * 1024 * 1024
		numStr = strings.TrimSuffix(strings.TrimSuffix(upper, "GIB"), "GB")
	case strings.HasSuffix(upper, "MB") || strings.HasSuffix(upper, "MIB"):
		unit = 1024 * 1024
		numStr = strings.TrimSuffix(strings.TrimSuffix(upper, "MIB"), "MB")
	case strings.HasSuffix(upper, "KB") || strings.HasSuffix(upper, "KIB"):
		unit = 1024
		numStr = strings.TrimSuffix(strings.TrimSuffix(upper, "KIB"), "KB")
	case strings.HasSuffix(upper, "B"):
		unit = 1
		numStr = strings.TrimSuffix(upper, "B")
	default:
		numStr = upper
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(numStr), 64)
	if err != nil {
		return -1
	}
	return int64(f * float64(unit))
}

func sortDockerImages(images []types.DockerImage) {
	sort.Slice(images, func(i, j int) bool {
		if images[i].Dangling != images[j].Dangling {
			return !images[i].Dangling
		}
		if images[i].Repository != images[j].Repository {
			return images[i].Repository < images[j].Repository
		}
		return images[i].Tag < images[j].Tag
	})
}
