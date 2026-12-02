package modals

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/AndreyJVM/container-ctl/internal/monitor"
	"github.com/AndreyJVM/container-ctl/internal/tui/components"
	"github.com/AndreyJVM/container-ctl/internal/tui/theme"
	"github.com/charmbracelet/lipgloss"
)

// Constants for inspect modal constraints.
const DefaultMaxVisibleInspect = 18

// BuildInspectLines converts container inspection data into formatted display lines.
func BuildInspectLines(d monitor.ContainerDetail) []string {
	var lines []string

	lines = append(lines, fmt.Sprintf("%s %s", theme.DimStyle.Render("ID:"), d.ID))
	lines = append(lines, fmt.Sprintf("%s %s", theme.DimStyle.Render("Image:"), theme.BoldStyle.Render(d.Image)))

	healthBadge := theme.DimStyle.Render("-")
	switch d.Health {
	case "healthy":
		healthBadge = theme.GreenStyle.Render("[healthy]")
	case "unhealthy":
		healthBadge = theme.RedStyle.Render("[unhealthy]")
	case "starting":
		healthBadge = theme.YellowStyle.Render("[starting]")
	}

	lines = append(lines, fmt.Sprintf("%s %s    %s %s",
		theme.DimStyle.Render("Status:"), theme.GreenStyle.Render(d.Status),
		theme.DimStyle.Render("Health:"), healthBadge,
	))

	if d.State == "running" {
		if d.CPUPerc > 0 || d.MemUsageMB > 0 {
			lines = append(lines, fmt.Sprintf("%s %.1f%%    %s %.1f MB (%.1f%%)",
				theme.DimStyle.Render("CPU:"), d.CPUPerc,
				theme.DimStyle.Render("Memory:"), d.MemUsageMB, d.MemPerc,
			))
		}
		if d.NetRxBytes > 0 || d.NetTxBytes > 0 || d.BlockReadBytes > 0 || d.BlockWriteBytes > 0 {
			lines = append(lines, fmt.Sprintf("%s %s / %s    %s %s / %s",
				theme.DimStyle.Render("Net I/O:"),
				monitor.FormatUintBytes(d.NetRxBytes),
				monitor.FormatUintBytes(d.NetTxBytes),
				theme.DimStyle.Render("Block I/O:"),
				monitor.FormatUintBytes(d.BlockReadBytes),
				monitor.FormatUintBytes(d.BlockWriteBytes),
			))
		}
	}

	restartVal := d.RestartPolicy
	if restartVal == "" {
		restartVal = "none"
	}
	restartDisplay := theme.CyanStyle.Render(restartVal)
	if d.RestartCount > 0 {
		restartDisplay += theme.DimStyle.Render(fmt.Sprintf(" (Restarts: %d)", d.RestartCount))
	}
	lines = append(lines, fmt.Sprintf("%s %s    %s %s",
		theme.DimStyle.Render("Created:"), d.Created,
		theme.DimStyle.Render("Restart Policy:"), restartDisplay,
	))
	if d.LimitsKnown {
		memLimitStr := "unlimited"
		if d.MemoryLimitBytes > 0 {
			memLimitStr = monitor.FormatBytes(d.MemoryLimitBytes)
		}
		cpuLimitStr := "unlimited"
		if d.NanoCPUs > 0 {
			cpuLimitStr = fmt.Sprintf("%.2f cores", float64(d.NanoCPUs)/1e9)
		} else if d.HasCPULimit {
			cpuLimitStr = "configured"
		}
		lines = append(lines, fmt.Sprintf("%s %s    %s %s",
			theme.DimStyle.Render("Memory Limit:"), memLimitStr,
			theme.DimStyle.Render("CPU Limit:"), cpuLimitStr,
		))
	}
	lines = append(lines, fmt.Sprintf("%s %s    %s %s",
		theme.DimStyle.Render("IP Address:"), theme.BoldStyle.Render(d.IP),
		theme.DimStyle.Render("Gateway:"), d.Gateway,
	))
	lines = append(lines, fmt.Sprintf("%s %s", theme.DimStyle.Render("Command:"), components.Truncate(components.MaskSensitiveText(d.Command), 60)))

	if findings := monitor.DiagnoseContainerDetail(d); len(findings) > 0 {
		lines = append(lines, "")
		lines = append(lines, theme.BoldStyle.Render("Diagnostics:")+" "+theme.DimStyle.Render(fmt.Sprintf("(%d)", len(findings))))
		for _, f := range findings {
			badge := formatInspectDiagnosticBadge(f.Severity)
			lines = append(lines, "  • "+formatInspectDiagnosticLine(badge, f))
		}
	}

	if len(d.Mounts) > 0 {
		lines = append(lines, "")
		lines = append(lines, theme.BoldStyle.Render("Mounts:"))
		for _, mnt := range d.Mounts {
			lines = append(lines, fmt.Sprintf("  • %s", components.MaskSensitiveText(mnt)))
		}
	}

	if len(d.Env) > 0 {
		lines = append(lines, "")
		lines = append(lines, theme.BoldStyle.Render("Environment:"))
		for _, e := range d.Env {
			lines = append(lines, fmt.Sprintf("  • %s", components.Truncate(MaskEnvVar(e), 76)))
		}
	}

	return lines
}

