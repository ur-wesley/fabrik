package chatintent

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveKinds(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		message    string
		agent      string
		kind       Kind
		target     string
		reason     string
		requested  Kind
		edits      bool
		executes   bool
		tracker    bool
		question   bool
		exclusions bool
	}{
		{
			name:    "incident screenshot text stays an answer",
			message: "i want to have a test build from the flutter code to the web, would it be possible?",
			agent:   "general",
			kind:    KindAnswer,
			reason:  "question",
		},
		{
			name:     "same outcome with an explicit instruction builds",
			message:  "I want to have a test build from the flutter code to the web. Please build it now.",
			agent:    "general",
			kind:     KindBuild,
			target:   "flutter web",
			executes: true,
			reason:   "build",
		},
		{
			name:    "bare feasibility question",
			message: "Would it be possible?",
			agent:   "general",
			kind:    KindAnswer,
		},
		{
			name:    "supported question",
			message: "Is it supported?",
			agent:   "general",
			kind:    KindAnswer,
		},
		{
			name:    "how would I question",
			message: "How would I build it?",
			agent:   "general",
			kind:    KindAnswer,
		},
		{
			name:    "german feasibility question",
			message: "Wäre das möglich?",
			agent:   "general",
			kind:    KindAnswer,
		},
		{
			name:    "question without punctuation",
			message: "Could we support web",
			agent:   "general",
			kind:    KindAnswer,
		},
		{
			name:    "check the repo is inspection",
			message: "Check whether this repo can target web.",
			agent:   "general",
			kind:    KindInspect,
			reason:  "inspection",
		},
		{
			name:    "make a plan",
			message: "Make a plan for a Flutter web build.",
			agent:   "general",
			kind:    KindPlan,
			reason:  "plan",
		},
		{
			name:     "direct build request with quoted command",
			message:  "Can you run `flutter build web` now?",
			agent:    "general",
			kind:     KindBuild,
			target:   "flutter web",
			executes: true,
			reason:   "build",
		},
		{
			name:     "goal without a next action is clarified",
			message:  "I want a web build.",
			agent:    "general",
			kind:     KindClarify,
			question: true,
		},
		{
			name:     "implement and build in one request",
			message:  "Add web support, fix compatibility and build locally.",
			agent:    "general",
			kind:     KindImplement,
			edits:    true,
			executes: true,
			reason:   "implementation",
		},
		{
			name:    "conditional request inspects first",
			message: "Is it possible? If so, build it.",
			agent:   "general",
			kind:    KindInspect,
			reason:  "conditional",
		},
		{
			name:       "explicit no-run keeps it an answer",
			message:    "Explain how to build, don't run anything.",
			agent:      "general",
			kind:       KindAnswer,
			exclusions: true,
			reason:     "exclusion",
		},
		{
			name:    "quoted request is content not instruction",
			message: "The log says \"run the build\" — what does it mean?",
			agent:   "general",
			kind:    KindAnswer,
		},
		{
			name:    "pasted failing command is an answer",
			message: "$ flutter build web\nError: Target dart2js failed.",
			agent:   "general",
			kind:    KindAnswer,
			reason:  "pasted",
		},
		{
			name:    "show an issue is a tool action",
			message: "Show @issue:f-12345678",
			agent:   "general",
			kind:    KindTools,
			target:  "issue",
			tracker: true,
			reason:  "tools",
		},
		{
			name:    "track steps creates issues",
			message: "Track steps 1 and 2",
			agent:   "general",
			kind:    KindTools,
			target:  "issues",
			tracker: true,
			reason:  "tools",
		},
		{
			name:    "draw the flow is an ordinary answer",
			message: "Draw the flow",
			agent:   "general",
			kind:    KindAnswer,
			reason:  "no-explicit-action",
		},
		{
			name:    "thanks is acknowledgement only",
			message: "Thanks",
			agent:   "general",
			kind:    KindAnswer,
		},
		{
			name:    "sounds good is acknowledgement only",
			message: "sounds good",
			agent:   "general",
			kind:    KindAnswer,
		},
		{
			name:    "accept handoff never executes",
			message: acceptPrompt,
			agent:   "general",
			kind:    KindAnswer,
			reason:  "accept",
		},
		{
			name:     "build here handoff is approved implementation",
			message:  buildHerePrompt,
			agent:    "general",
			kind:     KindImplement,
			target:   "approved plan",
			edits:    true,
			executes: true,
			reason:   "handoff",
		},
		{
			name:     "verify handoff runs gates without edits",
			message:  verifyInlinePrompt,
			agent:    "general",
			kind:     KindImplement,
			target:   "quality gates",
			executes: true,
			reason:   "handoff",
		},
		{
			name:    "ask slash command always answers",
			message: "/ask why does the build fail?",
			agent:   "general",
			kind:    KindAnswer,
			reason:  "ask",
		},
		{
			name:     "build slash command implements",
			message:  "/build add a dark mode toggle",
			agent:    "general",
			kind:     KindImplement,
			edits:    true,
			executes: true,
			reason:   "build",
		},
		{
			name:    "plan slash command plans",
			message: "/plan add a dark mode toggle",
			agent:   "general",
			kind:    KindPlan,
			reason:  "plan",
		},
		{
			name:     "verify slash command runs gates",
			message:  "/verify",
			agent:    "general",
			kind:     KindImplement,
			target:   "quality gates",
			executes: true,
			reason:   "verify",
		},
		{
			name:    "fresh question in a build thread still answers",
			message: "How does the build pipeline work?",
			agent:   "build",
			kind:    KindAnswer,
		},
		{
			name:     "direct edit in a build thread implements",
			message:  "Rename FooBar to Baz in x.go",
			agent:    "build",
			kind:     KindImplement,
			edits:    true,
			executes: true,
			reason:   "implementation",
		},
		{
			name:    "ticket and board task only touches tracking",
			message: "Create issues for steps 1 and 2 and add them to the board.",
			agent:   "general",
			kind:    KindTools,
			target:  "issues",
			tracker: true,
			reason:  "tools",
		},
		{
			name:       "mixed wording with quoted request and exclusion",
			message:    "The error says \"Please build it now\" but I only want an explanation.",
			agent:      "general",
			kind:       KindAnswer,
			exclusions: true,
			reason:     "exclusion",
		},
		{
			name:      "plan role downgrades implementation",
			message:   "Implement it.",
			agent:     "architect",
			kind:      KindPlan,
			requested: KindImplement,
			reason:    "role",
		},
		{
			name:      "discuss role downgrades a build request",
			message:   "build the feature",
			agent:     "discuss",
			kind:      KindAnswer,
			requested: KindBuild,
			reason:    "role",
		},
		{
			name:      "canvas role downgrades implementation",
			message:   "implement web support",
			agent:     "canvas",
			kind:      KindPlan,
			requested: KindImplement,
			reason:    "role",
		},
		{
			name:     "verify agent runs gates without edits",
			message:  "Run the quality gates",
			agent:    "queue-verify",
			kind:     KindImplement,
			target:   "quality gates",
			executes: true,
			reason:   "verification",
		},
		{
			name:     "german request with cue builds",
			message:  "Bitte jetzt den Web-Build ausführen.",
			agent:    "general",
			kind:     KindBuild,
			target:   "web",
			executes: true,
			reason:   "build",
		},
		{
			name:    "empty message is safe",
			message: "",
			agent:   "general",
			kind:    KindAnswer,
			reason:  "empty",
		},
		{
			name:    "bare yes has no pending action",
			message: "yes",
			agent:   "general",
			kind:    KindAnswer,
		},
		{
			name:     "pasted command with an imperative cue builds",
			message:  "Run this now:\n```\nflutter build web\n```",
			agent:    "general",
			kind:     KindBuild,
			target:   "flutter web",
			executes: true,
			reason:   "build",
		},
		{
			name:     "go ahead then build",
			message:  "The plan says to build it; go ahead and build it now.",
			agent:    "general",
			kind:     KindBuild,
			executes: true,
			reason:   "build",
		},
		{
			name:    "question about issues is a read tool action",
			message: "What issues are open across my projects?",
			agent:   "general",
			kind:    KindTools,
			target:  "issues",
			tracker: true,
			reason:  "tools",
		},
		{
			name:    "how to create an issue stays an answer",
			message: "Show me how to create an issue",
			agent:   "general",
			kind:    KindAnswer,
		},
		{
			name:       "scoped exclusion keeps the implementation",
			message:    "Implement web support but don't deploy.",
			agent:      "general",
			kind:       KindImplement,
			edits:      true,
			executes:   true,
			exclusions: true,
			reason:     "implementation",
		},
		{
			name:    "plan agent question stays an answer",
			message: "How does the build pipeline work?",
			agent:   "architect",
			kind:    KindAnswer,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := Resolve(tc.message, tc.agent)

			assert.Equal(t, tc.kind, got.Kind, "kind")
			assert.Equal(t, tc.target, got.Target, "target")
			assert.Equal(t, tc.edits, got.Edits, "edits")
			assert.Equal(t, tc.executes, got.Executes, "executes")
			assert.Equal(t, tc.tracker, got.Tracker, "tracker")
			assert.Equal(t, tc.requested, got.Requested, "requested")
			require.NotEmpty(t, got.Reason, "reason")
			require.NotEmpty(t, got.Source, "source")
			if tc.reason != "" {
				assert.Contains(t, got.Reason, tc.reason, "reason detail")
			}
			if tc.question {
				require.NotEmpty(t, got.Question, "clarify question")
			} else {
				assert.Empty(t, got.Question, "clarify question")
			}
			if tc.exclusions {
				require.NotEmpty(t, got.Exclusions, "exclusions")
			}
		})
	}
}

