package monitor

import (
	"fmt"
	"sort"
	"strings"
)

const (
	// MaxDependencyListItems bounds how many dependent resource names appear inline before truncating with (+N more).
	MaxDependencyListItems = 4
	// MaxDependencySummaryLines bounds the total number of summary lines rendered inside confirmation modals.
	MaxDependencySummaryLines = 5
)

// DependencyRisk classifies the operational impact of a destructive or lifecycle action.
type DependencyRisk string

const (
	RiskLow    DependencyRisk = "low"
	RiskMedium DependencyRisk = "medium"
	RiskHigh   DependencyRisk = "high"
)

// ResourceSnapshot captures cached runtime resource state used for offline dependency analysis.
type ResourceSnapshot struct {
	Containers []ContainerItem
	Images     []DockerImage
	Networks   []DockerNetwork
	Volumes    []DockerVolume
	Compose    []ComposeProject
	Swarm      SwarmSummary
}

// DependencySummary describes relationships, protected resources, and bounded impact notes for an action.
type DependencySummary struct {
	Risk         DependencyRisk
	Protected    bool
	RunningCount int
	StoppedCount int
	Notes        []string
	Inline       string
}

// FormatInline returns a compact single-line summary suitable for action toasts and previews.
func (s DependencySummary) FormatInline() string {
	return s.Inline
}

// IsProtectedNetwork reports whether a network name is a built-in Docker or Podman system network.
func IsProtectedNetwork(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "bridge", "host", "none", "ingress", "docker_gwbridge", "podman", "podman-default-kube-network":
		return true
	default:
		return false
	}
}

// AnalyzeContainerImpact computes dependencies and impact notes before stopping, killing, or removing a container.
func AnalyzeContainerImpact(target ContainerItem, snap ResourceSnapshot, action string) DependencySummary {
	return AnalyzeContainerBatchImpact([]ContainerItem{target}, snap, action)
}