func formatInspectDiagnosticLine(badge string, f monitor.DiagnosticFinding) string {
	const maxContentRunes = 76
	if f.Hint == "" {
		return fmt.Sprintf("%s %s", badge, components.Truncate(f.Summary, maxContentRunes))
	}
	summaryRunes := len([]rune(f.Summary))
	if summaryRunes >= maxContentRunes-4 {
		return fmt.Sprintf("%s %s", badge, components.Truncate(f.Summary, maxContentRunes))
	}
	remaining := maxContentRunes - summaryRunes
	hintPart := components.Truncate(" — "+f.Hint, remaining)
	return fmt.Sprintf("%s %s%s", badge, f.Summary, theme.DimStyle.Render(hintPart))
}

func formatInspectDiagnosticBadge(sev monitor.DiagnosticSeverity) string {
	switch sev {
	case monitor.SeverityCritical:
		return theme.RedStyle.Render("[CRIT]")
	case monitor.SeverityWarning:
		return theme.YellowStyle.Render("[WARN]")
	default:
		return theme.CyanStyle.Render("[INFO]")
	}
}

// BuildNetworkInspectLines converts network data and inspect JSON into structured display lines.
func BuildNetworkInspectLines(net monitor.DockerNetwork, rawJSON string) []string {
	var lines []string

	lines = append(lines, fmt.Sprintf("%s %s    %s %s",
		theme.DimStyle.Render("ID:"), net.ID,
		theme.DimStyle.Render("Name:"), theme.BoldStyle.Render(net.Name),
	))

	createdStr := net.Created
	if createdStr == "" {
		createdStr = "-"
	}
	lines = append(lines, fmt.Sprintf("%s %s    %s %s    %s %s",
		theme.DimStyle.Render("Driver:"), theme.CyanStyle.Render(net.Driver),
		theme.DimStyle.Render("Scope:"), net.Scope,
		theme.DimStyle.Render("Created:"), createdStr,
	))

	// IPAM section
	lines = append(lines, "")
	lines = append(lines, theme.BoldStyle.Render("IPAM Configuration:"))
	subnetVal := net.Subnet
	if subnetVal == "" {
		subnetVal = "-"
	}
	gatewayVal := net.Gateway
	if gatewayVal == "" {
		gatewayVal = "-"
	}
	lines = append(lines, fmt.Sprintf("  %s %s    %s %s",
		theme.DimStyle.Render("Subnet:"), theme.GreenStyle.Render(subnetVal),
		theme.DimStyle.Render("Gateway:"), theme.GreenStyle.Render(gatewayVal),
	))
	ipRange := net.IPRange
	if ipRange == "" {
		ipRange = "-"
	}
	ipamDriver := net.IPAMDriver
	if ipamDriver == "" {
		ipamDriver = "default"
	}
	ipv6Status := theme.DimStyle.Render("disabled")
	if net.EnableIPv6 {
		ipv6Status = theme.GreenStyle.Render("enabled")
	}
	lines = append(lines, fmt.Sprintf("  %s %s    %s %s    %s %s",
		theme.DimStyle.Render("IP Range:"), ipRange,
		theme.DimStyle.Render("IPAM Driver:"), ipamDriver,
		theme.DimStyle.Render("IPv6:"), ipv6Status,
	))

	// Security & Flags
	lines = append(lines, "")
	lines = append(lines, theme.BoldStyle.Render("Flags & Security:"))
	var flags []string
	if net.Internal {
		flags = append(flags, theme.YellowStyle.Render("internal (isolated from host/internet)"))
	} else {
		flags = append(flags, theme.DimStyle.Render("external (access enabled)"))
	}
	if net.Attachable {
		flags = append(flags, theme.CyanStyle.Render("attachable"))
	}
	if net.Ingress {
		flags = append(flags, theme.CyanStyle.Render("ingress"))
	}
	lines = append(lines, fmt.Sprintf("  %s", strings.Join(flags, " • ")))

	// Connected Containers
	lines = append(lines, "")
	lines = append(lines, theme.BoldStyle.Render(fmt.Sprintf("Connected Containers (%d):", net.Containers)))
	if len(net.ContainerDetails) > 0 {
		for _, c := range net.ContainerDetails {
			ip := c.IPv4Address
			if ip == "" {
				ip = "-"
			}
			mac := c.MacAddress
			if mac == "" {
				mac = "-"
			}
			lines = append(lines, fmt.Sprintf("  • %s (ID: %s)", theme.BoldStyle.Render(c.Name), c.ID))
			lines = append(lines, fmt.Sprintf("    IPv4: %s   MAC: %s", theme.GreenStyle.Render(ip), theme.DimStyle.Render(mac)))
		}
	} else if len(net.ConnectedContainers) > 0 {
		for _, c := range net.ConnectedContainers {
			lines = append(lines, fmt.Sprintf("  • %s", c))
		}
	} else {
		lines = append(lines, "  "+theme.DimStyle.Render("○ No containers currently connected (network unused)"))
	}

	// Options
	if len(net.Options) > 0 {
		lines = append(lines, "")
		lines = append(lines, theme.BoldStyle.Render("Driver Options:"))
		for k, v := range net.Options {
			lines = append(lines, fmt.Sprintf("  • %s: %s", theme.DimStyle.Render(k), maskKeyValueDisplay(k, v)))
		}
	}

	// Labels
	if len(net.Labels) > 0 {
		lines = append(lines, "")
		lines = append(lines, theme.BoldStyle.Render("Labels:"))
		for k, v := range net.Labels {
			lines = append(lines, fmt.Sprintf("  • %s: %s", theme.DimStyle.Render(k), maskKeyValueDisplay(k, v)))
		}
	}

	// Raw JSON
	if trimmed := strings.TrimSpace(rawJSON); trimmed != "" {
		lines = append(lines, "")
		lines = append(lines, theme.BoldStyle.Render("── RAW DOCKER INSPECT JSON ──"))
		for _, l := range strings.Split(components.MaskJSON(trimmed), "\n") {
			lines = append(lines, l)
		}
	}

	return lines
}

