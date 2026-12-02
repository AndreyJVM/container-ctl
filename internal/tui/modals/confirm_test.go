package modals

import (
	"strings"
	"testing"

	"github.com/AndreyJVM/container-ctl/internal/monitor"
)

func TestRenderComposeDown(t *testing.T) {
	view := RenderComposeDown("my-stack")
	if !strings.Contains(view, "my-stack") || !strings.Contains(view, "CONFIRM DOCKER COMPOSE DOWN") {
		t.Errorf("expected project name and title in compose down modal, got: %s", view)
	}
}

func TestRenderRemoveContainer(t *testing.T) {
	view := RenderRemoveContainer("my-db", "c98765")
	if !strings.Contains(view, "my-db") || !strings.Contains(view, "c98765") || !strings.Contains(view, "CONFIRM CONTAINER REMOVAL") {
		t.Errorf("expected container name, id and title in remove modal, got: %s", view)
	}
}

func TestRenderRemoveImage(t *testing.T) {
	// Normal unused image
	view := RenderRemoveImage("nginx:alpine", "img12345", false)
	if !strings.Contains(view, "nginx:alpine") || !strings.Contains(view, "img12345") || !strings.Contains(view, "CONFIRM IMAGE REMOVAL") {
		t.Errorf("expected image name, id and title in remove image modal, got: %s", view)
	}

	// In use image with warning
	viewInUse := RenderRemoveImage("redis:latest", "img67890", true)
	if !strings.Contains(viewInUse, "Warning: Image is currently in use by containers") {
		t.Errorf("expected in-use warning in modal, got: %s", viewInUse)
	}
	if strings.Contains(viewInUse, "Warning: Warning:") {
		t.Errorf("unexpected duplicate Warning prefix in modal, got: %s", viewInUse)
	}
}

func TestRenderRemoveNetwork(t *testing.T) {
	// Unused network
	view := RenderRemoveNetwork("frontend", "net12345", 0)
	if !strings.Contains(view, "CONFIRM NETWORK REMOVAL") || !strings.Contains(view, "frontend (net12345)") {
		t.Errorf("expected network name, id and title, got: %s", view)
	}
	if !strings.Contains(view, "docker network rm") {
		t.Errorf("expected docker network rm warning, got: %s", view)
	}

	// In use network with container count warning
	viewInUse := RenderRemoveNetwork("backend", "net67890", 3)
	if !strings.Contains(viewInUse, "currently in use by 3 container(s)") {
		t.Errorf("expected in-use warning with count 3, got: %s", viewInUse)
	}
}

func TestRenderRemoveVolume(t *testing.T) {
	// Unused volume
	view := RenderRemoveVolume("pg_data", false)
	if !strings.Contains(view, "CONFIRM VOLUME REMOVAL") || !strings.Contains(view, "pg_data") {
		t.Errorf("expected volume name and title, got: %s", view)
	}
	if !strings.Contains(view, "persistent data will be permanently deleted") {
		t.Errorf("expected permanent deletion warning, got: %s", view)
	}

	// In use volume with force removal warning
	viewInUse := RenderRemoveVolume("app_data", true)
	if !strings.Contains(viewInUse, "Force removal (-f) will be applied") {
		t.Errorf("expected force removal warning, got: %s", viewInUse)
	}
}

func TestRenderRemoveContainerBatch(t *testing.T) {
	items := []monitor.ContainerItem{
		{ID: "c1", Name: "api-gateway"},
		{ID: "c2", Name: "auth-service"},
		{ID: "c3", Name: "postgres-db"},
	}

	view := RenderRemoveContainerBatch(items)
	if !strings.Contains(view, "CONFIRM REMOVAL OF 3 CONTAINERS") {
		t.Errorf("expected title with count 3, got: %s", view)
	}
	if !strings.Contains(view, "api-gateway") || !strings.Contains(view, "auth-service") || !strings.Contains(view, "postgres-db") {
		t.Errorf("expected container names in batch remove modal, got: %s", view)
	}
	if !strings.Contains(view, "permanently deleted") {
		t.Errorf("expected permanent deletion warning, got: %s", view)
	}
}

