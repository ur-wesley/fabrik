// Package chatintent decides what the current chat turn asks Fabrik to do.
//
// A decision names the smallest action that satisfies the user's request:
// answer, inspect, plan, clarify, a named tool action, a build, or an
// implementation. It never grants access. The caller intersects the decision
// with the session access mode, project rules and adapter capabilities, and
// enforces it before any provider tool call.
//
// chatintent is pure and stdlib only: it reads no files, starts no processes
// and calls no model.
package chatintent

import (
	"slices"
	"strings"
)

// Kind is the resolved request kind of one chat turn.
type Kind string

const (
	// KindAnswer replies in conversation with no commands and no file changes.
	KindAnswer Kind = "answer"
	// KindInspect reads project files and reports, with no commands.
	KindInspect Kind = "inspect"
	// KindPlan returns an ordered plan with no execution and no edits.
	KindPlan Kind = "plan"
	// KindClarify asks one short question because the goal is not actionable.
	KindClarify Kind = "clarify"
	// KindTools performs the named issue, board or diagram action only.
	KindTools Kind = "tools"
	// KindBuild runs a build for Target without changing source.
	KindBuild Kind = "build"
	// KindImplement implements and verifies an explicit request.
	KindImplement Kind = "implement"
)

// Decision is the intent record for one chat turn. Edits, Executes and Tracker
// describe what the turn needs; they are not a permission grant.
type Decision struct {
	Kind       Kind     `json:"kind"`
	Reason     string   `json:"reason"`
	Target     string   `json:"target,omitempty"`
	Question   string   `json:"question,omitempty"`
	Requested  Kind     `json:"requested,omitempty"`
	Source     string   `json:"source"`
	Exclusions []string `json:"exclusions,omitempty"`
	Edits      bool     `json:"edits"`
	Executes   bool     `json:"executes"`
	Tracker    bool     `json:"tracker"`
}

// Resolve decides what one chat message asks for under the given agent.
//
// agent accepts the canvas agent names: "", "agent" and "general" are Chat,
// "architect" (or "plan") is Plan, plus "discuss", "build", "canvas",
// "dispatch", "orchestrator", "queue-build" and "queue-verify". Unknown names
// are treated as non-implementing.
func Resolve(message, agent string) Decision {
	r := roleOf(agent)
	t := newTurn(message)

	if decision, ok := explicitDecision(t); ok {
		return r.gate(decision)
	}
	if t.text == "" {
		return r.gate(Decision{Kind: KindAnswer, Reason: "empty-message", Source: "default"})
	}
	if cue := t.vetoCue(); cue != "" {
		decision := Decision{Kind: KindAnswer, Reason: "explicit-exclusion", Source: "message"}
		decision.Exclusions = appendUnique(t.exclusions, cue)
		return r.gate(decision)
	}

	decision := t.decide()
	decision.Exclusions = appendUnique(decision.Exclusions, t.exclusions...)
	return r.gate(decision)
}

// role is how an agent name constrains a turn. Non-implementing roles keep the
// verified request in Requested instead of granting it.
type role struct {
	name      string
	downgrade Kind
	implement bool
	edits     bool
}

func roleOf(agent string) role {
	switch normalizeAgent(agent) {
	case "", "agent", "general":
		return role{name: "general", implement: true, edits: true}
	case "build", "queue-build":
		return role{name: "build", implement: true, edits: true}
	case "queue-verify", "verify":
		return role{name: "verify", implement: true, edits: false}
	case "architect", "plan", "spec":
		return role{name: "architect", downgrade: KindPlan}
	case "discuss", "idea":
		return role{name: "discuss", downgrade: KindAnswer}
	case "canvas", "dispatch", "orchestrator":
		return role{name: "canvas", downgrade: KindPlan}
	default:
		return role{name: "unknown", downgrade: KindAnswer}
	}
}

func normalizeAgent(agent string) string {
	a := strings.ToLower(strings.TrimSpace(agent))
	a = strings.TrimPrefix(a, "agent:")
	return strings.TrimSpace(a)
}

// gate applies the agent role and derives the needed operation flags.
func (r role) gate(decision Decision) Decision {
	if decision.Kind == "" {
		decision.Kind = KindAnswer
	}
	if decision.Source == "" {
		decision.Source = "message"
	}
	if !r.implement && (decision.Kind == KindBuild || decision.Kind == KindImplement) {
		requested := decision.Kind
		decision.Requested = requested
		decision.Kind = r.downgrade
		if decision.Kind == "" {
			decision.Kind = KindAnswer
		}
		decision.Target = ""
		decision.Reason = "role:" + r.name + ":" + string(requested) + "-needs-handoff"
	}
	decision.Edits, decision.Executes, decision.Tracker = needs(decision.Kind)
	// A verification request runs gates and reports; it does not imply edits.
	if decision.Kind == KindImplement && decision.Target == "quality gates" {
		decision.Edits = false
	}
	if !r.edits {
		decision.Edits = false
	}
	return decision
}

func needs(kind Kind) (edits, executes, tracker bool) {
	switch kind {
	case KindImplement:
		return true, true, false
	case KindBuild:
		return false, true, false
	case KindTools:
		return false, false, true
	case KindAnswer, KindInspect, KindPlan, KindClarify:
		return false, false, false
	}
	return false, false, false
}

func appendUnique(dst []string, values ...string) []string {
	for _, value := range values {
		if value == "" || slices.Contains(dst, value) {
			continue
		}
		dst = append(dst, value)
	}
	return dst
}
