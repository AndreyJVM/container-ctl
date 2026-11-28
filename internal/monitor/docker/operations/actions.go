package operations

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/AndreyJVM/container-ctl/internal/monitor/docker/engine"
)

const containerActionTimeout = 10 * time.Second

func containerActionViaSocket(sockPath, containerID, action string, validCodes ...int) (handled bool, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), containerActionTimeout)
	defer cancel()

	client := engine.SocketClientFactory(sockPath)
	endpoint := fmt.Sprintf("http://localhost/containers/%s/%s", url.PathEscape(containerID), url.PathEscape(action))
	req, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
	if reqErr != nil {
		return false, reqErr
	}
	req.Header.Set("Content-Type", "application/json")

	resp, doErr := client.Do(req)
	if doErr != nil {
		return false, doErr
	}
	defer resp.Body.Close()

	for _, code := range validCodes {
		if resp.StatusCode == code {
			return true, nil
		}
	}
	return true, engine.ReadHTTPError(resp)
}

// containerAction performs a container lifecycle action through the socket with a CLI fallback.
func containerAction(containerID, action string, validCodes ...int) error {
	if strings.TrimSpace(containerID) == "" {
		return fmt.Errorf("container ID cannot be empty")
	}

	if sockPath := engine.DockerSocketFinder(); sockPath != "" {
		if handled, err := containerActionViaSocket(sockPath, containerID, action, validCodes...); handled {
			return err
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), containerActionTimeout)
	defer cancel()
	out, err := engine.DockerCLIRunner(ctx, action, containerID)
	if err != nil {
		return engine.FormatCLIError(action+" container", containerID, out, err)
	}
	return nil
}

// StartContainer starts a container by ID.
func StartContainer(containerID string) error {
	return containerAction(containerID, "start", http.StatusNoContent, http.StatusNotModified)
}

// StopContainer stops a container by ID.
func StopContainer(containerID string) error {
	return containerAction(containerID, "stop", http.StatusNoContent, http.StatusNotModified)
}

// RestartContainer restarts a container by ID.
func RestartContainer(containerID string) error {
	return containerAction(containerID, "restart", http.StatusNoContent)
}

// KillContainer terminates a container by ID with SIGKILL.
func KillContainer(containerID string) error {
	return containerAction(containerID, "kill", http.StatusNoContent)
}

func removeContainerViaSocket(sockPath, containerID string) (handled bool, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), containerActionTimeout)
	defer cancel()

	client := engine.SocketClientFactory(sockPath)
	endpoint := fmt.Sprintf("http://localhost/containers/%s?v=1&force=true", url.PathEscape(containerID))
	req, reqErr := http.NewRequestWithContext(ctx, http.MethodDelete, endpoint, nil)
	if reqErr != nil {
		return false, reqErr
	}

	resp, doErr := client.Do(req)
	if doErr != nil {
		return false, doErr
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK {
		return true, nil
	}
	return true, engine.ReadHTTPError(resp)
}

// RemoveContainer force-removes a container by ID.
func RemoveContainer(containerID string) error {
	if strings.TrimSpace(containerID) == "" {
		return fmt.Errorf("container ID cannot be empty")
	}

	if sockPath := engine.DockerSocketFinder(); sockPath != "" {
		if handled, err := removeContainerViaSocket(sockPath, containerID); handled {
			return err
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), containerActionTimeout)
	defer cancel()
	out, err := engine.DockerCLIRunner(ctx, "rm", "-f", containerID)
	if err != nil {
		return engine.FormatCLIError("remove container", containerID, out, err)
	}
	return nil
}
