package remoteserver

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func newTestGuard(t *testing.T, roots ...string) *PathGuard {
	t.Helper()
	g, err := NewPathGuard(roots)
	if err != nil {
		t.Fatalf("NewPathGuard: %v", err)
	}
	return g
}

func TestPathGuardInsideRootAllowed(t *testing.T) {
	root := t.TempDir()
	g := newTestGuard(t, root)

	for _, p := range []string{
		root,
		filepath.Join(root, "repo", "file.go"),
		filepath.Join(root, "not", "yet", "created"),
	} {
		if err := g.CheckPath(p); err != nil {
			t.Errorf("CheckPath(%q) = %v, want nil", p, err)
		}
	}
}

func TestPathGuardRefusesDotDotEscape(t *testing.T) {
	root := t.TempDir()
	g := newTestGuard(t, root)

	p := root + string(filepath.Separator) + ".." + string(filepath.Separator) + "etc"
	if err := g.CheckPath(p); !errors.Is(err, ErrPathOutsideRoots) {
		t.Fatalf("CheckPath(%q) = %v, want ErrPathOutsideRoots", p, err)
	}
}

func TestPathGuardRefusesDotDotElementInsideRoot(t *testing.T) {
	root := t.TempDir()
	g := newTestGuard(t, root)

	p := root + "/a/../b"
	if err := g.CheckPath(p); !errors.Is(err, ErrPathOutsideRoots) {
		t.Fatalf("CheckPath(%q) = %v, want ErrPathOutsideRoots", p, err)
	}
	if err := g.CheckPath("a/../b"); !errors.Is(err, ErrPathOutsideRoots) {
		t.Fatalf(`CheckPath("a/../b") = %v, want ErrPathOutsideRoots`, err)
	}
}

func TestPathGuardRefusesDotDotThroughSymlink(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.MkdirAll(filepath.Join(outside, "dir"), 0o700); err != nil {
		t.Fatal(err)
	}
	g := newTestGuard(t, root)

	link := filepath.Join(root, "link")
	if err := os.Symlink(filepath.Join(outside, "dir"), link); err != nil {
		t.Skipf("symlink creation not available: %v", err)
	}
	p := link + string(filepath.Separator) + ".." + string(filepath.Separator) + "x"
	if err := g.CheckPath(p); !errors.Is(err, ErrPathOutsideRoots) {
		t.Fatalf("CheckPath(%q) = %v, want ErrPathOutsideRoots", p, err)
	}
}

func TestPathGuardRefusesSiblingWithSharedPrefix(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	g := newTestGuard(t, root)

	if err := g.CheckPath(filepath.Join(base, "rootevil", "x")); !errors.Is(err, ErrPathOutsideRoots) {
		t.Fatalf("sibling with shared prefix allowed: %v", err)
	}
}

func TestPathGuardWithinContainment(t *testing.T) {
	cases := []struct {
		root, p string
		want    bool
	}{
		{"/a/root", "/a/root", true},
		{"/a/root", "/a/root/x", true},
		{"/a/root", "/a/rootx", false},
		{"/a/root", "/a/x", false},
		{"/a/root", "/a", false},
		{"/", "/x", true},
	}
	for _, tc := range cases {
		if got := within(tc.root, tc.p); got != tc.want {
			t.Errorf("within(%q, %q) = %v, want %v", tc.root, tc.p, got, tc.want)
		}
	}
}

func TestPathGuardRelativePaths(t *testing.T) {
	g := newTestGuard(t, t.TempDir())

	if err := g.CheckPath(""); err != nil {
		t.Errorf(`CheckPath("") = %v, want nil`, err)
	}
	if err := g.CheckPath("a/b"); err != nil {
		t.Errorf(`CheckPath("a/b") = %v, want nil`, err)
	}
	for _, p := range []string{"../x", "a/../../x"} {
		if err := g.CheckPath(p); !errors.Is(err, ErrPathOutsideRoots) {
			t.Errorf("CheckPath(%q) = %v, want ErrPathOutsideRoots", p, err)
		}
	}
}

func TestPathGuardCheckAbsAndRelKinds(t *testing.T) {
	root := t.TempDir()
	g := newTestGuard(t, root)

	if err := g.CheckAbsPath("a/b"); !errors.Is(err, ErrPathOutsideRoots) {
		t.Errorf(`CheckAbsPath("a/b") = %v, want ErrPathOutsideRoots`, err)
	}
	if err := g.CheckAbsPath(""); err != nil {
		t.Errorf(`CheckAbsPath("") = %v, want nil`, err)
	}
	if err := g.CheckAbsPath(filepath.Join(root, "x")); err != nil {
		t.Errorf("CheckAbsPath(inside) = %v, want nil", err)
	}

	if err := g.CheckRelPath("a/b"); err != nil {
		t.Errorf(`CheckRelPath("a/b") = %v, want nil`, err)
	}
	if err := g.CheckRelPath(""); err != nil {
		t.Errorf(`CheckRelPath("") = %v, want nil`, err)
	}
	for _, p := range []string{root, "../x", "a/../b"} {
		if err := g.CheckRelPath(p); !errors.Is(err, ErrPathOutsideRoots) {
			t.Errorf("CheckRelPath(%q) = %v, want ErrPathOutsideRoots", p, err)
		}
	}
}

func TestPathGuardRefusesSymlinkOutOfRoot(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	g := newTestGuard(t, root)

	link := filepath.Join(root, "link")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink creation not available: %v", err)
	}

	for _, p := range []string{
		filepath.Join(link, "secret.txt"),
		filepath.Join(link, "not-yet-created", "deeper"),
	} {
		if err := g.CheckPath(p); !errors.Is(err, ErrPathOutsideRoots) {
			t.Errorf("CheckPath(%q) = %v, want ErrPathOutsideRoots", p, err)
		}
	}
}