// AnalyzeContainerBatchImpact aggregates dependencies and impact notes for one or more containers.
func AnalyzeContainerBatchImpact(targets []ContainerItem, snap ResourceSnapshot, action string) DependencySummary {
	if len(targets) == 0 {
		return DependencySummary{Risk: RiskLow}
	}

	targetIDs := make(map[string]struct{}, len(targets))
	targetNames := make(map[string]struct{}, len(targets))
	composeStacks := make(map[string]struct{})
	swarmServices := make(map[string]struct{})
	imageRefs := make(map[string]struct{})
	var runningTargets, stoppedTargets []string

	for _, c := range targets {
		if c.ID != "" {
			targetIDs[c.ID] = struct{}{}
		}
		if c.Name != "" {
			targetNames[c.Name] = struct{}{}
		}
		name := containerDisplayName(c)
		if strings.EqualFold(strings.TrimSpace(c.State), "running") {
			runningTargets = append(runningTargets, name)
		} else {
			stoppedTargets = append(stoppedTargets, name)
		}
		if c.ComposeProject != "" {
			composeStacks[c.ComposeProject] = struct{}{}
		}
		if svc := swarmServiceLabel(c); svc != "" {
			swarmServices[svc] = struct{}{}
		}
		if c.Image != "" {
			imageRefs[c.Image] = struct{}{}
		}
	}

	sort.Strings(runningTargets)
	sort.Strings(stoppedTargets)

	summary := DependencySummary{
		Risk:         RiskLow,
		RunningCount: len(runningTargets),
		StoppedCount: len(stoppedTargets),
	}
	if len(runningTargets) > 0 {
		summary.Risk = RiskHigh
	} else if len(composeStacks) > 0 || len(swarmServices) > 0 {
		summary.Risk = RiskMedium
	}

	if action == "remove" && len(runningTargets) > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Active workload: %d running (%s) — will be force-stopped before removal",
			len(runningTargets), formatBoundedList(runningTargets, MaxDependencyListItems),
		))
	} else if action == "remove" && len(stoppedTargets) > 0 && len(targets) > 1 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"State: %d stopped container(s) (%s)",
			len(stoppedTargets), formatBoundedList(stoppedTargets, MaxDependencyListItems),
		))
	}

	if len(swarmServices) > 0 {
		summary.Protected = true
		summary.Risk = RiskHigh
		svcs := sortedKeys(swarmServices)
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Swarm-managed (%s) — Swarm may reschedule replacement task(s)",
			formatBoundedList(svcs, MaxDependencyListItems),
		))
	}

	// Compose stack siblings impacted
	if len(composeStacks) > 0 {
		stacks := sortedKeys(composeStacks)
		var siblings []string
		for _, c := range snap.Containers {
			if _, ok := composeStacks[c.ComposeProject]; !ok {
				continue
			}
			if _, isTarget := targetIDs[c.ID]; isTarget {
				continue
			}
			if _, isTargetName := targetNames[c.Name]; isTargetName && c.Name != "" {
				continue
			}
			siblings = append(siblings, containerDisplayName(c))
		}
		sort.Strings(siblings)
		stackMsg := fmt.Sprintf("Compose stack: %s", formatBoundedList(stacks, MaxDependencyListItems))
		if len(siblings) > 0 {
			stackMsg += fmt.Sprintf(" (%d peer container(s): %s)", len(siblings), formatBoundedList(siblings, MaxDependencyListItems))
		}
		summary.Notes = append(summary.Notes, stackMsg)
	}

	// Linked networks and peer containers sharing those networks
	netSet := make(map[string]struct{})
	peerSet := make(map[string]struct{})
	for _, c := range targets {
		for _, n := range splitCommaTrimmed(c.NetworkName) {
			netSet[n] = struct{}{}
		}
	}
	for _, net := range snap.Networks {
		attachedToTarget := false
		for _, c := range targets {
			if networkHasContainer(net, c) {
				attachedToTarget = true
				break
			}
		}
		if !attachedToTarget {
			_, attachedToTarget = netSet[net.Name]
		}
		if !attachedToTarget {
			continue
		}
		netSet[net.Name] = struct{}{}
		for _, peer := range networkContainerNames(net, snap.Containers) {
			if _, isTarget := targetNames[peer]; !isTarget {
				peerSet[peer] = struct{}{}
			}
		}
	}
	if len(netSet) > 0 {
		nets := sortedKeys(netSet)
		netMsg := fmt.Sprintf("Linked networks: %s", formatBoundedList(nets, MaxDependencyListItems))
		if len(peerSet) > 0 {
			peers := sortedKeys(peerSet)
			netMsg += fmt.Sprintf(" (shared with %s)", formatBoundedList(peers, MaxDependencyListItems))
		}
		summary.Notes = append(summary.Notes, netMsg)
	}

	// Linked volumes & persistent storage impact
	volSet := make(map[string]struct{})
	volPeerSet := make(map[string]struct{})
	for _, vol := range snap.Volumes {
		usedByTarget := false
		for _, c := range targets {
			if volumeHasContainer(vol, c) {
				usedByTarget = true
				break
			}
		}
		if !usedByTarget {
			continue
		}
		volSet[vol.Name] = struct{}{}
		for _, cName := range vol.Containers {
			if _, isTarget := targetNames[cName]; !isTarget && cName != "" {
				volPeerSet[cName] = struct{}{}
			}
		}
	}
	mountCount := 0
	for _, c := range targets {
		mountCount += len(c.Mounts)
	}
	if len(volSet) > 0 {
		if summary.Risk == RiskLow {
			summary.Risk = RiskMedium
		}
		vols := sortedKeys(volSet)
		volMsg := fmt.Sprintf("Named volumes (%s) remain intact unless removed separately", formatBoundedList(vols, MaxDependencyListItems))
		if len(volPeerSet) > 0 {
			volMsg = fmt.Sprintf("Named volumes (%s; shared with %s) remain intact",
				formatBoundedList(vols, MaxDependencyListItems),
				formatBoundedList(sortedKeys(volPeerSet), MaxDependencyListItems),
			)
		}
		summary.Notes = append(summary.Notes, volMsg)
	} else if mountCount > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf("Container mounts (%d): host/named data persists; container layer is deleted", mountCount))
	}

	// Image sharing context (for single-container preview or small batches)
	if len(imageRefs) > 0 && action == "remove" {
		imgs := sortedKeys(imageRefs)
		sharedImgCount := 0
		for _, c := range snap.Containers {
			if _, isTarget := targetIDs[c.ID]; isTarget {
				continue
			}
			if _, isTargetName := targetNames[c.Name]; isTargetName && c.Name != "" {
				continue
			}
			if _, sameImg := imageRefs[c.Image]; sameImg {
				sharedImgCount++
			}
		}
		if sharedImgCount > 0 {
			summary.Notes = append(summary.Notes, fmt.Sprintf("Image %s remains in use by %d other container(s)", formatBoundedList(imgs, 2), sharedImgCount))
		}
	}

	summary.Notes = capSummaryNotes(summary.Notes)
	summary.Inline = buildInlineContainerSummary(composeStacks, swarmServices, netSet, volSet)
	return summary
}

func buildInlineContainerSummary(composeStacks, swarmServices, netSet, volSet map[string]struct{}) string {
	var parts []string
	if len(swarmServices) > 0 {
		parts = append(parts, "swarm: "+formatBoundedList(sortedKeys(swarmServices), 2))
	}
	if len(composeStacks) > 0 {
		parts = append(parts, "stack: "+formatBoundedList(sortedKeys(composeStacks), 2))
	}
	if len(netSet) > 0 {
		parts = append(parts, fmt.Sprintf("%d net(s)", len(netSet)))
	}
	if len(volSet) > 0 {
		parts = append(parts, fmt.Sprintf("%d vol(s)", len(volSet)))
	}
	return strings.Join(parts, ", ")
}

