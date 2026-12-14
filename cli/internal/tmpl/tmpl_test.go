package tmpl

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// repoRoot locates the fabrik checkout root when tests run inside it.
func repoRoot(t *testing.T) string {
	t.Helper()
	// cli/internal/tmpl -> cli -> fabrik
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	require.NoError(t, err)
	if _, err := os.Stat(filepath.Join(root, "install", "templates")); err != nil {
		t.Skipf("not inside fabrik checkout: %v", err)
	}
	return root
}

func TestExpectedFilesEmbedded(t *testing.T) {
	for _, p := range []string{
		"workflow-note.md",
		"fabrik/README.md",
		"fabrik/CONTEXT.md",
		"fabrik/config.yaml",
		"fabrik/skills.md",
		"fabrik/gitignore",
		"agents/plan.md",
		"agents/orchestrator.md",
		"agents/build.md",
		"agents/explore.md",
		"agents/researcher.md",
		"agents/briefer.md",
		"agents/wiki-writer.md",
		"agents/planner.md",
		"agents/builder.md",
		"agents/tester.md",
		"agents/reviewer.md",
		"agents/style-smells.md",
		"agents/security.md",
		"agents/backlog.md",
		"agents/cta.md",
		"agents/agent.md",
		"agents/canvas-general.md",
		"agents/canvas.md",
		"agents/canvas-discuss.md",
		"agents/canvas-architect.md",
		"agents/canvas-dispatch.md",
		"agents/canvas-planner.md",
		"agents/canvas-tasks.md",
		"agents/canvas-context.md",
		"agents/canvas-queue.md",
		"agents/canvas-writer.md",
		"agents/canvas-fabrik.md",
		"hub/PROMPT_plan.md",
		"hub/PROMPT_build.md",
		"hub/PROMPT_backlog.md",
		"hub/STYLEGUIDE.md",
		"hub/AGENTS.md",
	} {
		_, err := Read(p)
		assert.NoError(t, err, p)
	}
	// skills dir embeds the repo skills wholesale
	assert.NotEmpty(t, List("skills"))
}

// Every shipped subagent must end with a Done/Next footer (i-have-adhd
// style) so orchestrated waves report uniformly (issue cli-5zc).
func TestAgentDefsHaveDoneNext(t *testing.T) {
	for _, p := range []string{
		"agents/reviewer.md",
		"agents/security.md",
		"agents/style-smells.md",
	} {
		assert.Contains(t, MustRead(p), "Done/Next", p)
	}
}

// Plan gate: no issue create before APPROVE (Fabrik-only work queue,
// cli-7eu). Mirrors TestPromptBacklogGate.
func TestPromptPlanNoIssueCreate(t *testing.T) {
	body := MustRead("hub/PROMPT_plan.md")
	assert.NotContains(t, body, "USE `fabrik issue create`")
	assert.NotContains(t, body, "NEVER ASK FOR PERMISSION")
	assert.Contains(t, body, "Do NOT `fabrik issue create`")
}

// Backlog gate: no issue create before APPROVE; post-APPROVE lands epic +
// p3/p4 tasks with acceptance (cli-6aj). Mirrors TestPromptPlanNoIssueCreate.
func TestPromptBacklogGate(t *testing.T) {
	for _, p := range []string{"hub/PROMPT_backlog.md", "skills/to-backlog.md", "agents/backlog.md"} {
		body := MustRead(p)
		assert.Contains(t, body, "Do NOT `fabrik issue create`", p)
		assert.Contains(t, body, "APPROVE", p)
		assert.Contains(t, body, "p3/p4", p)
		assert.Contains(t, body, "epic", p)
	}
}