// Visual wording is an ordinary answer request. It names no target, so no
// route sends it to a restricted turn that cannot call chat_render_html.
func TestVisualWordingKeepsDefaultRouting(t *testing.T) {
	t.Parallel()

	for _, message := range []string{
		"show the issue counts as a chart",
		"draw a diagram of the auth flow",
	} {
		for _, agent := range allAgents {
			decision := Resolve(message, agent)
			assert.NotEqual(t, "visualize", decision.Target, "%s/%s", agent, message)
		}
	}

	drawn := Resolve("draw a diagram of the auth flow", "general")
	assert.Equal(t, KindAnswer, drawn.Kind)
	assert.Empty(t, drawn.Target)
}

// TestNoVisualizeSlashCommand pins the removal of the /visualize composer
// command: it stays plain text and is never a routed tool action.
func TestNoVisualizeSlashCommand(t *testing.T) {
	t.Parallel()

	decision := Resolve("/visualize foo", "general")
	assert.Equal(t, KindAnswer, decision.Kind)
	assert.Empty(t, decision.Target)
	assert.NotEqual(t, "command", decision.Source)
}

func TestResolveIsPure(t *testing.T) {
	t.Parallel()

	message := "Is it possible? If so, build it."
	first := Resolve(message, "general")
	second := Resolve(message, "general")

	assert.Equal(t, first, second)
}