// AnalyzeComposeDownImpact computes affected containers, networks, and volumes for `docker compose down`.
func AnalyzeComposeDownImpact(projectName string, snap ResourceSnapshot) DependencySummary {
	projectName = strings.TrimSpace(projectName)
	if projectName == "" {
		return DependencySummary{Risk: RiskLow}
	}

	var running, stopped []string
	for _, c := range snap.Containers {
		if c.ComposeProject != projectName {
			continue
		}
		label := containerDisplayName(c)
		if c.ComposeService != "" && c.ComposeService != c.Name {
			label = c.ComposeService
		}
		if strings.EqualFold(c.State, "running") {
			running = append(running, label)
		} else {
			stopped = append(stopped, label)
		}
	}

	var stackNets []string
	for _, net := range snap.Networks {
		if net.ComposeProject == projectName && !IsProtectedNetwork(net.Name) {
			stackNets = append(stackNets, net.Name)
		}
	}
	var stackVols []string
	for _, vol := range snap.Volumes {
		if vol.ComposeProject == projectName {
			stackVols = append(stackVols, vol.Name)
		}
	}

	sort.Strings(running)
	sort.Strings(stopped)
	sort.Strings(stackNets)
	sort.Strings(stackVols)

	summary := DependencySummary{
		Risk:         RiskMedium,
		RunningCount: len(running),
		StoppedCount: len(stopped),
	}
	if len(running) > 0 {
		summary.Risk = RiskHigh
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Running services (%d): %s — will be stopped and removed",
			len(running), formatBoundedList(running, MaxDependencyListItems),
		))
	}
	if len(stopped) > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Stopped services (%d): %s — containers will be removed",
			len(stopped), formatBoundedList(stopped, MaxDependencyListItems),
		))
	}
	if len(stackNets) > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Project networks (%d): %s — will be removed",
			len(stackNets), formatBoundedList(stackNets, MaxDependencyListItems),
		))
	}
	if len(stackVols) > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Project volumes (%d): %s — preserved unless --volumes is used",
			len(stackVols), formatBoundedList(stackVols, MaxDependencyListItems),
		))
	}
	if len(summary.Notes) == 0 {
		summary.Notes = append(summary.Notes, "No active containers, project networks, or volumes found in current snapshot")
	}
	summary.Notes = capSummaryNotes(summary.Notes)

	var inlineParts []string
	if len(running) > 0 {
		inlineParts = append(inlineParts, fmt.Sprintf("%d running", len(running)))
	}
	if len(stackNets) > 0 {
		inlineParts = append(inlineParts, fmt.Sprintf("%d net(s)", len(stackNets)))
	}
	if len(stackVols) > 0 {
		inlineParts = append(inlineParts, fmt.Sprintf("%d vol(s)", len(stackVols)))
	}
	summary.Inline = strings.Join(inlineParts, ", ")
	return summary
}

// AnalyzeImageRemoval computes container, Swarm, and tag impact before removing a Docker image.
func AnalyzeImageRemoval(target DockerImage, snap ResourceSnapshot) DependencySummary {
	return AnalyzeImageBatchRemoval([]DockerImage{target}, snap)
}

// AnalyzeImageBatchRemoval computes aggregated dependency impact before removing one or more Docker images.
func AnalyzeImageBatchRemoval(targets []DockerImage, snap ResourceSnapshot) DependencySummary {
	if len(targets) == 0 {
		return DependencySummary{Risk: RiskLow}
	}

	var runningRefs, stoppedRefs, swarmRefs []string
	seenContainers := make(map[string]struct{})
	seenSwarm := make(map[string]struct{})
	var extraTags []string
	seenTags := make(map[string]struct{})
	unknownDaemonRefs := 0
	var totalSize int64

	for _, img := range targets {
		if img.Size > 0 {
			totalSize += img.Size
		}
		matchedForImage := 0
		for _, c := range snap.Containers {
			if !containerUsesImage(c, img) {
				continue
			}
			matchedForImage++
			key := c.ID + "|" + c.Name
			if _, exists := seenContainers[key]; exists {
				continue
			}
			seenContainers[key] = struct{}{}
			name := containerDisplayName(c)
			if strings.EqualFold(c.State, "running") {
				runningRefs = append(runningRefs, name)
			} else {
				stoppedRefs = append(stoppedRefs, name)
			}
		}
		if img.Containers > matchedForImage {
			unknownDaemonRefs += img.Containers - matchedForImage
		} else if img.InUse && matchedForImage == 0 && img.Containers <= 0 {
			unknownDaemonRefs++
		}

		for _, svc := range snap.Swarm.Services {
			if serviceUsesImage(svc, img) {
				if _, exists := seenSwarm[svc.Name]; !exists {
					seenSwarm[svc.Name] = struct{}{}
					swarmRefs = append(swarmRefs, svc.Name)
				}
			}
		}

		for _, t := range img.AllTags {
			if t == "" || t == "<none>:<none>" {
				continue
			}
			if _, ok := seenTags[t]; !ok {
				seenTags[t] = struct{}{}
				extraTags = append(extraTags, t)
			}
		}
	}

	sort.Strings(runningRefs)
	sort.Strings(stoppedRefs)
	sort.Strings(swarmRefs)

	summary := DependencySummary{
		Risk:         RiskLow,
		RunningCount: len(runningRefs),
		StoppedCount: len(stoppedRefs),
	}

	if len(runningRefs) > 0 || len(swarmRefs) > 0 {
		summary.Risk = RiskHigh
	} else if len(stoppedRefs) > 0 || unknownDaemonRefs > 0 {
		summary.Risk = RiskMedium
	}

	if len(runningRefs) > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Running containers (%d): %s — force removal (-f) only untags/removes if allowed by engine",
			len(runningRefs), formatBoundedList(runningRefs, MaxDependencyListItems),
		))
	}
	if len(stoppedRefs) > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Stopped containers (%d): %s — force removal (-f) may leave dangling image IDs",
			len(stoppedRefs), formatBoundedList(stoppedRefs, MaxDependencyListItems),
		))
	}
	if unknownDaemonRefs > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Daemon reports %d additional referencing container(s)", unknownDaemonRefs,
		))
	}
	if len(swarmRefs) > 0 {
		summary.Protected = true
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Referenced by Swarm service(s): %s",
			formatBoundedList(swarmRefs, MaxDependencyListItems),
		))
	}
	if len(targets) == 1 && len(extraTags) > 1 {
		sort.Strings(extraTags)
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Multiple tags (%d): %s",
			len(extraTags), formatBoundedList(extraTags, MaxDependencyListItems),
		))
	}
	if len(runningRefs) == 0 && len(stoppedRefs) == 0 && unknownDaemonRefs == 0 && len(swarmRefs) == 0 {
		sizeNote := "Unreferenced by containers or Swarm services — safe to remove"
		if totalSize > 0 {
			sizeNote += fmt.Sprintf(" (reclaims ~%s)", FormatBytes(totalSize))
		}
		summary.Notes = append(summary.Notes, sizeNote)
	}

	summary.Notes = capSummaryNotes(summary.Notes)
	return summary
}

