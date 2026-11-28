package resources

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/AndreyJVM/container-ctl/internal/monitor/docker/engine"
	"github.com/AndreyJVM/container-ctl/internal/monitor/docker/types"
)

// GetDockerNetworks returns Docker networks without changing daemon state.
func GetDockerNetworks() ([]types.DockerNetwork, error) {
	if sockPath := engine.DockerSocketFinder(); sockPath != "" {
		var raw []struct {
			ID         string `json:"Id"`
			Name       string `json:"Name"`
			Created    string `json:"Created"`
			Driver     string `json:"Driver"`
			Scope      string `json:"Scope"`
			Internal   bool   `json:"Internal"`
			Attachable bool   `json:"Attachable"`
			Ingress    bool   `json:"Ingress"`
			EnableIPv6 bool   `json:"EnableIPv6"`
			Containers map[string]struct {
				Name        string `json:"Name"`
				EndpointID  string `json:"EndpointID"`
				MacAddress  string `json:"MacAddress"`
				IPv4Address string `json:"IPv4Address"`
				IPv6Address string `json:"IPv6Address"`
			} `json:"Containers"`
			Labels  map[string]string `json:"Labels"`
			Options map[string]string `json:"Options"`
			IPAM    struct {
				Driver string `json:"Driver"`
				Config []struct {
					Subnet  string `json:"Subnet"`
					Gateway string `json:"Gateway"`
					IPRange string `json:"IPRange"`
				} `json:"Config"`
			} `json:"IPAM"`
		}
		if err := engine.FetchDockerResourceJSON(sockPath, "/networks", &raw); err == nil {
			networks := make([]types.DockerNetwork, 0, len(raw))
			for _, item := range raw {
				subnet, gateway, ipRange := "", "", ""
				if len(item.IPAM.Config) > 0 {
					subnet = item.IPAM.Config[0].Subnet
					gateway = item.IPAM.Config[0].Gateway
					ipRange = item.IPAM.Config[0].IPRange
				}
				var connected []string
				var containerDetails []types.NetworkContainerInfo
				for cid, cInfo := range item.Containers {
					cName := cInfo.Name
					if cName == "" {
						continue
					}
					ip := cInfo.IPv4Address
					displayIP := ip
					if idx := strings.IndexByte(displayIP, '/'); idx != -1 {
						displayIP = displayIP[:idx]
					}
					if displayIP != "" {
						connected = append(connected, fmt.Sprintf("%s (%s)", cName, displayIP))
					} else {
						connected = append(connected, cName)
					}
					containerDetails = append(containerDetails, types.NetworkContainerInfo{
						ID:          TruncateResourceID(cid),
						Name:        cName,
						IPv4Address: cInfo.IPv4Address,
						IPv6Address: cInfo.IPv6Address,
						MacAddress:  cInfo.MacAddress,
						EndpointID:  TruncateResourceID(cInfo.EndpointID),
					})
				}
				if len(connected) > 0 {
					sort.Strings(connected)
				}
				if len(containerDetails) > 0 {
					sort.Slice(containerDetails, func(i, j int) bool {
						return containerDetails[i].Name < containerDetails[j].Name
					})
				}

				networks = append(networks, types.DockerNetwork{
					ID:                  TruncateResourceID(item.ID),
					Name:                item.Name,
					Driver:              item.Driver,
					Scope:               item.Scope,
					Internal:            item.Internal,
					Attachable:          item.Attachable,
					Ingress:             item.Ingress,
					EnableIPv6:          item.EnableIPv6,
					Containers:          len(item.Containers),
					ConnectedContainers: connected,
					ContainerDetails:    containerDetails,
					Subnet:              subnet,
					Gateway:             gateway,
					IPRange:             ipRange,
					IPAMDriver:          item.IPAM.Driver,
					ComposeProject:      item.Labels[types.ComposeProjectLabel],
					Created:             item.Created,
					Labels:              item.Labels,
					Options:             item.Options,
				})
			}
			return networks, nil
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), engine.DefaultDockerTimeout)
	defer cancel()
	out, err := engine.DockerCLIRunner(ctx, "network", "ls", "--no-trunc", "--format", "{{json .}}")
	if err != nil {
		return nil, engine.FormatCLIError("list Docker networks", "", out, err)
	}

	rawCLI, err := decodeJSONLines[struct {
		ID       string     `json:"ID"`
		Name     string     `json:"Name"`
		Driver   string     `json:"Driver"`
		Scope    string     `json:"Scope"`
		Internal flexBool   `json:"Internal"`
		Labels   flexLabels `json:"Labels"`
	}](out)
	if err != nil {
		return nil, fmt.Errorf("failed to parse Docker networks JSON: %w", err)
	}

	networks := make([]types.DockerNetwork, 0, len(rawCLI))
	for _, item := range rawCLI {
		networks = append(networks, types.DockerNetwork{
			ID:             TruncateResourceID(item.ID),
			Name:           item.Name,
			Driver:         item.Driver,
			Scope:          item.Scope,
			Internal:       bool(item.Internal),
			ComposeProject: item.Labels.Get(types.ComposeProjectLabel),
		})
	}
	return networks, nil
}

// GetNetworkInspectJSON returns formatted JSON inspection for a Docker network.
func GetNetworkInspectJSON(idOrName string) (string, error) {
	idOrName = strings.TrimSpace(idOrName)
	if idOrName == "" {
		return "", fmt.Errorf("network identifier cannot be empty")
	}

	if sockPath := engine.DockerSocketFinder(); sockPath != "" {
		if formatted, ok := inspectNetworkViaSocket(sockPath, idOrName); ok {
			return formatted, nil
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), engine.DefaultDockerTimeout)
	defer cancel()
	out, err := engine.DockerCLIRunner(ctx, "network", "inspect", idOrName)
	if err == nil && len(out) > 0 {
		return formatIndentedJSON(out), nil
	}
	if err != nil {
		return "", fmt.Errorf("network not found: %s (%w)", idOrName, err)
	}
	return "", fmt.Errorf("network not found: %s", idOrName)
}

func inspectNetworkViaSocket(sockPath, idOrName string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), engine.DefaultDockerTimeout)
	defer cancel()

	client := engine.SocketClientFactory(sockPath)
	endpoint := fmt.Sprintf("http://localhost/networks/%s", url.PathEscape(idOrName))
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

// RemoveDockerNetwork removes a Docker network by ID or name.
func RemoveDockerNetwork(idOrName string) error {
	idOrName = strings.TrimSpace(idOrName)
	if idOrName == "" {
		return fmt.Errorf("network identifier cannot be empty")
	}

	if sockPath := engine.DockerSocketFinder(); sockPath != "" {
		if handled, err := removeDockerNetworkViaSocket(sockPath, idOrName); handled {
			return err
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), engine.DefaultDockerTimeout)
	defer cancel()
	out, err := engine.DockerCLIRunner(ctx, "network", "rm", idOrName)
	if err != nil {
		return engine.FormatCLIError("remove network", idOrName, out, err)
	}
	return nil
}

func removeDockerNetworkViaSocket(sockPath, idOrName string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), engine.DefaultDockerTimeout)
	defer cancel()

	client := engine.SocketClientFactory(sockPath)
	endpoint := fmt.Sprintf("http://localhost/networks/%s", url.PathEscape(idOrName))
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

func formatIndentedJSON(raw []byte) string {
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, raw, "", "  "); err == nil {
		return pretty.String()
	}
	return string(raw)
}