func TestRenderRemoveImageBatch(t *testing.T) {
	items := []monitor.DockerImage{
		{ID: "img1", Repository: "redis", Tag: "alpine", InUse: false},
		{ID: "img2", Repository: "postgres", Tag: "16", InUse: true},
	}

	view := RenderRemoveImageBatch(items, true)
	if !strings.Contains(view, "CONFIRM REMOVAL OF 2 IMAGES") {
		t.Errorf("expected title with count 2, got: %s", view)
	}
	if !strings.Contains(view, "redis:alpine") || !strings.Contains(view, "postgres:16") {
		t.Errorf("expected image names in batch modal, got: %s", view)
	}
	if !strings.Contains(view, "Force removal (-f) will be applied") {
		t.Errorf("expected force removal warning, got: %s", view)
	}
}

func TestRenderRemoveNetworkBatch(t *testing.T) {
	items := []monitor.DockerNetwork{
		{ID: "net1", Name: "frontend", Containers: 0},
		{ID: "net2", Name: "backend", Containers: 2},
	}

	view := RenderRemoveNetworkBatch(items, 2)
	if !strings.Contains(view, "CONFIRM REMOVAL OF 2 NETWORKS") {
		t.Errorf("expected title with count 2, got: %s", view)
	}
	if !strings.Contains(view, "frontend") || !strings.Contains(view, "backend") {
		t.Errorf("expected network names in batch modal, got: %s", view)
	}
	if !strings.Contains(view, "currently in use by 2 container(s)") {
		t.Errorf("expected container count warning, got: %s", view)
	}
}

func TestRenderRemoveVolumeBatch(t *testing.T) {
	items := []monitor.DockerVolume{
		{Name: "data-1", RefCount: 0},
		{Name: "data-2", RefCount: 1},
	}

	view := RenderRemoveVolumeBatch(items, true)
	if !strings.Contains(view, "CONFIRM REMOVAL OF 2 VOLUMES") {
		t.Errorf("expected title with count 2, got: %s", view)
	}
	if !strings.Contains(view, "data-1") || !strings.Contains(view, "data-2") {
		t.Errorf("expected volume names in batch modal, got: %s", view)
	}
	if !strings.Contains(view, "Force removal (-f) will be applied") {
		t.Errorf("expected force removal warning, got: %s", view)
	}
}

func TestRenderRemoveBatch_LargeListAndUnusedWarnings(t *testing.T) {
	t.Run("containers > 5 items truncation", func(t *testing.T) {
		items := make([]monitor.ContainerItem, 7)
		for i := range items {
			items[i] = monitor.ContainerItem{ID: string(rune('a' + i)), Name: "cont-" + string(rune('a'+i))}
		}
		view := RenderRemoveContainerBatch(items)
		if !strings.Contains(view, "(+2 more)") {
			t.Errorf("expected truncation hint (+2 more), got: %s", view)
		}
	})

	t.Run("images > 5 items truncation and unused warning", func(t *testing.T) {
		items := make([]monitor.DockerImage, 7)
		for i := range items {
			items[i] = monitor.DockerImage{ID: "img" + string(rune('0'+i)), Repository: "<none>", Tag: "<none>"}
		}
		view := RenderRemoveImageBatch(items, false)
		if !strings.Contains(view, "(+2 more)") {
			t.Errorf("expected truncation hint (+2 more), got: %s", view)
		}
		if !strings.Contains(view, "permanently deleted (docker rmi)") {
			t.Errorf("expected permanent delete warning, got: %s", view)
		}
		if !strings.Contains(view, "img0") {
			t.Errorf("expected fallback to ID for untagged image, got: %s", view)
		}
	})

	t.Run("networks > 5 items and 0 container warning", func(t *testing.T) {
		items := make([]monitor.DockerNetwork, 7)
		for i := range items {
			items[i] = monitor.DockerNetwork{ID: "net" + string(rune('0'+i)), Name: "net-" + string(rune('0'+i))}
		}
		view := RenderRemoveNetworkBatch(items, 0)
		if !strings.Contains(view, "(+2 more)") {
			t.Errorf("expected truncation hint (+2 more), got: %s", view)
		}
		if !strings.Contains(view, "permanently deleted (docker network rm)") {
			t.Errorf("expected permanent delete warning, got: %s", view)
		}
	})

	t.Run("volumes > 5 items and unused warning", func(t *testing.T) {
		items := make([]monitor.DockerVolume, 7)
		for i := range items {
			items[i] = monitor.DockerVolume{Name: "vol-" + string(rune('0'+i))}
		}
		view := RenderRemoveVolumeBatch(items, false)
		if !strings.Contains(view, "(+2 more)") {
			t.Errorf("expected truncation hint (+2 more), got: %s", view)
		}
		if !strings.Contains(view, "permanently deleted (docker volume rm)") {
			t.Errorf("expected permanent delete warning, got: %s", view)
		}
	})
}