// AnalyzeNetworkRemoval computes attached container and built-in protection warnings for a Docker network.
func AnalyzeNetworkRemoval(target DockerNetwork, snap ResourceSnapshot) DependencySummary {
	return AnalyzeNetworkBatchRemoval([]DockerNetwork{target}, snap)
}

// AnalyzeNetworkBatchRemoval aggregates dependency impact for removing one or more Docker networks.
func AnalyzeNetworkBatchRemoval(targets []DockerNetwork, snap ResourceSnapshot) DependencySummary {
	if len(targets) == 0 {
		return DependencySummary{Risk: RiskLow}
	}

	var protectedNets []string
	var runningRefs, stoppedRefs, unknownRefs []string
	seenContainers := make(map[string]struct{})
	composeStacks := make(map[string]struct{})
	swarmScoped := false
	fallbackCount := 0

	for _, net := range targets {
		if IsProtectedNetwork(net.Name) {
			protectedNets = append(protectedNets, net.Name)
		}
		if net.ComposeProject != "" {
			composeStacks[net.ComposeProject] = struct{}{}
		}
		if strings.EqualFold(net.Scope, "swarm") || net.Ingress {
			swarmScoped = true
		}

		attached := networkContainerNames(net, snap.Containers)
		for _, cname := range attached {
			if _, ok := seenContainers[cname]; ok {
				continue
			}
			seenContainers[cname] = struct{}{}
			if c, found := findContainerByNameOrID(cname, snap.Containers); found {
				if strings.EqualFold(c.State, "running") {
					runningRefs = append(runningRefs, c.Name)
				} else {
					stoppedRefs = append(stoppedRefs, c.Name)
				}
			} else {
				unknownRefs = append(unknownRefs, cname)
			}
		}
		if net.Containers > len(attached) {
			fallbackCount += net.Containers - len(attached)
		}
	}

	sort.Strings(protectedNets)
	sort.Strings(runningRefs)
	sort.Strings(stoppedRefs)
	sort.Strings(unknownRefs)

	summary := DependencySummary{
		Risk:         RiskLow,
		Protected:    len(protectedNets) > 0,
		RunningCount: len(runningRefs),
		StoppedCount: len(stoppedRefs),
	}

	if summary.Protected || len(runningRefs) > 0 || len(unknownRefs) > 0 || fallbackCount > 0 {
		summary.Risk = RiskHigh
	} else if len(stoppedRefs) > 0 || len(composeStacks) > 0 || swarmScoped {
		summary.Risk = RiskMedium
	}

	if len(protectedNets) > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Built-in system network (%s) — protected by Docker/Podman and cannot normally be removed",
			formatBoundedList(protectedNets, MaxDependencyListItems),
		))
	}
	if len(runningRefs) > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Attached running containers (%d): %s — disconnect containers before removal",
			len(runningRefs), formatBoundedList(runningRefs, MaxDependencyListItems),
		))
	}
	if len(stoppedRefs) > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Attached stopped containers (%d): %s",
			len(stoppedRefs), formatBoundedList(stoppedRefs, MaxDependencyListItems),
		))
	}
	if len(unknownRefs) > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Attached endpoints (%d): %s",
			len(unknownRefs), formatBoundedList(unknownRefs, MaxDependencyListItems),
		))
	} else if fallbackCount > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Attached containers reported by daemon: %d", fallbackCount,
		))
	}
	if len(composeStacks) > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Compose stack network: %s", formatBoundedList(sortedKeys(composeStacks), MaxDependencyListItems),
		))
	}
	if swarmScoped {
		summary.Notes = append(summary.Notes, "Swarm-scoped / ingress network — affects cluster services")
	}
	if !summary.Protected && len(runningRefs) == 0 && len(stoppedRefs) == 0 && len(unknownRefs) == 0 && fallbackCount == 0 {
		summary.Notes = append(summary.Notes, "No attached containers — safe to remove")
	}

	summary.Notes = capSummaryNotes(summary.Notes)
	return summary
}

// AnalyzeVolumeRemoval computes container reference and persistent data impact before removing a Docker volume.
func AnalyzeVolumeRemoval(target DockerVolume, snap ResourceSnapshot) DependencySummary {
	return AnalyzeVolumeBatchRemoval([]DockerVolume{target}, snap)
}

