package monitor

import (
	"fmt"
	"strings"
	"testing"
)

func TestIsProtectedNetwork(t *testing.T) {
	t.Parallel()

	protected := []string{
		"bridge",
		"host",
		"none",
		"ingress",
		"docker_gwbridge",
		"podman",
		"podman-default-kube-network",
		" Bridge ",
	}
	for _, name := range protected {
		if !IsProtectedNetwork(name) {
			t.Errorf("expected %q to be protected", name)
		}
	}

	unprotected := []string{"", "app-net", "my-bridge", "frontend"}
	for _, name := range unprotected {
		if IsProtectedNetwork(name) {
			t.Errorf("expected %q not to be protected", name)
		}
	}
}

func TestAnalyzeContainerImpact(t *testing.T) {
	t.Parallel()

	t.Run("empty target returns low risk", func(t *testing.T) {
		summary := AnalyzeContainerBatchImpact(nil, ResourceSnapshot{}, "remove")
		if summary.Risk != RiskLow || len(summary.Notes) != 0 || summary.FormatInline() != "" {
			t.Fatalf("expected empty low-risk summary, got %+v", summary)
		}
	})

	t.Run("running compose and swarm container with shared network and volume", func(t *testing.T) {
		snap := ResourceSnapshot{
			Containers: []ContainerItem{
				{
					ID:             "c1",
					Name:           "api-1",
					Image:          "api:v1",
					State:          "running",
					ComposeProject: "core-stack",
					NetworkName:    "app-net",
					Mounts:         []string{"app-data:/data"},
					Labels: map[string]string{
						"com.docker.swarm.service.name": "api-svc",
					},
				},
				{
					ID:             "c2",
					Name:           "worker-1",
					Image:          "worker:v1",
					State:          "running",
					ComposeProject: "core-stack",
					NetworkName:    "app-net",
				},
			},
			Networks: []DockerNetwork{
				{
					Name: "app-net",
					ContainerDetails: []NetworkContainerInfo{
						{ID: "c1", Name: "api-1"},
						{ID: "c2", Name: "worker-1"},
					},
				},
			},
			Volumes: []DockerVolume{
				{
					Name:       "app-data",
					Containers: []string{"api-1", "worker-1"},
				},
			},
		}

		summary := AnalyzeContainerImpact(snap.Containers[0], snap, "remove")
		if summary.Risk != RiskHigh || !summary.Protected {
			t.Fatalf("expected high risk & protected swarm summary, got %+v", summary)
		}
		if summary.RunningCount != 1 {
			t.Errorf("expected RunningCount=1, got %d", summary.RunningCount)
		}

		joined := strings.Join(summary.Notes, "\n")
		for _, want := range []string{
			"will be force-stopped before removal",
			"Swarm-managed (api-svc)",
			"Compose stack: core-stack (1 peer container(s): worker-1)",
			"Linked networks: app-net (shared with worker-1)",
			"Named volumes (app-data; shared with worker-1) remain intact",
		} {
			if !strings.Contains(joined, want) {
				t.Errorf("expected note %q in:\n%s", want, joined)
			}
		}

		inline := summary.FormatInline()
		for _, want := range []string{"swarm: api-svc", "stack: core-stack", "1 net(s)", "1 vol(s)"} {
			if !strings.Contains(inline, want) {
				t.Errorf("expected %q in inline summary %q", want, inline)
			}
		}

		// Adding shared image produces a 6th note, triggering MaxDependencySummaryLines capping.
		snap.Containers[1].Image = "api:v1"
		capped := AnalyzeContainerImpact(snap.Containers[0], snap, "remove")
		if len(capped.Notes) != MaxDependencySummaryLines || !strings.Contains(capped.Notes[len(capped.Notes)-1], "(+2 more impact note(s))") {
			t.Errorf("expected capped summary lines (%d) with overflow marker, got: %+v", MaxDependencySummaryLines, capped.Notes)
		}
	})

	t.Run("stopped container with mounts only and shared image", func(t *testing.T) {
		snap := ResourceSnapshot{
			Containers: []ContainerItem{
				{ID: "c1", Name: "job-old", Image: "alpine:3.20", State: "exited", Mounts: []string{"/tmp/in:/in"}},
				{ID: "c2", Name: "job-active", Image: "alpine:3.20", State: "running"},
			},
		}
		summary := AnalyzeContainerImpact(snap.Containers[0], snap, "remove")
		if summary.Risk != RiskLow || summary.StoppedCount != 1 {
			t.Fatalf("expected low risk with 1 stopped, got %+v", summary)
		}
		joined := strings.Join(summary.Notes, "\n")
		if !strings.Contains(joined, "Container mounts (1)") || !strings.Contains(joined, "Image alpine:3.20 remains in use by 1 other container(s)") {
			t.Errorf("unexpected notes: %s", joined)
		}
	})

	t.Run("truncates large peer lists cleanly", func(t *testing.T) {
		containers := []ContainerItem{
			{ID: "c0", Name: "gateway", State: "running", ComposeProject: "big", NetworkName: "mesh"},
		}
		var netDetails []NetworkContainerInfo
		netDetails = append(netDetails, NetworkContainerInfo{ID: "c0", Name: "gateway"})
		for i := 1; i <= 7; i++ {
			id := fmt.Sprintf("c%d", i)
			name := fmt.Sprintf("svc-%02d", i)
			containers = append(containers, ContainerItem{
				ID: id, Name: name, State: "running", ComposeProject: "big", NetworkName: "mesh",
			})
			netDetails = append(netDetails, NetworkContainerInfo{ID: id, Name: name})
		}
		snap := ResourceSnapshot{
			Containers: containers,
			Networks:   []DockerNetwork{{Name: "mesh", ContainerDetails: netDetails}},
		}
		summary := AnalyzeContainerImpact(containers[0], snap, "stop")
		joined := strings.Join(summary.Notes, "\n")
		if !strings.Contains(joined, "(+3 more)") {
			t.Errorf("expected bounded list truncation (+3 more), got:\n%s", joined)
		}
	})
}

