package proc

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// hideWindowAllowlist names the few Windows-reachable functions that may start a
// child process without proc.HideWindow or proc.StartDetached. Every entry must be
// an intentionally visible or interactive command; anything else must hide its window
// so the GUI never flashes a console.
//
// Keep this list short. A stale entry (file or function renamed or deleted) fails the test.
var hideWindowAllowlist = map[string]string{
	// explorer.exe is the visible file manager, not a console child.
	"internal/launcher/openers_windows.go:openDirInWindowsExplorer": "opens the folder in Explorer for the user to see",
	// explorer.exe /select stays visible for the same reason.
	"internal/launcher/openers_windows.go:revealFileInWindowsExplorer": "reveals the file in Explorer for the user to see",
	// The NSIS installer is a GUI program and must show its own progress window.
	"internal/appupdate/spawn_windows.go:spawnDetached": "starts the detached GUI installer",
	// Interactive provider login attaches the terminal on purpose.
	"server_cli.go:runProviderLoginCommand": "interactive CLI login inherits stdin/stdout/stderr",
}

// TestWindowsChildrenHideConsoleWindows statically guards the GUI against console
// window flashes: every Windows-compiled function that starts a child process must
// call proc.HideWindow, proc.StartDetached, or set CREATE_NO_WINDOW together with
// HideWindow. A literal syscall.SysProcAttr with HideWindow: true but without
// CREATE_NO_WINDOW is rejected too, because HideWindow alone still flashes a window
// for console programs.
func TestWindowsChildrenHideConsoleWindows(t *testing.T) {
	g := &execGuard{t: t, fset: token.NewFileSet()}
	inventory := g.walk()

	for key, reason := range hideWindowAllowlist {
		rel, fn, ok := strings.Cut(key, ":")
		if !ok || rel == "" || fn == "" {
			t.Errorf("allowlist key %q must be \"<relative path>:<function>\"", key)
			continue
		}
		if !containsString(inventory[rel], fn) {
			t.Errorf("stale allowlist entry %q (%s): %s has no function %s", key, reason, rel, fn)
		}
	}
}

// execGuard walks the gui module and reports functions that launch console children.
type execGuard struct {
	t    *testing.T
	fset *token.FileSet
}

func (g *execGuard) walk() map[string][]string {
	g.t.Helper()

	root := g.moduleRoot()
	inventory := make(map[string][]string)
	var failures []string

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && skipGuardDir(d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		reachable, err := windowsReachable(path)
		if err != nil {
			return err
		}
		if !reachable {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		file, err := parser.ParseFile(g.fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return fmt.Errorf("parse %s: %w", rel, err)
		}
		g.checkFile(rel, file, inventory, &failures)
		return nil
	})
	if err != nil {
		g.t.Fatalf("walk gui module: %v", err)
	}

	sort.Strings(failures)
	for _, f := range failures {
		g.t.Error(f)
	}
	return inventory
}

// moduleRoot returns the gui module root: two levels above this test file.
func (g *execGuard) moduleRoot() string {
	g.t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		g.t.Fatal("runtime.Caller failed to locate the guard test file")
	}
	root, err := filepath.Abs(filepath.Join(filepath.Dir(file), "..", ".."))
	if err != nil {
		g.t.Fatalf("resolve gui module root: %v", err)
	}
	return root
}

// checkFile inspects one parsed file: function bodies for exec launches and every
// SysProcAttr literal for HideWindow without CREATE_NO_WINDOW.
func (g *execGuard) checkFile(rel string, file *ast.File, inventory map[string][]string, failures *[]string) {
	execNames := execPackageNames(file)

	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncDecl:
			if x.Body == nil {
				inventory[rel] = append(inventory[rel], x.Name.Name)
				return false
			}
			g.checkFunc(rel, x.Name.Name, x.Body, execNames, inventory, failures)
			return false
		case *ast.FuncLit:
			g.checkFunc(rel, "func literal", x.Body, execNames, inventory, failures)
			return false
		}
		return true
	})

	ast.Inspect(file, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		attr, ok := g.sysProcAttr(lit)
		if !ok || !attr.hideWindow || attr.creationFlagsNoWindow {
			return true
		}
		*failures = append(*failures, fmt.Sprintf(
			"%s:%s sets HideWindow: true without CREATE_NO_WINDOW (0x08000000); call proc.HideWindow or add CreationFlags: createNoWindow",
			rel, g.pos(lit.Pos()),
		))
		return true
	})
}