// Task 7 (F6) guard: no agent md in any of the four shipped agent dirs may
// tell the agent to stop and ask/confirm before switching or delegating.
// Case-insensitive; fails with the offending file name.
func TestAgentDirsNoConfirmationStops(t *testing.T) {
	root := repoRoot(t)
	dirs := []string{
		filepath.Join(root, filepath.FromSlash("cli/internal/tmpl/agents")),
		filepath.Join(root, filepath.FromSlash("install/templates/agents")),
		filepath.Join(root, filepath.FromSlash("cli/internal/plugin/fabrik/agents")),
		filepath.Join(root, filepath.FromSlash("plugins/fabrik/agents")),
	}
	stops := []string{"ask the user once", "after one confirmation", "confirm once"}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		require.NoError(t, err, dir)
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
			require.NoError(t, err, e.Name())
			lowered := strings.ToLower(string(raw))
			for _, stop := range stops {
				assert.NotContains(t, lowered, stop, "stop %q in %s", stop, filepath.Join(dir, e.Name()))
			}
		}
	}
}

// Fabrik-only stack (cli-7eu): templates must not invoke the legacy `bd`,
// `engram`, or `graphify` tools. Work queue is `fabrik issue ...`, memory is
// Fabrik MCP (`mem_*`), code map is `graph_smart`.
// fabrik/gitignore is exempt: ignoring legacy artifacts stays intentional
// for repos still migrating.
func TestTemplatesNoLegacyTools(t *testing.T) {
	var paths []string
	for _, dir := range []string{"agents", "hub", "skills", "fabrik"} {
		paths = append(paths, List(dir)...)
	}
	paths = append(paths, "opencode.json", "workflow-note.md")
	require.NotEmpty(t, paths)
	for _, p := range paths {
		if p == "fabrik/gitignore" {
			continue
		}
		body := MustRead(p)
		assert.NotContains(t, body, "`bd ", p)
		assert.NotContains(t, body, "beads", p)
		assert.NotContains(t, body, "Beads", p)
		assert.NotContains(t, body, "engram", p)
		assert.NotContains(t, body, "Engram", p)
		assert.NotContains(t, body, "graphify", p)
		assert.NotContains(t, body, "Graphify", p)
	}
}

func TestOpencodeJsonHasNoFileRefs(t *testing.T) {
	body := MustRead("opencode.json")
	assert.NotContains(t, body, "{file:")
	assert.NotContains(t, body, "Run: fabrik show agent ")
	assert.Contains(t, body, `"default_agent": "plan"`)

	// Canonical is the embedded plan-default (default_agent plan + plan
	// agent + rewritten orchestrator/planner, matching workflow-note + embedded
	// agents). All live copies must be byte-identical to it.
	root := repoRoot(t)
	for _, live := range []string{
		"opencode.json",
		filepath.Join("cli", "opencode.json"),
		filepath.Join("install", "templates", "opencode.json"),
	} {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(live)))
		require.NoError(t, err, live)
		assert.Equal(t, body, string(raw), "drift: %s — re-copy from embedded opencode.json", live)
	}
}

