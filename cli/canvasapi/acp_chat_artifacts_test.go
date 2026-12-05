package canvasapi

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func TestClassifyArtifactPath(t *testing.T) {
	userFacing := &canvasacp.ArtifactEvent{Path: "x", UserFacing: true}
	feedback := &canvasacp.ArtifactEvent{Path: "x", RequestFeedback: true}
	cases := []struct {
		name string
		path string
		meta *canvasacp.ArtifactEvent
		want string
	}{
		{"fabrik spec", ".fabrik/specs/demo.md", nil, "plan"},
		{"plans dir", "plans/rollout.md", nil, "plan"},
		{"plan dir singular", "plan/rollout.md", nil, "plan"},
		{"plan name", "docs/implementation_plan.md", nil, "plan"},
		{"spec name", "notes/spec-v2.md", nil, "plan"},
		{"rfc name", "notes/rfc-auth.md", nil, "plan"},
		{"adr name", "notes/adr-001.md", nil, "plan"},
		{"claude plans", ".claude/plans/abc.md", nil, "plan"},
		{"cursor plans", ".cursor/plans/abc.md", nil, "plan"},
		{"request feedback forces plan", "notes/random.md", feedback, "plan"},
		{"request feedback on source", "main.go", feedback, "plan"},
		{"walkthrough", "notes/walkthrough.md", nil, "walkthrough"},
		{"walkthrough suffix", "notes/demo-walkthrough-v2.md", nil, "walkthrough"},
		{"summary user facing", "notes/sprint-summary.md", userFacing, "walkthrough"},
		{"fabrik docs", ".fabrik/docs/guide.md", nil, "doc"},
		{"fabrik wiki", ".fabrik/wiki/home.md", nil, "doc"},
		{"docs dir", "docs/setup.md", nil, "doc"},
		{"readme", "README.md", nil, "doc"},
		{"design", "DESIGN.md", nil, "doc"},
		{"changelog", "CHANGELOG.md", nil, "doc"},
		{"prd", "PRD.md", nil, "doc"},
		{"idea", "IDEA.md", nil, "doc"},
		{"stack", "STACK.md", nil, "doc"},
		{"brand", "BRAND.md", nil, "doc"},
		{"report name", "notes/q3-report.md", nil, "doc"},
		{"audit name", "notes/security-audit.md", nil, "doc"},
		{"review name", "notes/review-notes.md", nil, "doc"},
		{"user facing md", "notes/random.md", userFacing, "doc"},
		{"user facing mdx", "notes/random.mdx", userFacing, "doc"},
		{"png", "shots/screen.png", nil, "media"},
		{"jpg", "shots/photo.jpg", nil, "media"},
		{"jpeg", "shots/photo.jpeg", nil, "media"},
		{"webp", "shots/anim.webp", nil, "media"},
		{"gif", "shots/anim.gif", nil, "media"},
		{"svg", "diagrams/arch.svg", nil, "media"},
		{"pdf", "exports/brief.pdf", nil, "media"},
		{"csv in output", "output/rows.csv", nil, "data"},
		{"tsv in reports", "reports/grid.tsv", nil, "data"},
		{"json in artifacts", "artifacts/result.json", nil, "data"},
		{"jsonl in scratch", "scratch/events.jsonl", nil, "data"},
		{"json in export", "export/dump.json", nil, "data"},
		{"data user facing", "notes/data.json", userFacing, "data"},
		{"package json excluded", "output/package.json", nil, ""},
		{"package json user facing excluded", "output/package.json", userFacing, ""},
		{"tsconfig excluded", "output/tsconfig.json", nil, ""},
		{"tsconfig variant excluded", "output/tsconfig.build.json", nil, ""},
		{"go mod excluded", "output/go.mod", nil, ""},
		{"bare json not data", "config/settings.json", nil, ""},
		{"go source excluded", "pkg/main.go", nil, ""},
		{"ts source excluded", "src/app.tsx", nil, ""},
		{"css excluded", "src/app.css", nil, ""},
		{"rs excluded", "src/lib.rs", nil, ""},
		{"user facing source is file", "src/app.ts", userFacing, "file"},
		{"empty", "", nil, ""},
		// Backslash normalization (Windows-style paths).
		{"windows spec", ".fabrik\\specs\\demo.md", nil, "plan"},
		{"windows uppercase plan", "PLANS\\ROLLOUT.MD", nil, "plan"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, ClassifyArtifactPath(tc.path, tc.meta), "path %q", tc.path)
		})
	}
}

