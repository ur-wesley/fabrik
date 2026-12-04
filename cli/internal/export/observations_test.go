package export

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/memory"
)

func exportRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".fabrik"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".fabrik", "issues.db"), nil, 0o600))
	return dir
}

func hashFile(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Clean(path))
	require.NoError(t, err)
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

func TestObservationsForRepoDeterministicAndPortable(t *testing.T) {
	ctx := context.Background()
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	repo := exportRepo(t)
	other := exportRepo(t)

	keep, err := memory.Save(ctx, memory.SaveOptions{
		Title: "Keep me", Body: "alpha body", Kind: "decision", Cwd: repo,
	})
	require.NoError(t, err)
	_, err = memory.Save(ctx, memory.SaveOptions{
		Title: "Delete me", Body: "beta body", Kind: "bugfix", Cwd: repo,
	})
	require.NoError(t, err)
	// The second save returns an id we delete to produce a tombstone.
	res, err := memory.List(ctx, memory.ListOptions{Limit: 10})
	require.NoError(t, err)
	var tombstoneID string
	for _, o := range res.Observations {
		if o.Title == "Delete me" {
			tombstoneID = o.ID
		}
	}
	require.NotEmpty(t, tombstoneID)
	require.NoError(t, memory.Delete(ctx, tombstoneID))

	_, err = memory.Save(ctx, memory.SaveOptions{
		Title: "Prompt capture", Body: "never exported", Kind: "prompt", Cwd: repo,
	})
	require.NoError(t, err)
	_, err = memory.Save(ctx, memory.SaveOptions{
		Title: "Other repo", Body: "outside", Kind: "discovery", Cwd: other,
	})
	require.NoError(t, err)

	first, err := ObservationsForRepo(ctx, repo)
	require.NoError(t, err)
	firstHash := hashFile(t, first.Path)
	second, err := ObservationsForRepo(ctx, repo)
	require.NoError(t, err)
	secondHash := hashFile(t, second.Path)
	assert.Equal(t, firstHash, secondHash, "repeated exports must be byte-identical")
	assert.Equal(t, first.Count, second.Count)

	records := readObservationLines(t, first.Path)
	require.Len(t, records, 2)
	ids := map[string]bool{}
	var sawTombstone, sawKeep bool
	for _, rec := range records {
		assert.Equal(t, "repo", rec.Project)
		assert.NotEqual(t, "prompt", rec.Kind)
		ids[rec.ID] = true
		if rec.DeletedAt != nil {
			sawTombstone = true
			assert.Equal(t, tombstoneID, rec.ID)
		}
		if rec.ID == keep.ID {
			sawKeep = true
		}
	}
	assert.True(t, sawTombstone, "deleted_at tombstone must be exported")
	assert.True(t, sawKeep)
	assert.Len(t, ids, 2)
}

func TestGlobalObservationsDeterministic(t *testing.T) {
	ctx := context.Background()
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	repo := exportRepo(t)
	_, err := memory.Save(ctx, memory.SaveOptions{
		Title: "Global", Body: "global body", Kind: "discovery", Cwd: repo,
	})
	require.NoError(t, err)

	first, err := Observations(ctx)
	require.NoError(t, err)
	second, err := Observations(ctx)
	require.NoError(t, err)
	assert.Equal(t, hashFile(t, first.Path), hashFile(t, second.Path))
	assert.Equal(t, first.Count, second.Count)
}

func readObservationLines(t *testing.T, path string) []memory.Observation {
	t.Helper()
	f, err := os.Open(filepath.Clean(path))
	require.NoError(t, err)
	defer closeQuiet(f)
	var out []memory.Observation
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var rec memory.Observation
		require.NoError(t, json.Unmarshal(line, &rec))
		out = append(out, rec)
	}
	require.NoError(t, sc.Err())
	return out
}
