package chatintent

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestAllowsProposalIncidents pins the two release incidents: the Flutter
// feasibility question never authorizes a build or implementation, and the
// grouped-commit request authorizes a local Git commit (and its inspection) but
// not an implementation.
func TestAllowsProposalIncidents(t *testing.T) {
	t.Parallel()

	flutter := "i want to have a test build from the flutter code to the web, would it be possible?"
	assert.False(t, AllowsProposal(flutter, OperationLocalBuild, "test build from the flutter code to the web"))
	assert.False(t, AllowsProposal(flutter, OperationImplement, "test build from the flutter code to the web"))
	assert.False(t, AllowsProposal(flutter, OperationGitCommit, flutter))

	commit := "git commit everything grouped logically and by change with a short concise conventional message."
	assert.True(t, AllowsProposal(commit, OperationGitCommit, commit))
	assert.True(t, AllowsProposal(commit, OperationGitInspect, commit))
	assert.False(t, AllowsProposal(commit, OperationImplement, commit), "a Git request is not source work")
	assert.False(t, AllowsProposal(commit, OperationLocalBuild, commit))
}

func TestAllowsProposalGitWording(t *testing.T) {
	t.Parallel()

	positives := []string{
		"Commit these changes separately.",
		"Can you commit the changes now?",
		"Could you please commit the staged files?",
		"Please commit everything but don't push.",
		"Commit the fix and the test, do not push.",
		"Bitte committe alle Änderungen gruppiert mit kurzen Commit-Nachrichten.", //nolint:misspell // German test fixture
		"Kannst du die Änderungen jetzt committen?",
	}
	for _, message := range positives {
		assert.True(t, AllowsProposal(message, OperationGitCommit, message), message)
	}

	negatives := []string{
		"How do I commit these changes?",
		"Would it be possible to commit?",
		"Is commit safe?",
		"Can we commit?",
		"Don't commit anything yet.",
		"Never commit without asking.",
		"Suggest a commit message for these changes.",
		"Write a commit message.",
		"Wie committe ich die Änderungen?", //nolint:misspell // German test fixture
		"Wäre es möglich zu committen?",
		"Thanks, perfect.",
		"sounds good",
		"yes",
	}
	for _, message := range negatives {
		assert.False(t, AllowsProposal(message, OperationGitCommit, message), message)
	}
}

func TestAllowsProposalScopeNegationIsOperationSpecific(t *testing.T) {
	t.Parallel()

	message := "Commit these changes but do not push."
	assert.True(t, AllowsProposal(message, OperationGitCommit, "Commit these changes"))
	assert.True(t, AllowsProposal(message, OperationGitInspect, "Commit these changes"))
	assert.False(t, AllowsProposal("Do not push the branch", OperationGitCommit, "push the branch"),
		"a push request never authorizes a commit")
}

func TestAllowsProposalInspect(t *testing.T) {
	t.Parallel()

	assert.True(t, AllowsProposal("Show me what is staged.", OperationGitInspect, "Show me what is staged"))
	assert.True(t, AllowsProposal("What is changed in the checkout?", OperationGitInspect, "What is changed in the checkout"))
	assert.True(t, AllowsProposal("Zeige mir die Änderungen.", OperationGitInspect, "Zeige mir die Änderungen"))
	assert.False(t, AllowsProposal("Show me what is staged.", OperationGitCommit, "Show me what is staged"))
	assert.False(t, AllowsProposal("/ask git commit everything", OperationGitInspect, "git commit everything"))
}

