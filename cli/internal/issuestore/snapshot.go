package issuestore

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
)

// ExportIssues writes the .fabrik/export/issues.jsonl sync snapshot.
func (s *Store) ExportIssues(ctx context.Context) (int, error) {
	return s.ExportIssuesTo(ctx, filepath.Join(s.Repo, ".fabrik", "export", "issues.jsonl"))
}

// ExportIssuesTo writes the rich issues snapshot to an explicit path.
func (s *Store) ExportIssuesTo(ctx context.Context, path string) (int, error) {
	issues, err := s.List(ctx, "")
	if err != nil {
		return 0, err
	}
	deps, err := s.IssueDeps(ctx)
	if err != nil {
		return 0, err
	}
	byBlocked := map[string][]Dep{}
	for _, d := range deps {
		byBlocked[d.BlockedID] = append(byBlocked[d.BlockedID], d)
	}
	clean := filepath.Clean(path)
	if merr := os.MkdirAll(filepath.Dir(clean), fileutil.DirPerm); merr != nil {
		return 0, merr
	}
	f, err := os.Create(clean) //nolint:gosec // G304: caller-provided snapshot destination.
	if err != nil {
		return 0, err
	}
	defer closeQuiet(f)
	enc := json.NewEncoder(f)
	for _, iss := range issues {
		notes, nerr := s.IssueNotes(ctx, iss.ID)
		if nerr != nil {
			return 0, nerr
		}
		comments, cerr := s.ListComments(ctx, iss.ID)
		if cerr != nil {
			comments = nil
		}
		rec := Record{ExportIssue: iss.Export(), Deps: byBlocked[iss.ID], Notes: notes, Comments: comments}
		if rec.Deps == nil {
			rec.Deps = []Dep{}
		}
		if rec.Notes == nil {
			rec.Notes = []Note{}
		}
		if rec.Comments == nil {
			rec.Comments = []Comment{}
		}
		for i := range rec.Notes {
			rec.Notes[i].IssueID = iss.ID
		}
		for i := range rec.Comments {
			rec.Comments[i].IssueID = iss.ID
		}
		if eerr := enc.Encode(rec); eerr != nil {
			return 0, eerr
		}
	}
	return len(issues), nil
}

// ExportPath returns the sync snapshot path for this store.
func (s *Store) ExportPath() string {
	return filepath.Join(s.Repo, ".fabrik", "export", "issues.jsonl")
}
