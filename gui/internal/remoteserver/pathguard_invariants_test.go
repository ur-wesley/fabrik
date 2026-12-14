package remoteserver

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"
)

// FuzzPathGuard drives CheckPath (absolute and relative dispatch) with arbitrary
// UTF-8 inputs. It must never panic, an escape shape must always be refused, and
// an accepted absolute path must resolve inside the root. A NUL byte inside the
// root is the one shape the lexical guard accepts; the target proves it can
// never name a real file (os.Lstat rejects it), so the acceptance cannot escape.
func FuzzPathGuard(f *testing.F) {
	guard, err := NewPathGuard([]string{f.TempDir()})
	if err != nil {
		f.Fatalf("NewPathGuard: %v", err)
	}
	root := guard.Roots[0]

	for _, seed := range []string{
		"", ".", "..", "../..", "../../etc/passwd", "a/b/c.go", "a/../b",
		"file.go:12:3", "/etc/passwd", "/", "C:windows", `\\server\share`,
		"a\x00b", "\x00", "a/b\x00/../c", root, filepath.Join(root, "x", "y.go"),
		root + "2/file", root + "\x00/../../etc/passwd", `\\?\C:\Windows`,
		root + "\x00", root + "/sub/../file.go", "   ", "\xff\xfe",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, p string) {
		checkErr := guard.CheckPath(p)
		absErr := guard.CheckAbsPath(p)
		relErr := guard.CheckRelPath(p)

		// The nested walker applies the absolute rule to a "path" key.
		if utf8.ValidString(p) {
			raw, marshalErr := json.Marshal(map[string]any{"path": p})
			if marshalErr != nil {
				t.Fatalf("marshal %q: %v", p, marshalErr)
			}
			nested := guard.CheckArgs("test.Method", []json.RawMessage{raw}, PathArgs{})
			if (nested == nil) != (absErr == nil) {
				t.Fatalf("CheckArgs(nested path %q) = %v but CheckAbsPath = %v", p, nested, absErr)
			}
		}

		// Escape shapes always fail, whatever else they contain.
		if hasDotDotElement(p) {
			for name, err := range map[string]error{
				"CheckPath": checkErr, "CheckAbsPath": absErr, "CheckRelPath": relErr,
			} {
				if err == nil {
					t.Fatalf("%s(%q) accepted a path with a .. element", name, p)
				}
				if !errors.Is(err, ErrPathOutsideRoots) {
					t.Fatalf("%s(%q) = %v, want ErrPathOutsideRoots", name, p, err)
				}
			}
			return
		}

		if checkErr == nil && strings.ContainsRune(p, 0) {
			if _, statErr := os.Lstat(p); statErr == nil {
				t.Fatalf("CheckPath(%q) accepted a NUL path that exists on disk", p)
			}
		}

		if checkErr == nil && filepath.IsAbs(p) {
			resolved, resolveErr := resolveExisting(filepath.Clean(p))
			if resolveErr != nil {
				t.Fatalf("CheckPath(%q) accepted but resolveExisting failed: %v", p, resolveErr)
			}
			if !within(root, resolved) {
				t.Fatalf("CheckPath(%q) accepted %q outside root %q", p, resolved, root)
			}
		}
	})
}

// TestPathGuardRefusesEscapeShapes is the deterministic companion to the fuzz
// target: sibling-prefix roots, traversal, relative traversal and NUL-carrying
// traversal are all refused with ErrPathOutsideRoots.
func TestPathGuardRefusesEscapeShapes(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	sibling := filepath.Join(base, "root2")
	guard, err := NewPathGuard([]string{root})
	if err != nil {
		t.Fatalf("NewPathGuard: %v", err)
	}
	if mkdirErr := os.MkdirAll(sibling, 0o700); mkdirErr != nil {
		t.Fatalf("mkdir sibling: %v", mkdirErr)
	}
	siblingFile := filepath.Join(sibling, "file.go")
	if writeErr := os.WriteFile(siblingFile, []byte("package sibling\n"), 0o600); writeErr != nil {
		t.Fatalf("write sibling file: %v", writeErr)
	}

	absolute := []string{
		sibling,
		siblingFile,
		root + "2",
		root + "2/file",
		root + string(filepath.Separator) + ".." + string(filepath.Separator) + "root2",
		root + "/sub/../../root2/file",
		root + "\x00/../../etc/passwd",
		root + "\x00/../root2/file",
		filepath.Join(root, "..", "root2", "file.go"),
	}
	for _, p := range absolute {
		if err := guard.CheckAbsPath(p); !errors.Is(err, ErrPathOutsideRoots) {
			t.Errorf("CheckAbsPath(%q) = %v, want ErrPathOutsideRoots", p, err)
		}
		if err := guard.CheckPath(p); !errors.Is(err, ErrPathOutsideRoots) {
			t.Errorf("CheckPath(%q) = %v, want ErrPathOutsideRoots", p, err)
		}
	}

	relative := []string{
		"../../etc/passwd",
		"..",
		"a/../../b",
		"sub/../../../root2/file",
		"a\x00/../../etc/passwd",
	}
	if runtime.GOOS == "windows" {
		relative = append(relative, `..\..\windows\system32`)
	}
	for _, p := range relative {
		if err := guard.CheckRelPath(p); !errors.Is(err, ErrPathOutsideRoots) {
			t.Errorf("CheckRelPath(%q) = %v, want ErrPathOutsideRoots", p, err)
		}
		if err := guard.CheckPath(p); !errors.Is(err, ErrPathOutsideRoots) {
			t.Errorf("CheckPath(%q) = %v, want ErrPathOutsideRoots", p, err)
		}
	}

	// An absolute path handed to the relative check is refused, not re-anchored.
	if err := guard.CheckRelPath(siblingFile); !errors.Is(err, ErrPathOutsideRoots) {
		t.Errorf("CheckRelPath(%q) = %v, want ErrPathOutsideRoots", siblingFile, err)
	}

	// The root itself and a not-yet-created child stay allowed.
	for _, p := range []string{root, filepath.Join(root, "new", "file.go")} {
		if err := guard.CheckAbsPath(p); err != nil {
			t.Errorf("CheckAbsPath(%q) = %v, want nil", p, err)
		}
	}
}

