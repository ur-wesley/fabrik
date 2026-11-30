package wiki

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSiteNavTreeNumbersNestedPages(t *testing.T) {
	pages := []PageRecord{
		{Slug: "index", Title: "Overview", Order: 0},
		{Slug: "cli", Title: "CLI", Order: 1},
		{Slug: "cli/wiki", Title: "Wiki", ParentSlug: "cli", Order: 2},
		{Slug: "cli/graph", Title: "Graph", ParentSlug: "cli", Order: 3},
		{Slug: "gui", Title: "GUI", Order: 4},
	}
	nav := siteNavTree(pages, "cli/wiki", "../")

	if assert.Len(t, nav, 3) {
		assert.Equal(t, "1", nav[0].Number)
		assert.Equal(t, "2", nav[1].Number)
		assert.Equal(t, "3", nav[2].Number)
		assert.Equal(t, "../cli/wiki.html", nav[1].Children[0].Href)
	}
	assert.Equal(t, "2.1", nav[1].Children[0].Number)
	assert.Equal(t, "2.2", nav[1].Children[1].Number)
	assert.True(t, nav[1].Children[0].Active)
	assert.True(t, nav[1].Open, "ancestors of the active page open")
	assert.False(t, nav[2].Open, "unrelated branches stay closed")
}

func TestSiteNavTreeKeepsOrphansAndCyclesAsRoots(t *testing.T) {
	pages := []PageRecord{
		{Slug: "index", Title: "Overview", Order: 0},
		{Slug: "orphan", Title: "Orphan", ParentSlug: "ghost", Order: 1},
		{Slug: "x", Title: "X", ParentSlug: "y", Order: 2},
		{Slug: "y", Title: "Y", ParentSlug: "x", Order: 3},
	}
	nav := siteNavTree(pages, "index", "")

	var titles []string
	var walk func(items []siteNavItem)
	walk = func(items []siteNavItem) {
		for _, item := range items {
			titles = append(titles, item.Title)
			walk(item.Children)
		}
	}
	walk(nav)
	assert.ElementsMatch(t, []string{"Overview", "Orphan", "X", "Y"}, titles, "every page appears exactly once")
	assert.Equal(t, "Orphan", nav[1].Title, "an unknown parent becomes a root")
	assert.Equal(t, "3", nav[2].Number, "a cycle member becomes a root")
}

func TestSiteRelRootClimbsOnePerSlugLevel(t *testing.T) {
	assert.Equal(t, "", siteRelRoot("index"))
	assert.Equal(t, "../", siteRelRoot("cli/wiki"))
	assert.Equal(t, "../../", siteRelRoot("gui/features/graph"))
}

func TestExportSiteNestedPageLinksAndNavState(t *testing.T) {
	pages := []PageRecord{
		{Slug: "index", Title: "Overview", Path: "index.md", Order: 0},
		{Slug: "gui", Title: "GUI", Path: "gui.md", Order: 1},
		{Slug: "gui/features", Title: "Features", ParentSlug: "gui", Path: "gui/features.md", Order: 2},
		{Slug: "gui/features/graph", Title: "Graph", ParentSlug: "gui/features", Path: "gui/features/graph.md", Order: 3},
	}
	contents := map[string]string{
		"index":              "# Overview",
		"gui":                "# GUI",
		"gui/features":       "# Features",
		"gui/features/graph": "# Graph",
	}
	siteDir := filepath.Join(t.TempDir(), "site")
	require.NoError(t, ExportSite(context.Background(), Manifest{Pages: pages}, contents, siteDir))

	raw, err := os.ReadFile(filepath.Join(siteDir, "gui", "features", "graph.html"))
	require.NoError(t, err)
	page := string(raw)
	assert.Contains(t, page, `href="../../index.html"`, "depth-2 page climbs two levels to the root")
	assert.Equal(t, 1, strings.Count(page, `aria-current="page"`), "only the active page is marked")
	assert.Contains(t, page, `<details open>`, "ancestors of the active page are expanded")
	assert.NotContains(t, page, "Modules")
	assert.NotContains(t, page, "<summary><a", "the label link is separate from the disclosure")
}

func TestExportSiteAndLoadManifestRejectTraversal(t *testing.T) {
	err := ExportSite(
		context.Background(),
		Manifest{Pages: []PageRecord{{Slug: "../escape", Title: "Evil", Path: "index.md"}}},
		map[string]string{"../escape": "# Evil"},
		filepath.Join(t.TempDir(), "site"),
	)
	require.Error(t, err)

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "manifest.json"),
		[]byte(`{"pages":[{"slug":"../evil","title":"Evil","path":"../../secret.txt"}]}`),
		0o644,
	))
	_, err = LoadManifest(dir)
	require.Error(t, err)
}

func TestIsSafeLocalPostRequestBlocksCrossOriginAndNonJSON(t *testing.T) {
	ctx := t.Context()
	const askURL = "http://127.0.0.1:4321/api/ask"
	badCT := httptest.NewRequestWithContext(ctx, http.MethodPost, askURL, strings.NewReader(`{}`))
	badCT.Header.Set("Content-Type", "text/plain")
	assert.False(t, isSafeLocalPostRequest(badCT))

	badOrigin := httptest.NewRequestWithContext(ctx, http.MethodPost, askURL, strings.NewReader(`{}`))
	badOrigin.Header.Set("Content-Type", "application/json")
	badOrigin.Header.Set("Origin", "https://evil.example")
	assert.False(t, isSafeLocalPostRequest(badOrigin))

	badFetch := httptest.NewRequestWithContext(ctx, http.MethodPost, askURL, strings.NewReader(`{}`))
	badFetch.Header.Set("Content-Type", "application/json")
	badFetch.Header.Set("Sec-Fetch-Site", "cross-site")
	assert.False(t, isSafeLocalPostRequest(badFetch))

	good := httptest.NewRequestWithContext(ctx, http.MethodPost, askURL, strings.NewReader(`{}`))
	good.Header.Set("Content-Type", "application/json; charset=utf-8")
	good.Header.Set("Origin", "http://127.0.0.1:4321")
	good.Header.Set("Sec-Fetch-Site", "same-origin")
	assert.True(t, isSafeLocalPostRequest(good))
}
