package canvasapi

import (
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/wiki"
)

func resetWikiRunsForTest(t *testing.T) {
	t.Helper()
	wikiRunsMu.Lock()
	wikiRuns = map[string]*WikiBuildSnapshot{}
	wikiRunsMu.Unlock()
	t.Cleanup(func() {
		wikiRunsMu.Lock()
		wikiRuns = map[string]*WikiBuildSnapshot{}
		wikiRunsMu.Unlock()
	})
}

func TestWikiRunRegistryHoldsRunUntilDone(t *testing.T) {
	resetWikiRunsForTest(t)
	registerWikiRun(WikiBuildSnapshot{
		RepoPath: "/repo/a", RunID: "wiki-1", Mode: "ai", Provider: "opencode", Model: "m",
		Stage: "graph", StartedAt: time.Now(),
	})
	recordWikiProgress(WikiBuildProgressEvent{RunID: "wiki-1", RepoPath: "/repo/a", Stage: "outline", TotalPages: 2,
		Pages: []wiki.ProgressPage{{Slug: "a", Title: "A"}, {Slug: "b", Title: "B", ParentSlug: "a"}}})
	recordWikiProgress(WikiBuildProgressEvent{RunID: "wiki-1", RepoPath: "/repo/a", Stage: "writing", TotalPages: 2,
		CompletedPages: 1, CurrentSlug: "a", CurrentTitle: "A", PageStatus: "done"})

	active := ActiveWikiBuilds()
	if len(active) != 1 {
		t.Fatalf("active builds = %d, want 1", len(active))
	}
	s := active[0]
	if s.RunID != "wiki-1" || s.Stage != "writing" || s.CompletedPages != 1 || s.TotalPages != 2 || s.CurrentSlug != "a" {
		t.Fatalf("snapshot = %+v, want the writing state from the events", s)
	}
	if s.Mode != "ai" || s.Provider != "opencode" || s.Model != "m" || s.RepoPath != "/repo/a" || s.StartedAt.IsZero() {
		t.Fatalf("snapshot identity = %+v", s)
	}
	if len(s.Pages) != 2 || s.Pages[0].Status != "done" || s.Pages[1].Status != "queued" || s.Pages[1].ParentSlug != "a" {
		t.Fatalf("pages = %+v, want a done and b queued under a", s.Pages)
	}
	if repo, ok := WikiBuildRepo("wiki-1"); !ok || repo != "/repo/a" {
		t.Fatalf("WikiBuildRepo = %q, %v; want /repo/a, true", repo, ok)
	}

	recordWikiProgress(WikiBuildProgressEvent{
		RunID: "wiki-1", RepoPath: "/repo/a", Stage: "done", TotalPages: 2, CompletedPages: 2,
	})
	if got := ActiveWikiBuilds(); len(got) != 0 {
		t.Fatalf("after done, active builds = %+v, want none", got)
	}
	if _, ok := WikiBuildRepo("wiki-1"); ok {
		t.Fatal("after done, WikiBuildRepo must not resolve the run")
	}
}

func TestWikiRunRegistryDropsRunOnErrorAndCancel(t *testing.T) {
	for _, stage := range []string{"error", "cancelled"} {
		resetWikiRunsForTest(t)
		registerWikiRun(WikiBuildSnapshot{RepoPath: "/repo/a", RunID: "wiki-2", StartedAt: time.Now()})
		recordWikiProgress(WikiBuildProgressEvent{RunID: "wiki-2", RepoPath: "/repo/a", Stage: "writing"})
		recordWikiProgress(WikiBuildProgressEvent{RunID: "wiki-2", RepoPath: "/repo/a", Stage: stage})
		if got := ActiveWikiBuilds(); len(got) != 0 {
			t.Fatalf("stage %s: active builds = %+v, want none", stage, got)
		}
	}
}

func TestWikiRunRegistryAdoptsEventsWithoutStartAndIgnoresUnkeyed(t *testing.T) {
	resetWikiRunsForTest(t)
	recordWikiProgress(WikiBuildProgressEvent{RepoPath: "/repo/b", Stage: "writing"})
	if got := ActiveWikiBuilds(); len(got) != 0 {
		t.Fatalf("event without run id tracked: %+v", got)
	}
	recordWikiProgress(WikiBuildProgressEvent{
		RunID: "wiki-3", RepoPath: "/repo/b", Stage: "writing", TotalPages: 4, CompletedPages: 1,
	})
	got := ActiveWikiBuilds()
	if len(got) != 1 || got[0].RunID != "wiki-3" || got[0].RepoPath != "/repo/b" || got[0].TotalPages != 4 {
		t.Fatalf("adopted run = %+v, want wiki-3 for /repo/b", got)
	}
}

func TestWikiRunRegistryForgetRemovesRun(t *testing.T) {
	resetWikiRunsForTest(t)
	registerWikiRun(WikiBuildSnapshot{RepoPath: "/repo/c", RunID: "wiki-4", StartedAt: time.Now()})
	forgetWikiRun("wiki-4")
	if got := ActiveWikiBuilds(); got == nil || len(got) != 0 {
		t.Fatalf("after forget, ActiveWikiBuilds = %#v, want empty non-nil slice", got)
	}
}