func TestRenderModalsWithImpact(t *testing.T) {
	t.Parallel()

	impact := monitor.DependencySummary{
		Risk:      monitor.RiskHigh,
		Protected: true,
		Notes: []string{
			"Attached running containers (2): web, worker",
			"Built-in system network (bridge) — protected",
		},
	}

	t.Run("compose down with impact", func(t *testing.T) {
		view := RenderComposeDownWithImpact("prod-stack", impact)
		if !strings.Contains(view, "Impact & Dependencies:") || !strings.Contains(view, "[PROTECTED]") || !strings.Contains(view, "Attached running containers (2): web, worker") {
			t.Errorf("expected dependency summary in compose down modal, got:\n%s", view)
		}
	})

	t.Run("container remove single and batch with impact", func(t *testing.T) {
		single := RenderRemoveContainerWithImpact("web", "c1", impact)
		if !strings.Contains(single, "Impact & Dependencies:") || !strings.Contains(single, "Built-in system network") {
			t.Errorf("expected dependency summary in remove container modal, got:\n%s", single)
		}
		batch := RenderRemoveContainerBatchWithImpact([]monitor.ContainerItem{{ID: "c1", Name: "web"}}, impact)
		if !strings.Contains(batch, "Impact & Dependencies:") {
			t.Errorf("expected dependency summary in batch container modal, got:\n%s", batch)
		}
	})

	t.Run("image network volume remove with impact promotes warnings", func(t *testing.T) {
		imgImpact := monitor.DependencySummary{Risk: monitor.RiskHigh, RunningCount: 1, Notes: []string{"Running containers (1): api"}}
		imgView := RenderRemoveImageWithImpact("nginx:latest", "img1", false, imgImpact)
		if !strings.Contains(imgView, "Image is currently in use") || !strings.Contains(imgView, "Running containers (1): api") {
			t.Errorf("expected promoted in-use warning + impact note, got:\n%s", imgView)
		}

		netView := RenderRemoveNetworkWithImpact("bridge", "n0", 0, monitor.DependencySummary{
			Risk:      monitor.RiskHigh,
			Protected: true,
			Notes:     []string{"Built-in system network (bridge)"},
		})
		if !strings.Contains(netView, "[PROTECTED]") || !strings.Contains(netView, "Built-in network is protected") {
			t.Errorf("expected protected network warning, got:\n%s", netView)
		}

		volView := RenderRemoveVolumeWithImpact("pgdata", false, monitor.DependencySummary{
			Risk:         monitor.RiskHigh,
			RunningCount: 1,
			Notes:        []string{"Mounted by running container(s) (1): db"},
		})
		if !strings.Contains(volView, "Force removal (-f) will be applied") || !strings.Contains(volView, "Mounted by running container(s) (1): db") || !strings.Contains(volView, "[HIGH RISK]") {
			t.Errorf("expected promoted volume warning + HIGH RISK badge + note, got:\n%s", volView)
		}
	})

	t.Run("risk level badges render for medium and low summaries", func(t *testing.T) {
		med := RenderRemoveContainerWithImpact("api", "c1", monitor.DependencySummary{
			Risk:  monitor.RiskMedium,
			Notes: []string{"Warning: Shared volume attached"},
		})
		if !strings.Contains(med, "[MEDIUM]") || !strings.Contains(med, "Warning:") {
			t.Errorf("expected [MEDIUM] badge and Warning note, got:\n%s", med)
		}

		low := RenderRemoveNetworkWithImpact("unused-net", "n1", 0, monitor.DependencySummary{
			Risk:  monitor.RiskLow,
			Notes: []string{"Protected: Not in use"},
		})
		if !strings.Contains(low, "[LOW]") || !strings.Contains(low, "Protected:") {
			t.Errorf("expected [LOW] badge and Protected note, got:\n%s", low)
		}
	})
}