// BuildVolumeInspectLines converts volume data and inspect JSON into structured display lines.
func BuildVolumeInspectLines(vol monitor.DockerVolume, rawJSON string) []string {
	var lines []string

	lines = append(lines, fmt.Sprintf("%s %s",
		theme.DimStyle.Render("Volume Name:"), theme.BoldStyle.Render(vol.Name),
	))

	createdStr := vol.Created
	if createdStr == "" {
		createdStr = "-"
	}
	lines = append(lines, fmt.Sprintf("%s %s    %s %s    %s %s",
		theme.DimStyle.Render("Driver:"), theme.CyanStyle.Render(vol.Driver),
		theme.DimStyle.Render("Scope:"), vol.Scope,
		theme.DimStyle.Render("Created:"), createdStr,
	))

	// Storage section
	lines = append(lines, "")
	lines = append(lines, theme.BoldStyle.Render("Storage & Mountpoint:"))
	lines = append(lines, fmt.Sprintf("  %s %s",
		theme.DimStyle.Render("Mountpoint (Host):"), theme.GreenStyle.Render(vol.Mountpoint),
	))
	sizeDisplay := "-"
	if vol.Size >= 0 {
		sizeDisplay = monitor.FormatBytes(vol.Size)
	}
	refsDisplay := "-"
	if vol.RefCount >= 0 {
		refsDisplay = fmt.Sprintf("%d", vol.RefCount)
	}
	statusDisplay := theme.DimStyle.Render("unknown")
	if vol.RefCount > 0 || len(vol.Containers) > 0 {
		statusDisplay = theme.GreenStyle.Render("in-use")
	} else if vol.RefCount == 0 {
		statusDisplay = theme.YellowStyle.Render("unused (reclaimable)")
	}
	lines = append(lines, fmt.Sprintf("  %s %s    %s %s    %s %s",
		theme.DimStyle.Render("Size:"), theme.BoldStyle.Render(sizeDisplay),
		theme.DimStyle.Render("References:"), refsDisplay,
		theme.DimStyle.Render("Status:"), statusDisplay,
	))

	// Containers Mounted
	lines = append(lines, "")
	lines = append(lines, theme.BoldStyle.Render("Mounted By Containers:"))
	if len(vol.ContainerMounts) > 0 {
		for _, m := range vol.ContainerMounts {
			lines = append(lines, fmt.Sprintf("  • %s", components.MaskSensitiveText(m)))
		}
	} else if len(vol.Containers) > 0 {
		for _, c := range vol.Containers {
			lines = append(lines, fmt.Sprintf("  • %s", c))
		}
	} else if vol.RefCount == 0 {
		lines = append(lines, "  "+theme.YellowStyle.Render("○ Not mounted by any container (reclaimable with prune)"))
	} else {
		lines = append(lines, "  "+theme.DimStyle.Render("○ No container mount metadata available"))
	}

	// Options
	if len(vol.Options) > 0 {
		lines = append(lines, "")
		lines = append(lines, theme.BoldStyle.Render("Driver Options:"))
		for k, v := range vol.Options {
			lines = append(lines, fmt.Sprintf("  • %s: %s", theme.DimStyle.Render(k), maskKeyValueDisplay(k, v)))
		}
	}

	// Labels
	if len(vol.Labels) > 0 {
		lines = append(lines, "")
		lines = append(lines, theme.BoldStyle.Render("Labels:"))
		for k, v := range vol.Labels {
			lines = append(lines, fmt.Sprintf("  • %s: %s", theme.DimStyle.Render(k), maskKeyValueDisplay(k, v)))
		}
	}

	// Raw JSON
	if trimmed := strings.TrimSpace(rawJSON); trimmed != "" {
		lines = append(lines, "")
		lines = append(lines, theme.BoldStyle.Render("── RAW DOCKER INSPECT JSON ──"))
		for _, l := range strings.Split(components.MaskJSON(trimmed), "\n") {
			lines = append(lines, l)
		}
	}

	return lines
}

