package swarm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/AndreyJVM/container-ctl/internal/monitor/docker"
)

const swarmScaleTimeout = 15 * time.Second

// ScaleSwarmService scales a Docker Swarm service to the requested number of replicas.
func ScaleSwarmService(serviceID string, replicas int) error {
	cleanID := strings.TrimSpace(serviceID)
	if cleanID == "" {
		return fmt.Errorf("service ID cannot be empty")
	}
	if replicas < 0 {
		return fmt.Errorf("replicas cannot be negative")
	}

	sockPath := docker.DockerSocketFinder()
	if sockPath != "" {
		client := docker.SocketClientFactory(sockPath)
		if handled, err := scaleSwarmServiceViaSocket(client, cleanID, replicas); handled {
			return err
		}
	}

	return scaleSwarmServiceViaCLI(cleanID, replicas)
}

func scaleSwarmServiceViaSocket(client *http.Client, serviceID string, replicas int) (bool, error) {
	if client == nil {
		return false, fmt.Errorf("http client is nil")
	}

	ctx, cancel := context.WithTimeout(context.Background(), swarmScaleTimeout)
	defer cancel()

	// 1. Inspect existing service to obtain current Version.Index and Spec
	inspectURL := fmt.Sprintf("http://localhost/services/%s", url.PathEscape(serviceID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, inspectURL, nil)
	if err != nil {
		return false, err
	}

	resp, doErr := client.Do(req)
	if doErr != nil {
		return false, doErr
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return true, docker.ReadHTTPError(resp)
	}

	var svcInfo struct {
		Version struct {
			Index uint64 `json:"Index"`
		} `json:"Version"`
		Spec map[string]interface{} `json:"Spec"`
	}

	if decErr := json.NewDecoder(io.LimitReader(resp.Body, docker.MaxAPIResponseBytes)).Decode(&svcInfo); decErr != nil {
		return false, decErr
	}

	// 2. Modify Mode.Replicated.Replicas in Spec
	mode, ok := svcInfo.Spec["Mode"].(map[string]interface{})
	if !ok || mode == nil {
		mode = make(map[string]interface{})
		svcInfo.Spec["Mode"] = mode
	}

	repl, ok := mode["Replicated"].(map[string]interface{})
	if !ok || repl == nil {
		repl = make(map[string]interface{})
		mode["Replicated"] = repl
	}
	repl["Replicas"] = replicas

	// 3. Update service with new Spec
	bodyBytes, mErr := json.Marshal(svcInfo.Spec)
	if mErr != nil {
		return false, mErr
	}

	updateURL := fmt.Sprintf("http://localhost/services/%s/update?version=%d", url.PathEscape(serviceID), svcInfo.Version.Index)
	postReq, postErr := http.NewRequestWithContext(ctx, http.MethodPost, updateURL, bytes.NewReader(bodyBytes))
	if postErr != nil {
		return false, postErr
	}
	postReq.Header.Set("Content-Type", "application/json")

	updateResp, updateDoErr := client.Do(postReq)
	if updateDoErr != nil {
		return false, updateDoErr
	}
	defer updateResp.Body.Close()

	if updateResp.StatusCode != http.StatusOK && updateResp.StatusCode != http.StatusAccepted {
		return true, docker.ReadHTTPError(updateResp)
	}

	return true, nil
}

func scaleSwarmServiceViaCLI(serviceID string, replicas int) error {
	ctx, cancel := context.WithTimeout(context.Background(), swarmScaleTimeout)
	defer cancel()

	scaleArg := fmt.Sprintf("%s=%d", serviceID, replicas)
	out, err := docker.DockerCLIRunner(ctx, "service", "scale", scaleArg)
	if err != nil {
		return docker.FormatCLIError("scale swarm service", serviceID, out, err)
	}
	return nil
}