func TestDeriveArtifactTitle(t *testing.T) {
	dir := t.TempDir()

	// Explicit title wins.
	art := deriveArtifactTitle(filepath.Join(dir, "whatever.md"),
		&canvasacp.ArtifactEvent{Title: "  Custom Title  "})
	assert.Equal(t, "Custom Title", art)

	// First Markdown heading, skipping YAML frontmatter.
	md := filepath.Join(dir, "implementation_plan.md")
	require.NoError(t, os.WriteFile(md, []byte("---\ntitle: front\n---\n\n# Real Heading\n\nbody\n"), 0o644))
	assert.Equal(t, "Real Heading", deriveArtifactTitle(md, nil))

	// No frontmatter.
	plain := filepath.Join(dir, "guide.md")
	require.NoError(t, os.WriteFile(plain, []byte("# Plain Guide\n\ntext\n"), 0o644))
	assert.Equal(t, "Plain Guide", deriveArtifactTitle(plain, nil))

	// No heading falls back to humanized filename.
	noHead := filepath.Join(dir, "chat-artifacts.md")
	require.NoError(t, os.WriteFile(noHead, []byte("just prose\n"), 0o644))
	assert.Equal(t, "Chat Artifacts", deriveArtifactTitle(noHead, nil))

	// Missing file falls back to humanized filename.
	assert.Equal(t, "Chat Plan",
		deriveArtifactTitle(filepath.Join(dir, "chat-plan.md"), nil))
}

func startArtifactSession(t *testing.T, b Board, repo string,
	onSend func(ctx context.Context, handle SessionHandle, userMsg string, out chan<- PatchEvent),
) string {
	t.Helper()
	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)
	prov := &scriptedChatProvider{onSend: onSend}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle: SessionHandle{
			ID:       "h-artifact",
			Provider: canvasacp.ProviderOpenCode,
			BoardID:  b.ID,
			Model:    "fake-default",
			RepoPath: repo,
		},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })
	return sess.ID
}

func TestRecordListGetChatArtifact(t *testing.T) {
	repo, b := setupToolsTestBoard(t)
	ResetForTest()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)

	// Non-artifact paths are ignored.
	_, ok, err := RecordChatArtifactFromEvent(
		context.Background(), sess.ID, "m1", repo, &canvasacp.ArtifactEvent{Path: "src/app.go"},
	)
	require.NoError(t, err)
	assert.False(t, ok)

	// Nil event is ignored.
	_, ok, err = RecordChatArtifactFromEvent(context.Background(), sess.ID, "m1", repo, nil)
	require.NoError(t, err)
	assert.False(t, ok)

	// Record a plan.
	specPath := ".fabrik/specs/demo.md"
	art, ok, err := RecordChatArtifactFromEvent(context.Background(), sess.ID, "m1", repo,
		&canvasacp.ArtifactEvent{Path: specPath, Summary: "demo plan"})
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "plan", art.Kind)
	assert.Equal(t, ".fabrik/specs/demo.md", art.Path)
	assert.Equal(t, "repo", art.Scope)
	assert.Equal(t, "Demo", art.Title)
	assert.Equal(t, "m1", art.MessageID)
	assert.Equal(t, 1, art.Revision)

	// Re-upsert bumps revision and keeps message id when blank.
	art2, ok, err := RecordChatArtifactFromEvent(context.Background(), sess.ID, "", repo,
		&canvasacp.ArtifactEvent{Path: specPath})
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, 2, art2.Revision)
	assert.Equal(t, "m1", art2.MessageID)

	list, err := ListChatArtifacts(sess.ID)
	require.NoError(t, err)
	require.NotNil(t, list)
	require.Len(t, list, 1)

	got, err := GetChatArtifact(sess.ID, art.ID)
	require.NoError(t, err)
	assert.Equal(t, art.ID, got.ID)

	// Cross-session reads are rejected.
	other, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)
	_, err = GetChatArtifact(other.ID, art.ID)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")

	// A fresh session lists empty (non-nil).
	empty, err := ListChatArtifacts(other.ID)
	require.NoError(t, err)
	assert.NotNil(t, empty)
	assert.Empty(t, empty)

	// External absolute paths store with scope external.
	extDir := t.TempDir()
	extFile := filepath.Join(extDir, "brief.pdf")
	require.NoError(t, os.WriteFile(extFile, []byte("%PDF-1.4"), 0o644))
	extArt, ok, err := RecordChatArtifactFromEvent(context.Background(), sess.ID, "m1", repo,
		&canvasacp.ArtifactEvent{Path: extFile})
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "external", extArt.Scope)
	assert.Equal(t, "media", extArt.Kind)

	// Store-level: listing the session returns both rows without error.
	_, storeErr := canvasstore.ListChatArtifacts(context.Background(), sess.ID)
	require.NoError(t, storeErr)
}

