package modals

import (
	"fmt"
	"strings"

	"github.com/AndreyJVM/container-ctl/internal/monitor"
	"github.com/AndreyJVM/container-ctl/internal/tui/theme"
)

func appendDependencySummary(s *strings.Builder, summary monitor.DependencySummary) {
	if len(summary.Notes) == 0 && !summary.Protected {
		return
	}
	headerStyle := theme.CyanStyle
	switch summary.Risk {
	case monitor.RiskHigh:
		headerStyle = theme.RedStyle
	case monitor.RiskMedium:
		headerStyle = theme.YellowStyle
	case monitor.RiskLow:
		headerStyle = theme.GreenStyle
	}
	header := headerStyle.Render("Impact & Dependencies:")
	if summary.Protected {
		header += " " + theme.RedStyle.Render("[PROTECTED]")
	}
	s.WriteString(fmt.Sprintf("  %s\n", header))
	for _, note := range summary.Notes {
		s.WriteString(fmt.Sprintf("    - %s\n", note))
	}
	s.WriteString("\n")
}

// RenderComposeDown renders the compose stack down confirmation modal.
func RenderComposeDown(target string) string {
	return RenderComposeDownWithImpact(target, monitor.DependencySummary{})
}

// RenderComposeDownWithImpact renders the compose stack down confirmation modal with a dependency summary.
func RenderComposeDownWithImpact(target string, impact monitor.DependencySummary) string {
	var s strings.Builder
	s.WriteString(theme.TitleStyle.Render("CONFIRM DOCKER COMPOSE DOWN") + "\n\n")
	s.WriteString(fmt.Sprintf("  Stack: %s\n\n", theme.BoldStyle.Render(target)))
	appendDependencySummary(&s, impact)
	s.WriteString(fmt.Sprintf("  %s %s\n\n", theme.YellowStyle.Render("Warning:"), "This will stop and remove all containers, networks, and volumes defined in the project."))
	s.WriteString(fmt.Sprintf("  Are you sure you want to run compose down on %s?\n\n", theme.BoldStyle.Render(target)))
	s.WriteString(fmt.Sprintf("  %s %s (Down)    %s %s\n", theme.GreenStyle.Render("[Y]"), "Confirm", theme.DimStyle.Render("[N / Esc]"), "Cancel"))
	return theme.BoxStyle.Render(s.String())
}

// RenderRemoveContainer renders the container deletion confirmation modal.
func RenderRemoveContainer(containerName, containerID string) string {
	return RenderRemoveContainerWithImpact(containerName, containerID, monitor.DependencySummary{})
}

// RenderRemoveContainerWithImpact renders the container deletion confirmation modal with a dependency summary.
func RenderRemoveContainerWithImpact(containerName, containerID string, impact monitor.DependencySummary) string {
	var s strings.Builder
	s.WriteString(theme.TitleStyle.Render("CONFIRM CONTAINER REMOVAL") + "\n\n")
	label := fmt.Sprintf("%s (%s)", containerName, containerID)
	s.WriteString(fmt.Sprintf("  Container: %s\n\n", theme.BoldStyle.Render(label)))
	appendDependencySummary(&s, impact)
	s.WriteString(fmt.Sprintf("  %s %s\n\n", theme.YellowStyle.Render("Warning:"), "The container and all non-persisted state will be permanently deleted (docker rm)."))
	s.WriteString(fmt.Sprintf("  Are you sure you want to remove container %s?\n\n", theme.BoldStyle.Render(containerName)))
	s.WriteString(fmt.Sprintf("  %s %s (Remove)    %s %s\n", theme.RedStyle.Render("[Y]"), "Confirm", theme.DimStyle.Render("[N / Esc]"), "Cancel"))
	return theme.BoxStyle.Render(s.String())
}

// RenderRemoveContainerBatch renders confirmation modal for removing multiple containers.
func RenderRemoveContainerBatch(items []monitor.ContainerItem) string {
	return RenderRemoveContainerBatchWithImpact(items, monitor.DependencySummary{})
}