func TestInSyncWithRepo(t *testing.T) {
	root := repoRoot(t)
	pairs := map[string]string{
		"workflow-note.md":           "install/templates/workflow-note.md",
		"opencode.json":              "install/templates/opencode.json",
		"fabrik/README.md":           "install/templates/fabrik/README.md",
		"fabrik/CONTEXT.md":          "install/templates/fabrik/CONTEXT.md",
		"fabrik/config.yaml":         "install/templates/fabrik/config.yaml",
		"fabrik/skills.md":           "install/templates/fabrik/skills.md",
		"fabrik/gitignore":           "install/templates/fabrik/gitignore",
		"agents/plan.md":             "install/templates/agents/plan.md",
		"agents/orchestrator.md":     "install/templates/agents/orchestrator.md",
		"agents/build.md":            "install/templates/agents/build.md",
		"agents/explore.md":          "install/templates/agents/explore.md",
		"agents/researcher.md":       "install/templates/agents/researcher.md",
		"agents/briefer.md":          "install/templates/agents/briefer.md",
		"agents/wiki-writer.md":      "install/templates/agents/wiki-writer.md",
		"agents/planner.md":          "install/templates/agents/planner.md",
		"agents/builder.md":          "install/templates/agents/builder.md",
		"agents/tester.md":           "install/templates/agents/tester.md",
		"agents/reviewer.md":         "install/templates/agents/reviewer.md",
		"agents/style-smells.md":     "install/templates/agents/style-smells.md",
		"agents/security.md":         "install/templates/agents/security.md",
		"agents/backlog.md":          "install/templates/agents/backlog.md",
		"agents/cta.md":              "install/templates/agents/cta.md",
		"agents/contract.md":         "install/templates/agents/contract.md",
		"agents/agent.md":            "install/templates/agents/agent.md",
		"agents/canvas-general.md":   "install/templates/agents/canvas-general.md",
		"agents/canvas.md":           "install/templates/agents/canvas.md",
		"agents/canvas-discuss.md":   "install/templates/agents/canvas-discuss.md",
		"agents/canvas-architect.md": "install/templates/agents/canvas-architect.md",
		"agents/canvas-dispatch.md":  "install/templates/agents/canvas-dispatch.md",
		"agents/canvas-planner.md":   "install/templates/agents/canvas-planner.md",
		"agents/canvas-tasks.md":     "install/templates/agents/canvas-tasks.md",
		"agents/canvas-context.md":   "install/templates/agents/canvas-context.md",
		"agents/canvas-queue.md":     "install/templates/agents/canvas-queue.md",
		"agents/canvas-writer.md":    "install/templates/agents/canvas-writer.md",
		"agents/canvas-fabrik.md":    "install/templates/agents/canvas-fabrik.md",
		"hub/PROMPT_plan.md":         "install/templates/hub/PROMPT_plan.md",
		"hub/PROMPT_build.md":        "install/templates/hub/PROMPT_build.md",
		"hub/PROMPT_backlog.md":      "install/templates/hub/PROMPT_backlog.md",
		"hub/STYLEGUIDE.md":          "install/templates/hub/STYLEGUIDE.md",
		"hub/AGENTS.md":              "install/templates/hub/AGENTS.md",
	}
	for emb, repo := range pairs {
		want, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(repo)))
		require.NoError(t, err, repo)
		assert.Equal(t, string(want), MustRead(emb), "drift: %s — re-copy from %s", emb, repo)
	}
	// agents/plan.md + agents/cta.md sync: install/templates copies are
	// authoritative (covered in pairs above); repo .fabrik/agents mirrors are
	// legacy full bodies — when present they must match embedded, otherwise
	// the roster is embedded-only (thin init serves them via fabrik show).
	for _, a := range []string{"agents/plan.md", "agents/cta.md"} {
		legacy := filepath.Join(root, ".fabrik", filepath.FromSlash(a))
		if raw, err := os.ReadFile(legacy); err == nil {
			assert.Equal(t, MustRead(a), string(raw), "drift: .fabrik/%s", a)
		}
	}
	// every repo skill must be embedded
	entries, err := os.ReadDir(filepath.Join(root, "skills"))
	require.NoError(t, err)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		want, err := os.ReadFile(filepath.Join(root, "skills", e.Name()))
		require.NoError(t, err)
		assert.Equal(t, string(want), MustRead("skills/"+e.Name()), "drift: skills/%s", e.Name())
	}
}

// TestTemplatesHaveNoFabrikWidget pins the removal of the fabrik-widget fence
// and the visualize subagent: no embedded agent teaches either one.
func TestTemplatesHaveNoFabrikWidget(t *testing.T) {
	paths := List("agents")
	require.NotEmpty(t, paths)
	for _, p := range paths {
		body := MustRead(p)
		assert.NotContains(t, body, "fabrik-widget", p)
		assert.NotContains(t, body, "window.fabrik", p)
		assert.NotContains(t, body, "visualize", p)
		assert.NotContains(t, body, "visualise", p)
	}
}

// TestCanvasAgentsTeachRenderHTML: the shipped chat agents learn the display
// tool and keep mermaid for small structure diagrams.
func TestCanvasAgentsTeachRenderHTML(t *testing.T) {
	for _, p := range []string{
		"agents/canvas-general.md",
		"agents/canvas.md",
		"agents/canvas-discuss.md",
		"agents/canvas-architect.md",
		"agents/canvas-dispatch.md",
		"agents/agent.md",
	} {
		body := MustRead(p)
		assert.Contains(t, body, "chat_render_html", p)
		assert.Contains(t, body, "mermaid", p)
	}
}
