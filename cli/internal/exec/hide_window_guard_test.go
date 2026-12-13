package exec

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// hideWindowGuardCallNames are the helper names that make a command spawn
// console-safe: they either hide the console window or install a hidden
// process-tree kill.
//
//nolint:gochecknoglobals // static guard data, never mutated.
var hideWindowGuardCallNames = map[string]bool{
	"HideWindow":           true,
	"ConfigureProcessTree": true,
	"configureDetached":    true,
	"prepareCommand":       true,
}

// hideWindowGuardAllowlist is the tiny, documented exemption list for commands
// that intentionally own a visible console. Keys are "<path under cli/>:<func>".
// Every entry must still exist in Windows-compiled sources.
//
//nolint:gochecknoglobals // static guard data, never mutated.
var hideWindowGuardAllowlist = map[string]string{
	"internal/exec/exec.go:RunInteractive": "attaches the real stdio of an interactive TUI; it must keep the user's console visible",
}

// TestWindowsCompiledCommandsSuppressConsoleWindow statically enforces that
// every os/exec.Command / os/exec.CommandContext call site in code that can
// compile for Windows hides the spawned console window.
func TestWindowsCompiledCommandsSuppressConsoleWindow(t *testing.T) {
	root := cliModuleRoot(t)
	files := windowsCompiledFiles(t, root)
	if len(files) == 0 {
		t.Fatalf("no Windows-compiled Go files found under %s", root)
	}

	declared := make(map[string]bool, len(files))
	violations := make([]string, 0, len(files))

	for _, path := range files {
		rel, relErr := relativeToRoot(root, path)
		if relErr != nil {
			t.Fatalf("relative path for %s: %v", path, relErr)
		}
		fset := token.NewFileSet()
		file, parseErr := parser.ParseFile(fset, path, nil, 0)
		if parseErr != nil {
			t.Fatalf("parse %s: %v", rel, parseErr)
		}
		aliases, dotImport := osExecImportAliases(file)
		if len(aliases) == 0 && !dotImport {
			continue
		}
		ast.Inspect(file, func(node ast.Node) bool {
			switch fn := node.(type) {
			case *ast.FuncDecl:
				if fn.Body == nil || fn.Name == nil {
					return true
				}
				key := rel + ":" + fn.Name.Name
				declared[key] = true
				pos, unguarded := unguardedExecCall(fn.Body, aliases, dotImport)
				if !unguarded {
					return true
				}
				if _, allowlisted := hideWindowGuardAllowlist[key]; allowlisted {
					return false
				}
				violations = append(violations, fmt.Sprintf(
					"%s: function %s spawns os/exec.Command* without HideWindow/ConfigureProcessTree/createNoWindow",
					fset.Position(pos), fn.Name.Name))
			case *ast.FuncLit:
				if fn.Body == nil {
					return true
				}
				pos, unguarded := unguardedExecCall(fn.Body, aliases, dotImport)
				if !unguarded {
					return true
				}
				violations = append(violations, fmt.Sprintf(
					"%s: function literal spawns os/exec.Command* without HideWindow/ConfigureProcessTree/createNoWindow",
					fset.Position(pos)))
			}
			return true
		})
	}

	sort.Strings(violations)
	if len(violations) > 0 {
		t.Errorf("Windows console-window guard found %d unguarded command spawn(s):\n%s",
			len(violations), strings.Join(violations, "\n"))
	}
	for key, reason := range hideWindowGuardAllowlist {
		if !declared[key] {
			t.Errorf("stale allowlist entry %q (%s): function not found in Windows-compiled sources", key, reason)
		}
	}
}

