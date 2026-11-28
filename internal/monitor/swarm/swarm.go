package swarm

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/AndreyJVM/container-ctl/internal/monitor/docker"
)

func fetchSocketAPI(client *http.Client, path string, timeout time.Duration) ([]byte, error) {
	if client == nil {
		return nil, fmt.Errorf("http client is nil")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://localhost"+path, nil)
	if err != nil {
		return nil, err
	}

	resp, doErr := client.Do(req)
	if doErr != nil {
		return nil, doErr
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d from %s", resp.StatusCode, path)
	}

	return docker.ReadLimited(resp.Body, docker.MaxAPIResponseBytes)
}

func fetchSwarmSummaryViaSocket(sockPath string, summary *SwarmSummary) bool {
	client := docker.SocketClientFactory(sockPath)
	body, err := fetchSocketAPI(client, "/info", swarmTimeout)
	if err != nil {
		return false
	}

	parsed, ok := parseSwarmInfo(body)
	if !ok {
		return false
	}
	*summary = parsed

	// Concurrent querying of /tasks, /nodes, and /services to minimize latency
	var (
		tasksBody    []byte
		nodesBody    []byte
		servicesBody []byte
		wg           sync.WaitGroup
	)
	wg.Add(3)
	go func() {
		defer wg.Done()
		tasksBody, _ = fetchSocketAPI(client, "/tasks", swarmTimeout)
	}()
	go func() {
		defer wg.Done()
		nodesBody, _ = fetchSocketAPI(client, "/nodes", swarmTimeout)
	}()
	go func() {
		defer wg.Done()
		servicesBody, _ = fetchSocketAPI(client, "/services", swarmTimeout)
	}()
	wg.Wait()

	svcTasks, nodeTasks := parseSwarmTasks(tasksBody)
	summary.Nodes = parseSwarmNodes(nodesBody, nodeTasks)
	summary.Services = parseSwarmServices(servicesBody, svcTasks)
	summary.Text = fmt.Sprintf("Swarm cluster: %d nodes (%d managers), %d services", summary.NodesCount, summary.ManagersCount, len(summary.Services))
	return true
}

func runSwarmCLICommand(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), swarmTimeout)
	defer cancel()
	return docker.DockerCLIRunner(ctx, args...)
}

func fetchSwarmSummaryViaCLI(summary *SwarmSummary) {
	out, err := runSwarmCLICommand("info", "--format", "{{.Swarm.LocalNodeState}} {{.Swarm.ControlAvailable}} {{.Swarm.Nodes}} {{.Swarm.Managers}}")
	if err != nil {
		return
	}

	active, isManager, nodes, managers := parseSwarmCLIInfo(string(out))
	if !active {
		return
	}

	summary.IsActive = true
	summary.StatusDisplay = swarmStatusActive
	summary.IsManager = isManager
	summary.NodesCount = nodes
	summary.ManagersCount = managers

	if isManager {
		if nodeOut, nErr := runSwarmCLICommand("node", "ls", "--format", "{{json .}}"); nErr == nil {
			if parsedNodes, pErr := parseSwarmCLINodes(string(nodeOut)); pErr == nil {
				summary.Nodes = parsedNodes
			}
		}
		if svcOut, sErr := runSwarmCLICommand("service", "ls", "--format", "{{json .}}"); sErr == nil {
			if parsedSvcs, pErr := parseSwarmCLIServices(string(svcOut)); pErr == nil {
				summary.Services = parsedSvcs
			}
		}
	}

	if len(summary.Services) > 0 {
		summary.Text = fmt.Sprintf("Swarm cluster: %d nodes (%d managers), %d services", summary.NodesCount, summary.ManagersCount, len(summary.Services))
	} else {
		summary.Text = fmt.Sprintf("Swarm cluster: %d nodes (%d managers)", nodes, managers)
	}
}

// GetSwarmSummary collects information about Docker Swarm cluster state and topology.
func GetSwarmSummary() SwarmSummary {
	summary := SwarmSummary{
		IsActive:      false,
		StatusDisplay: swarmStatusInactive,
		Text:          swarmTextInactive,
	}

	sockPath := docker.DockerSocketFinder()
	if sockPath != "" {
		if fetchSwarmSummaryViaSocket(sockPath, &summary) {
			return summary
		}
	}

	fetchSwarmSummaryViaCLI(&summary)
	return summary
}