// BuildLxcInspectLines formats Linux LXC container inspection details and masked CLI info output.
func BuildLxcInspectLines(c monitor.LxcContainer, rawInfo string) []string {
	var lines []string

	backend := c.Backend
	if backend == "" {
		backend = "lxc"
	}
	cType := c.Type
	if cType == "" {
		cType = "container"
	}
	lines = append(lines, fmt.Sprintf("%s %s    %s %s    %s %s",
		theme.DimStyle.Render("Name:"), theme.BoldStyle.Render(c.Name),
		theme.DimStyle.Render("Backend:"), theme.CyanStyle.Render(backend),
		theme.DimStyle.Render("Type:"), cType,
	))

	stateStyle := theme.DimStyle
	switch c.State {
	case "running":
		stateStyle = theme.GreenStyle
	case "frozen", "stopping", "starting":
		stateStyle = theme.YellowStyle
	case "error":
		stateStyle = theme.RedStyle
	}
	pidStr := "-"
	if c.PID > 0 {
		pidStr = fmt.Sprintf("%d", c.PID)
	}
	memStr := c.MemoryDisplay
	if memStr == "" {
		memStr = "-"
	}
	lines = append(lines, fmt.Sprintf("%s %s    %s %s    %s %s",
		theme.DimStyle.Render("State:"), stateStyle.Render(c.State),
		theme.DimStyle.Render("PID:"), pidStr,
		theme.DimStyle.Render("Memory:"), memStr,
	))

	if c.IPv4 != "" || c.IPv6 != "" {
		ipv4 := c.IPv4
		if ipv4 == "" {
			ipv4 = "-"
		}
		ipv6 := c.IPv6
		if ipv6 == "" {
			ipv6 = "-"
		}
		lines = append(lines, fmt.Sprintf("%s %s    %s %s",
			theme.DimStyle.Render("IPv4:"), theme.BoldStyle.Render(ipv4),
			theme.DimStyle.Render("IPv6:"), ipv6,
		))
	}
	if c.Image != "" || c.Architecture != "" {
		img := c.Image
		if img == "" {
			img = "-"
		}
		arch := c.Architecture
		if arch == "" {
			arch = "-"
		}
		lines = append(lines, fmt.Sprintf("%s %s    %s %s",
			theme.DimStyle.Render("Image:"), components.MaskSensitiveText(img),
			theme.DimStyle.Render("Arch:"), arch,
		))
	}
	if c.Autostart != "" || c.CreatedAt != "" {
		auto := c.Autostart
		if auto == "" {
			auto = "-"
		}
		created := c.CreatedAt
		if created == "" {
			created = "-"
		}
		lines = append(lines, fmt.Sprintf("%s %s    %s %s",
			theme.DimStyle.Render("Autostart:"), auto,
			theme.DimStyle.Render("Created:"), created,
		))
	}

	if trimmed := strings.TrimSpace(rawInfo); trimmed != "" {
		lines = append(lines, "")
		lines = append(lines, theme.BoldStyle.Render("── LXC INFO OUTPUT ──"))
		for _, l := range strings.Split(components.MaskSensitiveText(trimmed), "\n") {
			lines = append(lines, l)
		}
	}

	return lines
}

