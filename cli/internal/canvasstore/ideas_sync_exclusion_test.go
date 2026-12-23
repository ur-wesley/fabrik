package canvasstore

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/ideas"
)

// Ideas are machine-local: no idea table name and no idea text may ever reach a
// canvas sync snapshot.
func TestIdeaTablesExcludedFromSyncSnapshot(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()

	sheet, err := SaveIdeaSheet(ctx, ideas.SaveSheetInput{
		Paragraphs: ideaTestParagraphs("SECRET-IDEA-BODY mit Umlauten"),
	})
	require.NoError(t, err)
	ideaID := sheet.Ideas[0].ID
	require.NoError(t, AddIdeaTag(ctx, ideaID, "geheim"))
	_, err = SaveIdeaSettings(ctx, ideas.Settings{
		AIEnabled: true, NoticeSeen: true, AutoNudges: true, Provider: "p", Model: "m", DailyLimit: 50,
	})
	require.NoError(t, err)
	require.NoError(t, RecordIdeaAIRun(ctx, time.Now(), 1, "letzter Fehler"))

	saved, err := SaveIdeaNudges(ctx, ideas.Nudges{
		IdeaID: ideaID, Revision: 1, Questions: []string{"SECRET-NUDGE"}, Directions: []string{},
	})
	require.NoError(t, err)
	require.True(t, saved)

	repo := t.TempDir()
	project, err := CreateProject(ctx, "Sync project", repo)
	require.NoError(t, err)
	board, err := CreateBoard(ctx, project.ID, "Sync-Board")
	require.NoError(t, err)
	_, err = CreateThought(ctx, board.ID, ThoughtInput{
		Kind: ThoughtKindIdea, Title: "Portable thought", Body: "portable body",
	})
	require.NoError(t, err)

	db, err := ensureDB(ctx)
	require.NoError(t, err)
	var ideaRows int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ideas`).Scan(&ideaRows))
	releaseDB(db)
	require.Equal(t, 1, ideaRows, "the idea exists locally")

	globalPath := filepath.Join(t.TempDir(), "canvas-global.jsonl")
	n, err := ExportGlobalCanvas(ctx, globalPath)
	require.NoError(t, err)
	require.Greater(t, n, 0)

	repoPath := filepath.Join(repo, ".fabrik", "export", "canvas.jsonl")
	n, err = ExportRepoCanvas(ctx, repo)
	require.NoError(t, err)
	require.Greater(t, n, 0)

	for _, path := range []string{globalPath, repoPath} {
		body, readErr := os.ReadFile(filepath.Clean(path))
		require.NoError(t, readErr)
		text := string(body)
		assert.Contains(t, text, "Sync-Board")
		for _, forbidden := range []string{
			"SECRET-IDEA-BODY",
			"SECRET-NUDGE",
			ideaID,
			sheet.ID,
			"geheim",
			"idea_sheets",
			"idea_tags",
			"idea_links",
			"idea_ai_runs",
			"idea_settings",
			"idea_",
		} {
			assert.NotContains(t, text, forbidden, "%s leaked into %s", forbidden, path)
		}
	}
}