// RenderRemoveContainerBatchWithImpact renders batch container removal confirmation with a dependency summary.
func RenderRemoveContainerBatchWithImpact(items []monitor.ContainerItem, impact monitor.DependencySummary) string {
	var s strings.Builder
	title := fmt.Sprintf("CONFIRM REMOVAL OF %d CONTAINERS", len(items))
	s.WriteString(theme.TitleStyle.Render(title) + "\n\n")

	var names []string
	const maxNames = 5
	for i, c := range items {
		if i >= maxNames {
			names = append(names, fmt.Sprintf("... (+%d more)", len(items)-maxNames))
			break
		}
		names = append(names, c.Name)
	}

	s.WriteString(fmt.Sprintf("  Selected: %s\n\n", theme.BoldStyle.Render(strings.Join(names, ", "))))
	appendDependencySummary(&s, impact)
	s.WriteString(fmt.Sprintf("  %s %s\n\n", theme.YellowStyle.Render("Warning:"), "All selected containers and their non-persisted state will be permanently deleted."))
	s.WriteString(fmt.Sprintf("  Are you sure you want to remove %d container(s)?\n\n", len(items)))
	s.WriteString(fmt.Sprintf("  %s %s (Remove All)    %s %s\n", theme.RedStyle.Render("[Y]"), "Confirm", theme.DimStyle.Render("[N / Esc]"), "Cancel"))
	return theme.BoxStyle.Render(s.String())
}

// RenderRemoveImage renders the Docker image deletion confirmation modal.
func RenderRemoveImage(imageName, imageID string, inUse bool) string {
	return RenderRemoveImageWithImpact(imageName, imageID, inUse, monitor.DependencySummary{})
}

// RenderRemoveImageWithImpact renders the Docker image deletion confirmation modal with a dependency summary.
func RenderRemoveImageWithImpact(imageName, imageID string, inUse bool, impact monitor.DependencySummary) string {
	var s strings.Builder
	s.WriteString(theme.TitleStyle.Render("CONFIRM IMAGE REMOVAL") + "\n\n")

	effectiveInUse := inUse || impact.RunningCount > 0 || impact.StoppedCount > 0 || impact.Protected
	if effectiveInUse {
		s.WriteString(fmt.Sprintf("  %s %s\n\n", theme.RedStyle.Render("Warning:"), "Warning: Image is currently in use by containers. Force removal (-f) will be applied."))
	} else {
		s.WriteString(fmt.Sprintf("  %s %s\n\n", theme.YellowStyle.Render("Warning:"), "The Docker image will be deleted (docker rmi)."))
	}

	appendDependencySummary(&s, impact)
	s.WriteString(fmt.Sprintf("  Are you sure you want to remove image %s?\n\n", theme.BoldStyle.Render(imageName)))
	s.WriteString(fmt.Sprintf("  %-18s %s\n", "ID:", imageID))
	s.WriteString(fmt.Sprintf("  %-18s %s\n\n", "Repository:", imageName))
	s.WriteString(fmt.Sprintf("  %s %s (Remove Image)    %s %s\n", theme.RedStyle.Render("[Y]"), "Confirm", theme.DimStyle.Render("[N / Esc]"), "Cancel"))
	return theme.BoxStyle.Render(s.String())
}

// RenderRemoveNetwork renders the Docker network deletion confirmation modal.
func RenderRemoveNetwork(networkName, networkID string, containersCount int) string {
	return RenderRemoveNetworkWithImpact(networkName, networkID, containersCount, monitor.DependencySummary{})
}

// RenderRemoveNetworkWithImpact renders the Docker network deletion confirmation modal with a dependency summary.
func RenderRemoveNetworkWithImpact(networkName, networkID string, containersCount int, impact monitor.DependencySummary) string {
	var s strings.Builder
	s.WriteString(theme.TitleStyle.Render("CONFIRM NETWORK REMOVAL") + "\n\n")

	effectiveCount := max(containersCount, impact.RunningCount+impact.StoppedCount)
	if effectiveCount > 0 {
		s.WriteString(fmt.Sprintf("  %s %s\n\n", theme.RedStyle.Render("Warning:"), fmt.Sprintf("Network is currently in use by %d container(s). Removal may fail until disconnected.", effectiveCount)))
	} else if impact.Protected {
		s.WriteString(fmt.Sprintf("  %s %s\n\n", theme.RedStyle.Render("Warning:"), "Built-in network is protected by the container engine and cannot normally be removed."))
	} else {
		s.WriteString(fmt.Sprintf("  %s %s\n\n", theme.YellowStyle.Render("Warning:"), "The Docker network configuration will be permanently removed (docker network rm)."))
	}

	appendDependencySummary(&s, impact)
	label := networkName
	if networkID != "" && networkID != networkName {
		label = fmt.Sprintf("%s (%s)", networkName, networkID)
	}
	s.WriteString(fmt.Sprintf("  Are you sure you want to remove network %s?\n\n", theme.BoldStyle.Render(label)))
	s.WriteString(fmt.Sprintf("  %s %s (Remove Network)    %s %s\n", theme.RedStyle.Render("[Y]"), "Confirm", theme.DimStyle.Render("[N / Esc]"), "Cancel"))
	return theme.BoxStyle.Render(s.String())
}

