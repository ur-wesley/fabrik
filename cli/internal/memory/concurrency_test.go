package memory

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSessionStartConcurrentSameActorReturnsExisting(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FABRIK_MEMORY_DIR", dir)
	ctx := context.Background()

	const workers = 8
	type result struct {
		err error
		res SessionStartResult
	}
	out := make(chan result, workers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			r, err := SessionStart(ctx, "shared-actor")
			out <- result{res: r, err: err}
		}()
	}
	wg.Wait()
	close(out)

	var id string
	created := 0
	for item := range out {
		require.NoError(t, item.err)
		if item.res.Created {
			created++
		}
		if id == "" {
			id = item.res.ID
		}
		assert.Equal(t, id, item.res.ID, "all concurrent SessionStart calls must agree on the open session")
	}
	assert.Equal(t, 1, created, "exactly one caller creates the session")
}

func TestUpdateTombstonedRaceReturnsNotFoundAndSkipsFTS(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FABRIK_MEMORY_DIR", dir)
	ctx := context.Background()

	saved, err := Save(ctx, SaveOptions{Title: "Original title", Body: "Original body", Kind: "decision"})
	require.NoError(t, err)

	newTitle := "Updated title"
	_, err = updateWithHook(ctx, UpdateOptions{ID: saved.ID, Title: &newTitle},
		func(hctx context.Context, tx *sql.Tx, id string) error {
			_, execErr := tx.ExecContext(hctx,
				`UPDATE observations SET deleted_at = ? WHERE id = ?`,
				time.Now().UTC().Format(time.RFC3339), id)
			return execErr
		})
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrNotFound), "tombstoned row must surface ErrNotFound, got %v", err)

	got, err := Get(ctx, saved.ID)
	require.NoError(t, err)
	assert.Equal(t, "Original title", got.Title, "failed update must roll back to the original row")

	oldMatches, err := Search(ctx, SearchOptions{Query: "Original"})
	require.NoError(t, err)
	assert.Len(t, oldMatches, 1, "original FTS entry must survive rollback")

	newMatches, err := Search(ctx, SearchOptions{Query: "Updated"})
	require.NoError(t, err)
	assert.Empty(t, newMatches, "failed update must not insert an FTS entry")
}

func TestSaveRetriesOnIDCollision(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FABRIK_MEMORY_DIR", dir)
	ctx := context.Background()

	existing, err := Save(ctx, SaveOptions{Title: "First", Body: "body one", Kind: "decision"})
	require.NoError(t, err)

	ids := []string{existing.ID, "o-ffffffffffffffff"}
	calls := 0
	second, err := saveWithID(ctx, SaveOptions{Title: "Second", Body: "body two", Kind: "decision"},
		func(prefix string) (string, error) {
			assert.Equal(t, "o-", prefix)
			id := ids[calls]
			calls++
			return id, nil
		})
	require.NoError(t, err)
	assert.Equal(t, 2, calls, "collision must trigger one retry with a fresh id")
	assert.Equal(t, "o-ffffffffffffffff", second.ID)

	got, err := Get(ctx, second.ID)
	require.NoError(t, err)
	assert.Equal(t, "Second", got.Title)
}

func TestSessionStartRetriesOnIDCollision(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FABRIK_MEMORY_DIR", dir)
	ctx := context.Background()

	alice, err := SessionStart(ctx, "alice")
	require.NoError(t, err)

	ids := []string{alice.ID, "s-ffffffffffffffff"}
	calls := 0
	bob, err := sessionStartWithID(ctx, "bob", func(prefix string) (string, error) {
		assert.Equal(t, "s-", prefix)
		id := ids[calls]
		calls++
		return id, nil
	})
	require.NoError(t, err)
	assert.True(t, bob.Created)
	assert.Equal(t, 2, calls)
	assert.Equal(t, "s-ffffffffffffffff", bob.ID)
}

func TestSaveAttributesOpenSessionByActor(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FABRIK_MEMORY_DIR", dir)
	ctx := context.Background()

	aliceSession, err := SessionStart(ctx, "alice")
	require.NoError(t, err)
	bobSession, err := SessionStart(ctx, "bob")
	require.NoError(t, err)

	db, err := DB(ctx)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `UPDATE sessions SET started_at = ? WHERE id = ?`,
		"2026-01-01T00:00:01Z", aliceSession.ID)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `UPDATE sessions SET started_at = ? WHERE id = ?`,
		"2026-01-01T00:00:02Z", bobSession.ID)
	require.NoError(t, err)
	CloseDB(db)

	aliceObs, err := Save(ctx, SaveOptions{Title: "Alice", Body: "a", Kind: "decision", Actor: "alice"})
	require.NoError(t, err)
	require.NotNil(t, aliceObs.SessionID)
	assert.Equal(t, aliceSession.ID, *aliceObs.SessionID)

	bobObs, err := Save(ctx, SaveOptions{Title: "Bob", Body: "b", Kind: "decision", Actor: " bob "})
	require.NoError(t, err)
	require.NotNil(t, bobObs.SessionID)
	assert.Equal(t, bobSession.ID, *bobObs.SessionID)

	charlieObs, err := Save(ctx, SaveOptions{Title: "Charlie", Body: "c", Kind: "decision", Actor: "charlie"})
	require.NoError(t, err)
	assert.Nil(t, charlieObs.SessionID, "unknown actor must not inherit another actor's session")

	unspecified, err := Save(ctx, SaveOptions{Title: "Unspecified", Body: "u", Kind: "decision"})
	require.NoError(t, err)
	require.NotNil(t, unspecified.SessionID)
	assert.Equal(t, bobSession.ID, *unspecified.SessionID, "empty actor falls back to most recent open session")
}

func TestOpenSessionQueriesPreferMostRecentlyStarted(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FABRIK_MEMORY_DIR", dir)
	ctx := context.Background()

	first, err := SessionStart(ctx, "alice")
	require.NoError(t, err)

	db, err := DB(ctx)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `DROP INDEX IF EXISTS sessions_actor_open`)
	if err != nil {
		CloseDB(db)
		require.NoError(t, err)
	}
	_, err = db.ExecContext(ctx, `
		INSERT INTO sessions (id, actor, started_at) VALUES (?, ?, ?)`,
		"s-newer", "alice", "2099-01-01T00:00:00Z")
	CloseDB(db)
	require.NoError(t, err)

	summary, err := SessionSummary(ctx, SessionSummaryOptions{
		Actor: "alice", GoalSet: true, Goal: "latest session",
	})
	require.NoError(t, err)
	assert.Equal(t, "s-newer", summary.ID)

	ended, err := SessionEnd(ctx, "alice")
	require.NoError(t, err)
	assert.Equal(t, "s-newer", ended.ID)

	_ = first
}
