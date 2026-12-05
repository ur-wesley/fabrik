package main

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func TestRepoStartDirUsesFlag(t *testing.T) {
	repo := t.TempDir()
	st, err := issuestore.Open(context.Background(), repo)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	repoDirFlag = repo
	defer func() { repoDirFlag = "" }()

	root, ok := store.RepoRoot(repoStartDir())
	require.True(t, ok)
	require.Equal(t, repo, root)
}