// AnalyzeVolumeBatchRemoval aggregates dependency impact before removing one or more Docker volumes.
func AnalyzeVolumeBatchRemoval(targets []DockerVolume, snap ResourceSnapshot) DependencySummary {
	if len(targets) == 0 {
		return DependencySummary{Risk: RiskLow}
	}

	var runningRefs, stoppedRefs, unknownRefs []string
	seenContainers := make(map[string]struct{})
	composeStacks := make(map[string]struct{})
	fallbackRefs := 0
	hasUnknownRefCount := false
	var totalSize int64

	for _, vol := range targets {
		if vol.Size > 0 {
			totalSize += vol.Size
		}
		if vol.ComposeProject != "" {
			composeStacks[vol.ComposeProject] = struct{}{}
		}

		attached := volumeContainerNames(vol, snap.Containers)
		for _, cname := range attached {
			if _, ok := seenContainers[cname]; ok {
				continue
			}
			seenContainers[cname] = struct{}{}
			if c, found := findContainerByNameOrID(cname, snap.Containers); found {
				if strings.EqualFold(c.State, "running") {
					runningRefs = append(runningRefs, c.Name)
				} else {
					stoppedRefs = append(stoppedRefs, c.Name)
				}
			} else {
				unknownRefs = append(unknownRefs, cname)
			}
		}

		if vol.RefCount > len(attached) {
			fallbackRefs += vol.RefCount - len(attached)
		} else if vol.RefCount < 0 && len(attached) == 0 {
			hasUnknownRefCount = true
		}
	}

	sort.Strings(runningRefs)
	sort.Strings(stoppedRefs)
	sort.Strings(unknownRefs)

	summary := DependencySummary{
		Risk:         RiskMedium,
		RunningCount: len(runningRefs),
		StoppedCount: len(stoppedRefs),
	}

	if len(runningRefs) > 0 || len(unknownRefs) > 0 || fallbackRefs > 0 {
		summary.Risk = RiskHigh
	}

	if len(runningRefs) > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Mounted by running container(s) (%d): %s — force removal (-f) may fail or break writes",
			len(runningRefs), formatBoundedList(runningRefs, MaxDependencyListItems),
		))
	}
	if len(stoppedRefs) > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Referenced by stopped container(s) (%d): %s",
			len(stoppedRefs), formatBoundedList(stoppedRefs, MaxDependencyListItems),
		))
	}
	if len(unknownRefs) > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Referencing container(s) (%d): %s",
			len(unknownRefs), formatBoundedList(unknownRefs, MaxDependencyListItems),
		))
	} else if fallbackRefs > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Daemon reports %d active volume reference(s)", fallbackRefs,
		))
	}
	if len(composeStacks) > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Compose stack volume: %s", formatBoundedList(sortedKeys(composeStacks), MaxDependencyListItems),
		))
	}
	if len(runningRefs) == 0 && len(stoppedRefs) == 0 && len(unknownRefs) == 0 && fallbackRefs == 0 {
		if hasUnknownRefCount {
			summary.Notes = append(summary.Notes, "Reference count unavailable — verify no stopped containers rely on this volume")
		} else {
			note := "Unused volume (0 container references) — stored data will be permanently deleted"
			if totalSize > 0 {
				note += fmt.Sprintf(" (%s)", FormatBytes(totalSize))
			}
			summary.Notes = append(summary.Notes, note)
		}
	} else if totalSize > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf("Data at risk: %s of persistent volume storage", FormatBytes(totalSize)))
	}

	summary.Notes = capSummaryNotes(summary.Notes)
	return summary
}

// AnalyzePruneImpact computes affected and protected resources for prune options 1..4 using disk usage and cached snapshot.
func AnalyzePruneImpact(option int, usage DockerDiskUsage, snap ResourceSnapshot) DependencySummary {
	switch option {
	case 1:
		return analyzePruneContainers(usage, snap)
	case 2:
		return analyzePruneImages(usage, snap)
	case 3:
		return analyzePruneVolumes(usage, snap)
	case 4:
		return analyzePruneAll(usage, snap)
	default:
		return DependencySummary{Risk: RiskLow}
	}
}

func analyzePruneContainers(usage DockerDiskUsage, snap ResourceSnapshot) DependencySummary {
	var stoppedNames, runningNames []string
	composeStacks := make(map[string]struct{})
	for _, c := range snap.Containers {
		if strings.EqualFold(c.State, "running") {
			runningNames = append(runningNames, containerDisplayName(c))
		} else {
			stoppedNames = append(stoppedNames, containerDisplayName(c))
			if c.ComposeProject != "" {
				composeStacks[c.ComposeProject] = struct{}{}
			}
		}
	}
	sort.Strings(stoppedNames)

	summary := DependencySummary{
		Risk:         RiskMedium,
		RunningCount: len(runningNames),
		StoppedCount: len(stoppedNames),
	}
	if len(stoppedNames) > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Stopped containers to remove (%d): %s",
			len(stoppedNames), formatBoundedList(stoppedNames, MaxDependencyListItems),
		))
	} else if usage.Containers.TotalCount > usage.Containers.ActiveCount {
		stopped := usage.Containers.TotalCount - usage.Containers.ActiveCount
		summary.StoppedCount = stopped
		summary.Notes = append(summary.Notes, fmt.Sprintf("Stopped containers to remove: %d", stopped))
	} else {
		summary.Risk = RiskLow
		summary.Notes = append(summary.Notes, "No stopped containers detected in current snapshot")
	}

	if len(runningNames) > 0 || usage.Containers.ActiveCount > 0 {
		active := max(len(runningNames), usage.Containers.ActiveCount)
		summary.Notes = append(summary.Notes, fmt.Sprintf("Protected: %d running container(s) will remain untouched", active))
	}
	if len(composeStacks) > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Stopped Compose stack containers affected: %s",
			formatBoundedList(sortedKeys(composeStacks), MaxDependencyListItems),
		))
	}
	if usage.Containers.Reclaimable > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf("Estimated space reclaimed: %s (named volumes preserved)", FormatBytes(usage.Containers.Reclaimable)))
	} else {
		summary.Notes = append(summary.Notes, "Named volumes remain preserved")
	}

	summary.Notes = capSummaryNotes(summary.Notes)
	return summary
}