func TestAnalyzeComposeDownImpact(t *testing.T) {
	t.Parallel()

	if empty := AnalyzeComposeDownImpact("  ", ResourceSnapshot{}); empty.Risk != RiskLow || len(empty.Notes) != 0 {
		t.Fatalf("expected empty summary for blank project, got %+v", empty)
	}

	snap := ResourceSnapshot{
		Containers: []ContainerItem{
			{ID: "c1", Name: "stack_web_1", ComposeProject: "webstack", ComposeService: "web", State: "running"},
			{ID: "c2", Name: "stack_migrate_1", ComposeProject: "webstack", ComposeService: "migrate", State: "exited"},
			{ID: "c3", Name: "other_app_1", ComposeProject: "other", ComposeService: "app", State: "running"},
		},
		Networks: []DockerNetwork{
			{Name: "webstack_default", ComposeProject: "webstack"},
			{Name: "bridge", ComposeProject: "webstack"},
		},
		Volumes: []DockerVolume{
			{Name: "webstack_pgdata", ComposeProject: "webstack"},
		},
	}

	summary := AnalyzeComposeDownImpact("webstack", snap)
	if summary.Risk != RiskHigh || summary.RunningCount != 1 || summary.StoppedCount != 1 {
		t.Fatalf("unexpected compose down summary: %+v", summary)
	}
	joined := strings.Join(summary.Notes, "\n")
	for _, want := range []string{
		"Running services (1): web",
		"Stopped services (1): migrate",
		"Project networks (1): webstack_default",
		"Project volumes (1): webstack_pgdata",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("expected %q in:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "bridge") {
		t.Errorf("built-in network bridge should not be listed as removable project network: %s", joined)
	}
	if summary.FormatInline() != "1 running, 1 net(s), 1 vol(s)" {
		t.Errorf("unexpected compose inline summary: %q", summary.FormatInline())
	}

	none := AnalyzeComposeDownImpact("missing", snap)
	if none.Risk != RiskMedium || len(none.Notes) != 1 || !strings.Contains(none.Notes[0], "No active containers") {
		t.Errorf("unexpected fallback for unknown stack: %+v", none)
	}
}

func TestAnalyzeImageRemoval(t *testing.T) {
	t.Parallel()

	t.Run("running container and swarm pinning and short ID prefix", func(t *testing.T) {
		img := DockerImage{
			ID:         "1234567890ab",
			FullID:     "sha256:1234567890abcdef1234567890abcdef1234567890abcdef1234567890abcdef",
			Repository: "ghcr.io/org/api",
			Tag:        "1.2.3",
			AllTags:    []string{"ghcr.io/org/api:1.2.3", "ghcr.io/org/api:latest"},
			Containers: 3,
		}
		snap := ResourceSnapshot{
			Containers: []ContainerItem{
				{ID: "c1", Name: "api-live", Image: "sha256:1234567890abcdef9999", State: "running"},
				{ID: "c2", Name: "api-old", Image: "ghcr.io/org/api:latest", State: "exited"},
			},
			Swarm: SwarmSummary{
				Services: []SwarmService{
					{ID: "s1", Name: "prod-api", Image: "ghcr.io/org/api:1.2.3@sha256:deadbeef"},
				},
			},
		}

		summary := AnalyzeImageRemoval(img, snap)
		if summary.Risk != RiskHigh || !summary.Protected || summary.RunningCount != 1 || summary.StoppedCount != 1 {
			t.Fatalf("unexpected image summary: %+v", summary)
		}
		joined := strings.Join(summary.Notes, "\n")
		for _, want := range []string{
			"Running containers (1): api-live",
			"Stopped containers (1): api-old",
			"Daemon reports 1 additional referencing container(s)",
			"Referenced by Swarm service(s): prod-api",
			"Multiple tags (2)",
		} {
			if !strings.Contains(joined, want) {
				t.Errorf("expected %q in:\n%s", want, joined)
			}
		}
	})

	t.Run("unreferenced image reports reclaimable size", func(t *testing.T) {
		img := DockerImage{
			ID:         "img-unused",
			Repository: "busybox",
			Tag:        "latest",
			Size:       5 * 1024 * 1024,
		}
		summary := AnalyzeImageRemoval(img, ResourceSnapshot{})
		if summary.Risk != RiskLow {
			t.Fatalf("expected low risk, got %+v", summary)
		}
		if len(summary.Notes) == 0 || !strings.Contains(summary.Notes[0], "Unreferenced") || !strings.Contains(summary.Notes[0], "reclaims ~") {
			t.Errorf("expected safe-to-remove + reclaimable note, got %+v", summary.Notes)
		}
	})
}

func TestAnalyzeNetworkRemoval(t *testing.T) {
	t.Parallel()

	t.Run("built-in network flagged protected", func(t *testing.T) {
		summary := AnalyzeNetworkRemoval(DockerNetwork{ID: "n0", Name: "podman"}, ResourceSnapshot{})
		if !summary.Protected || summary.Risk != RiskHigh {
			t.Fatalf("expected protected high risk, got %+v", summary)
		}
		if len(summary.Notes) == 0 || !strings.Contains(summary.Notes[0], "Built-in system network") {
			t.Errorf("expected built-in warning, got %+v", summary.Notes)
		}
	})

	t.Run("attached running and stopped containers plus daemon fallback", func(t *testing.T) {
		net := DockerNetwork{
			ID:             "n1",
			Name:           "app-net",
			ComposeProject: "app",
			Scope:          "swarm",
			Containers:     4,
			ContainerDetails: []NetworkContainerInfo{
				{ID: "c1", Name: "web"},
			},
			ConnectedContainers: []string{"worker (172.18.0.3)", "ghost-ep (172.18.0.4)"},
		}
		snap := ResourceSnapshot{
			Containers: []ContainerItem{
				{ID: "c1", Name: "web", State: "running"},
				{ID: "c2", Name: "worker", State: "exited"},
			},
		}

		summary := AnalyzeNetworkRemoval(net, snap)
		if summary.Risk != RiskHigh || summary.RunningCount != 1 || summary.StoppedCount != 1 {
			t.Fatalf("unexpected network summary: %+v", summary)
		}
		joined := strings.Join(summary.Notes, "\n")
		for _, want := range []string{
			"Attached running containers (1): web",
			"Attached stopped containers (1): worker",
			"Attached endpoints (1): ghost-ep",
			"Compose stack network: app",
		} {
			if !strings.Contains(joined, want) {
				t.Errorf("expected %q in:\n%s", want, joined)
			}
		}
	})

	t.Run("unattached custom network", func(t *testing.T) {
		summary := AnalyzeNetworkRemoval(DockerNetwork{ID: "n2", Name: "custom-unused"}, ResourceSnapshot{})
		if summary.Risk != RiskLow || summary.Protected {
			t.Fatalf("expected low risk unprotected, got %+v", summary)
		}
		if len(summary.Notes) == 0 || !strings.Contains(summary.Notes[0], "No attached containers") {
			t.Errorf("expected safe note, got %+v", summary.Notes)
		}
	})
}

func TestAnalyzeVolumeRemoval(t *testing.T) {
	t.Parallel()

	t.Run("mounted by running and stopped containers", func(t *testing.T) {
		vol := DockerVolume{
			Name:            "pgdata",
			ComposeProject:  "dbstack",
			Containers:      []string{"db"},
			ContainerMounts: []string{"pg-backup:/backup (ro)"},
			RefCount:        2,
			Size:            256 * 1024 * 1024,
		}
		snap := ResourceSnapshot{
			Containers: []ContainerItem{
				{ID: "c1", Name: "db", State: "running"},
				{ID: "c2", Name: "pg-backup", State: "exited"},
			},
		}
		summary := AnalyzeVolumeRemoval(vol, snap)
		if summary.Risk != RiskHigh || summary.RunningCount != 1 || summary.StoppedCount != 1 {
			t.Fatalf("unexpected volume summary: %+v", summary)
		}
		joined := strings.Join(summary.Notes, "\n")
		for _, want := range []string{
			"Mounted by running container(s) (1): db",
			"Referenced by stopped container(s) (1): pg-backup",
			"Compose stack volume: dbstack",
			"Data at risk:",
		} {
			if !strings.Contains(joined, want) {
				t.Errorf("expected %q in:\n%s", want, joined)
			}
		}
	})

	t.Run("unused volume and unknown refcount fallback", func(t *testing.T) {
		unused := AnalyzeVolumeRemoval(DockerVolume{Name: "scratch", RefCount: 0, Size: 1024 * 1024}, ResourceSnapshot{})
		if unused.Risk != RiskMedium || !strings.Contains(strings.Join(unused.Notes, "\n"), "Unused volume (0 container references)") {
			t.Errorf("unexpected unused volume summary: %+v", unused)
		}

		unknown := AnalyzeVolumeRemoval(DockerVolume{Name: "mystery", RefCount: -1}, ResourceSnapshot{})
		if !strings.Contains(strings.Join(unknown.Notes, "\n"), "Reference count unavailable") {
			t.Errorf("unexpected unknown refcount summary: %+v", unknown)
		}
	})
}

func TestAnalyzePruneImpact(t *testing.T) {
	t.Parallel()

	snap := ResourceSnapshot{
		Containers: []ContainerItem{
			{ID: "c1", Name: "live-web", Image: "nginx:1.27", State: "running"},
			{ID: "c2", Name: "old-job", Image: "alpine:3.19", State: "exited", ComposeProject: "batch"},
		},
		Images: []DockerImage{
			// Simulate CLI fallback where InUse is false even though c1 uses nginx:1.27
			{ID: "img1", Repository: "nginx", Tag: "1.27", InUse: false, Size: 50 * 1024 * 1024},
			{ID: "img2", Repository: "<none>", Tag: "<none>", Dangling: true, Size: 10 * 1024 * 1024},
			{ID: "img3", Repository: "ubuntu", Tag: "24.04", Dangling: false, Size: 70 * 1024 * 1024},
		},
		Networks: []DockerNetwork{
			{ID: "n0", Name: "bridge", Containers: 0},
			{ID: "n1", Name: "orphan-net", Containers: 0},
		},
		Volumes: []DockerVolume{
			{Name: "live-vol", RefCount: 1, Size: 100 * 1024 * 1024},
			{Name: "orphan-vol", RefCount: 0, ComposeProject: "batch", Size: 20 * 1024 * 1024},
		},
	}
	usage := DockerDiskUsage{
		Containers: DockerDiskItem{TotalCount: 2, ActiveCount: 1, Reclaimable: 15 * 1024 * 1024},
		Images:     DockerDiskItem{TotalCount: 3, ActiveCount: 1, Reclaimable: 80 * 1024 * 1024},
		Volumes:    DockerDiskItem{TotalCount: 2, ActiveCount: 1, Reclaimable: 20 * 1024 * 1024},
		TotalRecl:  115 * 1024 * 1024,
	}

	step1 := AnalyzePruneImpact(1, usage, snap)
	if step1.Risk != RiskMedium || !strings.Contains(strings.Join(step1.Notes, "\n"), "Stopped containers to remove (1): old-job") {
		t.Errorf("unexpected step 1 summary: %+v", step1)
	}
	if !strings.Contains(strings.Join(step1.Notes, "\n"), "Protected: 1 running container(s)") {
		t.Errorf("expected protected container note in step 1: %+v", step1.Notes)
	}

	step2 := AnalyzePruneImpact(2, usage, snap)
	joined2 := strings.Join(step2.Notes, "\n")
	if !strings.Contains(joined2, "Dangling images (1): img2") || !strings.Contains(joined2, "Other unreferenced images (1): ubuntu:24.04") {
		t.Errorf("unexpected step 2 notes: %s", joined2)
	}
	if strings.Contains(joined2, "nginx:1.27") {
		t.Errorf("in-use image nginx:1.27 must not be marked unused in CLI mode: %s", joined2)
	}
	if !strings.Contains(joined2, "Protected: 1 in-use image(s)") {
		t.Errorf("expected protected in-use image note in step 2: %s", joined2)
	}

	step3 := AnalyzePruneImpact(3, usage, snap)
	joined3 := strings.Join(step3.Notes, "\n")
	if step3.Risk != RiskHigh || !strings.Contains(joined3, "Unused volumes to delete (1): orphan-vol") || !strings.Contains(joined3, "Protected: 1 referenced volume(s)") {
		t.Errorf("unexpected step 3 summary: %+v", step3)
	}

	step4 := AnalyzePruneImpact(4, usage, snap)
	joined4 := strings.Join(step4.Notes, "\n")
	if step4.Risk != RiskHigh || !strings.Contains(joined4, "1 stopped container(s), 2 unused image(s), 1 unused volume(s)") {
		t.Errorf("unexpected step 4 summary: %+v", step4)
	}
	if !strings.Contains(joined4, "Unused custom networks (CLI fallback): 1 (orphan-net)") {
		t.Errorf("expected custom unused network in step 4: %s", joined4)
	}

	if invalid := AnalyzePruneImpact(99, usage, snap); invalid.Risk != RiskLow || len(invalid.Notes) != 0 {
		t.Errorf("expected empty low-risk summary for invalid option, got %+v", invalid)
	}
}

func TestDependencies_UsageFallbacksAndEmptyBatches(t *testing.T) {
	t.Parallel()

	// Empty batches return low-risk empty summaries
	if s := AnalyzeImageBatchRemoval(nil, ResourceSnapshot{}); s.Risk != RiskLow || len(s.Notes) != 0 {
		t.Errorf("expected empty image batch summary, got %+v", s)
	}
	if s := AnalyzeNetworkBatchRemoval(nil, ResourceSnapshot{}); s.Risk != RiskLow || len(s.Notes) != 0 {
		t.Errorf("expected empty network batch summary, got %+v", s)
	}
	if s := AnalyzeVolumeBatchRemoval(nil, ResourceSnapshot{}); s.Risk != RiskLow || len(s.Notes) != 0 {
		t.Errorf("expected empty volume batch summary, got %+v", s)
	}

	// Usage-only fallbacks when snapshot lists are empty
	usageOnly := DockerDiskUsage{
		Containers: DockerDiskItem{TotalCount: 4, ActiveCount: 1, Reclaimable: 0},
		Images:     DockerDiskItem{TotalCount: 5, ActiveCount: 2, Reclaimable: 0},
		Volumes:    DockerDiskItem{TotalCount: 3, ActiveCount: 1, Reclaimable: 0},
		BuildCache: DockerDiskItem{Reclaimable: 4096},
	}

	p1 := AnalyzePruneImpact(1, usageOnly, ResourceSnapshot{})
	if p1.StoppedCount != 3 || !strings.Contains(strings.Join(p1.Notes, "\n"), "Stopped containers to remove: 3") {
		t.Errorf("expected usage-only stopped count=3, got %+v", p1)
	}

	p2 := AnalyzePruneImpact(2, usageOnly, ResourceSnapshot{})
	if p2.Risk != RiskMedium || !strings.Contains(strings.Join(p2.Notes, "\n"), "Unused images reported by disk usage: 3") {
		t.Errorf("expected usage-only unused images=3, got %+v", p2)
	}

	p3 := AnalyzePruneImpact(3, usageOnly, ResourceSnapshot{})
	joined3 := strings.Join(p3.Notes, "\n")
	if p3.Risk != RiskHigh || !strings.Contains(joined3, "Unused volumes to delete: 2") || !strings.Contains(joined3, "cannot be recovered") {
		t.Errorf("expected usage-only unused volumes=2 and warning fallback, got %+v", p3)
	}

	p4 := AnalyzePruneImpact(4, usageOnly, ResourceSnapshot{})
	joined4 := strings.Join(p4.Notes, "\n")
	if !strings.Contains(joined4, "3 stopped container(s), 3 unused image(s), 2 unused volume(s)") || !strings.Contains(joined4, "4.0 KB") {
		t.Errorf("expected usage-only prune-all counts and build cache size, got %+v", p4)
	}

	// Zero disk usage / empty snapshot paths
	empty1 := AnalyzePruneImpact(1, DockerDiskUsage{}, ResourceSnapshot{})
	if empty1.Risk != RiskLow || !strings.Contains(strings.Join(empty1.Notes, "\n"), "No stopped containers detected") {
		t.Errorf("expected clean empty prune-containers summary, got %+v", empty1)
	}
	empty2 := AnalyzePruneImpact(2, DockerDiskUsage{}, ResourceSnapshot{})
	if empty2.Risk != RiskLow || !strings.Contains(strings.Join(empty2.Notes, "\n"), "No dangling or unused images detected") {
		t.Errorf("expected clean empty prune-images summary, got %+v", empty2)
	}
	empty3 := AnalyzePruneImpact(3, DockerDiskUsage{}, ResourceSnapshot{})
	if empty3.Risk != RiskLow || !strings.Contains(strings.Join(empty3.Notes, "\n"), "No unused volumes detected") {
		t.Errorf("expected clean empty prune-volumes summary, got %+v", empty3)
	}
}

func TestDependencies_HelpersAndMatchingEdgeCases(t *testing.T) {
	t.Parallel()

	// networkHasContainer via ConnectedContainers with IP suffix & volumeHasContainer via ContainerMounts/c.Mounts
	c := ContainerItem{
		ID:     "c1",
		Name:   "worker",
		Image:  "repo/app",
		State:  "running",
		Mounts: []string{"vol-by-mount:/data"},
	}
	net := DockerNetwork{
		Name:                "custom-net",
		ConnectedContainers: []string{"worker (172.20.0.5)"},
	}
	vol := DockerVolume{
		Name:            "vol-by-mount",
		ContainerMounts: []string{"worker:/data (rw)"},
	}
	snap := ResourceSnapshot{
		Containers: []ContainerItem{c},
		Networks:   []DockerNetwork{net},
		Volumes:    []DockerVolume{vol},
	}
	impact := AnalyzeContainerImpact(c, snap, "stop")
	joined := strings.Join(impact.Notes, "\n")
	if !strings.Contains(joined, "Linked networks: custom-net") || !strings.Contains(joined, "Named volumes (vol-by-mount)") {
		t.Errorf("expected matched network and volume in container impact, got:\n%s", joined)
	}

	// serviceUsesImage empty image & formatBoundedList fallback
	if serviceUsesImage(SwarmService{}, DockerImage{ID: "img1"}) {
		t.Errorf("expected false for empty service image")
	}
	if got := formatBoundedList(nil, 2); got != "" {
		t.Errorf("expected empty string for empty bounded list, got %q", got)
	}
	if got := formatBoundedList([]string{"a", "b", "c", "d", "e"}, 0); !strings.Contains(got, "(+1 more)") {
		t.Errorf("expected default MaxDependencyListItems cap when limit<=0, got %q", got)
	}
	if got := imageDisplayName(DockerImage{ID: "sha-short", Repository: "busybox", Tag: "<none>"}); got != "busybox" {
		t.Errorf("expected repo without <none> tag, got %q", got)
	}
}
