package graph

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func setupGraphRepo(t *testing.T) string {
	dir := t.TempDir()
	src := filepath.Join("testdata", "callgraph")
	require.NoError(t, copyDir(src, dir))
	st, err := issuestore.Open(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	return dir
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

func TestBuildCallgraph(t *testing.T) {
	dir := setupGraphRepo(t)
	db, err := Open(context.Background(), dir)
	require.NoError(t, err)
	defer closeGraphDB(db)

	r, err := db.Build(context.Background())
	require.NoError(t, err)
	assert.GreaterOrEqual(t, r.Parsed, 2)
	// Other() has zero resolution candidates: dropped per spec 2.3,
	// counted in the build stats, never stored as a label edge.
	assert.Equal(t, 1, r.UnresolvedCalls)

	var helperID string
	err = db.sql.QueryRowContext(context.Background(), `SELECT id FROM nodes WHERE name = 'Helper'`).Scan(&helperID)
	require.NoError(t, err)
	assert.Equal(t, "sym:pkg/lib/lib.go:Helper", helperID)

	var extracted int
	err = db.sql.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM edges
		WHERE kind = 'calls' AND confidence = 'extracted' AND dst = ?`, helperID).Scan(&extracted)
	require.NoError(t, err)
	assert.Equal(t, 1, extracted)

	var dangling int
	err = db.sql.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM edges WHERE dst = ''`).Scan(&dangling)
	require.NoError(t, err)
	assert.Equal(t, 0, dangling, "v3 stores no unresolved edges")
}

func TestBuildJavaCallgraph(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join("testdata", "jvm")
	require.NoError(t, copyDir(src, dir))
	st, err := issuestore.Open(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	db, err := Open(context.Background(), dir)
	require.NoError(t, err)
	defer closeGraphDB(db)
	_, err = db.Build(context.Background())
	require.NoError(t, err)
	var helperID string
	err = db.sql.QueryRowContext(context.Background(), `SELECT id FROM nodes WHERE name = 'helper'`).Scan(&helperID)
	require.NoError(t, err)
	var extracted int
	err = db.sql.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM edges
		WHERE kind = 'calls' AND confidence = 'extracted' AND dst = ?`, helperID).Scan(&extracted)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, extracted, 1)
}

func TestStructEdgeConfidence(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join("testdata", "csharp")
	require.NoError(t, copyDir(src, dir))
	st, err := issuestore.Open(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	db, err := Open(context.Background(), dir)
	require.NoError(t, err)
	defer closeGraphDB(db)
	_, err = db.Build(context.Background())
	require.NoError(t, err)
	var bad int
	err = db.sql.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM edges
		WHERE kind IN ('inherits','implements','member')
		AND confidence NOT IN ('extracted','inferred','ambiguous')`).Scan(&bad)
	require.NoError(t, err)
	assert.Equal(t, 0, bad)
	var badWeight int
	err = db.sql.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM edges
		WHERE kind IN ('inherits','implements','member') AND weight <= 0`).Scan(&badWeight)
	require.NoError(t, err)
	assert.Equal(t, 0, badWeight)
}

func TestBuildCSharpCallgraph(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join("testdata", "csharp")
	require.NoError(t, copyDir(src, dir))
	st, err := issuestore.Open(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	db, err := Open(context.Background(), dir)
	require.NoError(t, err)
	defer closeGraphDB(db)
	_, err = db.Build(context.Background())
	require.NoError(t, err)
	var helperID string
	err = db.sql.QueryRowContext(context.Background(), `SELECT id FROM nodes WHERE name = 'Helper'`).Scan(&helperID)
	require.NoError(t, err)
	var extracted int
	err = db.sql.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM edges
		WHERE kind = 'calls' AND confidence = 'extracted' AND dst = ?`, helperID).Scan(&extracted)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, extracted, 1)
}

func TestSmartNotIndexed(t *testing.T) {
	dir := t.TempDir()
	st, err := issuestore.Open(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	db, err := Open(context.Background(), dir)
	require.NoError(t, err)
	defer closeGraphDB(db)
	_, err = db.Smart(context.Background(), "Run", ReadOpts{})
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrEmpty), "unindexed repo names graph build, got: %v", err)
}

func itoa(i int) string {
	return fmt.Sprintf("%02d", i)
}