func analyzePruneImages(usage DockerDiskUsage, snap ResourceSnapshot) DependencySummary {
	var danglingNames, unusedNames, inUseNames []string
	var unusedSize int64
	for _, img := range snap.Images {
		label := imageDisplayName(img)
		if img.InUse || imageReferencedByAny(img, snap.Containers, snap.Swarm.Services) {
			inUseNames = append(inUseNames, label)
			continue
		}
		if img.Size > 0 {
			unusedSize += img.Size
		}
		if img.Dangling {
			danglingNames = append(danglingNames, label)
		} else {
			unusedNames = append(unusedNames, label)
		}
	}

	sort.Strings(danglingNames)
	sort.Strings(unusedNames)

	summary := DependencySummary{Risk: RiskLow}
	if len(danglingNames) > 0 || len(unusedNames) > 0 {
		summary.Risk = RiskMedium
	}
	if len(danglingNames) > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Dangling images (%d): %s",
			len(danglingNames), formatBoundedList(danglingNames, MaxDependencyListItems),
		))
	}
	if len(unusedNames) > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Other unreferenced images (%d): %s (socket prune removes dangling; CLI removes dangling unless -a)",
			len(unusedNames), formatBoundedList(unusedNames, MaxDependencyListItems),
		))
	}
	if len(danglingNames) == 0 && len(unusedNames) == 0 {
		if usage.Images.TotalCount > usage.Images.ActiveCount {
			summary.Risk = RiskMedium
			summary.Notes = append(summary.Notes, fmt.Sprintf("Unused images reported by disk usage: %d", usage.Images.TotalCount-usage.Images.ActiveCount))
		} else {
			summary.Notes = append(summary.Notes, "No dangling or unused images detected")
		}
	}
	if len(inUseNames) > 0 || usage.Images.ActiveCount > 0 {
		active := max(len(inUseNames), usage.Images.ActiveCount)
		summary.Notes = append(summary.Notes, fmt.Sprintf("Protected: %d in-use image(s) remain untouched", active))
	}
	reclaim := usage.Images.Reclaimable
	if reclaim <= 0 {
		reclaim = unusedSize
	}
	if reclaim > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf("Estimated space reclaimed: up to %s", FormatBytes(reclaim)))
	}

	summary.Notes = capSummaryNotes(summary.Notes)
	return summary
}

func analyzePruneVolumes(usage DockerDiskUsage, snap ResourceSnapshot) DependencySummary {
	var unusedVols, inUseVols []string
	composeStacks := make(map[string]struct{})
	var unusedSize int64

	for _, vol := range snap.Volumes {
		attached := volumeContainerNames(vol, snap.Containers)
		if vol.RefCount > 0 || len(attached) > 0 {
			inUseVols = append(inUseVols, vol.Name)
			continue
		}
		if vol.RefCount == 0 || len(snap.Containers) > 0 {
			unusedVols = append(unusedVols, vol.Name)
			if vol.Size > 0 {
				unusedSize += vol.Size
			}
			if vol.ComposeProject != "" {
				composeStacks[vol.ComposeProject] = struct{}{}
			}
		}
	}
	sort.Strings(unusedVols)

	summary := DependencySummary{Risk: RiskMedium}
	if len(unusedVols) > 0 {
		summary.Risk = RiskHigh
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Unused volumes to delete (%d): %s",
			len(unusedVols), formatBoundedList(unusedVols, MaxDependencyListItems),
		))
	} else if usage.Volumes.TotalCount > usage.Volumes.ActiveCount {
		summary.Risk = RiskHigh
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Unused volumes to delete: %d",
			usage.Volumes.TotalCount-usage.Volumes.ActiveCount,
		))
	} else {
		summary.Risk = RiskLow
		summary.Notes = append(summary.Notes, "No unused volumes detected")
	}

	if len(composeStacks) > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Unused Compose stack volumes affected: %s",
			formatBoundedList(sortedKeys(composeStacks), MaxDependencyListItems),
		))
	}
	if len(inUseVols) > 0 || usage.Volumes.ActiveCount > 0 {
		active := max(len(inUseVols), usage.Volumes.ActiveCount)
		summary.Notes = append(summary.Notes, fmt.Sprintf("Protected: %d referenced volume(s) remain untouched", active))
	}
	reclaim := usage.Volumes.Reclaimable
	if reclaim <= 0 {
		reclaim = unusedSize
	}
	if reclaim > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf("Persistent data at risk: %s will be permanently deleted", FormatBytes(reclaim)))
	} else {
		summary.Notes = append(summary.Notes, "Warning: data inside unused volumes cannot be recovered after pruning")
	}

	summary.Notes = capSummaryNotes(summary.Notes)
	return summary
}

