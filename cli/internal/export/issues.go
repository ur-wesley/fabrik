package export

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// Store is the issue-store surface the export snapshot needs.
type Store interface {
	List(ctx context.Context, statusFilter string) ([]issuestore.Issue, error)
	IssueDeps(ctx context.Context) ([]issuestore.Dep, error)
	IssueNotes(ctx context.Context, issueID string) ([]issuestore.Note, error)
	ListComments(ctx context.Context, issueID string) ([]issuestore.Comment, error)
	RepoPath() string
}

// Issues writes the .fabrik/export/issues.jsonl sync snapshot: one rich
// record per issue (row + dep edges + notes). Every line still decodes as a
// plain issue object; the extra deps/notes keys drive the last-write-wins
// merge on import (see issuestore.ImportFile). The file is git-tracked: it
// is the cross-machine sync unit.
func Issues(ctx context.Context, st Store) (int, error) {
	if s, ok := st.(*issuestore.Store); ok {
		return s.ExportIssues(ctx)
	}
	return writeIssuesJSONLTo(ctx, st, filepath.Join(st.RepoPath(), ".fabrik", "export", "issues.jsonl"))
}

// IssuesTo writes the issues snapshot to an explicit path (used by orphan
// sync-branch worktrees so the active repo tree stays untouched).
func IssuesTo(ctx context.Context, st Store, path string) (int, error) {
	if s, ok := st.(*issuestore.Store); ok {
		return s.ExportIssuesTo(ctx, path)
	}
	return writeIssuesJSONLTo(ctx, st, path)
}

func writeIssuesJSONLTo(ctx context.Context, st Store, path string) (int, error) {
	issues, err := st.List(ctx, "")
	if err != nil {
		return 0, err
	}
	deps, err := st.IssueDeps(ctx)
	if err != nil {
		return 0, err
	}
	byBlocked := map[string][]issuestore.Dep{}
	for _, d := range deps {
		byBlocked[d.BlockedID] = append(byBlocked[d.BlockedID], d)
	}
	if merr := os.MkdirAll(filepath.Dir(path), fileutil.DirPerm); merr != nil {
		return 0, merr
	}
	f, err := os.Create(filepath.Clean(path)) //nolint:gosec // path is the caller's snapshot destination
	if err != nil {
		return 0, err
	}
	defer closeQuiet(f)
	enc := json.NewEncoder(f)
	for _, iss := range issues {
		notes, err := st.IssueNotes(ctx, iss.ID)
		if err != nil {
			return 0, err
		}
		comments, cerr := st.ListComments(ctx, iss.ID)
		if cerr != nil {
			comments = nil
		}
		rec := issuestore.Record{ExportIssue: iss.Export(), Deps: byBlocked[iss.ID], Notes: notes, Comments: comments}
		if rec.Deps == nil {
			rec.Deps = []issuestore.Dep{}
		}
		if rec.Notes == nil {
			rec.Notes = []issuestore.Note{}
		}
		if rec.Comments == nil {
			rec.Comments = []issuestore.Comment{}
		}
		for i := range rec.Notes {
			rec.Notes[i].IssueID = iss.ID
		}
		for i := range rec.Comments {
			rec.Comments[i].IssueID = iss.ID
		}
		if err := enc.Encode(rec); err != nil {
			return 0, err
		}
	}
	return len(issues), nil
}
