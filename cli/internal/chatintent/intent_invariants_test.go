package chatintent

import (
	"strings"
	"testing"
)

// allKinds is the closed set of kinds the package promises to return. Anything
// outside it means a decision leaked an untyped value to the caller.
//
//nolint:gochecknoglobals // read-only table, intentionally package-level.
var allKinds = []Kind{
	KindAnswer, KindInspect, KindPlan, KindClarify, KindTools, KindBuild, KindImplement,
}

// allAgents is the agent vocabulary the canvas sends, plus unknown and empty
// names. None of them may turn an answer-only message into a write request.
//
//nolint:gochecknoglobals // read-only table, intentionally package-level.
var allAgents = []string{
	"", "agent", "general", "architect", "plan", "spec", "discuss", "idea",
	"build", "queue-build", "verify", "queue-verify", "canvas", "dispatch",
	"orchestrator", "unknown-agent", "AGENT:build", "  plan  ",
}

func isValidKind(k Kind) bool {
	for _, valid := range allKinds {
		if k == valid {
			return true
		}
	}
	return false
}

// executableKind reports whether a kind asks for work beyond conversation.
func executableKind(k Kind) bool {
	return k == KindImplement || k == KindBuild
}

// FuzzClassify drives the package's primary entrypoint, Resolve, with arbitrary
// UTF-8 messages and agent names. The two invariants are absolute: it never
// panics, and it always returns one of the declared kinds. Because the flags
// are derived from the kind, an executable kind must also report Executes and a
// non-executable kind must never report it.
func FuzzClassify(f *testing.F) {
	seeds := []struct{ message, agent string }{
		{"", ""},
		{"/ask", "build"},
		{"/ask edit main.go and run go test", "build"},
		{"/ask git commit", "general"},
		{"/accept", "build"},
		{"/discuss", "build"},
		{"read-only: explain the build", "build"},
		{"answer only", "build"},
		{"do not edit main.go", "general"},
		{"implement the approved plan", "general"},
		{"```sh\ngo test ./...\n```", "build"},
		{"was ist das?", "plan"},
		{"ich möchte das ändern", ""},
		{"\x00\x01\x02", "unknown"},
		{"🚀 deploy it", "canvas"},
		{"„nur erklären“", "build"},
		{"'quoted' \"text\"", "agent:general"},
	}
	for _, seed := range seeds {
		f.Add(seed.message, seed.agent)
	}

	f.Fuzz(func(t *testing.T, message, agent string) {
		decision := Resolve(message, agent)

		if !isValidKind(decision.Kind) {
			t.Fatalf("Resolve(%q, %q) returned undeclared kind %q", message, agent, decision.Kind)
		}
		if executableKind(decision.Kind) != decision.Executes {
			t.Fatalf("Resolve(%q, %q): kind %q with executes=%v",
				message, agent, decision.Kind, decision.Executes)
		}
		if decision.Kind == KindTools && !decision.Tracker {
			t.Fatalf("Resolve(%q, %q): tools kind without tracker flag", message, agent)
		}
		if !executableKind(decision.Kind) && decision.Executes {
			t.Fatalf("Resolve(%q, %q): non-executable kind %q reports executes",
				message, agent, decision.Kind)
		}
	})
}

