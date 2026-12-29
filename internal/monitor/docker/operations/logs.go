package operations

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/AndreyJVM/container-ctl/internal/monitor/docker/engine"
)

const (
	defaultTailLines = 100
	logsTimeout      = 10 * time.Second
)

func getContainerLogsViaSocket(sockPath, containerID string, tailLines int) (string, bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), logsTimeout)
	defer cancel()

	client := engine.SocketClientFactory(sockPath)
	endpoint := fmt.Sprintf("http://localhost/containers/%s/logs?stdout=1&stderr=1&tail=%d", url.PathEscape(containerID), tailLines)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", false, nil
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", false, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", true, fmt.Errorf("logs for %s: %w", containerID, engine.ReadHTTPError(resp))
	}
	return DemuxDockerLogs(resp.Body), true, nil
}

// GetContainerLogs reads the latest log lines from a container.
func GetContainerLogs(containerID string, tailLines int) (string, error) {
	if strings.TrimSpace(containerID) == "" {
		return "", fmt.Errorf("container ID cannot be empty")
	}
	if tailLines <= 0 {
		tailLines = defaultTailLines
	}

	if sockPath := engine.DockerSocketFinder(); sockPath != "" {
		if logs, ok, err := getContainerLogsViaSocket(sockPath, containerID, tailLines); ok {
			return logs, err
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), logsTimeout)
	defer cancel()
	out, err := engine.DockerCLIRunner(ctx, "logs", "--tail", fmt.Sprintf("%d", tailLines), containerID)
	if err != nil {
		if strings.TrimSpace(string(out)) == "" {
			return "", fmt.Errorf("%w (get logs for container %s)", err, containerID)
		}
		return "", engine.FormatCLIError("get logs for container", containerID, out, err)
	}
	if int64(len(out)) > engine.MaxLogReadBytes {
		return formatLogOutput(string(out[:engine.MaxLogReadBytes]), true), nil
	}
	return string(out), nil
}

// DemuxDockerLogs decodes the Docker Engine API multiplexed stream with an 8-byte frame header.
func DemuxDockerLogs(r io.Reader) string {
	if r == nil {
		return ""
	}
	all, err := io.ReadAll(io.LimitReader(r, engine.MaxLogReadBytes+1))
	if err != nil || len(all) == 0 {
		return ""
	}

	truncated := false
	if int64(len(all)) > engine.MaxLogReadBytes {
		all = all[:engine.MaxLogReadBytes]
		truncated = true
	}

	var sb strings.Builder
	idx := 0
	for idx+8 <= len(all) {
		streamType := all[idx]
		if streamType > 2 { // Not a multiplexed frame (0=stdin, 1=stdout, 2=stderr)
			if idx > 0 {
				break
			}
			return formatLogOutput(string(all), truncated)
		}
		size := int(binary.BigEndian.Uint32(all[idx+4 : idx+8]))
		if size < 0 || idx+8+size > len(all) {
			if idx > 0 {
				if size > 0 && idx+8 < len(all) {
					sb.Write(all[idx+8:])
				}
				return formatLogOutput(sb.String(), truncated)
			}
			if truncated && size > 0 && len(all) > 8 {
				return formatLogOutput(string(all[8:]), true)
			}
			return formatLogOutput(string(all), truncated)
		}
		sb.Write(all[idx+8 : idx+8+size])
		idx += 8 + size
	}

	if idx == len(all) && idx > 0 {
		return formatLogOutput(sb.String(), truncated)
	}
	if idx > 0 {
		return formatLogOutput(sb.String(), truncated)
	}
	return formatLogOutput(string(all), truncated)
}

func formatLogOutput(out string, truncated bool) string {
	if !truncated {
		return out
	}
	return out + "\n... [logs truncated at 4 MiB limit]"
}

// CleanLogSnippet trims whitespace and extracts the last maxLines non-empty lines from log content.
func CleanLogSnippet(raw string, maxLines int) string {
	if maxLines <= 0 {
		maxLines = 3
	}
	rawLines := strings.Split(strings.TrimSpace(raw), "\n")
	var lines []string
	for _, l := range rawLines {
		t := strings.TrimSpace(l)
		if t != "" {
			lines = append(lines, t)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return strings.Join(lines, "\n")
}