func TestAllowsProposalBuild(t *testing.T) {
	t.Parallel()

	positives := []string{
		"I want to have a test build from the flutter code to the web. Please build it now.",
		"Build the project locally.",
		"Can you run the local build now?",
		"Baue das Projekt lokal.",
		"Kannst du das Projekt jetzt lokal bauen?",
		"Please build the app, don't deploy it.",
	}
	for _, message := range positives {
		assert.True(t, AllowsProposal(message, OperationLocalBuild, message), message)
	}

	negatives := []string{
		"Would it be possible to build the app?",
		"How do I build the app?",
		"Create a Flutter web build script.",
		"Don't build anything yet.",
		"Wie baue ich das Projekt?",
		"Wäre es möglich, das Projekt lokal zu bauen?",
	}
	for _, message := range negatives {
		assert.False(t, AllowsProposal(message, OperationLocalBuild, message), message)
	}
}

func TestAllowsProposalImplement(t *testing.T) {
	t.Parallel()

	positives := []string{
		"Fix the login bug and run the tests.",
		"Add a dark mode toggle to the settings page.",
		"Refactor the cache layer.",
		"Implement the approved plan.",
	}
	for _, message := range positives {
		assert.True(t, AllowsProposal(message, OperationImplement, message), message)
	}

	negatives := []string{
		"Check whether this repo can target web.",
		"Show me what is staged.",
		"Show the login bug.",
		"List the files to change.",
		"Create an issue for the login bug.",
		"Add these to the board.",
		"Push the branch.",
		"Deploy the app.",
		"Make a plan for web support.",
		"Thanks!",
	}
	for _, message := range negatives {
		assert.False(t, AllowsProposal(message, OperationImplement, message), message)
	}
}

func TestAllowsProposalRejectsReferenceMaterial(t *testing.T) {
	t.Parallel()

	quoted := "The user wrote \"git commit everything grouped logically\" earlier."
	assert.False(t, AllowsProposal(quoted, OperationGitCommit, "git commit everything grouped logically"))

	transcript := "user: git commit everything grouped logically\nassistant: sure"
	assert.False(t, AllowsProposal(transcript, OperationGitCommit, "git commit everything grouped logically"))

	pasted := "$ git commit -am \"x\"\n$ git status\nError: nothing to commit"
	assert.False(t, AllowsProposal(pasted, OperationGitCommit, "git commit"))

	fenced := "Run this:\n```\ngit commit everything\n```"
	assert.False(t, AllowsProposal(fenced, OperationGitCommit, "git commit everything"))
}

func TestAllowsProposalRejectsUnknownOperation(t *testing.T) {
	t.Parallel()

	assert.False(t, AllowsProposal("commit everything", "git_push", "commit everything"))
	assert.False(t, AllowsProposal("commit everything", "", "commit everything"))
}

// TestAllowsProposalEvidenceCannotChangeIntent pins the integration finding:
// a narrow quoted fragment never changes what the full message asks for. Each
// pair is an exact substring, so only the surrounding clauses can refuse it.
func TestAllowsProposalEvidenceCannotChangeIntent(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		message   string
		operation string
		evidence  string
	}{
		{
			name:      "commit message suggestion with bare commit quote",
			message:   "Suggest a commit message",
			operation: OperationGitCommit,
			evidence:  "commit",
		},
		{
			name:      "plan lead with change quote",
			message:   "Plan how to change the app",
			operation: OperationImplement,
			evidence:  "change the app",
		},
		{
			name:      "explain lead with code noun quote",
			message:   "Explain this function",
			operation: OperationImplement,
			evidence:  "function",
		},
		{
			name:      "git request with everything quote",
			message:   "git commit everything grouped logically and by change with a short concise conventional message.",
			operation: OperationImplement,
			evidence:  "everything",
		},
		{
			name:      "local build is not implementation",
			message:   "Build the project locally",
			operation: OperationImplement,
			evidence:  "Build the project locally",
		},
		{
			name:      "negated fix",
			message:   "Don’t fix the code",
			operation: OperationImplement,
			evidence:  "fix the code",
		},
		{
			name:      "negated fix with ascii apostrophe",
			message:   "Don't fix the code.",
			operation: OperationImplement,
			evidence:  "fix the code",
		},
		{
			name:      "terminal question after the quote",
			message:   "Commit the changes. Would that work?",
			operation: OperationGitCommit,
			evidence:  "Commit the changes",
		},
		{
			name:      "broad negation elsewhere in the message",
			message:   "Don't change anything, just commit the docs.",
			operation: OperationGitCommit,
			evidence:  "commit the docs",
		},
	}
	for _, tc := range cases {
		assert.False(t, AllowsProposal(tc.message, tc.operation, tc.evidence), tc.name)
	}
}

