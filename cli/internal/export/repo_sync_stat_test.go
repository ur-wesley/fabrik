package export

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// mustNoErr and requireNoErrB keep the benchmark free of testing.T-only helpers.
func mustNoErr(b *testing.B, err error) {
	b.Helper()
	if err != nil {
		b.Fatal(err)
	}
}

func requireNoErrB(b *testing.B, err error) {
	b.Helper()
	mustNoErr(b, err)
}

// newImportFixture builds a source repo with an exported issues.jsonl plus a
// target repo (own issues.db, auto_import on) that receives the snapshot.
func newImportFixture(t *testing.T) (source, target string) {
	t.Helper()
	ctx := context.Background()
	source = t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(source, ".fabrik"), 0o755))
	createExportedIssue(t, ctx, source, "stat cached issue")

	target = t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(target, ".fabrik"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(target, ".fabrik", "issues.db"), nil, 0o600))
	writeSyncConfig(t, target, "", true, false, false, true)
	copyFileTo(t, filepath.Join(source, ".fabrik", "export", "issues.jsonl"),
		filepath.Join(target, ".fabrik", "export", "issues.jsonl"))
	return source, target
}

// TestImportRepoIfChangedStatCache covers the warm no-op path: an unchanged
// stat fingerprint answers without hashing or opening any store, while every
// observable change falls back to the hash/import path.
func TestImportRepoIfChangedStatCache(t *testing.T) {
	ctx := context.Background()
	t.Setenv("FABRIK_DATA_DIR", t.TempDir())
	t.Setenv("FABRIK_MEMORY_DIR", "")
	t.Setenv("FABRIK_CANVAS_DIR", "")
	ResetImportStatCacheForTest()
	t.Cleanup(ResetImportStatCacheForTest)

	_, target := newImportFixture(t)

	first, err := ImportRepoIfChanged(ctx, target)
	require.NoError(t, err)
	assert.Contains(t, first.Imported, "issues")
	assert.False(t, first.NoOp)
	assert.Zero(t, ImportStatCacheHits())

	warm, err := ImportRepoIfChanged(ctx, target)
	require.NoError(t, err)
	assert.True(t, warm.NoOp)
	assert.Contains(t, warm.Skipped, "issues:unchanged")
	assert.Equal(t, int64(1), ImportStatCacheHits(), "second call must answer from the stat cache")

	// A changed snapshot invalidates the fingerprint and imports again.
	source2 := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(source2, ".fabrik"), 0o755))
	createExportedIssue(t, ctx, source2, "second stat cached issue")
	copyFileTo(t, filepath.Join(source2, ".fabrik", "export", "issues.jsonl"),
		filepath.Join(target, ".fabrik", "export", "issues.jsonl"))

	changed, err := ImportRepoIfChanged(ctx, target)
	require.NoError(t, err)
	assert.Contains(t, changed.Imported, "issues", "a changed snapshot must be imported")
	assert.Equal(t, int64(1), ImportStatCacheHits(), "changed fingerprint bypasses the cache")

	// Deleting a tracked snapshot also invalidates the fingerprint.
	require.NoError(t, os.Remove(filepath.Join(target, ".fabrik", "export", "issues.jsonl")))
	missing, err := ImportRepoIfChanged(ctx, target)
	require.NoError(t, err)
	assert.True(t, missing.NoOp)
	assert.Contains(t, missing.Skipped, "issues:missing")
}

// TestImportRepoIfChangedStatCacheConfigChange proves config.toml participates in
// the fingerprint: disabling auto_import is honoured on the very next call.
func TestImportRepoIfChangedStatCacheConfigChange(t *testing.T) {
	ctx := context.Background()
	t.Setenv("FABRIK_DATA_DIR", t.TempDir())
	t.Setenv("FABRIK_MEMORY_DIR", "")
	t.Setenv("FABRIK_CANVAS_DIR", "")
	ResetImportStatCacheForTest()
	t.Cleanup(ResetImportStatCacheForTest)

	_, target := newImportFixture(t)
	_, err := ImportRepoIfChanged(ctx, target)
	require.NoError(t, err)
	_, err = ImportRepoIfChanged(ctx, target)
	require.NoError(t, err)
	require.Equal(t, int64(1), ImportStatCacheHits())

	writeSyncConfig(t, target, "", true, false, false, false)
	disabled, err := ImportRepoIfChanged(ctx, target)
	require.NoError(t, err)
	assert.True(t, disabled.NoOp)
	assert.Contains(t, disabled.Skipped, "auto_import disabled")
	assert.Equal(t, int64(1), ImportStatCacheHits(), "config change must re-read the config")
}

