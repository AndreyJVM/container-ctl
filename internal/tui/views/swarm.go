package views

import (
	"fmt"
	"strings"

	"github.com/AndreyJVM/container-ctl/internal/monitor"
	"github.com/AndreyJVM/container-ctl/internal/tui/components"
	"github.com/AndreyJVM/container-ctl/internal/tui/theme"
)

// SwarmContext contains data needed to render the Swarm Cluster tab.
type SwarmContext struct {
	Swarm        monitor.SwarmSummary
	CursorIdx    int
	FormatStatus func(isActive bool) string
	Width        int
	MaxRows      int
}

// RenderSwarm renders the Swarm Cluster tab.
func RenderSwarm(ctx SwarmContext) string {
	var s strings.Builder

	s.WriteString(theme.TitleStyle.Render("DOCKER SWARM CLUSTER") + "\n\n")

	swarmStatus := ctx.FormatStatus(ctx.Swarm.IsActive)
	if !ctx.Swarm.IsActive {
		s.WriteString(fmt.Sprintf("  Status: %s\n\n", swarmStatus))
		s.WriteString("  " + theme.DimStyle.Render("Host is not part of an active Swarm cluster.") + "\n")
		s.WriteString("  " + "To initialize a cluster, run: docker swarm init" + "\n")
		return s.String()
	}

	s.WriteString(fmt.Sprintf("  %s %s    %s %d    %s %d\n\n",
		theme.DimStyle.Render("Status:"), swarmStatus,
		theme.DimStyle.Render("Cluster nodes:"), ctx.Swarm.NodesCount,
		theme.DimStyle.Render("Managers:"), ctx.Swarm.ManagersCount,
	))

	contentWidth := max(ctx.Width-4, 88)

	if len(ctx.Swarm.Nodes) > 0 {
		s.WriteString(theme.BoldStyle.Render("  CLUSTER NODES:") + "\n")
		nodeHeader := fmt.Sprintf("  %-14s %-20s %-12s %-10s %-14s %-8s %-10s",
			"NODE ID", "HOSTNAME", "ROLE", "STATE", "AVAILABILITY", "TASKS", "LEADER",
		)
		s.WriteString(theme.DimStyle.Render(nodeHeader) + "\n")
		s.WriteString("  " + theme.DimStyle.Render(strings.Repeat("─", contentWidth)) + "\n")
		for _, n := range ctx.Swarm.Nodes {
			avail := n.Availability
			if avail == "" {
				avail = "active"
			}
			nodeID := padRightVisual(components.Truncate(n.ID, 14), 14)
			hostCol := padRightVisual(components.Truncate(n.Hostname, 18), 20)
			roleCol := padRightVisual(components.Truncate(n.Role, 12), 12)
			stateCol := padRightVisual(components.Truncate(n.State, 10), 10)
			availCol := padRightVisual(components.Truncate(avail, 14), 14)
			tasksCol := padRightVisual(fmt.Sprintf("%d", n.ActiveTasks), 8)
			leaderCol := padRightVisual("", 10)
			if n.IsLeader {
				leaderCol = theme.YellowStyle.Render(padRightVisual("[Leader]", 10))
			}
			s.WriteString(fmt.Sprintf("  %s %s %s %s %s %s %s\n",
				nodeID, theme.BoldStyle.Render(hostCol), roleCol, stateCol, availCol, tasksCol, leaderCol,
			))
		}
		s.WriteString("\n")
	}

	if len(ctx.Swarm.Services) > 0 {
		start, end := 0, len(ctx.Swarm.Services)
		svcTitle := theme.BoldStyle.Render("  SWARM SERVICES:")
		if ctx.MaxRows > 0 && len(ctx.Swarm.Services) > ctx.MaxRows {
			start, end = components.CalculateTableWindow(len(ctx.Swarm.Services), ctx.CursorIdx, ctx.MaxRows)
			if badge := components.FormatWindowBadge(start, end, len(ctx.Swarm.Services)); badge != "" {
				svcTitle += "   " + theme.CyanStyle.Render(badge)
			}
		}
		s.WriteString(svcTitle + "\n")

		svcHeader := fmt.Sprintf("  %-14s %-20s %-20s %-10s %-12s %s",
			"SERVICE ID", "NAME", "IMAGE", "MODE", "REPLICAS", "PORTS",
		)
		s.WriteString(theme.DimStyle.Render(svcHeader) + "\n")
		s.WriteString("  " + theme.DimStyle.Render(strings.Repeat("─", contentWidth)) + "\n")
		for i := start; i < end; i++ {
			svc := ctx.Swarm.Services[i]
			prefix := "  "
			if i == ctx.CursorIdx {
				prefix = theme.GreenStyle.Render("► ")
			}

			idCol := padRightVisual(components.Truncate(svc.ID, 14), 14)
			nameCol := padRightVisual(components.Truncate(svc.Name, 18), 20)
			imageCol := padRightVisual(components.Truncate(svc.Image, 18), 20)
			modeCol := padRightVisual(components.Truncate(svc.Mode, 10), 10)
			repCol := padRightVisual(components.Truncate(svc.Replicas, 12), 12)

			if i == ctx.CursorIdx {
				plainRow := fmt.Sprintf("%s %s %s %s %s %s",
					idCol, nameCol, imageCol, modeCol, repCol, svc.Ports,
				)
				s.WriteString(fmt.Sprintf("%s%s\n", prefix, theme.SelectedRowStyle.Render(plainRow)))
				continue
			}

			repStyled := repCol
			if svc.Mode == "replicated" && svc.TargetReplicas > 0 {
				if svc.RunningReplicas == 0 {
					repStyled = theme.RedStyle.Render(repCol)
				} else if svc.RunningReplicas < svc.TargetReplicas {
					repStyled = theme.YellowStyle.Render(repCol)
				} else {
					repStyled = theme.GreenStyle.Render(repCol)
				}
			}

			row := fmt.Sprintf("%s %s %s %s %s %s",
				idCol, theme.BoldStyle.Render(nameCol), imageCol, modeCol, repStyled, svc.Ports,
			)
			s.WriteString(fmt.Sprintf("%s%s\n", prefix, row))
		}

		if start > 0 || end < len(ctx.Swarm.Services) {
			var hints []string
			if start > 0 {
				hints = append(hints, fmt.Sprintf("▲ %d more above", start))
			}
			if end < len(ctx.Swarm.Services) {
				hints = append(hints, fmt.Sprintf("▼ %d more below", len(ctx.Swarm.Services)-end))
			}
			s.WriteString("  " + theme.DimStyle.Render(strings.Join(hints, "  │  ")) + "\n")
		}
	}

	return s.String()
}
