package memory

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeJSONLForTest(path string, records []Observation) error {
	f, err := os.Create(filepath.Clean(path))
	if err != nil {
		return err
	}
	defer closeQuiet(f)
	enc := json.NewEncoder(f)
	for i := range records {
		if encErr := enc.Encode(records[i]); encErr != nil {
			return encErr
		}
	}
	return nil
}

// syncRepo creates a directory that store.RepoRoot recognizes as a repo.
func syncRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".fabrik"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".fabrik", "issues.db"), nil, 0o600))
	return dir
}

func TestObservationsImportPathPortability(t *testing.T) {
	ctx := context.Background()
	memA := t.TempDir()
	t.Setenv("FABRIK_MEMORY_DIR", memA)
	repoA := syncRepo(t)
	repoB := syncRepo(t)

	saved, err := Save(ctx, SaveOptions{
		Title: "Portable observation",
		Body:  "body lives in repoA",
		Kind:  "decision",
		Cwd:   repoA,
	})
	require.NoError(t, err)
	require.Equal(t, repoA, saved.Project)

	exportPath := filepath.Join(repoA, ".fabrik", "export", "observations.jsonl")
	require.NoError(t, os.MkdirAll(filepath.Dir(exportPath), 0o755))
	records := []Observation{saved}
	records[0].Project = "repo"
	require.NoError(t, writeJSONLForTest(exportPath, records))

	memB := t.TempDir()
	t.Setenv("FABRIK_MEMORY_DIR", memB)
	res, err := ImportObservationsFile(ctx, exportPath, repoB)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Observations)

	got, err := Get(ctx, saved.ID)
	require.NoError(t, err)
	assert.Equal(t, repoB, got.Project)
	assert.Equal(t, "Portable observation", got.Title)
}

func TestObservationsImportTombstonePropagatesAndClearsFTS(t *testing.T) {
	ctx := context.Background()
	memA := t.TempDir()
	t.Setenv("FABRIK_MEMORY_DIR", memA)
	repoA := syncRepo(t)
	repoB := syncRepo(t)

	saved, err := Save(ctx, SaveOptions{
		Title: "Unique tombstone needle",
		Body:  "zebra-quasar token",
		Kind:  "bugfix",
		Cwd:   repoA,
	})
	require.NoError(t, err)

	memB := t.TempDir()
	t.Setenv("FABRIK_MEMORY_DIR", memB)
	res, err := ImportObservationsRecords(ctx, []Observation{{
		ID:        saved.ID,
		Project:   "repo",
		Kind:      saved.Kind,
		Title:     saved.Title,
		Body:      saved.Body,
		CreatedAt: saved.CreatedAt,
		UpdatedAt: saved.UpdatedAt,
	}}, repoB)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Observations)

	matches, err := Search(ctx, SearchOptions{Query: "zebra-quasar"})
	require.NoError(t, err)
	require.Len(t, matches, 1)

	// Clone A deletes the observation; its tombstone must win in clone B.
	t.Setenv("FABRIK_MEMORY_DIR", memA)
	require.NoError(t, Delete(ctx, saved.ID))

	deleted := "2026-12-04T18:00:00Z"
	if !timestampAfter(deleted, saved.UpdatedAt) {
		deleted = "2999-01-01T00:00:00Z"
	}
	t.Setenv("FABRIK_MEMORY_DIR", memB)
	res, err = ImportObservationsRecords(ctx, []Observation{{
		ID:        saved.ID,
		Project:   "repo",
		Kind:      saved.Kind,
		Title:     saved.Title,
		Body:      saved.Body,
		CreatedAt: saved.CreatedAt,
		UpdatedAt: deleted,
		DeletedAt: &deleted,
	}}, repoB)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Deleted)

	t.Setenv("FABRIK_MEMORY_DIR", memB)
	matches, err = Search(ctx, SearchOptions{Query: "zebra-quasar"})
	require.NoError(t, err)
	assert.Empty(t, matches)

	db, err := DB(ctx)
	require.NoError(t, err)
	defer CloseDB(db)
	var deletedAt string
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT COALESCE(deleted_at, '') FROM observations WHERE id = ?`, saved.ID,
	).Scan(&deletedAt))
	assert.Equal(t, deleted, deletedAt)
}

func TestObservationsImportLastWriteWins(t *testing.T) {
	ctx := context.Background()
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	repo := syncRepo(t)

	saved, err := Save(ctx, SaveOptions{
		Title: "LWW target", Body: "original", Kind: "discovery", Cwd: repo,
	})
	require.NoError(t, err)

	older := "2000-01-01T00:00:00Z"
	res, err := ImportObservationsRecords(ctx, []Observation{{
		ID: saved.ID, Project: "repo", Kind: saved.Kind,
		Title: "stale", Body: "stale", CreatedAt: saved.CreatedAt, UpdatedAt: older,
	}}, repo)
	require.NoError(t, err)
	assert.Equal(t, 1, res.ObservationsPresent)
	got, err := Get(ctx, saved.ID)
	require.NoError(t, err)
	assert.Equal(t, "LWW target", got.Title)

	newer := "2999-01-01T00:00:00Z"
	res, err = ImportObservationsRecords(ctx, []Observation{{
		ID: saved.ID, Project: "repo", Kind: saved.Kind,
		Title: "winner", Body: "newer body", CreatedAt: saved.CreatedAt, UpdatedAt: newer,
	}}, repo)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Observations)
	got, err = Get(ctx, saved.ID)
	require.NoError(t, err)
	assert.Equal(t, "winner", got.Title)
	assert.Equal(t, "newer body", got.Body)
	assert.Equal(t, newer, got.UpdatedAt)
}

func TestSyncHashRoundTrip(t *testing.T) {
	ctx := context.Background()
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())

	sum, err := GetSyncHash(ctx, "repo/.fabrik/export/observations.jsonl")
	require.NoError(t, err)
	assert.Empty(t, sum)

	require.NoError(t, SetSyncHash(ctx, "repo/.fabrik/export/observations.jsonl", "abc123"))
	sum, err = GetSyncHash(ctx, "repo/.fabrik/export/observations.jsonl")
	require.NoError(t, err)
	assert.Equal(t, "abc123", sum)

	require.NoError(t, SetSyncHash(ctx, "repo/.fabrik/export/observations.jsonl", "def456"))
	sum, err = GetSyncHash(ctx, "repo/.fabrik/export/observations.jsonl")
	require.NoError(t, err)
	assert.Equal(t, "def456", sum)
}
