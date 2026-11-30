package canvasstore

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestG03LinkUnlinkRoundtrip(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()

	// Start virtual: NULL repo_path.
	p, err := CreateProject(ctx, "G03 virtual", "")
	require.NoError(t, err)
	assert.Nil(t, p.RepoPath)
	assert.True(t, IsVirtual(p))

	// Link to a real directory (the temp canvas dir works as an existing dir).
	repoDir := t.TempDir()
	linked, err := LinkRepo(ctx, p.ID, repoDir)
	require.NoError(t, err)
	require.NotNil(t, linked.RepoPath)
	assert.False(t, IsVirtual(linked))
	assert.NoError(t, RequireRepo(linked))

	// Stored path is absolute.
	abs, err := filepath.Abs(repoDir)
	require.NoError(t, err)
	assert.Equal(t, abs, *linked.RepoPath)

	// GetProject reflects the link.
	got, err := GetProject(ctx, p.ID)
	require.NoError(t, err)
	require.NotNil(t, got.RepoPath)
	assert.Equal(t, abs, *got.RepoPath)

	// Unlink back to virtual (NULL).
	unlinked, err := UnlinkRepo(ctx, p.ID)
	require.NoError(t, err)
	assert.Nil(t, unlinked.RepoPath)
	assert.True(t, IsVirtual(unlinked))
}

func TestG03VirtualDetection(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()

	v, err := CreateProject(ctx, "G03 brainstorm", "")
	require.NoError(t, err)
	assert.True(t, IsVirtual(v))

	empty := Project{ID: v.ID, Title: v.Title, RepoPath: strPtrOf("   ")}
	assert.True(t, IsVirtual(empty), "whitespace repo_path counts as virtual")

	repoDir := t.TempDir()
	l, err := CreateProject(ctx, "G03 linked", repoDir)
	require.NoError(t, err)
	// CreateProject stores the raw path; linking normalizes to absolute.
	assert.False(t, IsVirtual(l))

	_ = ctx
}

func TestG03RequireRepoFailsOnVirtual(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()

	v, err := CreateProject(ctx, "G03 needs repo", "")
	require.NoError(t, err)

	err = RequireRepo(v)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "virtual project - link repo first")

	err = RequireLinked(v)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "virtual project - link repo first")

	// After linking, the guard passes.
	linked, err := LinkRepo(ctx, v.ID, t.TempDir())
	require.NoError(t, err)
	assert.NoError(t, RequireRepo(linked))
	assert.NoError(t, RequireLinked(linked))
}

func TestG03LinkRejectsNonexistentDir(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()

	p, err := CreateProject(ctx, "G03 bad link", "")
	require.NoError(t, err)

	missing := filepath.Join(t.TempDir(), "does-not-exist")
	_, err = LinkRepo(ctx, p.ID, missing)
	require.Error(t, err)
	assert.Contains(t, strings.ToLower(err.Error()), "does not exist")

	_, err = LinkRepo(ctx, p.ID, "   ")
	require.Error(t, err)

	// Relative nonexistent path is also rejected.
	_, err = ValidateRepoPath(filepath.Join("no-such-dir-xyz", "sub"))
	require.Error(t, err)

	// Project stays virtual after failed links.
	got, err := GetProject(ctx, p.ID)
	require.NoError(t, err)
	assert.True(t, IsVirtual(got))

	// Link/Unlink on missing projects fail.
	_, err = LinkRepo(ctx, "missing", t.TempDir())
	require.Error(t, err)
	_, err = UnlinkRepo(ctx, "missing")
	require.Error(t, err)
}

func strPtrOf(s string) *string {
	v := s
	return &v
}
