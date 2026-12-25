package canvasapi

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupIdeasTest isolates the canvas store and environment for one ideas test.
func setupIdeasTest(t *testing.T) context.Context {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	ResetForTest()
	t.Cleanup(func() {
		SetIdeasRunner(nil)
		ResetForTest()
	})
	return context.Background()
}

func TestIdeasFacadeSaveGetListAndConflict(t *testing.T) {
	ctx := setupIdeasTest(t)
	sheet, err := SaveIdeaSheet(ctx, SaveIdeaSheetData{Paragraphs: []IdeaParagraph{
		{Body: "Erster Gedanke über Fokus"},
		{Body: "Zweiter Gedanke über Zeit"},
	}})
	require.NoError(t, err)
	require.Len(t, sheet.Ideas, 2)
	require.Equal(t, 1, sheet.Revision)

	got, err := GetIdeaSheet(ctx, sheet.ID)
	require.NoError(t, err)
	assert.Equal(t, sheet.ID, got.ID)
	assert.Len(t, got.Ideas, 2)

	snap, err := ListIdeas(ctx)
	require.NoError(t, err)
	assert.Len(t, snap.Ideas, 2)

	require.NoError(t, SetIdeaPositions(ctx, []IdeaPosition{{ID: sheet.Ideas[0].ID, X: 10, Y: 20, Pinned: true}}))
	require.NoError(t, VisitIdea(ctx, sheet.Ideas[0].ID))
	require.NoError(t, AddIdeaTag(ctx, sheet.Ideas[0].ID, "#Fokus"))
	require.NoError(t, RemoveIdeaTag(ctx, sheet.Ideas[0].ID, "Fokus"))
	require.NoError(t, LinkIdeas(ctx, sheet.Ideas[0].ID, sheet.Ideas[1].ID))
	require.NoError(t, UnlinkIdeas(ctx, sheet.Ideas[0].ID, sheet.Ideas[1].ID))
	require.NoError(t, DismissIdeaQuestion(ctx, sheet.Ideas[0].ID))
	require.NoError(t, SetIdeaPromoted(ctx, sheet.Ideas[0].ID, "task", "task-1"))
	require.NoError(t, DeleteIdea(ctx, sheet.Ideas[1].ID))
	require.NoError(t, RestoreIdea(ctx, sheet.Ideas[1].ID))

	_, err = SaveIdeaSheet(ctx, SaveIdeaSheetData{
		SheetID:      sheet.ID,
		BaseRevision: 0,
		Paragraphs:   []IdeaParagraph{{Body: "veraltet"}},
	})
	require.Error(t, err)
	assert.True(t, strings.HasPrefix(err.Error(), "fabrik: idea sheet conflict"), "err = %q", err.Error())
}

func TestExportIdeasMarkdownDatedFolderUniqueNames(t *testing.T) {
	ctx := setupIdeasTest(t)
	sheet, err := SaveIdeaSheet(ctx, SaveIdeaSheetData{Paragraphs: []IdeaParagraph{
		{Body: "Beim Joggen kommen mir die besten Ideen"},
		{Body: "Geheimer privater Gedanke"},
	}})
	require.NoError(t, err)
	require.Len(t, sheet.Ideas, 2)
	privateID := sheet.Ideas[1].ID
	require.NoError(t, SetIdeaPrivate(ctx, privateID, true))
	require.NoError(t, AddIdeaTag(ctx, sheet.Ideas[0].ID, "fokus"))
	require.NoError(t, LinkIdeas(ctx, sheet.Ideas[0].ID, privateID))

	dir := t.TempDir()
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.Local)
	count, err := exportIdeasMarkdownAt(ctx, dir, now)
	require.NoError(t, err)
	assert.Equal(t, 1, count)

	first := filepath.Join(dir, "ideas-2026-12-23", "2026-12-23-"+sheet.ID+".md")
	raw, err := os.ReadFile(first)
	require.NoError(t, err)
	text := string(raw)
	assert.Contains(t, text, "Beim Joggen kommen mir die besten Ideen")
	assert.Contains(t, text, "Geheimer privater Gedanke")
	assert.Contains(t, text, "fokus")
	assert.Contains(t, text, "Connections:")

	count, err = exportIdeasMarkdownAt(ctx, dir, now)
	require.NoError(t, err)
	assert.Equal(t, 1, count)
	second := filepath.Join(dir, "ideas-2026-12-23", "2026-12-23-"+sheet.ID+"-2.md")
	_, err = os.Stat(second)
	require.NoError(t, err)
	after, err := os.ReadFile(first)
	require.NoError(t, err)
	assert.Equal(t, string(raw), string(after), "second export must not overwrite the first file")
}

func TestExportIdeasMarkdownRejectsEmptyDir(t *testing.T) {
	ctx := setupIdeasTest(t)
	_, err := ExportIdeasMarkdown(ctx, "   ")
	require.Error(t, err)
}

func TestIdeaExportFileNameSanitizes(t *testing.T) {
	assert.Equal(t, "2026-12-23-is-abc.md", ideaExportFileName("2026-12-23", "is-abc"))
	assert.Equal(t, "2026-12-23-a-b.md", ideaExportFileName("2026-12-23", "a/b"))
	assert.Equal(t, "2026-12-23-sheet.md", ideaExportFileName("2026-12-23", "  "))
}