// RenderInspectLines renders an inspection modal with custom title and lines.
func RenderInspectLines(title string, lines []string, scrollOpts ...int) string {
	scroll := 0
	if len(scrollOpts) > 0 {
		scroll = scrollOpts[0]
	}
	return RenderInspectLinesWithSize(title, lines, scroll, 0, 0)
}

// RenderInspectLinesWithSize renders an inspection modal constrained to optional terminal width and height.
func RenderInspectLinesWithSize(title string, lines []string, scroll, width, height int) string {
	var s strings.Builder

	s.WriteString(theme.TitleStyle.Render(title) + "\n\n")

	maxVisible := CalculateVisibleRows(height, DefaultMaxVisibleInspect)
	maxLineWidth := 0
	if width > 0 {
		maxLineWidth = max(MinLogLineWidth, width-LogModalBorderMargin)
	}
	formatLine := func(l string) string {
		if maxLineWidth > 0 && lipgloss.Width(l) > maxLineWidth {
			return lipgloss.NewStyle().MaxWidth(maxLineWidth).Render(l)
		}
		return l
	}

	if len(lines) <= maxVisible {
		for _, l := range lines {
			s.WriteString("  " + formatLine(l) + "\n")
		}
		s.WriteString(fmt.Sprintf("\n  %s\n", theme.DimStyle.Render("[y] Copy ID  •  [s] Safe copy  •  [w] Export  •  [Esc / Q] Close")))
	} else {
		start, end := calculateLogRange(len(lines), scroll, maxVisible)
		for i := start; i < end; i++ {
			s.WriteString("  " + formatLine(lines[i]) + "\n")
		}
		s.WriteString(fmt.Sprintf("\n  %s\n", theme.DimStyle.Render(fmt.Sprintf("[Lines %d-%d of %d]  •  ↑/↓/PgUp/PgDn Scroll  •  [y] Copy ID  •  [s] Safe copy  •  [w] Export  •  [Esc / Q] Close", start+1, end, len(lines)))))
	}

	return theme.BoxStyle.Render(s.String())
}

// RenderInspect renders the detailed container inspection modal with optional scrolling.
func RenderInspect(d monitor.ContainerDetail, scrollOpts ...int) string {
	scroll := 0
	if len(scrollOpts) > 0 {
		scroll = scrollOpts[0]
	}
	return RenderInspectWithSize(d, scroll, 0, 0)
}

// RenderInspectWithSize renders the detailed container inspection modal constrained to optional terminal width and height.
func RenderInspectWithSize(d monitor.ContainerDetail, scroll, width, height int) string {
	title := fmt.Sprintf("CONTAINER INSPECTION: %s", theme.BoldStyle.Render(d.Name))
	lines := BuildInspectLines(d)
	return RenderInspectLinesWithSize(title, lines, scroll, width, height)
}

func maskKeyValueDisplay(key, val string) string {
	if components.IsSensitiveKey(key) {
		if val == "" {
			return ""
		}
		return "******"
	}
	return components.MaskSensitiveText(val)
}

// MaskEnvVar obscures values of sensitive environment variables containing passwords, secrets, keys, or tokens.
func MaskEnvVar(entry string) string {
	idx := strings.IndexByte(entry, '=')
	if idx == -1 {
		return entry
	}
	key := entry[:idx]
	val := entry[idx+1:]
	if components.IsSensitiveKey(key) {
		return key + "=******"
	}

	// Redact embedded credentials in URLs (e.g. postgres://user:password@host/db)
	if strings.Contains(val, "://") && strings.Contains(val, "@") {
		if u, err := url.Parse(val); err == nil && u.User != nil {
			return key + "=" + u.Redacted()
		}
	}

	// Check for embedded password fields in connection strings
	upperVal := strings.ToUpper(val)
	if strings.Contains(upperVal, "PASSWORD=") || strings.Contains(upperVal, "PWD=") {
		return key + "=******"
	}

	return key + "=" + components.MaskSensitiveText(val)
}