// TestAllowsProposalKeepsOperationBoundaries pins the boundary cases: a build
// request authorizes only local_build, and a Git request authorizes only its
// own Git operation even when both name a change.
func TestAllowsProposalKeepsOperationBoundaries(t *testing.T) {
	t.Parallel()

	build := "Build the project locally."
	assert.True(t, AllowsProposal(build, OperationLocalBuild, build))
	assert.False(t, AllowsProposal(build, OperationImplement, build))
	assert.False(t, AllowsProposal(build, OperationGitCommit, build))

	commit := "git commit everything grouped logically and by change with a short concise conventional message."
	assert.True(t, AllowsProposal(commit, OperationGitCommit, commit))
	assert.True(t, AllowsProposal(commit, OperationGitInspect, commit))
	assert.False(t, AllowsProposal(commit, OperationImplement, commit))
	assert.False(t, AllowsProposal(commit, OperationImplement, "everything"))
	assert.False(t, AllowsProposal(commit, OperationLocalBuild, commit))

	// The Flutter feasibility question stays refused for every mutation.
	flutter := "i want to have a test build from the flutter code to the web, would it be possible?"
	for _, op := range []string{OperationGitCommit, OperationLocalBuild, OperationImplement} {
		assert.False(t, AllowsProposal(flutter, op, flutter), op)
	}
}

// TestAllowsProposalAcceptsRealRequests: real English and German requests and
// unfamiliar verbs reach the agent. No verb allowlist is required — a concrete
// work object with an unknown verb is an implementation request.
func TestAllowsProposalAcceptsRealRequests(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		message   string
		operation string
		evidence  string
	}{
		{
			name:      "commit after a message suggestion",
			message:   "Suggest a commit message and then commit the changes.",
			operation: OperationGitCommit,
			evidence:  "commit the changes",
		},
		{
			name:      "polite commit without push",
			message:   "Please commit the staged files but do not push.",
			operation: OperationGitCommit,
			evidence:  "Please commit the staged files",
		},
		{
			name:      "unfamiliar english verb",
			message:   "Swap the LRU cache implementation.",
			operation: OperationImplement,
			evidence:  "Swap the LRU cache implementation.",
		},
		{
			name:      "unfamiliar english verb with module",
			message:   "Rework the parser module.",
			operation: OperationImplement,
			evidence:  "Rework the parser module.",
		},
		{
			name:      "german unfamiliar verb",
			message:   "Tausche den Cache gegen einen LRU-Cache.",
			operation: OperationImplement,
			evidence:  "Tausche den Cache gegen einen LRU-Cache.",
		},
		{
			name:      "scoped negation keeps the fix",
			message:   "Fix the cache without changing the public API.",
			operation: OperationImplement,
			evidence:  "Fix the cache without changing the public API.",
		},
		{
			name:      "german edit verb",
			message:   "Behebe den Login-Fehler und teste die Änderung.",
			operation: OperationImplement,
			evidence:  "Behebe den Login-Fehler",
		},
		{
			name:      "fix and commit",
			message:   "Fix the login bug, then commit it.",
			operation: OperationImplement,
			evidence:  "Fix the login bug",
		},
	}
	for _, tc := range cases {
		assert.True(t, AllowsProposal(tc.message, tc.operation, tc.evidence), tc.name)
	}
}