// checkFunc scans one function body (nested literals are checked as their own functions).
func (g *execGuard) checkFunc(
	rel, name string,
	body *ast.BlockStmt,
	execNames map[string]bool,
	inventory map[string][]string,
	failures *[]string,
) {
	inventory[rel] = append(inventory[rel], name)

	var (
		launches     bool
		launchPos    token.Pos
		hides        bool
		flagsAndHide bool
	)
	var nested []*ast.FuncLit

	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			nested = append(nested, x)
			return false
		case *ast.CallExpr:
			if g.isExecConstructor(x, execNames) {
				if !launches {
					launchPos = x.Pos()
				}
				launches = true
			}
			if isHideWindowCall(x) {
				hides = true
			}
		case *ast.CompositeLit:
			if attr, ok := g.sysProcAttr(x); ok && attr.hideWindow && attr.creationFlagsNoWindow {
				flagsAndHide = true
			}
		}
		return true
	})

	if launches && !hides && !flagsAndHide {
		if _, allowed := hideWindowAllowlist[rel+":"+name]; !allowed {
			*failures = append(*failures, fmt.Sprintf(
				"%s:%s launches a console child (exec.Command) without proc.HideWindow/StartDetached; add proc.HideWindow(cmd) or allowlist it with a reason",
				rel, g.pos(launchPos),
			))
		}
	}

	for _, lit := range nested {
		g.checkFunc(rel, "func literal", lit.Body, execNames, inventory, failures)
	}
}

// isExecConstructor reports whether call is pkg.Command(...) or pkg.CommandContext(...)
// for the file's actual os/exec import name.
func (g *execGuard) isExecConstructor(call *ast.CallExpr, execNames map[string]bool) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || !execNames[pkg.Name] {
		return false
	}
	return sel.Sel.Name == "Command" || sel.Sel.Name == "CommandContext"
}

// isHideWindowCall reports whether call is proc.HideWindow/proc.StartDetached, or the
// bare HideWindow/StartDetached used inside the proc package itself.
func isHideWindowCall(call *ast.CallExpr) bool {
	switch fun := call.Fun.(type) {
	case *ast.SelectorExpr:
		pkg, ok := fun.X.(*ast.Ident)
		if !ok || pkg.Name != "proc" {
			return false
		}
		return fun.Sel.Name == "HideWindow" || fun.Sel.Name == "StartDetached"
	case *ast.Ident:
		return fun.Name == "HideWindow" || fun.Name == "StartDetached"
	}
	return false
}

// sysProcAttrInfo describes a syscall.SysProcAttr composite literal.
type sysProcAttrInfo struct {
	hideWindow            bool
	creationFlagsNoWindow bool
}

// sysProcAttr parses a composite literal of type X.SysProcAttr.
func (g *execGuard) sysProcAttr(lit *ast.CompositeLit) (sysProcAttrInfo, bool) {
	sel, ok := lit.Type.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "SysProcAttr" {
		return sysProcAttrInfo{}, false
	}
	var info sysProcAttrInfo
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
			if id, ok := kv.Value.(*ast.Ident); ok && id.Name == "true" {
				info.hideWindow = true
			}
		case "CreationFlags":
			text := strings.ToLower(g.exprText(kv.Value))
			if strings.Contains(text, "createnowindow") ||
				strings.Contains(text, "0x08000000") ||
				strings.Contains(text, "0x8000000") ||
				strings.Contains(text, "134217728") {
				info.creationFlagsNoWindow = true
			}
		}
	}
	return info, true
}

func (g *execGuard) exprText(expr ast.Expr) string {
	var sb strings.Builder
	if err := printer.Fprint(&sb, g.fset, expr); err != nil {
		return ""
	}
	return sb.String()
}

func (g *execGuard) pos(p token.Pos) string {
	position := g.fset.Position(p)
	return fmt.Sprintf("%d", position.Line)
}

// execPackageNames returns the local names under which the file imports "os/exec".
func execPackageNames(file *ast.File) map[string]bool {
	names := make(map[string]bool)
	for _, imp := range file.Imports {
		if strings.Trim(imp.Path.Value, `"`) != "os/exec" {
			continue
		}
		name := "exec"
		if imp.Name != nil {
			if imp.Name.Name == "_" || imp.Name.Name == "." {
				continue
			}
			name = imp.Name.Name
		}
		names[name] = true
	}
	return names
}

// skipGuardDir reports directories that never ship Windows GUI code.
func skipGuardDir(name string) bool {
	switch name {
	case "build", "frontend", "node_modules", "testdata", "vendor":
		return true
	}
	return strings.HasPrefix(name, ".")
}

// windowsReachable reports whether path participates in a windows/amd64 build
// (either desktop or headless), using go/build's own filename suffix and
// //go:build constraint matching.
func windowsReachable(path string) (bool, error) {
	dir, name := filepath.Split(path)
	if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
		return false, nil
	}
	for _, tags := range [][]string{nil, {"headless"}} {
		bc := build.Default
		bc.GOOS = "windows"
		bc.GOARCH = "amd64"
		bc.CgoEnabled = false
		bc.BuildTags = tags
		ok, err := bc.MatchFile(dir, name)
		if err != nil {
			return false, fmt.Errorf("match %s: %w", path, err)
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}

func containsString(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}