func TestTurnCaptureIntegration(t *testing.T) {
	repoDir, b := setupToolsTestBoard(t)
	ResetForTest()

	specRel := "plans/demo.md"
	require.NoError(t, writeCheckpointFile(repoDir, specRel, "# Demo Plan\n\nbody\n"))

	sid := startArtifactSession(t, b, repoDir,
		func(_ context.Context, _ SessionHandle, _ string, out chan<- PatchEvent) {
			out <- PatchEvent{
				Kind:  canvasacp.EventKindToolEnd,
				Tool:  "write",
				Title: "Write plans/demo.md",
				Artifact: &canvasacp.ArtifactEvent{
					Path:      specRel,
					Operation: "create",
				},
			}
			// Same path twice in one turn must not double-bump revision.
			out <- PatchEvent{
				Kind:  canvasacp.EventKindToolEnd,
				Tool:  "edit",
				Title: "Edit plans/demo.md",
				Artifact: &canvasacp.ArtifactEvent{
					Path:      specRel,
					Operation: "update",
				},
			}
			// Source edits are never artifacts.
			out <- PatchEvent{
				Kind:  canvasacp.EventKindToolEnd,
				Tool:  "edit",
				Title: "Edit main.go",
				Artifact: &canvasacp.ArtifactEvent{
					Path:      "pkg/main.go",
					Operation: "update",
				},
			}
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}
		})

	out, err := StreamChat(sid, "write the plan", nil)
	require.NoError(t, err)
	assert.True(t, out.ArtifactsChanged, "turn with artifacts must set ArtifactsChanged")

	arts, err := ListChatArtifacts(sid)
	require.NoError(t, err)
	require.Len(t, arts, 1)
	assert.Equal(t, "plan", arts[0].Kind)
	assert.Equal(t, "Demo Plan", arts[0].Title)
	assert.Equal(t, 1, arts[0].Revision, "same path twice in one turn bumps once")
	assert.Equal(t, "repo", arts[0].Scope)
	assert.Equal(t, "plans/demo.md", arts[0].Path)

	// The artifact links the turn's user message, matching TurnChangesCard.
	uid := firstUserMessageID(t, sid)
	assert.Equal(t, uid, arts[0].MessageID)

	// A second turn editing the same file bumps the revision.
	defaultChatStore.set(sid, chatEntry{
		provider: &scriptedChatProvider{onSend: func(_ context.Context, _ SessionHandle, _ string, out chan<- PatchEvent) {
			out <- PatchEvent{
				Kind: canvasacp.EventKindToolEnd,
				Tool: "edit",
				Artifact: &canvasacp.ArtifactEvent{
					Path:      specRel,
					Operation: "update",
				},
			}
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "updated"}
		}},
		handle: SessionHandle{
			ID:       "h-artifact",
			Provider: canvasacp.ProviderOpenCode,
			BoardID:  b.ID,
			Model:    "fake-default",
			RepoPath: repoDir,
		},
	})
	out2, err := StreamChat(sid, "revise the plan", nil)
	require.NoError(t, err)
	assert.True(t, out2.ArtifactsChanged)

	arts2, err := ListChatArtifacts(sid)
	require.NoError(t, err)
	require.Len(t, arts2, 1)
	assert.Equal(t, 2, arts2[0].Revision, "same path in a later turn bumps revision")
}
