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
	records := make([]Record, 0, len(issues))
	for _, iss := range issues {
		notes, nerr := s.IssueNotes(ctx, iss.ID)
		if nerr != nil {
			return 0, nerr
		}
		comments, cerr := s.ListComments(ctx, iss.ID)
		if cerr != nil {
			return 0, cerr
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
		records = append(records, rec)
	}
	if werr := writeSnapshotAtomic(path, records); werr != nil {
		return 0, werr
	}
	return len(issues), nil
}

// writeSnapshotAtomic writes a same-directory temp file, syncs and closes it,
// then renames it over target so a failed export never truncates the live
// snapshot in place.
func writeSnapshotAtomic(path string, records []Record) error {
	clean := filepath.Clean(path)
	dir := filepath.Dir(clean)
	if merr := os.MkdirAll(dir, fileutil.DirPerm); merr != nil {
		return merr
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(clean)+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	removeTmp := true
	defer func() {
		if removeTmp {
			_ = os.Remove(tmpName) //nolint:errcheck // best-effort temp cleanup
		}
	}()
	enc := json.NewEncoder(tmp)
	for _, rec := range records {
		if eerr := enc.Encode(rec); eerr != nil {
			closeQuiet(tmp)
			return eerr
		}
	}
	if cerr := tmp.Chmod(fileutil.ConfigPerm); cerr != nil {
		closeQuiet(tmp)
		return cerr
	}
	if serr := tmp.Sync(); serr != nil {
		closeQuiet(tmp)
		return serr
	}
	if cerr := tmp.Close(); cerr != nil {
		return cerr
	}
	if rerr := os.Rename(tmpName, clean); rerr != nil {
		return rerr
	}
	removeTmp = false
	return nil
}

// ExportPath returns the sync snapshot path for this store.
func (s *Store) ExportPath() string {
	return filepath.Join(s.Repo, ".fabrik", "export", "issues.jsonl")
}
