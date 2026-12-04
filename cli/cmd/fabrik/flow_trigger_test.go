package main

import "testing"

// Git hooks forward their own arguments after the event; pre-push passes the
// remote name and URL, so the command must accept more than one argument.
func TestFlowTriggerGitHookAcceptsHookArgs(t *testing.T) {
	cmd := newFlowTriggerGitHookCmd()
	if err := cmd.Args(cmd, []string{"pre-push", "origin", "https://example.com/repo.git"}); err != nil {
		t.Fatalf("pre-push hook args rejected: %v", err)
	}
	if err := cmd.Args(cmd, []string{"pre-commit"}); err != nil {
		t.Fatalf("single event rejected: %v", err)
	}
	if err := cmd.Args(cmd, nil); err == nil {
		t.Fatal("missing event accepted")
	}
}
