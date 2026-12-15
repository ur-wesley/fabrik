package scheduler

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func TestCloseIssueForJobDefaultsActorToCanvasQueue(t *testing.T) {
	ctx := context.Background()
	repo := t.TempDir()
	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	iss, err := st.Create(ctx, issuestore.CreateInput{Title: "Queue owned", Kind: "task"})
	require.NoError(t, err)
	_, err = st.Claim(ctx, iss.ID, "canvas-queue")
	require.NoError(t, err)
	require.NoError(t, st.Close())

	require.NoError(t, CloseIssueForJob(ctx, repo, iss.ID, "done", ""))

	st2, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	defer func() { require.NoError(t, st2.Close()) }()
	got, err := st2.Get(ctx, iss.ID)
	require.NoError(t, err)
	require.Equal(t, "done", got.Status)
}