// RenderRemoveVolume renders the Docker volume deletion confirmation modal.
func RenderRemoveVolume(volumeName string, inUse bool) string {
	return RenderRemoveVolumeWithImpact(volumeName, inUse, monitor.DependencySummary{})
}

// RenderRemoveVolumeWithImpact renders the Docker volume deletion confirmation modal with a dependency summary.
func RenderRemoveVolumeWithImpact(volumeName string, inUse bool, impact monitor.DependencySummary) string {
	var s strings.Builder
	s.WriteString(theme.TitleStyle.Render("CONFIRM VOLUME REMOVAL") + "\n\n")

	effectiveInUse := inUse || impact.RunningCount > 0 || impact.StoppedCount > 0
	if effectiveInUse {
		s.WriteString(fmt.Sprintf("  %s %s\n\n", theme.RedStyle.Render("Warning:"), "Volume is currently referenced by container(s). Force removal (-f) will be applied."))
	} else {
		s.WriteString(fmt.Sprintf("  %s %s\n\n", theme.YellowStyle.Render("Warning:"), "The volume and all stored persistent data will be permanently deleted (docker volume rm)."))
	}

	appendDependencySummary(&s, impact)
	s.WriteString(fmt.Sprintf("  Are you sure you want to remove volume %s?\n\n", theme.BoldStyle.Render(volumeName)))
	s.WriteString(fmt.Sprintf("  %s %s (Remove Volume)    %s %s\n", theme.RedStyle.Render("[Y]"), "Confirm", theme.DimStyle.Render("[N / Esc]"), "Cancel"))
	return theme.BoxStyle.Render(s.String())
}

// RenderRemoveImageBatch renders confirmation modal for removing multiple Docker images.
func RenderRemoveImageBatch(items []monitor.DockerImage, anyInUse bool) string {
	return RenderRemoveImageBatchWithImpact(items, anyInUse, monitor.DependencySummary{})
}

// RenderRemoveImageBatchWithImpact renders batch image removal confirmation with a dependency summary.
func RenderRemoveImageBatchWithImpact(items []monitor.DockerImage, anyInUse bool, impact monitor.DependencySummary) string {
	var s strings.Builder
	title := fmt.Sprintf("CONFIRM REMOVAL OF %d IMAGES", len(items))
	s.WriteString(theme.TitleStyle.Render(title) + "\n\n")

	var names []string
	const maxNames = 5
	for i, img := range items {
		if i >= maxNames {
			names = append(names, fmt.Sprintf("... (+%d more)", len(items)-maxNames))
			break
		}
		repo := img.Repository
		if repo == "" || repo == "<none>" {
			repo = img.ID
		} else if img.Tag != "" && img.Tag != "<none>" {
			repo = fmt.Sprintf("%s:%s", repo, img.Tag)
		}
		names = append(names, repo)
	}

	s.WriteString(fmt.Sprintf("  Selected: %s\n\n", theme.BoldStyle.Render(strings.Join(names, ", "))))
	effectiveInUse := anyInUse || impact.RunningCount > 0 || impact.StoppedCount > 0 || impact.Protected
	if effectiveInUse {
		s.WriteString(fmt.Sprintf("  %s %s\n\n", theme.RedStyle.Render("Warning:"), "Some images are currently referenced by containers. Force removal (-f) will be applied."))
	} else {
		s.WriteString(fmt.Sprintf("  %s %s\n\n", theme.YellowStyle.Render("Warning:"), "All selected Docker images will be permanently deleted (docker rmi)."))
	}
	appendDependencySummary(&s, impact)
	s.WriteString(fmt.Sprintf("  Are you sure you want to remove %d image(s)?\n\n", len(items)))
	s.WriteString(fmt.Sprintf("  %s %s (Remove All)    %s %s\n", theme.RedStyle.Render("[Y]"), "Confirm", theme.DimStyle.Render("[N / Esc]"), "Cancel"))
	return theme.BoxStyle.Render(s.String())
}