// TestAllowsProposalGitFetchPullPush covers the remote Git operations: direct
// requests are allowed, questions and negations are refused, and a combined
// commit-and-push request authorizes both operations.
func TestAllowsProposalGitFetchPullPush(t *testing.T) {
	t.Parallel()

	allows := []struct {
		name      string
		message   string
		operation string
		evidence  string
	}{
		{name: "polite pull", message: "Pls git pull", operation: OperationGitPull, evidence: "git pull"},
		{name: "corrected pull", message: "Sorry. I meant pull", operation: OperationGitPull, evidence: "pull"},
		{name: "german pull", message: "Bitte git pull", operation: OperationGitPull, evidence: "git pull"},
		{name: "fetch origin", message: "fetch origin", operation: OperationGitFetch, evidence: "fetch origin"},
		{name: "git push", message: "git push", operation: OperationGitPush, evidence: "git push"},
		{name: "german push", message: "committe alles und pushe", operation: OperationGitPush, evidence: "committe alles und pushe"}, //nolint:misspell // German test fixture
		{name: "german fetch", message: "Bitte abrufen", operation: OperationGitFetch, evidence: "abrufen"},
		{name: "commit and push allows commit", message: "Git commit every change grouped logically and push", operation: OperationGitCommit, evidence: "Git commit every change grouped logically"},
		{name: "commit and push allows push", message: "Git commit every change grouped logically and push", operation: OperationGitPush, evidence: "push"},
		{name: "inspect allowed alongside pull", message: "git pull", operation: OperationGitInspect, evidence: "git pull"},
	}
	for _, tc := range allows {
		assert.True(t, AllowsProposal(tc.message, tc.operation, tc.evidence), tc.name)
	}

	denies := []struct {
		name      string
		message   string
		operation string
		evidence  string
	}{
		{name: "commit only denies push", message: "Git commit every change grouped logically", operation: OperationGitPush, evidence: "Git commit every change grouped logically"},
		{name: "commit only denies pull", message: "Git commit every change grouped logically", operation: OperationGitPull, evidence: "Git commit every change grouped logically"},
		{name: "don't push denies push", message: "Commit but don't push", operation: OperationGitPush, evidence: "push"},
		{name: "don't push full message", message: "Commit but don't push", operation: OperationGitPush, evidence: "Commit but don't push"},
		{name: "how to pull", message: "How do I git pull?", operation: OperationGitPull, evidence: "git pull"},
		{name: "would pull work", message: "Would git pull work?", operation: OperationGitPull, evidence: "git pull"},
		{name: "ask command", message: "/ask git pull", operation: OperationGitPull, evidence: "git pull"},
		{name: "pasted transcript", message: "user: git pull\nassistant: ok", operation: OperationGitPull, evidence: "git pull"},
		{name: "pasted commands", message: "$ git pull\n$ git status", operation: OperationGitPull, evidence: "git pull"},
		{name: "negated pull", message: "Don't pull yet", operation: OperationGitPull, evidence: "pull"},
		{name: "pull never authorizes implement", message: "git pull the branch", operation: OperationImplement, evidence: "git pull the branch"},
		{name: "push never authorizes implement", message: "git push the branch", operation: OperationImplement, evidence: "git push the branch"},
	}
	for _, tc := range denies {
		assert.False(t, AllowsProposal(tc.message, tc.operation, tc.evidence), tc.name)
	}

	assert.True(t, AllowsProposal("Commit but don't push", OperationGitCommit, "Commit"),
		"the negated push must not veto the commit")
}

// TestAllowsProposalRejectsReadOnlyGermanRequests: the German counterparts of
// the read-only leads stay refusals without needing a verb table addition.
func TestAllowsProposalRejectsReadOnlyGermanRequests(t *testing.T) {
	t.Parallel()

	for _, message := range []string{
		"Zeige mir die Einstellungen.",
		"Erkläre diese Funktion.",
		"Beschreibe den Cache.",
	} {
		assert.False(t, AllowsProposal(message, OperationImplement, message), message)
		assert.False(t, AllowsProposal(message, OperationGitCommit, message), message)
	}
}
