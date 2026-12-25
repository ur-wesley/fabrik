package export

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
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
//
// The snapshot is recorded as already imported. Import only ever adds
// dependency edges, so reading back this store's own, by then outdated,
// snapshot would restore an edge that was removed in the meantime.
func Issues(ctx context.Context, st *issuestore.Store) (int, error) {
	root, err := normalizeRepoRoot(st.RepoPath())
	if err != nil {
		return 0, err
	}
	count, sum, err := writeIssuesJSONLTo(ctx, st, filepath.Join(root, ".fabrik", "export", "issues.jsonl"))
	if err != nil {
		return 0, err
	}
	return count, st.SetSyncHash(ctx, issuesSourceKey(repoStorageKey(root)), sum)
}

// IssuesTo writes the issues snapshot to an explicit path (used by orphan
// sync-branch worktrees so the active repo tree stays untouched).
func IssuesTo(ctx context.Context, st Store, path string) (int, error) {
	count, _, err := writeIssuesJSONLTo(ctx, st, path)
	return count, err
}

// writeIssuesJSONLTo returns the number of issues and the SHA-256 of the snapshot.
func writeIssuesJSONLTo(ctx context.Context, st Store, path string) (int, string, error) {
	issues, err := st.List(ctx, "")
	if err != nil {
		return 0, "", err
	}
	deps, err := st.IssueDeps(ctx)
	if err != nil {
		return 0, "", err
	}
	byBlocked := map[string][]issuestore.Dep{}
	for _, d := range deps {
		byBlocked[d.BlockedID] = append(byBlocked[d.BlockedID], d)
	}
	if merr := os.MkdirAll(filepath.Dir(path), fileutil.DirPerm); merr != nil {
		return 0, "", merr
	}
	cleanPath := filepath.Clean(path)
	tmp, err := os.CreateTemp(filepath.Dir(cleanPath), "."+filepath.Base(cleanPath)+".*.tmp")
	if err != nil {
		return 0, "", err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName) //nolint:errcheck // best-effort temp cleanup
		}
	}()
	if chmodErr := tmp.Chmod(fileutil.ConfigPerm); chmodErr != nil {
		_ = tmp.Close() //nolint:errcheck // preserve chmod error
		return 0, "", chmodErr
	}
	sum := sha256.New()
	enc := json.NewEncoder(io.MultiWriter(tmp, sum))
	for _, iss := range issues {
		notes, err := st.IssueNotes(ctx, iss.ID)
		if err != nil {
			_ = tmp.Close() //nolint:errcheck // preserve notes error
			return 0, "", err
		}
		comments, cerr := st.ListComments(ctx, iss.ID)
		if cerr != nil {
			_ = tmp.Close() //nolint:errcheck // preserve comments error
			return 0, "", cerr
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
			_ = tmp.Close() //nolint:errcheck // preserve encode error
			return 0, "", err
		}
	}
	if syncErr := tmp.Sync(); syncErr != nil {
		_ = tmp.Close() //nolint:errcheck // preserve sync error
		return 0, "", syncErr
	}
	if closeErr := tmp.Close(); closeErr != nil {
		return 0, "", closeErr
	}
	if renameErr := os.Rename(tmpName, cleanPath); renameErr != nil {
		return 0, "", renameErr
	}
	cleanup = false
	return len(issues), hex.EncodeToString(sum.Sum(nil)), nil
}
