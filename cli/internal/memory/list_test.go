package memory

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListPaging(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FABRIK_MEMORY_DIR", dir)
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		_, err := Save(ctx, SaveOptions{Title: "t", Body: "b", Kind: "discovery"})
		require.NoError(t, err)
	}

	page0, err := List(ctx, ListOptions{Limit: 2, Offset: 0})
	require.NoError(t, err)
	require.Len(t, page0.Observations, 2)
	assert.Equal(t, 3, page0.Total)

	page1, err := List(ctx, ListOptions{Limit: 2, Offset: 2})
	require.NoError(t, err)
	require.Len(t, page1.Observations, 1)
	assert.Equal(t, 3, page1.Total)
}

func TestListKindFilter(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FABRIK_MEMORY_DIR", dir)
	ctx := context.Background()
	_, err := Save(ctx, SaveOptions{Title: "d", Body: "b", Kind: "decision"})
	require.NoError(t, err)
	_, err = Save(ctx, SaveOptions{Title: "x", Body: "b", Kind: "discovery"})
	require.NoError(t, err)

	r, err := List(ctx, ListOptions{Kind: "decision"})
	require.NoError(t, err)
	require.Len(t, r.Observations, 1)
	assert.Equal(t, "decision", r.Observations[0].Kind)
	assert.Equal(t, 1, r.Total)
}

func TestListProjectPathNormalization(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FABRIK_MEMORY_DIR", dir)
	ctx := context.Background()

	db, err := ensureDB(ctx)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `
		INSERT INTO observations (id, project, kind, title, body, created_at)
		VALUES ('o-win1', 'C:/Arbeit/project-vault', 'decision', 'Vault rule', 'body', '2026-11-26T10:00:00Z')
	`)
	require.NoError(t, err)
	releaseDB(db)

	for _, query := range []string{`C:\Arbeit\project-vault`, `c:\Arbeit\project-vault\`, `C:/Arbeit/project-vault`} {
		r, listErr := List(ctx, ListOptions{Project: query})
		require.NoError(t, listErr, "query=%q", query)
		require.Len(t, r.Observations, 1, "query=%q", query)
		assert.Equal(t, "o-win1", r.Observations[0].ID)
		assert.Equal(t, 1, r.Total)
	}

	_, err = List(ctx, ListOptions{Project: "nonexistent-project"})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrProjectNotFound)
}
