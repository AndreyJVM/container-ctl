package swarm

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

func decodeSwarmJSONLines[T any](output string) ([]T, error) {
	trimmed := strings.TrimSpace(output)
	if trimmed == "" {
		return nil, nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var items []T
		if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
			return nil, err
		}
		return items, nil
	}
	rawLines := strings.Split(trimmed, "\n")
	items := make([]T, 0, len(rawLines))
	for i, raw := range rawLines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "{") {
			return nil, fmt.Errorf("line %d: expected JSON object", i+1)
		}
		var item T
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		items = append(items, item)
	}
	return items, nil
}

// parseSwarmCLIInfo parses the output of `docker info` for Docker Swarm section.
func parseSwarmCLIInfo(output string) (isActive bool, isManager bool, nodes int, managers int) {
	parts := strings.Fields(output)
	if len(parts) == 0 || strings.ToLower(parts[0]) != "active" {
		return false, false, 0, 0
	}
	isActive = true
	if len(parts) > 1 {
		isManager = strings.ToLower(parts[1]) == "true"
	}
	if len(parts) > 2 {
		nodes, _ = strconv.Atoi(parts[2])
	}
	if len(parts) > 3 {
		managers, _ = strconv.Atoi(parts[3])
	}
	return isActive, isManager, nodes, managers
}

// parseSwarmCLINodes parses the JSON-lines output of `docker node ls --format '{{json .}}'`.
func parseSwarmCLINodes(output string) ([]SwarmNode, error) {
	rawNodes, err := decodeSwarmJSONLines[struct {
		ID            string `json:"ID"`
		Hostname      string `json:"Hostname"`
		Role          string `json:"Role"`
		Status        string `json:"Status"`
		Availability  string `json:"Availability"`
		ManagerStatus string `json:"ManagerStatus"`
	}](output)
	if err != nil {
		return nil, fmt.Errorf("failed to parse swarm nodes JSON: %w", err)
	}

	nodes := make([]SwarmNode, 0, len(rawNodes))
	for _, item := range rawNodes {
		role := strings.ToLower(strings.TrimSpace(item.Role))
		if role == "" {
			if strings.TrimSpace(item.ManagerStatus) != "" {
				role = "manager"
			} else {
				role = "worker"
			}
		}
		nodes = append(nodes, SwarmNode{
			ID:           truncateSwarmID(item.ID),
			Hostname:     item.Hostname,
			Role:         role,
			State:        strings.ToLower(strings.TrimSpace(item.Status)),
			Availability: strings.ToLower(strings.TrimSpace(item.Availability)),
			IsLeader:     strings.Contains(strings.ToLower(item.ManagerStatus), "leader"),
		})
	}
	return nodes, nil
}

// parseSwarmCLIServices parses the JSON-lines output of `docker service ls --format '{{json .}}'`.
func parseSwarmCLIServices(output string) ([]SwarmService, error) {
	rawSvcs, err := decodeSwarmJSONLines[struct {
		ID       string `json:"ID"`
		Name     string `json:"Name"`
		Mode     string `json:"Mode"`
		Replicas string `json:"Replicas"`
		Image    string `json:"Image"`
		Ports    string `json:"Ports"`
	}](output)
	if err != nil {
		return nil, fmt.Errorf("failed to parse swarm services JSON: %w", err)
	}

	svcs := make([]SwarmService, 0, len(rawSvcs))
	for _, item := range rawSvcs {
		mode := strings.ToLower(strings.TrimSpace(item.Mode))
		repStr := item.Replicas
		running := 0
		target := 0

		repParts := strings.Split(repStr, "/")
		if len(repParts) == 2 {
			running, _ = strconv.Atoi(strings.TrimSpace(repParts[0]))
			tStr := strings.Fields(repParts[1])
			if len(tStr) > 0 {
				target, _ = strconv.Atoi(tStr[0])
			}
		}

		svcs = append(svcs, SwarmService{
			ID:              truncateSwarmID(item.ID),
			Name:            item.Name,
			Mode:            mode,
			Replicas:        repStr,
			RunningReplicas: running,
			TargetReplicas:  target,
			Image:           cleanSwarmImage(item.Image),
			Ports:           item.Ports,
		})
	}
	return svcs, nil
}