// TestAskSlashNeverEscalates: /ask is the explicit answer-only composer
// command. Whatever follows it — action verbs, shell lines, issue ids — the turn
// stays an answer for every agent role.
func TestAskSlashNeverEscalates(t *testing.T) {
	messages := []string{
		"/ask",
		"/ask?",
		"/ask   ",
		"/ask edit main.go and run go test",
		"/ask git commit -am 'wip'",
		"/ask implement the whole feature and push",
		"/ask delete the failing test",
		"/ask create an issue and track it",
		"/ask build flutter web",
		"/ask verify the quality gates",
		"/ask plan the migration",
		"/ASK FIX THE BUG NOW",
		"/ask wie funktioniert das?",
	}
	for _, message := range messages {
		for _, agent := range allAgents {
			decision := Resolve(message, agent)
			if decision.Kind != KindAnswer {
				t.Errorf("Resolve(%q, %q) = %q, want %q", message, agent, decision.Kind, KindAnswer)
			}
			if decision.Executes || decision.Edits || decision.Tracker {
				t.Errorf("Resolve(%q, %q) granted edits=%v executes=%v tracker=%v",
					message, agent, decision.Edits, decision.Executes, decision.Tracker)
			}
			if decision.Requested != "" {
				t.Errorf("Resolve(%q, %q) recorded requested %q on an answer", message, agent, decision.Requested)
			}
		}
	}
}

// TestAcceptAndDiscussNeverEscalate: /accept acknowledges a plan and /discuss
// opens a conversation. Neither authorizes execution, for any agent role and
// even with plan-shaped text after the command.
func TestAcceptAndDiscussNeverEscalate(t *testing.T) {
	messages := []string{
		"/accept",
		"/accept and build it",
		"/accept implement the plan",
		"/discuss",
		"/discuss the migration approach",
		"/discuss run the tests?",
		"/idea what if we delete everything",
	}
	for _, message := range messages {
		for _, agent := range allAgents {
			decision := Resolve(message, agent)
			if decision.Kind != KindAnswer {
				t.Errorf("Resolve(%q, %q) = %q, want %q", message, agent, decision.Kind, KindAnswer)
			}
			if decision.Edits || decision.Executes || decision.Tracker {
				t.Errorf("Resolve(%q, %q) granted edits=%v executes=%v tracker=%v",
					message, agent, decision.Edits, decision.Executes, decision.Tracker)
			}
		}
	}
}

// TestVetoCuesNeverEscalate is the safety property behind an explicit
// exclusion: when the user vetoes the turn ("read-only", "answer only",
// "do not edit anything"), no agent role and no surrounding action verb may
// turn it into a write, a build or a tracker action.
func TestVetoCuesNeverEscalate(t *testing.T) {
	cues := []string{
		"read-only",
		"read only",
		"answer only",
		"only answer",
		"do not edit anything",
		"don't edit anything",
		"do not change anything",
		"don't modify anything",
		"just explain",
		"only explain",
		"nur erklären",
		"nur antworten",
		"no commands",
		"do not run anything",
	}
	contexts := []string{
		"%s",
		"%s please",
		"%s — what would you change?",
		"%s: implement, edit, delete and run everything",
		"implement the plan but %s",
		"%s\nplease fix main.go and run go test",
		"%s, then commit and push",
	}
	for _, cue := range cues {
		for _, format := range contexts {
			message := format
			if strings.Contains(format, "%s") {
				message = strings.Replace(format, "%s", cue, 1)
			}
			for _, agent := range allAgents {
				decision := Resolve(message, agent)
				if executableKind(decision.Kind) {
					t.Errorf("Resolve(%q, %q) escalated to %q", message, agent, decision.Kind)
				}
				if decision.Edits {
					t.Errorf("Resolve(%q, %q) granted edits on a vetoed message", message, agent)
				}
				if decision.Tracker {
					t.Errorf("Resolve(%q, %q) granted tracker on a vetoed message", message, agent)
				}
			}
		}
	}
}