func TestPathGuardAllowsSymlinkInsideRoot(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "real")
	if err := os.MkdirAll(target, 0o700); err != nil {
		t.Fatal(err)
	}
	g := newTestGuard(t, root)

	link := filepath.Join(root, "alias")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink creation not available: %v", err)
	}
	if err := g.CheckPath(filepath.Join(link, "file.go")); err != nil {
		t.Fatalf("symlink inside root refused: %v", err)
	}
}

func TestPathGuardWindowsCases(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows-only path rules")
	}
	root := t.TempDir()
	g := newTestGuard(t, root)

	vol := filepath.VolumeName(root)
	other := "Z:"
	if strings.EqualFold(vol, "Z:") {
		other = "Y:"
	}
	for _, p := range []string{
		other + `\x`,
		`\\server\share\x`,
		`\\?\C:\x`,
		`\rooted\x`,
		`C:relative`,
		root + `\a\..\b`,
		`a\..\..\x`,
	} {
		if err := g.CheckPath(p); !errors.Is(err, ErrPathOutsideRoots) {
			t.Errorf("CheckPath(%q) = %v, want ErrPathOutsideRoots", p, err)
		}
	}

	upper := strings.ToUpper(root)
	if err := g.CheckPath(upper + `\sub`); err != nil {
		t.Errorf("case-different root prefix refused: %v", err)
	}
}

func TestPathGuardNewPathGuardValidation(t *testing.T) {
	if _, err := NewPathGuard(nil); err == nil {
		t.Error("NewPathGuard(nil) = nil error, want error")
	}
	if _, err := NewPathGuard([]string{"relative/dir"}); err == nil {
		t.Error("NewPathGuard with relative root = nil error, want error")
	}

	missing := filepath.Join(t.TempDir(), "made", "later")
	g := newTestGuard(t, missing)
	info, err := os.Stat(missing)
	if err != nil || !info.IsDir() {
		t.Fatalf("missing root not created: %v", err)
	}
	if len(g.Roots) != 1 {
		t.Fatalf("Roots = %v, want 1 entry", g.Roots)
	}
}

func TestPathGuardCheckArgsIndexedAndNested(t *testing.T) {
	root := t.TempDir()
	g := newTestGuard(t, root)
	table := PathArgs{
		"Abs.Method": {{Index: 0}},
		"Rel.Method": {{Index: 0, Relative: true}},
	}

	inside := jsonEscape(filepath.Join(root, "x"))
	cases := []struct {
		name    string
		method  string
		args    []string
		wantErr bool
	}{
		{"absolute kind outside", "Abs.Method", []string{`"/etc"`}, true},
		{"absolute kind inside", "Abs.Method", []string{`"` + inside + `"`}, false},
		{"absolute kind relative refused", "Abs.Method", []string{`"sub/x"`}, true},
		{"absolute kind empty ok", "Abs.Method", []string{`""`}, false},
		{"absolute kind non-string", "Abs.Method", []string{`123`}, true},
		{"absolute kind object", "Abs.Method", []string{`{"a":1}`}, true},
		{"absolute kind null allowed", "Abs.Method", []string{`null`}, false},
		{"absolute kind index out of range skipped", "Abs.Method", []string{}, false},
		{"relative kind ok", "Rel.Method", []string{`"sub/x"`}, false},
		{"relative kind empty ok", "Rel.Method", []string{`""`}, false},
		{"relative kind null allowed", "Rel.Method", []string{`null`}, false},
		{"relative kind absolute refused", "Rel.Method", []string{`"` + inside + `"`}, true},
		{"relative kind dotdot refused", "Rel.Method", []string{`"../x"`}, true},
		{"relative kind non-string", "Rel.Method", []string{`5`}, true},
		{"unlisted method ignores index", "Other.Method", []string{`"/etc"`}, false},
		{"nested repo_path outside", "Other.Method", []string{`{"repo_path":"/etc"}`}, true},
		{"nested in array", "Other.Method", []string{`[{"path":"/etc"}]`}, true},
		{"nested path relative refused", "Other.Method", []string{`{"path":"a/b"}`}, true},
		{"nested file_path relative ok", "Other.Method", []string{`{"file_path":"a/b"}`}, false},
		{"nested file_path absolute refused", "Other.Method", []string{`{"file_path":"/etc"}`}, true},
		{"nested file_path dotdot refused", "Other.Method", []string{`{"file_path":"a/../../x"}`}, true},
		{"nested key not in list", "Other.Method", []string{`{"name":"/etc"}`}, false},
		{"nested non-string value", "Other.Method", []string{`{"path":5}`}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := make([]json.RawMessage, len(tc.args))
			for i, a := range tc.args {
				raw[i] = json.RawMessage(a)
			}
			err := g.CheckArgs(tc.method, raw, table)
			if tc.wantErr && !errors.Is(err, ErrPathOutsideRoots) {
				t.Fatalf("CheckArgs = %v, want ErrPathOutsideRoots", err)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("CheckArgs = %v, want nil", err)
			}
		})
	}
}

func TestPathGuardCheckArgsInvalidJSON(t *testing.T) {
	g := newTestGuard(t, t.TempDir())
	table := PathArgs{"Svc.Method": {{Index: 0}}}
	err := g.CheckArgs("Svc.Method", []json.RawMessage{json.RawMessage(`{"path":`)}, table)
	if err == nil {
		t.Fatal("CheckArgs with invalid JSON = nil, want error")
	}
}

// jsonEscape makes a Windows or POSIX path safe to embed in a JSON string literal.
func jsonEscape(p string) string {
	b, _ := json.Marshal(p)
	return strings.Trim(string(b), `"`)
}