// symlinkOrSkip creates a symlink, skipping on a host that forbids it.
func symlinkOrSkip(t *testing.T, oldname, newname string) {
	t.Helper()
	err := os.Symlink(oldname, newname)
	if err == nil {
		return
	}
	lower := strings.ToLower(err.Error())
	if errors.Is(err, os.ErrPermission) || strings.Contains(lower, "privilege") ||
		strings.Contains(lower, "not supported") || strings.Contains(lower, "cannot create") {
		t.Skipf("host forbids symlink creation: %v", err)
	}
	t.Fatalf("symlink %s -> %s: %v", newname, oldname, err)
}

// TestPathGuardRefusesSymlinkEscape creates a symlink inside the root that
// points outside it. The guard resolves symlinks, so the escape must be refused
// while an inside link stays usable.
func TestPathGuardRefusesSymlinkEscape(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatalf("mkdir root: %v", err)
	}
	if err := os.MkdirAll(outside, 0o700); err != nil {
		t.Fatalf("mkdir outside: %v", err)
	}
	target := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(target, []byte("secret\n"), 0o600); err != nil {
		t.Fatalf("write target: %v", err)
	}

	link := filepath.Join(root, "escape")
	symlinkOrSkip(t, outside, link)

	guard, err := NewPathGuard([]string{root})
	if err != nil {
		t.Fatalf("NewPathGuard: %v", err)
	}

	for _, p := range []string{
		link,
		filepath.Join(link, "secret.txt"),
	} {
		if checkErr := guard.CheckAbsPath(p); !errors.Is(checkErr, ErrPathOutsideRoots) {
			t.Errorf("CheckAbsPath(%q) = %v, want ErrPathOutsideRoots", p, checkErr)
		}
		if checkErr := guard.CheckPath(p); !errors.Is(checkErr, ErrPathOutsideRoots) {
			t.Errorf("CheckPath(%q) = %v, want ErrPathOutsideRoots", p, checkErr)
		}
	}

	// A symlink that stays inside the root is still allowed.
	insideDir := filepath.Join(root, "inside")
	if err := os.MkdirAll(insideDir, 0o700); err != nil {
		t.Fatalf("mkdir inside: %v", err)
	}
	insideLink := filepath.Join(root, "inside-link")
	symlinkOrSkip(t, insideDir, insideLink)
	if checkErr := guard.CheckAbsPath(filepath.Join(insideLink, "file.go")); checkErr != nil {
		t.Errorf("CheckAbsPath(inside symlink) = %v, want nil", checkErr)
	}
}

