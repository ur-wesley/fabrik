package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// suggestNames returns the entry names of a suggestion result.
func suggestNames(res ServerDirSuggestions) []string {
	out := make([]string, 0, len(res.Entries))
	for _, e := range res.Entries {
		out = append(out, e.Name)
	}
	return out
}

func mkdirs(t *testing.T, base string, names ...string) {
	t.Helper()
	for _, n := range names {
		if err := os.MkdirAll(filepath.Join(base, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSuggestDirectoriesEmptyInputListsRoots(t *testing.T) {
	r1 := filepath.Join(t.TempDir(), "one")
	r2 := filepath.Join(t.TempDir(), "two")
	mkdirs(t, r1, "inside")
	mkdirs(t, r2)
	svc := newServerInfoService([]string{r1, r2}, false, false, "test", nil)

	res, err := svc.SuggestDirectories("", 20)
	if err != nil {
		t.Fatal(err)
	}
	if res.Base != "" {
		t.Fatalf("Base = %q, want empty", res.Base)
	}
	canon1, err := filepath.EvalSymlinks(r1)
	if err != nil {
		t.Fatal(err)
	}
	canon2, err := filepath.EvalSymlinks(r2)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 2 || res.Entries[0].Path != filepath.Clean(canon1) || res.Entries[1].Path != filepath.Clean(canon2) {
		t.Fatalf("entries = %+v, want the two roots", res.Entries)
	}
}

func TestSuggestDirectoriesRootWithoutSeparatorListsItsChildren(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "shared")
	mkdirs(t, root, "child")
	mkdirs(t, parent, "sibling-outside")
	svc := newServerInfoService([]string{root}, false, false, "test", nil)

	res, err := svc.SuggestDirectories(root, 20)
	if err != nil {
		t.Fatal(err)
	}
	if got := suggestNames(res); len(got) != 1 || got[0] != "child" {
		t.Fatalf("names = %v, want [child] (children of the root, not of its parent)", got)
	}
	if res.Base != filepath.Clean(root) {
		t.Fatalf("Base = %q, want %q", res.Base, root)
	}
}

func TestSuggestDirectoriesPrefixFilterIsCaseInsensitive(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "alpha", "alphabet", "beta")
	svc := newServerInfoService([]string{root}, false, false, "test", nil)

	res, err := svc.SuggestDirectories(filepath.Join(root, "ALP"), 20)
	if err != nil {
		t.Fatal(err)
	}
	got := suggestNames(res)
	if len(got) != 2 || got[0] != "alpha" || got[1] != "alphabet" {
		t.Fatalf("names = %v, want [alpha alphabet]", got)
	}
	if res.Base != filepath.Clean(root) {
		t.Fatalf("Base = %q, want %q", res.Base, root)
	}
}

func TestSuggestDirectoriesTrailingSeparatorListsDirectory(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "docs", "src")
	svc := newServerInfoService([]string{root}, false, false, "test", nil)

	res, err := svc.SuggestDirectories(root+string(filepath.Separator), 20)
	if err != nil {
		t.Fatal(err)
	}
	if got := suggestNames(res); len(got) != 2 {
		t.Fatalf("names = %v, want docs and src", got)
	}
}

func TestSuggestDirectoriesBaseOutsideRootsIsEmpty(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	mkdirs(t, outside, "secret")
	svc := newServerInfoService([]string{root}, false, false, "test", nil)

	for _, in := range []string{
		outside + string(filepath.Separator),
		filepath.Join(outside, "sec"),
		filepath.Dir(root) + string(filepath.Separator),
	} {
		res, err := svc.SuggestDirectories(in, 20)
		if err != nil {
			t.Fatalf("SuggestDirectories(%q) error = %v, want empty result", in, err)
		}
		if len(res.Entries) != 0 {
			t.Fatalf("SuggestDirectories(%q) entries = %v, want none", in, suggestNames(res))
		}
	}
}

func TestSuggestDirectoriesRefusesRelativeHomeAndDotDot(t *testing.T) {
	root := t.TempDir()
	svc := newServerInfoService([]string{root}, false, false, "test", nil)

	for _, in := range []string{"projects", "relative/path", "~", "~/code", "~/", root + string(filepath.Separator) + "..", root + "/../x"} {
		if _, err := svc.SuggestDirectories(in, 20); err == nil {
			t.Fatalf("SuggestDirectories(%q) succeeded, want error", in)
		}
	}
	_, err := svc.SuggestDirectories("projects", 20)
	if err == nil || !strings.Contains(err.Error(), "absolute path inside a shared folder") {
		t.Fatalf("relative input error = %v, want the absolute-path message", err)
	}
}

func TestSuggestDirectoriesSkipsHiddenUnlessPrefixDot(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, ".cache", "visible")
	svc := newServerInfoService([]string{root}, false, false, "test", nil)

	res, err := svc.SuggestDirectories(root+string(filepath.Separator), 20)
	if err != nil {
		t.Fatal(err)
	}
	if got := suggestNames(res); len(got) != 1 || got[0] != "visible" {
		t.Fatalf("names = %v, want [visible]", got)
	}
	res, err = svc.SuggestDirectories(filepath.Join(root, "."+"c"), 20)
	if err != nil {
		t.Fatal(err)
	}
	if got := suggestNames(res); len(got) != 1 || got[0] != ".cache" {
		t.Fatalf("dot prefix names = %v, want [.cache]", got)
	}
}

func TestSuggestDirectoriesMarksGitRepos(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "repo", "plain")
	mkdirs(t, filepath.Join(root, "repo"), ".git")
	svc := newServerInfoService([]string{root}, false, false, "test", nil)

	res, err := svc.SuggestDirectories(root+string(filepath.Separator), 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 2 {
		t.Fatalf("entries = %+v, want 2", res.Entries)
	}
	for _, e := range res.Entries {
		if want := e.Name == "repo"; e.IsGitRepo != want {
			t.Fatalf("entry %s IsGitRepo = %v, want %v", e.Name, e.IsGitRepo, want)
		}
	}
}

func TestSuggestDirectoriesLimit(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "a", "b", "c", "d", "e")
	svc := newServerInfoService([]string{root}, false, false, "test", nil)
	in := root + string(filepath.Separator)

	res, err := svc.SuggestDirectories(in, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got := suggestNames(res); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("limit 2 names = %v, want [a b]", got)
	}
	res, err = svc.SuggestDirectories(in, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 5 {
		t.Fatalf("limit 0 (default 20) gave %d entries, want 5", len(res.Entries))
	}
}

func TestSuggestDirectoriesDropsSymlinkEscapes(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	mkdirs(t, root, "real")
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Skipf("symlink creation not available: %v", err)
	}
	svc := newServerInfoService([]string{root}, false, false, "test", nil)

	res, err := svc.SuggestDirectories(root+string(filepath.Separator), 20)
	if err != nil {
		t.Fatal(err)
	}
	if got := suggestNames(res); len(got) != 1 || got[0] != "real" {
		t.Fatalf("names = %v, want [real] (symlink to outside excluded)", got)
	}
}