func TestBuildOutputDoesNotAuthorizeSourceChanges(t *testing.T) {
	for _, s := range []string{
		"/build flutter web",
		"/do run flutter build web",
		"Create a test build for Flutter web.",
		"Please make a Flutter web build.",
		"Generate a release build for Flutter web.",
		"Can you create a Flutter web build now?",
	} {
		got := Resolve(s, "general")
		assert.Equal(t, KindBuild, got.Kind, s)
		assert.Equal(t, "flutter web", got.Target, s)
		assert.False(t, got.Edits, s)
	}
	for _, s := range []string{
		"/build would it be possible to support Flutter web?",
		"/do answer only, can we add web support?",
		"/build how do I run the tests?",
		"Create a Flutter web build, would that be possible?",
		"Please build Flutter web, is that possible?",
		"Could you build Flutter web or is that impossible?",
		"Can you build Flutter web without changing anything, is it possible?",
		"Create a test build for Flutter web. Just explain, don’t run anything.",
		"Build the Flutter app, don’t run commands.",
	} {
		got := Resolve(s, "build")
		assert.False(t, got.Executes || got.Edits, s)
	}
	assert.Equal(t, KindImplement, Resolve("Create a Flutter web build script", "general").Kind)
}

func TestResolveDefaultsToAnswer(t *testing.T) {
	t.Parallel()

	got := Resolve("something entirely unrelated", "unknown-agent")
	assert.Equal(t, KindAnswer, got.Kind)
	assert.False(t, got.Edits)
	assert.False(t, got.Executes)
}

func TestKindValues(t *testing.T) {
	t.Parallel()

	want := map[Kind]string{
		KindAnswer:    "answer",
		KindInspect:   "inspect",
		KindPlan:      "plan",
		KindClarify:   "clarify",
		KindTools:     "tools",
		KindBuild:     "build",
		KindImplement: "implement",
	}
	for kind, value := range want {
		assert.Equal(t, value, string(kind))
	}
}

func TestExclusionsAreCollected(t *testing.T) {
	t.Parallel()

	got := Resolve("Implement web support but don't deploy or publish.", "general")
	assert.Equal(t, KindImplement, got.Kind)
	assert.True(t, got.Edits)
	require.NotEmpty(t, got.Exclusions)
	assert.Contains(t, got.Exclusions, "don't deploy")
}

func TestQuotedInstructionDoesNotGrant(t *testing.T) {
	t.Parallel()

	got := Resolve("The plan says \"implement it now\" and asks for approval.", "general")
	assert.NotEqual(t, KindImplement, got.Kind)
	assert.False(t, got.Edits)
}