func analyzePruneAll(usage DockerDiskUsage, snap ResourceSnapshot) DependencySummary {
	stoppedContainers := 0
	runningContainers := 0
	for _, c := range snap.Containers {
		if strings.EqualFold(c.State, "running") {
			runningContainers++
		} else {
			stoppedContainers++
		}
	}
	if stoppedContainers == 0 && usage.Containers.TotalCount > usage.Containers.ActiveCount {
		stoppedContainers = usage.Containers.TotalCount - usage.Containers.ActiveCount
	}
	if runningContainers == 0 {
		runningContainers = usage.Containers.ActiveCount
	}

	unusedImages := 0
	inUseImages := 0
	for _, img := range snap.Images {
		if img.InUse || imageReferencedByAny(img, snap.Containers, snap.Swarm.Services) {
			inUseImages++
		} else {
			unusedImages++
		}
	}
	if unusedImages == 0 && usage.Images.TotalCount > usage.Images.ActiveCount {
		unusedImages = usage.Images.TotalCount - usage.Images.ActiveCount
	}
	if inUseImages == 0 {
		inUseImages = usage.Images.ActiveCount
	}

	unusedVols := 0
	inUseVols := 0
	for _, vol := range snap.Volumes {
		if vol.RefCount > 0 || len(volumeContainerNames(vol, snap.Containers)) > 0 {
			inUseVols++
		} else if vol.RefCount == 0 || len(snap.Containers) > 0 {
			unusedVols++
		}
	}
	if unusedVols == 0 && usage.Volumes.TotalCount > usage.Volumes.ActiveCount {
		unusedVols = usage.Volumes.TotalCount - usage.Volumes.ActiveCount
	}
	if inUseVols == 0 {
		inUseVols = usage.Volumes.ActiveCount
	}

	var unusedNets []string
	for _, net := range snap.Networks {
		if !IsProtectedNetwork(net.Name) && net.Containers == 0 && len(networkContainerNames(net, snap.Containers)) == 0 {
			unusedNets = append(unusedNets, net.Name)
		}
	}
	sort.Strings(unusedNets)

	totalRecl := usage.TotalRecl
	if totalRecl <= 0 {
		totalRecl = usage.Images.Reclaimable + usage.Containers.Reclaimable + usage.Volumes.Reclaimable + usage.BuildCache.Reclaimable
	}

	summary := DependencySummary{
		Risk:         RiskHigh,
		RunningCount: runningContainers,
		StoppedCount: stoppedContainers,
	}

	summary.Notes = append(summary.Notes, fmt.Sprintf(
		"Scope: %d stopped container(s), %d unused image(s), %d unused volume(s), plus build cache",
		stoppedContainers, unusedImages, unusedVols,
	))
	if len(unusedNets) > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Unused custom networks (CLI fallback): %d (%s)",
			len(unusedNets), formatBoundedList(unusedNets, MaxDependencyListItems),
		))
	}
	if totalRecl > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf("Estimated space reclaimed: %s", FormatBytes(totalRecl)))
	}
	if runningContainers > 0 || inUseImages > 0 || inUseVols > 0 {
		summary.Notes = append(summary.Notes, fmt.Sprintf(
			"Protected in-use resources: %d container(s), %d image(s), %d volume(s)",
			runningContainers, inUseImages, inUseVols,
		))
	}
	summary.Notes = append(summary.Notes, "Warning: unused volumes & build cache will be permanently deleted")

	summary.Notes = capSummaryNotes(summary.Notes)
	return summary
}

func imageReferencedByAny(img DockerImage, containers []ContainerItem, services []SwarmService) bool {
	for _, c := range containers {
		if containerUsesImage(c, img) {
			return true
		}
	}
	for _, svc := range services {
		if serviceUsesImage(svc, img) {
			return true
		}
	}
	return false
}

func containerDisplayName(c ContainerItem) string {
	if strings.TrimSpace(c.Name) != "" {
		return c.Name
	}
	return c.ID
}

func imageDisplayName(img DockerImage) string {
	repo := strings.TrimSpace(img.Repository)
	tag := strings.TrimSpace(img.Tag)
	if idx := strings.Index(tag, " (+"); idx != -1 {
		tag = tag[:idx]
	}
	if repo == "" || repo == "<none>" {
		return img.ID
	}
	if tag == "" || tag == "<none>" {
		return repo
	}
	return repo + ":" + tag
}

func swarmServiceLabel(c ContainerItem) string {
	if c.Labels == nil {
		return ""
	}
	return strings.TrimSpace(c.Labels["com.docker.swarm.service.name"])
}

func containerUsesImage(c ContainerItem, img DockerImage) bool {
	cImg := strings.TrimSpace(c.Image)
	if cImg == "" {
		return false
	}
	cImgNorm := strings.TrimPrefix(cImg, "sha256:")
	imgID := strings.TrimPrefix(strings.TrimSpace(img.ID), "sha256:")
	imgFullID := strings.TrimPrefix(strings.TrimSpace(img.FullID), "sha256:")

	if imgID != "" && (cImgNorm == imgID || (len(imgID) >= 12 && strings.HasPrefix(cImgNorm, imgID)) || (len(cImgNorm) >= 12 && strings.HasPrefix(imgFullID, cImgNorm))) {
		return true
	}
	if imgFullID != "" && cImgNorm == imgFullID {
		return true
	}
	for _, tag := range img.AllTags {
		if tag != "" && tag != "<none>:<none>" && cImg == tag {
			return true
		}
	}
	repo := strings.TrimSpace(img.Repository)
	tag := strings.TrimSpace(img.Tag)
	if idx := strings.Index(tag, " (+"); idx != -1 {
		tag = tag[:idx]
	}
	if repo != "" && repo != "<none>" {
		if tag != "" && tag != "<none>" && cImg == repo+":"+tag {
			return true
		}
		if (tag == "latest" || tag == "<none>" || tag == "") && cImg == repo {
			return true
		}
	}
	return false
}

