package clirunner

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveBinPrefersCheckoutCli(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatalf("abs: %v", err)
	}
	cli := filepath.Join(root, "cli", BinBaseName())
	if _, statErr := os.Stat(cli); statErr != nil {
		t.Skipf("checkout cli missing (%s)", cli)
	}
	r := New()
	badRepo := filepath.Join(root, "..", "calplan-nonexistent-probe")
	bin := r.ResolveBin(badRepo)
	got, gotErr := filepath.Abs(bin)
	if gotErr != nil {
		t.Fatalf("abs bin: %v", gotErr)
	}
	want, wantErr := filepath.Abs(cli)
	if wantErr != nil {
		t.Fatalf("abs cli: %v", wantErr)
	}
	if got != want {
		t.Fatalf("ResolveBin: got %q want %q", got, want)
	}
	// Cached second lookup should match.
	if second := r.ResolveBin(badRepo); second != bin {
		t.Fatalf("cached ResolveBin: got %q want %q", second, bin)
	}
}

func TestOrderedCandidatesIncludesCwdWalk(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	cands := OrderedCandidates("")
	found := false
	for _, c := range cands {
		if strings.HasSuffix(filepath.ToSlash(c), "/cli/"+BinBaseName()) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected cwd-walk candidate under cli/%s from wd %s, got %v", BinBaseName(), wd, cands)
	}
}

func TestRunOmitsAttemptedPathsOnCliExitError(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatalf("abs: %v", err)
	}
	cli := filepath.Join(root, "cli", BinBaseName())
	if _, statErr := os.Stat(cli); statErr != nil {
		t.Skipf("checkout cli missing (%s)", cli)
	}
	r := New()
	_, err = r.Run("", "mem", "list", "--limit", "101")
	if err == nil {
		t.Fatalf("expected non-zero exit error")
	}
	var svcErr *ServiceError
	if !errors.As(err, &svcErr) {
		t.Fatalf("expected *ServiceError, got %T", err)
	}
	if len(svcErr.Attempted) != 0 {
		t.Fatalf("expected no Attempted paths when CLI ran, got %v", svcErr.Attempted)
	}
	if strings.Contains(svcErr.Error(), "tried ") {
		t.Fatalf("unexpected binary-resolution hint in %q", svcErr.Error())
	}
}

func TestShouldIncludeAttemptedPaths(t *testing.T) {
	if shouldIncludeAttemptedPaths(errors.New("timeout"), context.DeadlineExceeded) {
		t.Fatalf("expected false on deadline exceeded")
	}
	if !shouldIncludeAttemptedPaths(exec.ErrNotFound, nil) {
		t.Fatalf("expected true when executable was not found")
	}
}

// TestOrderedCandidateEntriesIncludesNestedCli covers the `wails3 dev` layout:
// gui/bin/fabrik-gui.exe sits two levels below the repo root, so the checkout
// CLI resolves to <exeDir>/../../cli/fabrik[.exe].
func TestOrderedCandidateEntriesIncludesNestedCli(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("executable: %v", err)
	}
	want := filepath.Clean(filepath.Join(filepath.Dir(exe), "..", "..", "cli", BinBaseName()))
	entries := orderedCandidateEntries("")
	for _, e := range entries {
		if e.path == want {
			return
		}
	}
	t.Fatalf("expected nested cli candidate %q in %v", want, OrderedCandidates(""))
}
