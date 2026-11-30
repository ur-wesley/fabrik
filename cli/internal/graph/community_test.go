package graph

import (
	"testing"
)

func TestCommunityLabel(t *testing.T) {
	cases := []struct {
		infos   map[string]nodeCommInfo
		name    string
		best    string
		want    string
		members []string
	}{
		{
			name:    "windows backslash paths normalized and noise dirs stripped with generic hub skipped",
			members: []string{"s1", "s2"},
			infos: map[string]nodeCommInfo{
				"s1": {name: "splitProps", kind: "func", path: `gui\frontend\src\features\settings\pane.tsx`, pr: 0.9},
				"s2": {name: "SaveSettings", kind: "func", path: `gui\frontend\src\features\settings\pane.tsx`, pr: 0.5},
			},
			best: "s1",
			want: "frontend/settings",
		},
		{
			name:    "distinctive hub kept with clean forward-slash short dir",
			members: []string{"s1", "s2"},
			infos: map[string]nodeCommInfo{
				"s1": {name: "OverviewWikiReader", kind: "func", path: `gui\frontend\src\features\overview\` +
					`overview-wiki-reader.tsx`, pr: 0.9},
				"s2": {name: "WikiNavSidebar", kind: "func", path: `gui\frontend\src\features\overview\` +
					`overview-wiki-panels.tsx`, pr: 0.4},
			},
			best: "s1",
			want: "frontend/overview · OverviewWikiReader",
		},
		{
			name:    "cli internal strips internal and skips Error",
			members: []string{"s1"},
			infos: map[string]nodeCommInfo{
				"s1": {name: "Error", kind: "method", path: `cli\cmd\fabrik\issue.go`, pr: 0.8},
			},
			best: "s1",
			want: "cmd/fabrik",
		},
		{
			name:    "generic hub mu skipped on cli internal package",
			members: []string{"s1"},
			infos: map[string]nodeCommInfo{
				"s1": {name: "mu", kind: "field", path: `cli\internal\canvasstore\store.go`, pr: 0.8},
			},
			best: "s1",
			want: "cli/canvasstore",
		},
		{
			name:    "short <=2 char hub skipped and lib stripped to gui/frontend",
			members: []string{"s1"},
			infos: map[string]nodeCommInfo{
				"s1": {name: "fn", kind: "func", path: `gui\frontend\src\lib\hasWindow.ts`, pr: 0.8},
			},
			best: "s1",
			want: "gui/frontend",
		},
		{
			name:    "no directory falls back to hub name",
			members: []string{"s1"},
			infos: map[string]nodeCommInfo{
				"s1": {name: "GraphEngine", kind: "struct", path: "", pr: 0.8},
			},
			best: "s1",
			want: "GraphEngine",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := communityLabel(tc.members, tc.infos, tc.best)
			if got != tc.want {
				t.Fatalf("communityLabel() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestShortDirLabel(t *testing.T) {
	cases := []struct {
		dir  string
		want string
	}{
		{`gui\frontend\src\features\graph`, "frontend/graph"},
		{`gui/frontend/src/components/ui`, "frontend/ui"},
		{`cli/internal/scheduler`, "cli/scheduler"},
		{`cli/cmd/fabrik`, "cmd/fabrik"},
		{`gui/frontend/src/lib`, "gui/frontend"},
		{`src`, "src"},
		{``, ""},
	}
	for _, tc := range cases {
		if got := shortDirLabel(tc.dir); got != tc.want {
			t.Fatalf("shortDirLabel(%q) = %q, want %q", tc.dir, got, tc.want)
		}
	}
}

func TestBuildFinalCommunitiesDisambiguatesDuplicates(t *testing.T) {
	infos := map[string]nodeCommInfo{
		"a1": {name: "splitProps", kind: "func", path: `gui\frontend\src\features\graph\a.ts`, pr: 0.9},
		"a2": {name: "buildGanttLanes", kind: "func", path: `gui\frontend\src\features\graph\a.ts`, pr: 0.5},
		"b1": {name: "splitProps", kind: "func", path: `gui\frontend\src\features\graph\b.ts`, pr: 0.9},
		"b2": {name: "computeMinimapRect", kind: "func", path: `gui\frontend\src\features\graph\b.ts`, pr: 0.5},
	}
	ids := []string{"a1", "a2", "b1", "b2"}
	part := map[string]int{"a1": 1, "a2": 1, "b1": 2, "b2": 2}
	cg := communityGraph{adj: map[string]map[string]float64{}, loop: map[string]float64{}}

	fins := buildFinalCommunities(ids, part, cg, infos)
	if len(fins) != 2 {
		t.Fatalf("got %d communities, want 2", len(fins))
	}
	if fins[0].label == fins[1].label {
		t.Fatalf("expected unique labels, both got %q", fins[0].label)
	}
}