func serviceUsesImage(svc SwarmService, img DockerImage) bool {
	sImg := strings.TrimSpace(svc.Image)
	if sImg == "" {
		return false
	}
	// Swarm service image strings frequently include @sha256:... pinning.
	if at := strings.IndexByte(sImg, '@'); at != -1 {
		sImg = sImg[:at]
	}
	return containerUsesImage(ContainerItem{Image: sImg}, img)
}

func networkHasContainer(net DockerNetwork, c ContainerItem) bool {
	for _, netName := range splitCommaTrimmed(c.NetworkName) {
		if netName == net.Name {
			return true
		}
	}
	for _, cd := range net.ContainerDetails {
		if (c.ID != "" && cd.ID == c.ID) || (c.Name != "" && cd.Name == c.Name) {
			return true
		}
	}
	for _, cc := range net.ConnectedContainers {
		name := stripParenSuffix(cc)
		if (c.Name != "" && name == c.Name) || (c.ID != "" && name == c.ID) {
			return true
		}
	}
	return false
}

func networkContainerNames(net DockerNetwork, containers []ContainerItem) []string {
	seen := make(map[string]struct{})
	var names []string
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		if _, ok := seen[name]; !ok {
			seen[name] = struct{}{}
			names = append(names, name)
		}
	}

	for _, cd := range net.ContainerDetails {
		if cd.Name != "" {
			add(cd.Name)
		} else {
			add(cd.ID)
		}
	}
	for _, cc := range net.ConnectedContainers {
		add(stripParenSuffix(cc))
	}
	for _, c := range containers {
		for _, n := range splitCommaTrimmed(c.NetworkName) {
			if n == net.Name {
				add(containerDisplayName(c))
				break
			}
		}
	}
	sort.Strings(names)
	return names
}

func volumeHasContainer(vol DockerVolume, c ContainerItem) bool {
	for _, cname := range vol.Containers {
		if (c.Name != "" && cname == c.Name) || (c.ID != "" && cname == c.ID) {
			return true
		}
	}
	for _, cm := range vol.ContainerMounts {
		if idx := strings.IndexByte(cm, ':'); idx != -1 {
			cname := strings.TrimSpace(cm[:idx])
			if (c.Name != "" && cname == c.Name) || (c.ID != "" && cname == c.ID) {
				return true
			}
		}
	}
	for _, m := range c.Mounts {
		if vol.Name != "" && strings.Contains(m, vol.Name) {
			return true
		}
	}
	return false
}

func volumeContainerNames(vol DockerVolume, containers []ContainerItem) []string {
	seen := make(map[string]struct{})
	var names []string
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		if _, ok := seen[name]; !ok {
			seen[name] = struct{}{}
			names = append(names, name)
		}
	}

	for _, cname := range vol.Containers {
		add(cname)
	}
	for _, cm := range vol.ContainerMounts {
		if idx := strings.IndexByte(cm, ':'); idx != -1 {
			add(cm[:idx])
		}
	}
	for _, matched := range MatchContainersForVolume(vol.Name, containers) {
		add(matched)
	}
	sort.Strings(names)
	return names
}

func findContainerByNameOrID(ref string, containers []ContainerItem) (ContainerItem, bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ContainerItem{}, false
	}
	for _, c := range containers {
		if c.Name == ref || c.ID == ref {
			return c, true
		}
		if len(ref) >= 12 && len(c.ID) >= 12 && (strings.HasPrefix(c.ID, ref[:12]) || strings.HasPrefix(ref, c.ID[:12])) {
			return c, true
		}
	}
	return ContainerItem{}, false
}

func splitCommaTrimmed(val string) []string {
	if strings.TrimSpace(val) == "" {
		return nil
	}
	raw := strings.Split(val, ",")
	var out []string
	for _, part := range raw {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func stripParenSuffix(s string) string {
	s = strings.TrimSpace(s)
	if idx := strings.Index(s, " ("); idx != -1 {
		return strings.TrimSpace(s[:idx])
	}
	return s
}

func sortedKeys(m map[string]struct{}) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func formatBoundedList(items []string, limit int) string {
	if len(items) == 0 {
		return ""
	}
	if limit <= 0 {
		limit = MaxDependencyListItems
	}
	if len(items) <= limit {
		return strings.Join(items, ", ")
	}
	return fmt.Sprintf("%s (+%d more)", strings.Join(items[:limit], ", "), len(items)-limit)
}

func capSummaryNotes(notes []string) []string {
	if len(notes) <= MaxDependencySummaryLines {
		return notes
	}
	remaining := len(notes) - (MaxDependencySummaryLines - 1)
	capped := make([]string, 0, MaxDependencySummaryLines)
	capped = append(capped, notes[:MaxDependencySummaryLines-1]...)
	capped = append(capped, fmt.Sprintf("... (+%d more impact note(s))", remaining))
	return capped
}
