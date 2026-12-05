package canvasapi

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/wiki"
)

// WikiBuildPageSnapshot is one page of a running wiki build's outline with its latest status.
type WikiBuildPageSnapshot struct {
	Slug       string `json:"slug"`
	Title      string `json:"title"`
	ParentSlug string `json:"parent_slug,omitempty"`
	Status     string `json:"status,omitempty"`
	Error      string `json:"error,omitempty"`
}

// WikiBuildSnapshot is the state of one async wiki build that is still running in this engine. It mirrors what
// the run's `wiki-build-progress` events last said, so a window that opens mid-run can catch up.
type WikiBuildSnapshot struct {
	RepoPath       string                  `json:"repo_path"`
	RunID          string                  `json:"run_id"`
	Mode           string                  `json:"mode"`
	Provider       string                  `json:"provider"`
	Model          string                  `json:"model"`
	Stage          string                  `json:"stage"`
	CurrentSlug    string                  `json:"current_slug"`
	CurrentTitle   string                  `json:"current_title"`
	StartedAt      time.Time               `json:"started_at"`
	Pages          []WikiBuildPageSnapshot `json:"pages"`
	TotalPages     int                     `json:"total_pages"`
	CompletedPages int                     `json:"completed_pages"`
}

// wikiRunsMu guards wikiRuns. The registry is process-wide and lives only while a build runs.
//
//nolint:gochecknoglobals // run registry is intentionally process-wide and mutex-guarded.
var (
	wikiRunsMu sync.Mutex
	wikiRuns   = map[string]*WikiBuildSnapshot{}
)

// newWikiRunID returns a process-unique run id for a wiki build.
func newWikiRunID() string {
	return fmt.Sprintf("wiki-%d", time.Now().UnixNano())
}

// registerWikiRun records a build as running as soon as it starts, before its first event.
func registerWikiRun(snap WikiBuildSnapshot) {
	if snap.RunID == "" {
		return
	}
	snap.Pages = []WikiBuildPageSnapshot{}
	wikiRunsMu.Lock()
	defer wikiRunsMu.Unlock()
	wikiRuns[snap.RunID] = &snap
}

// forgetWikiRun removes a run from the registry. It is called on every exit path of a build.
func forgetWikiRun(runID string) {
	wikiRunsMu.Lock()
	defer wikiRunsMu.Unlock()
	delete(wikiRuns, runID)
}

// recordWikiProgress applies one progress event to the registry. It runs on the same path that emits the event,
// so the snapshot always agrees with the events already sent. A terminal stage removes the run.
func recordWikiProgress(ev WikiBuildProgressEvent) {
	if ev.RunID == "" {
		return
	}
	wikiRunsMu.Lock()
	defer wikiRunsMu.Unlock()
	switch ev.Stage {
	case "done", "error", "cancelled":
		delete(wikiRuns, ev.RunID)
		return
	}
	snap, ok := wikiRuns[ev.RunID]
	if !ok {
		snap = &WikiBuildSnapshot{
			RepoPath:  ev.RepoPath,
			RunID:     ev.RunID,
			StartedAt: time.Now(),
			Pages:     []WikiBuildPageSnapshot{},
		}
		wikiRuns[ev.RunID] = snap
	}
	snap.Stage = ev.Stage
	if ev.Mode != "" {
		snap.Mode = ev.Mode
	}
	snap.TotalPages = ev.TotalPages
	snap.CompletedPages = ev.CompletedPages
	if ev.Provider != "" {
		snap.Provider = ev.Provider
	}
	if ev.Model != "" {
		snap.Model = ev.Model
	}
	if ev.CurrentSlug != "" {
		snap.CurrentSlug = ev.CurrentSlug
		snap.CurrentTitle = ev.CurrentTitle
	}
	if ev.Stage == "outline" {
		snap.Pages = outlineSnapshotPages(ev.Pages)
	}
	if ev.CurrentSlug != "" && ev.PageStatus != "" {
		applyWikiPageStatus(snap, ev)
	}
}

func outlineSnapshotPages(pages []wiki.ProgressPage) []WikiBuildPageSnapshot {
	out := make([]WikiBuildPageSnapshot, 0, len(pages))
	for _, p := range pages {
		out = append(out, WikiBuildPageSnapshot{Slug: p.Slug, Title: p.Title, ParentSlug: p.ParentSlug, Status: "queued"})
	}
	return out
}

func applyWikiPageStatus(snap *WikiBuildSnapshot, ev WikiBuildProgressEvent) {
	// A failed page carries its reason in the warning; the error field is the fallback.
	reason := ev.Warning
	if reason == "" {
		reason = ev.Error
	}
	var errText string
	if ev.PageStatus == "failed" {
		errText = reason
	}
	for i := range snap.Pages {
		if snap.Pages[i].Slug == ev.CurrentSlug {
			snap.Pages[i].Status = ev.PageStatus
			snap.Pages[i].Error = errText
			return
		}
	}
	snap.Pages = append(snap.Pages, WikiBuildPageSnapshot{
		Slug: ev.CurrentSlug, Title: ev.CurrentTitle, Status: ev.PageStatus, Error: errText,
	})
}

// ActiveWikiBuilds lists the async wiki builds running in this engine, oldest first. It never returns nil.
func ActiveWikiBuilds() []WikiBuildSnapshot {
	wikiRunsMu.Lock()
	defer wikiRunsMu.Unlock()
	out := make([]WikiBuildSnapshot, 0, len(wikiRuns))
	for _, snap := range wikiRuns {
		cp := *snap
		cp.Pages = append([]WikiBuildPageSnapshot{}, snap.Pages...)
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].StartedAt.Equal(out[j].StartedAt) {
			return out[i].StartedAt.Before(out[j].StartedAt)
		}
		return out[i].RunID < out[j].RunID
	})
	return out
}

// WikiBuildRepo returns the repo path of a running build. ok is false for an unknown or finished run.
func WikiBuildRepo(runID string) (string, bool) {
	runID = strings.TrimSpace(runID)
	wikiRunsMu.Lock()
	defer wikiRunsMu.Unlock()
	snap, ok := wikiRuns[runID]
	if !ok {
		return "", false
	}
	return snap.RepoPath, true
}