// RenderRemoveNetworkBatch renders confirmation modal for removing multiple Docker networks.
func RenderRemoveNetworkBatch(items []monitor.DockerNetwork, totalContainers int) string {
	return RenderRemoveNetworkBatchWithImpact(items, totalContainers, monitor.DependencySummary{})
}

// RenderRemoveNetworkBatchWithImpact renders batch network removal confirmation with a dependency summary.
func RenderRemoveNetworkBatchWithImpact(items []monitor.DockerNetwork, totalContainers int, impact monitor.DependencySummary) string {
	var s strings.Builder
	title := fmt.Sprintf("CONFIRM REMOVAL OF %d NETWORKS", len(items))
	s.WriteString(theme.TitleStyle.Render(title) + "\n\n")

	var names []string
	const maxNames = 5
	for i, net := range items {
		if i >= maxNames {
			names = append(names, fmt.Sprintf("... (+%d more)", len(items)-maxNames))
			break
		}
		names = append(names, net.Name)
	}

	s.WriteString(fmt.Sprintf("  Selected: %s\n\n", theme.BoldStyle.Render(strings.Join(names, ", "))))
	effectiveCount := max(totalContainers, impact.RunningCount+impact.StoppedCount)
	if effectiveCount > 0 {
		s.WriteString(fmt.Sprintf("  %s %s\n\n", theme.RedStyle.Render("Warning:"), fmt.Sprintf("Selected networks are currently in use by %d container(s). Removal may fail until disconnected.", effectiveCount)))
	} else if impact.Protected {
		s.WriteString(fmt.Sprintf("  %s %s\n\n", theme.RedStyle.Render("Warning:"), "Selection includes built-in system network(s) protected by Docker/Podman."))
	} else {
		s.WriteString(fmt.Sprintf("  %s %s\n\n", theme.YellowStyle.Render("Warning:"), "All selected Docker networks will be permanently deleted (docker network rm)."))
	}
	appendDependencySummary(&s, impact)
	s.WriteString(fmt.Sprintf("  Are you sure you want to remove %d network(s)?\n\n", len(items)))
	s.WriteString(fmt.Sprintf("  %s %s (Remove All)    %s %s\n", theme.RedStyle.Render("[Y]"), "Confirm", theme.DimStyle.Render("[N / Esc]"), "Cancel"))
	return theme.BoxStyle.Render(s.String())
}

// RenderRemoveVolumeBatch renders confirmation modal for removing multiple Docker volumes.
func RenderRemoveVolumeBatch(items []monitor.DockerVolume, anyInUse bool) string {
	return RenderRemoveVolumeBatchWithImpact(items, anyInUse, monitor.DependencySummary{})
}

// RenderRemoveVolumeBatchWithImpact renders batch volume removal confirmation with a dependency summary.
func RenderRemoveVolumeBatchWithImpact(items []monitor.DockerVolume, anyInUse bool, impact monitor.DependencySummary) string {
	var s strings.Builder
	title := fmt.Sprintf("CONFIRM REMOVAL OF %d VOLUMES", len(items))
	s.WriteString(theme.TitleStyle.Render(title) + "\n\n")

	var names []string
	const maxNames = 5
	for i, vol := range items {
		if i >= maxNames {
			names = append(names, fmt.Sprintf("... (+%d more)", len(items)-maxNames))
			break
		}
		names = append(names, vol.Name)
	}

	s.WriteString(fmt.Sprintf("  Selected: %s\n\n", theme.BoldStyle.Render(strings.Join(names, ", "))))
	effectiveInUse := anyInUse || impact.RunningCount > 0 || impact.StoppedCount > 0
	if effectiveInUse {
		s.WriteString(fmt.Sprintf("  %s %s\n\n", theme.RedStyle.Render("Warning:"), "Some volumes are referenced by container(s). Force removal (-f) will be applied."))
	} else {
		s.WriteString(fmt.Sprintf("  %s %s\n\n", theme.YellowStyle.Render("Warning:"), "All selected volumes and stored persistent data will be permanently deleted (docker volume rm)."))
	}
	appendDependencySummary(&s, impact)
	s.WriteString(fmt.Sprintf("  Are you sure you want to remove %d volume(s)?\n\n", len(items)))
	s.WriteString(fmt.Sprintf("  %s %s (Remove All)    %s %s\n", theme.RedStyle.Render("[Y]"), "Confirm", theme.DimStyle.Render("[N / Esc]"), "Cancel"))
	return theme.BoxStyle.Render(s.String())
}
