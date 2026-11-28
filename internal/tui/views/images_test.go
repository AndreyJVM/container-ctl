package views

import (
	"strings"
	"testing"

	"github.com/AndreyJVM/container-ctl/internal/monitor"
	"github.com/AndreyJVM/container-ctl/internal/testutil"
)

func TestRenderImagesView(t *testing.T) {
	view := RenderImages(ImagesContext{
		Images: []monitor.DockerImage{
			testutil.AnImage(
				testutil.WithImageID("c557bd415052", "sha256:c557bd415052858081f023e8d17500073317df437ae79ea4d2c4077cd9a1a6ae"),
				testutil.WithRepoTag("sambryx-web", "latest (+1)"),
				testutil.WithAllTags("sambryx-web:latest", "sambryx-web:v1.0"),
				testutil.WithImageStatus(true, false, 1),
			),
			testutil.AnImage(
				testutil.WithImageID("a857ab57fe2d", "sha256:a857ab57fe2d98a0a33432586f16a6b0d2e256ed9d915ec56ecfaaeb81ac36bd"),
				testutil.WithRepoTag("<none>", "<none>"),
				testutil.WithImageStatus(false, true, 0),
			),
		},
		CursorIdx: 0,
		Width:     100,
	})

	for _, expected := range []string{"c557bd415052", "sambryx-web", "latest (+1)", "DOCKER IMAGES", "[In Use]", "[Dangling]"} {
		if !strings.Contains(view, expected) {
			t.Errorf("expected %q in images view, got: %s", expected, view)
		}
	}

	// Details card for selected image
	if !strings.Contains(view, "SELECTED IMAGE DETAILS") || !strings.Contains(view, "sambryx-web:latest, sambryx-web:v1.0") || !strings.Contains(view, "Image Size:") {
		t.Errorf("expected image details card with Image Size in images view, got: %s", view)
	}

	// In Use and Reclaimable summary in header
	if !strings.Contains(view, "In Use:") || !strings.Contains(view, "Reclaimable:") {
		t.Errorf("expected In Use and Reclaimable summary in images view, got: %s", view)
	}

	// Status row in details card
	if !strings.Contains(view, "Status:") {
		t.Errorf("expected status row in images view, got: %s", view)
	}

	// OnlyUnused filter mode
	unusedOnlyView := RenderImages(ImagesContext{
		Images: []monitor.DockerImage{
			testutil.AnImage(testutil.WithImageID("a857ab57fe2d", ""), testutil.WithImageStatus(false, false, 0)),
		},
		OnlyUnused: true,
		Width:      100,
	})
	if !strings.Contains(unusedOnlyView, "[Filter: Unused Images Only — press 'u' or 'Esc' to show all]") {
		t.Errorf("expected unused badge in unused only view, got: %s", unusedOnlyView)
	}
	if !strings.Contains(unusedOnlyView, "Unused (reclaimable)") {
		t.Errorf("expected reclaimable status for unused image, got: %s", unusedOnlyView)
	}

	// Error view
	errorView := RenderImages(ImagesContext{Error: "daemon unavailable"})
	if !strings.Contains(errorView, "daemon unavailable") {
		t.Errorf("expected discovery error in images view, got: %s", errorView)
	}

	// Compact width vs wide width adaptive rendering
	compactView := RenderImages(ImagesContext{
		Images: []monitor.DockerImage{{ID: "c557bd415052", Repository: "sambryx-web", Tag: "latest"}},
		Width:  80,
	})
	wideView := RenderImages(ImagesContext{
		Images: []monitor.DockerImage{{ID: "c557bd415052", Repository: "sambryx-web", Tag: "latest"}},
		Width:  160,
	})
	if !strings.Contains(compactView, "sambryx-web") || !strings.Contains(wideView, "sambryx-web") {
		t.Errorf("expected repository in both compact and wide views")
	}

	// Empty view
	emptyView := RenderImages(ImagesContext{})
	if !strings.Contains(emptyView, "No Docker images found.") {
		t.Errorf("expected no images notice in images view, got: %s", emptyView)
	}
}

