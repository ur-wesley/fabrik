package chatintent

import "strings"

// Handoff prompts the GUI sends as ordinary user text. They are real user
// requests, so they stay recognizable after the composer stops adding them.
const (
	// buildHerePrompt is sent by "Build here" and by an inline /build.
	buildHerePrompt = "Implement the approved plan above step by step with tests and verify all quality gates."
	// verifyInlinePrompt is sent by /verify without arguments.
	verifyInlinePrompt = "Run the project test, lint, and build gates, report results and any failures."
	// acceptPrompt is sent by /accept. It acknowledges a plan and never
	// authorizes execution.
	acceptPrompt = "I approve the plan above. Acknowledge only. Wait for a separate request to build, publish or track it."
)

// explicitDecision resolves UI commands and handoff literals before any text
// heuristics run.
func explicitDecision(t turn) (Decision, bool) {
	norm := strings.ToLower(collapseSpace(t.raw))
	switch {
	case norm == "":
		return Decision{}, false
	case strings.HasPrefix(norm, strings.ToLower(acceptPrompt)):
		return Decision{
			Kind: KindAnswer, Reason: "accept-acknowledgement", Source: "handoff",
			Exclusions: t.exclusions,
		}, true
	case strings.HasPrefix(norm, strings.ToLower(buildHerePrompt)):
		return Decision{
			Kind: KindImplement, Target: "approved plan", Reason: "handoff:build-here", Source: "handoff",
		}, true
	case strings.HasPrefix(norm, strings.ToLower(verifyInlinePrompt)):
		return Decision{
			Kind: KindImplement, Target: "quality gates", Reason: "handoff:verify", Source: "handoff",
		}, true
	}
	return slashDecision(norm)
}

// slashDecision maps composer slash commands. Unknown commands fall through to
// normal text handling instead of being forced into a kind.
func slashDecision(norm string) (Decision, bool) {
	fields := strings.Fields(norm)
	if len(fields) == 0 || !strings.HasPrefix(fields[0], "/") {
		return Decision{}, false
	}
	switch fields[0] {
	case "/ask":
		return Decision{Kind: KindAnswer, Reason: "slash:ask", Source: "command"}, true
	case "/build", "/do":
		return buildCommand(strings.TrimSpace(strings.TrimPrefix(norm, fields[0]))), true
	case "/plan", "/spec":
		return Decision{Kind: KindPlan, Reason: "slash:plan", Source: "command"}, true
	case "/verify":
		return Decision{Kind: KindImplement, Target: "quality gates", Reason: "slash:verify", Source: "command"}, true
	case "/visualize":
		return Decision{Kind: KindTools, Target: "visualize", Reason: "slash:visualize", Source: "command"}, true
	case "/accept":
		return Decision{Kind: KindAnswer, Reason: "slash:accept", Source: "command"}, true
	case "/discuss", "/idea":
		return Decision{Kind: KindAnswer, Reason: "slash:discuss", Source: "command"}, true
	}
	return Decision{}, false
}

// The composer retains the role command when forwarding a non-empty draft.
// Preserve narrower requests even after the UI has switched to Build.
func buildCommand(body string) Decision {
	t := newTurn(body)
	if cue := t.vetoCue(); cue != "" {
		return Decision{Kind: KindAnswer, Reason: "explicit-exclusion", Source: "command", Exclusions: []string{cue}}
	}
	d := t.decide()
	if d.Kind != KindAnswer || d.Reason != "no-explicit-action" {
		d.Source = "command"
		d.Reason = "slash:build/" + d.Reason
		return d
	}
	switch strings.Trim(body, " `") {
	case "flutter web", "flutter build web", "go build", "go build ./...", "npm run build", "bun run build":
		return Decision{Kind: KindBuild, Target: buildTarget(body), Reason: "slash:build-target", Source: "command"}
	}
	return Decision{Kind: KindImplement, Reason: "slash:build", Source: "command"}
}