// TestPathGuardFileRefSuffix applies the ":line:col" rule to relative and
// absolute file references at the argument-table level.
func TestPathGuardFileRefSuffix(t *testing.T) {
	root := t.TempDir()
	guard, err := NewPathGuard([]string{root})
	if err != nil {
		t.Fatalf("NewPathGuard: %v", err)
	}
	target := filepath.Join(root, "main.go")
	if writeErr := os.WriteFile(target, []byte("package main\n"), 0o600); writeErr != nil {
		t.Fatalf("write target: %v", writeErr)
	}

	relativeTable := PathArgs{"FilesService.ReadRepoFile": {
		{Index: 0},
		{Index: 1, Relative: true, FileRef: true},
	}}
	plainRelative := PathArgs{"FilesService.ReadRepoFile": {
		{Index: 0},
		{Index: 1, Relative: true},
	}}
	absoluteTable := PathArgs{"FilesService.ReadRepoFile": {
		{Index: 0},
		{Index: 1, FileRef: true},
	}}
	args := func(t *testing.T, repo, ref string) []json.RawMessage {
		t.Helper()
		repoRaw, marshalErr := json.Marshal(repo)
		if marshalErr != nil {
			t.Fatalf("marshal repo: %v", marshalErr)
		}
		refRaw, marshalErr := json.Marshal(ref)
		if marshalErr != nil {
			t.Fatalf("marshal ref: %v", marshalErr)
		}
		return []json.RawMessage{repoRaw, refRaw}
	}

	for _, ref := range []string{
		"main.go", "main.go:1", "main.go:7:3", "pkg/deep/file.go:120:9",
	} {
		if checkErr := guard.CheckArgs("FilesService.ReadRepoFile", args(t, root, ref), relativeTable); checkErr != nil {
			t.Errorf("CheckArgs(ref=%q) = %v, want nil", ref, checkErr)
		}
	}

	// Without FileRef the line suffix stays part of the path. Windows rejects
	// the colon; Unix accepts it, which is exactly why the generated table marks
	// file references explicitly.
	if runtime.GOOS == "windows" {
		for _, ref := range []string{"main.go:1", "main.go:7:3"} {
			if checkErr := guard.CheckArgs("FilesService.ReadRepoFile", args(t, root, ref), plainRelative); checkErr == nil {
				t.Errorf("CheckArgs(ref=%q, no FileRef) accepted, want error", ref)
			}
		}
	} else if checkErr := guard.CheckArgs("FilesService.ReadRepoFile", args(t, root, "main.go:1"), plainRelative); checkErr != nil {
		t.Logf("plain relative ref rejected on %s: %v", runtime.GOOS, checkErr)
	}

	// The suffix must not hide an escape.
	for _, ref := range []string{
		"../main.go:1", "../../etc/passwd:1:2", "a/../../b:3",
	} {
		if checkErr := guard.CheckArgs("FilesService.ReadRepoFile", args(t, root, ref), relativeTable); checkErr == nil {
			t.Errorf("CheckArgs(ref=%q) accepted an escape, want error", ref)
		}
	}

	// Absolute file refs keep the containment check after the suffix is removed.
	if checkErr := guard.CheckArgs("FilesService.ReadRepoFile", args(t, root, target+":4:2"), absoluteTable); checkErr != nil {
		t.Errorf("CheckArgs(absolute ref) = %v, want nil", checkErr)
	}
	outsideRef := filepath.Join(t.TempDir(), "outside.go") + ":1"
	if checkErr := guard.CheckArgs("FilesService.ReadRepoFile", args(t, root, outsideRef), absoluteTable); checkErr == nil {
		t.Errorf("CheckArgs(ref=%q) accepted an outside path, want error", outsideRef)
	}

	// JSON null is an absent argument; a non-string path value is refused.
	nullArgs := []json.RawMessage{json.RawMessage(`null`), json.RawMessage(`null`)}
	if checkErr := guard.CheckArgs("FilesService.ReadRepoFile", nullArgs, relativeTable); checkErr != nil {
		t.Errorf("CheckArgs(null args) = %v, want nil", checkErr)
	}
	repoRaw, marshalErr := json.Marshal(root)
	if marshalErr != nil {
		t.Fatalf("marshal root: %v", marshalErr)
	}
	numberArgs := []json.RawMessage{repoRaw, json.RawMessage(`123`)}
	if checkErr := guard.CheckArgs("FilesService.ReadRepoFile", numberArgs, relativeTable); !errors.Is(checkErr, ErrPathOutsideRoots) {
		t.Errorf("CheckArgs(numeric ref) = %v, want ErrPathOutsideRoots", checkErr)
	}

	// An out-of-range index is ignored instead of panicking.
	outOfRange := PathArgs{"FilesService.ReadRepoFile": {{Index: 9, Relative: true}}}
	if checkErr := guard.CheckArgs("FilesService.ReadRepoFile", args(t, root, "main.go"), outOfRange); checkErr != nil {
		t.Errorf("CheckArgs(out-of-range index) = %v, want nil", checkErr)
	}
}

// TestPathGuardNulByteIsInert documents the one shape the lexical guard accepts:
// a NUL byte inside the root. It cannot name a real file, so the acceptance is
// inert, and it is still refused as soon as it carries traversal.
func TestPathGuardNulByteIsInert(t *testing.T) {
	root := t.TempDir()
	guard, err := NewPathGuard([]string{root})
	if err != nil {
		t.Fatalf("NewPathGuard: %v", err)
	}

	inert := root + string(filepath.Separator) + "a\x00b"
	if checkErr := guard.CheckAbsPath(inert); checkErr != nil {
		t.Fatalf("CheckAbsPath(%q) = %v, want the documented lexical acceptance", inert, checkErr)
	}
	if _, statErr := os.Lstat(inert); statErr == nil {
		t.Fatal("a NUL path exists on disk; the acceptance is no longer inert")
	}

	for _, p := range []string{
		inert + "/../../etc/passwd",
		root + "\x00/../../etc/passwd",
		"a\x00/../../etc/passwd",
		"\x00/../etc/passwd",
	} {
		if checkErr := guard.CheckPath(p); !errors.Is(checkErr, ErrPathOutsideRoots) {
			t.Errorf("CheckPath(%q) = %v, want ErrPathOutsideRoots", p, checkErr)
		}
	}
}