func BenchmarkImportRepoIfChangedWarm(b *testing.B) {
	ctx := context.Background()
	b.Setenv("FABRIK_DATA_DIR", b.TempDir())
	b.Setenv("FABRIK_MEMORY_DIR", "")
	b.Setenv("FABRIK_CANVAS_DIR", "")
	ResetImportStatCacheForTest()
	b.Cleanup(ResetImportStatCacheForTest)

	source := b.TempDir()
	mustNoErr(b, os.MkdirAll(filepath.Join(source, ".fabrik"), 0o755))
	st, err := issuestore.Open(ctx, source)
	mustNoErr(b, err)
	_, err = st.Create(ctx, issuestore.CreateInput{
		Title: "bench issue", Body: "body", Kind: "task", Status: "open",
	})
	mustNoErr(b, err)
	_, err = st.ExportIssues(ctx)
	mustNoErr(b, err)
	mustNoErr(b, st.Close())

	target := b.TempDir()
	mustNoErr(b, os.MkdirAll(filepath.Join(target, ".fabrik"), 0o755))
	mustNoErr(b, os.WriteFile(filepath.Join(target, ".fabrik", "issues.db"), nil, 0o600))
	config := "[sync]\nissues = true\nmemory = false\ncanvas = false\n" +
		"auto_import = true\nauto_export = true\n"
	mustNoErr(b, os.WriteFile(filepath.Join(target, ".fabrik", "config.toml"), []byte(config), 0o644))
	snapshot, err := os.ReadFile(filepath.Join(source, ".fabrik", "export", "issues.jsonl"))
	mustNoErr(b, err)
	requireNoErrB(b, os.MkdirAll(filepath.Join(target, ".fabrik", "export"), 0o755))
	mustNoErr(b, os.WriteFile(filepath.Join(target, ".fabrik", "export", "issues.jsonl"), snapshot, 0o644))

	if _, err := ImportRepoIfChanged(ctx, target); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for range b.N {
		res, importErr := ImportRepoIfChanged(ctx, target)
		if importErr != nil {
			b.Fatal(importErr)
		}
		if !res.NoOp {
			b.Fatal("warm import must be a no-op")
		}
	}
}

// BenchmarkImportRepoIfChangedHashPath forces the pre-optimization behavior by
// clearing the stat cache every iteration: SHA-256 of every snapshot plus up to
// three SQLite opens.
func BenchmarkImportRepoIfChangedHashPath(b *testing.B) {
	ctx := context.Background()
	b.Setenv("FABRIK_DATA_DIR", b.TempDir())
	b.Setenv("FABRIK_MEMORY_DIR", "")
	b.Setenv("FABRIK_CANVAS_DIR", "")

	source := b.TempDir()
	mustNoErr(b, os.MkdirAll(filepath.Join(source, ".fabrik"), 0o755))
	st, err := issuestore.Open(ctx, source)
	mustNoErr(b, err)
	_, err = st.Create(ctx, issuestore.CreateInput{
		Title: "bench issue", Body: "body", Kind: "task", Status: "open",
	})
	mustNoErr(b, err)
	_, err = st.ExportIssues(ctx)
	mustNoErr(b, err)
	mustNoErr(b, st.Close())

	target := b.TempDir()
	mustNoErr(b, os.MkdirAll(filepath.Join(target, ".fabrik"), 0o755))
	mustNoErr(b, os.WriteFile(filepath.Join(target, ".fabrik", "issues.db"), nil, 0o600))
	config := "[sync]\nissues = true\nmemory = false\ncanvas = false\n" +
		"auto_import = true\nauto_export = true\n"
	mustNoErr(b, os.WriteFile(filepath.Join(target, ".fabrik", "config.toml"), []byte(config), 0o644))
	snapshot, err := os.ReadFile(filepath.Join(source, ".fabrik", "export", "issues.jsonl"))
	mustNoErr(b, err)
	requireNoErrB(b, os.MkdirAll(filepath.Join(target, ".fabrik", "export"), 0o755))
	mustNoErr(b, os.WriteFile(filepath.Join(target, ".fabrik", "export", "issues.jsonl"), snapshot, 0o644))

	if _, err := ImportRepoIfChanged(ctx, target); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for range b.N {
		ResetImportStatCacheForTest()
		if _, importErr := ImportRepoIfChanged(ctx, target); importErr != nil {
			b.Fatal(importErr)
		}
	}
}
