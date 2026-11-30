package canvasapi

import (
	"context"
	"strings"
	"testing"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
)

func TestSanitizeCommitMessage(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"plain subject", "feat: add git workbench.\n", "feat: add git workbench"},
		{
			"preamble and fence",
			"Here is the commit message:\n\n```text\nfix(gui): handle empty repo\n\n- guard nil status\n```",
			"fix(gui): handle empty repo\n\n- guard nil status",
		},
		{"quoted", "\"chore: bump deps\"", "chore: bump deps"},
		{"label", "Commit message: docs: update readme", "docs: update readme"},
		{"missing blank line", "feat: x\n- one\n- two", "feat: x\n\n- one\n- two"},
		{"collapse blank lines", "feat: x\n\n\n\nbody  \n\n\n", "feat: x\n\nbody"},
		{"crlf", "feat: x\r\n\r\nbody\r\n", "feat: x\n\nbody"},
		{"empty", "  \n ", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := sanitizeCommitMessage(c.in); got != c.want {
				t.Fatalf("sanitizeCommitMessage(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestCommitMessagePrompt(t *testing.T) {
	subjects := make([]string, 0, 15)
	for i := 0; i < 15; i++ {
		subjects = append(subjects, "feat: change "+string(rune('a'+i)))
	}
	p := commitMessagePrompt(CommitMessageInput{
		Branch:         "feature/x",
		Stat:           " a.go | 2 +-\n 1 file changed",
		Diff:           "diff --git a/a.go b/a.go\n+new\n",
		DiffTruncated:  true,
		RecentSubjects: subjects,
	})
	for _, want := range []string{
		"Branch: feature/x", "- feat: change a", " a.go | 2 +-",
		"+new", "(truncated", "Conventional Commits",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt missing %q", want)
		}
	}
	if strings.Contains(p, "feat: change k") {
		t.Error("prompt should cap recent subjects at 10")
	}
}

func TestGenerateCommitMessageRequiresChanges(t *testing.T) {
	_, err := GenerateCommitMessage(context.Background(), CommitMessageInput{}, "", "")
	if err == nil || !strings.Contains(err.Error(), "nothing staged") {
		t.Fatalf("err = %v", err)
	}
}

func TestGenerateCommitMessageFakeProvider(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	msg, err := GenerateCommitMessage(context.Background(), CommitMessageInput{
		RepoPath: t.TempDir(),
		Branch:   "main",
		Stat:     " a.go | 1 +",
		Diff:     "diff --git a/a.go b/a.go\n+x\n",
	}, string(canvasacp.ProviderOpenCode), canvasacp.DefaultFakeModels[0].ID)
	if err != nil {
		t.Fatalf("GenerateCommitMessage: %v", err)
	}
	if !strings.HasPrefix(msg, "fake reply to:") || !strings.Contains(msg, "Branch: main") {
		t.Fatalf("unexpected message %q", msg)
	}
	if strings.Contains(msg, "created one thought") {
		t.Fatal("patch events must not leak into the message")
	}
}

func TestGenerateCommitMessageCancelled(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := GenerateCommitMessage(
		ctx, CommitMessageInput{Diff: "+x"},
		string(canvasacp.ProviderOpenCode), canvasacp.DefaultFakeModels[0].ID,
	)
	if err == nil {
		t.Fatal("expected an error for a cancelled context")
	}
}