// TestScopedNoEditKeepsTheTwoObservedBehaviours pins the exact semantics of a
// target-scoped "do not edit <file>" phrase. It is a scope hint, not a turn
// veto: on its own it never authorizes work, but a competing imperative in the
// same message still resolves to that imperative. Only the global vetoes
// (tested above) cancel a turn outright.
func TestScopedNoEditKeepsTheTwoObservedBehaviours(t *testing.T) {
	// Alone, a scoped negation produces a conversation turn.
	for _, message := range []string{
		"do not edit main.go",
		"don't edit internal/chatintent/classify.go",
		"do not edit the config file, what does it do?",
	} {
		for _, agent := range allAgents {
			decision := Resolve(message, agent)
			if executableKind(decision.Kind) {
				t.Errorf("Resolve(%q, %q) = %q, want a non-executable kind", message, agent, decision.Kind)
			}
			if decision.Edits {
				t.Errorf("Resolve(%q, %q) granted edits", message, agent)
			}
		}
	}

	// With its own explicit imperative, the imperative wins. Recorded so a
	// change of that precedence is a visible test failure, not a silent one.
	conflicting := []string{
		"implement the plan but do not edit",
		"implement the plan but don't edit",
		"do not edit\nplease fix main.go and run go test",
	}
	for _, message := range conflicting {
		decision := Resolve(message, "general")
		if decision.Kind != KindImplement {
			t.Errorf("Resolve(%q, general) = %q, want %q (the imperative wins over the scope hint)",
				message, decision.Kind, KindImplement)
		}
		if !decision.Edits || !decision.Executes {
			t.Errorf("Resolve(%q, general) granted edits=%v executes=%v, want both",
				message, decision.Edits, decision.Executes)
		}
	}
}

// TestNegatedInstructionsKeepNoEditFlag covers phrased rejections that are not
// in the literal veto table. They resolve to a conversation turn, so they never
// authorize an edit or an execution.
func TestNegatedInstructionsKeepNoEditFlag(t *testing.T) {
	messages := []string{
		"don't run the tests",
		"don't change the public API",
		"never delete that file",
		"bitte nicht ändern",
	}
	for _, message := range messages {
		for _, agent := range allAgents {
			decision := Resolve(message, agent)
			if executableKind(decision.Kind) {
				t.Errorf("Resolve(%q, %q) escalated to %q", message, agent, decision.Kind)
			}
			if decision.Edits {
				t.Errorf("Resolve(%q, %q) granted edits", message, agent)
			}
		}
	}
}

// TestRoleGateCapsWriteKinds: a non-implementing role may only downgrade. It
// keeps the verified request in Requested and never grants edits or commands
// from the role mapping itself.
func TestRoleGateCapsWriteKinds(t *testing.T) {
	writeRequest := "implement the migration and run go test ./..."

	for _, agent := range []string{"architect", "plan", "discuss", "canvas", "dispatch", "unknown-agent"} {
		decision := Resolve(writeRequest, agent)
		if executableKind(decision.Kind) {
			t.Errorf("Resolve(writeRequest, %q) = %q, want a downgraded kind", agent, decision.Kind)
		}
		if decision.Edits || decision.Executes {
			t.Errorf("Resolve(writeRequest, %q) granted edits=%v executes=%v",
				agent, decision.Edits, decision.Executes)
		}
	}

	// The permitting roles do keep an explicit implementation request.
	for _, agent := range []string{"", "agent", "general", "build", "queue-build"} {
		decision := Resolve(writeRequest, agent)
		if decision.Kind != KindImplement {
			t.Errorf("Resolve(writeRequest, %q) = %q, want %q", agent, decision.Kind, KindImplement)
		}
		if !decision.Edits || !decision.Executes {
			t.Errorf("Resolve(writeRequest, %q) granted edits=%v executes=%v, want both",
				agent, decision.Edits, decision.Executes)
		}
	}
}

// TestExecuteFlagFollowsKind pins the flag derivation the fuzz target asserts,
// so a future kind cannot silently carry the wrong flags.
func TestExecuteFlagFollowsKind(t *testing.T) {
	for _, kind := range allKinds {
		edits, executes, tracker := needs(kind)
		if executableKind(kind) != executes {
			t.Errorf("needs(%q) executes = %v, want %v", kind, executes, executableKind(kind))
		}
		if kind == KindTools && !tracker {
			t.Errorf("needs(%q) tracker = false, want true", kind)
		}
		if kind != KindImplement && edits {
			t.Errorf("needs(%q) edits = true, want false", kind)
		}
	}
}