func TestRenderImagesView_HideDetails(t *testing.T) {
	images := []monitor.DockerImage{
		testutil.AnImage(
			testutil.WithImageID("c557bd415052", "sha256:c557bd415052858081f023e8d17500073317df437ae79ea4d2c4077cd9a1a6ae"),
			testutil.WithRepoTag("sambryx-web", "latest"),
			testutil.WithImageStatus(true, false, 1),
		),
	}

	// 1. Details visible (HideDetails: false)
	viewVisible := RenderImages(ImagesContext{
		Images:      images,
		CursorIdx:   0,
		Width:       100,
		HideDetails: false,
	})
	if !strings.Contains(viewVisible, "SELECTED IMAGE DETAILS") {
		t.Errorf("expected image details card when HideDetails is false")
	}

	// 2. Details hidden (HideDetails: true)
	viewHidden := RenderImages(ImagesContext{
		Images:      images,
		CursorIdx:   0,
		Width:       100,
		HideDetails: true,
	})
	if strings.Contains(viewHidden, "SELECTED IMAGE DETAILS") {
		t.Errorf("expected image details card to be hidden when HideDetails is true")
	}
	if !strings.Contains(viewHidden, "sambryx-web") {
		t.Errorf("expected images table row to still be rendered when HideDetails is true")
	}
}

func TestRenderImagesView_Selection_Pagination_Filtering(t *testing.T) {
	images := []monitor.DockerImage{
		{ID: "img1", Repository: "repo1", Tag: "v1", InUse: true, Containers: 2, Size: 100 * 1024 * 1024},
		{ID: "img2", Repository: "repo2", Tag: "v2", InUse: false, Dangling: true, Containers: 0, Size: 50 * 1024 * 1024},
		{ID: "img3", Repository: "repo3", Tag: "v3", InUse: false, Dangling: false, Containers: 0, Size: 25 * 1024 * 1024},
		{ID: "img4", Repository: "repo4", Tag: "v4", InUse: false, Containers: -1, Size: -1},
	}

	t.Run("selection and cursor badges", func(t *testing.T) {
		selected := map[string]struct{}{
			"img1": {},
			"img2": {},
		}
		view := RenderImages(ImagesContext{
			Images:      images,
			SelectedIDs: selected,
			CursorIdx:   0,
			Width:       100,
		})
		if !strings.Contains(view, "2 selected") {
			t.Errorf("expected 2 selected badge, got: %s", view)
		}
		if !strings.Contains(view, "►●") {
			t.Errorf("expected marked cursor prefix ►●, got: %s", view)
		}
		if !strings.Contains(view, "● ") {
			t.Errorf("expected marked prefix ●, got: %s", view)
		}
	})

	t.Run("pagination with max rows", func(t *testing.T) {
		view := RenderImages(ImagesContext{
			Images:    images,
			CursorIdx: 3,
			MaxRows:   2,
			Width:     100,
		})
		if !strings.Contains(view, "more above") {
			t.Errorf("expected scroll up indicator in: %s", view)
		}
	})

	t.Run("filtering and active search input", func(t *testing.T) {
		viewSearch := RenderImages(ImagesContext{
			Images:      images,
			IsFiltering: true,
			FilterQuery: "rep",
			Width:       100,
		})
		if !strings.Contains(viewSearch, "[Search: rep█]") {
			t.Errorf("expected search prompt in: %s", viewSearch)
		}

		viewFiltered := RenderImages(ImagesContext{
			Images:           images[:1],
			TotalImagesCount: 4,
			FilterQuery:      "repo1",
			Width:            100,
		})
		if !strings.Contains(viewFiltered, "Filter: repo1") || !strings.Contains(viewFiltered, "Found: 1 of 4") {
			t.Errorf("expected filter query badge in: %s", viewFiltered)
		}
	})

	t.Run("empty states for onlyUnused and search query", func(t *testing.T) {
		viewEmptyUnused := RenderImages(ImagesContext{
			Images:     nil,
			OnlyUnused: true,
			Width:      100,
		})
		if !strings.Contains(viewEmptyUnused, "No unused images detected") {
			t.Errorf("expected no unused notice in: %s", viewEmptyUnused)
		}

		viewEmptySearch := RenderImages(ImagesContext{
			Images:      nil,
			FilterQuery: "nonexistent",
			Width:       100,
		})
		if !strings.Contains(viewEmptySearch, "No images found matching") {
			t.Errorf("expected no search match notice in: %s", viewEmptySearch)
		}
	})
}