// TestSysProcAttrHideWindowLiteralsSetCreationFlags blocks the Windows 11 bug
// where SW_HIDE (HideWindow: true) without CREATE_NO_WINDOW still flashes a
// console: a SysProcAttr literal that sets HideWindow must also set
// CreationFlags with createNoWindow/0x08000000.
func TestSysProcAttrHideWindowLiteralsSetCreationFlags(t *testing.T) {
	root := cliModuleRoot(t)
	violations := make([]string, 0)

	for _, path := range windowsCompiledFiles(t, root) {
		rel, relErr := relativeToRoot(root, path)
		if relErr != nil {
			t.Fatalf("relative path for %s: %v", path, relErr)
		}
		fset := token.NewFileSet()
		file, parseErr := parser.ParseFile(fset, path, nil, 0)
		if parseErr != nil {
			t.Fatalf("parse %s: %v", rel, parseErr)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			lit, isLit := node.(*ast.CompositeLit)
			if !isLit || !isSysProcAttrType(lit.Type) {
				return true
			}
			hide, hasCreationFlags, hasNoWindow := sysProcAttrLiteralFields(lit)
			if hide && (!hasCreationFlags || !hasNoWindow) {
				violations = append(violations, fmt.Sprintf(
					"%s: syscall.SysProcAttr{HideWindow: true} must also set CreationFlags to createNoWindow/0x08000000",
					fset.Position(lit.Pos())))
			}
			return true
		})
	}

	sort.Strings(violations)
	if len(violations) > 0 {
		t.Errorf("Windows console-window guard found %d incomplete SysProcAttr literal(s):\n%s",
			len(violations), strings.Join(violations, "\n"))
	}
}

// unguardedExecCall reports the first os/exec spawn in body that has no
// console-hiding guard in the same function scope. Nested function literals are
// inspected on their own, so a guard hidden inside a closure does not count.
func unguardedExecCall(body *ast.BlockStmt, aliases map[string]bool, dotImport bool) (token.Pos, bool) {
	guarded := false
	spawn := token.NoPos
	ast.Inspect(body, func(node ast.Node) bool {
		if node == nil {
			return false
		}
		if _, nested := node.(*ast.FuncLit); nested {
			return false
		}
		switch n := node.(type) {
		case *ast.CallExpr:
			if isConsoleWindowGuardCall(n) {
				guarded = true
			}
			if spawn == token.NoPos && isOSExecSpawnCall(n, aliases, dotImport) {
				spawn = n.Pos()
			}
		case *ast.CompositeLit:
			if isSysProcAttrType(n.Type) {
				hide, hasCreationFlags, hasNoWindow := sysProcAttrLiteralFields(n)
				if hide && hasCreationFlags && hasNoWindow {
					guarded = true
				}
			}
		}
		return true
	})
	if spawn == token.NoPos || guarded {
		return token.NoPos, false
	}
	return spawn, true
}

// osExecImportAliases returns the local names bound to the "os/exec" package in
// file, plus whether it was dot-imported.
func osExecImportAliases(file *ast.File) (map[string]bool, bool) {
	aliases := make(map[string]bool, 1)
	dotImport := false
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil || path != "os/exec" {
			continue
		}
		if spec.Name == nil {
			aliases["exec"] = true
			continue
		}
		switch spec.Name.Name {
		case "_":
		case ".":
			dotImport = true
		default:
			aliases[spec.Name.Name] = true
		}
	}
	return aliases, dotImport
}

// isOSExecSpawnCall reports whether call is os/exec.Command or
// os/exec.CommandContext through one of the file's os/exec aliases.
func isOSExecSpawnCall(call *ast.CallExpr, aliases map[string]bool, dotImport bool) bool {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		return dotImport && (fun.Name == "Command" || fun.Name == "CommandContext")
	case *ast.SelectorExpr:
		qualifier, ok := fun.X.(*ast.Ident)
		if !ok {
			return false
		}
		return aliases[qualifier.Name] && (fun.Sel.Name == "Command" || fun.Sel.Name == "CommandContext")
	default:
		return false
	}
}

// isConsoleWindowGuardCall reports whether call is one of the console-hiding
// helpers referenced with the documented name.
func isConsoleWindowGuardCall(call *ast.CallExpr) bool {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		return hideWindowGuardCallNames[fun.Name]
	case *ast.SelectorExpr:
		return hideWindowGuardCallNames[fun.Sel.Name]
	default:
		return false
	}
}

// isSysProcAttrType reports whether expr spells syscall.SysProcAttr (or a bare
// SysProcAttr inside the syscall package).
func isSysProcAttrType(expr ast.Expr) bool {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name == "SysProcAttr"
	case *ast.SelectorExpr:
		return t.Sel.Name == "SysProcAttr"
	case *ast.StarExpr:
		return isSysProcAttrType(t.X)
	default:
		return false
	}
}

// sysProcAttrLiteralFields reports the SysProcAttr literal keys that matter for
// console suppression: HideWindow: true, a CreationFlags key at all, and a
// CreationFlags value that mentions createNoWindow/0x08000000.
func sysProcAttrLiteralFields(lit *ast.CompositeLit) (hide, hasCreationFlags, hasNoWindow bool) {
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch key.Name {
		case "HideWindow":
			value, isIdent := kv.Value.(*ast.Ident)
			if isIdent && value.Name == "true" {
				hide = true
			}
		case "CreationFlags":
			hasCreationFlags = true
			hasNoWindow = mentionsCreateNoWindow(kv.Value)
		}
	}
	return hide, hasCreationFlags, hasNoWindow
}

// mentionsCreateNoWindow reports whether expr references the console-suppressing
// creation flag by name or by its 0x08000000 value.
func mentionsCreateNoWindow(expr ast.Expr) bool {
	found := false
	ast.Inspect(expr, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.Ident:
			if n.Name == "createNoWindow" {
				found = true
			}
		case *ast.BasicLit:
			if n.Kind != token.INT {
				return !found
			}
			if value, err := strconv.ParseUint(n.Value, 0, 64); err == nil && value == 0x08000000 {
				found = true
			}
		}
		return !found
	})
	return found
}

// cliModuleRoot returns the cli/ module root that owns this test.
func cliModuleRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller could not locate the guard test")
	}
	// <cli>/internal/exec/hide_window_guard_test.go -> <cli>
	root := filepath.Dir(filepath.Dir(filepath.Dir(file)))
	if !hasCLIModule(t, root) {
		alt, err := filepath.Abs(filepath.Join("..", ".."))
		if err != nil {
			t.Fatalf("resolve cli module root: %v", err)
		}
		root = alt
	}
	if !hasCLIModule(t, root) {
		t.Fatalf("%s does not look like the cli module root", root)
	}
	return root
}

// hasCLIModule reports whether dir holds the cli go.mod.
func hasCLIModule(t *testing.T, dir string) bool {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return false
	}
	return strings.Contains(string(data), "module github.com/ur-wesley/fabrik/cli")
}

// windowsCompiledFiles lists every non-test .go file under root that the Go
// toolchain would compile for windows/amd64 (build tags and filename suffixes
// included).
func windowsCompiledFiles(t *testing.T, root string) []string {
	t.Helper()
	buildContext := build.Default
	buildContext.GOOS = "windows"
	buildContext.GOARCH = "amd64"
	buildContext.CgoEnabled = false

	files := make([]string, 0, 512)
	walkErr := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := entry.Name()
		if entry.IsDir() {
			if path == root {
				return nil
			}
			if name == "vendor" || name == "testdata" || name == "node_modules" ||
				strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		matches, matchErr := buildContext.MatchFile(filepath.Dir(path), name)
		if matchErr != nil {
			return fmt.Errorf("match %s: %w", path, matchErr)
		}
		if matches {
			files = append(files, path)
		}
		return nil
	})
	if walkErr != nil {
		t.Fatalf("walk %s: %v", root, walkErr)
	}
	sort.Strings(files)
	return files
}

// relativeToRoot rewrites path as a slash path relative to root.
func relativeToRoot(root, path string) (string, error) {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(rel), nil
}
