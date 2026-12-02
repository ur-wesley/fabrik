package remoteserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// ErrPathOutsideRoots is returned when a path argument falls outside every configured root.
var ErrPathOutsideRoots = errors.New("path outside allowed roots")

// pathArgKeyNames are JSON object keys whose string values are treated as paths wherever they nest.
// They are compared after normalizeKey, so every casing and separator style matches.
var pathArgKeyNames = []string{
	"repo",
	"repo_path",
	"repo_root",
	"repo_dir",
	"root",
	"cwd",
	"dir",
	"path",
	"file_path",
	"workdir",
	"work_dir",
	"working_dir",
	"worktree_path",
	"project_root",
	"target_dir",
	"dest",
	"destination",
	"output_dir",
}

// pathArgKeys is the normalized set of pathArgKeyNames.
var pathArgKeys = normalizedSet(pathArgKeyNames)

// relativeKeyNames are the path keys whose values are relative paths; the rest are absolute-kind.
var relativeKeyNames = []string{"file_path"}

// relativeKeys is the normalized set of relativeKeyNames.
var relativeKeys = normalizedSet(relativeKeyNames)

// normalizeKey folds a JSON key the way encoding/json matches struct fields, then drops
// separators so that "repo_path", "repoPath" and "REPOPATH" compare equal.
func normalizeKey(k string) string {
	k = strings.ToLower(strings.ToUpper(k))
	return strings.NewReplacer("_", "", "-", "").Replace(k)
}

func normalizedSet(names []string) map[string]bool {
	set := make(map[string]bool, len(names))
	for _, n := range names {
		set[normalizeKey(n)] = true
	}
	return set
}

// fileRefLineSuffix matches the ":line" or ":line:col" suffix of a file reference.
var fileRefLineSuffix = regexp.MustCompile(`:\d+(:\d+)?$`)

// PathArg describes one wire argument that carries a path.
// Relative marks arguments that must be relative (validated lexically, never anchored).
type PathArg struct {
	Index    int
	Relative bool
	// FileRef marks a file reference that may end in ":line" or ":line:col". The suffix is
	// removed before the check, because filepath.IsLocal rejects colons on Windows.
	FileRef bool
}

// PathArgs maps "Service.Method" to the path arguments of that method.
type PathArgs map[string][]PathArg

// PathGuard refuses path arguments that resolve outside the server's root folders.
type PathGuard struct {
	Roots []string
}

// NewPathGuard validates and resolves the root folders, creating missing ones with mode 0700.
func NewPathGuard(roots []string) (*PathGuard, error) {
	if len(roots) == 0 {
		return nil, errors.New("path guard: at least one root is required")
	}
	resolved := make([]string, 0, len(roots))
	for _, r := range roots {
		clean := filepath.Clean(r)
		if !filepath.IsAbs(clean) {
			return nil, fmt.Errorf("path guard: root must be absolute: %s", r)
		}
		if err := os.MkdirAll(clean, 0o700); err != nil {
			return nil, fmt.Errorf("path guard: create root %s: %w", clean, err)
		}
		resolvedPath, err := filepath.EvalSymlinks(clean)
		if err != nil {
			return nil, fmt.Errorf("path guard: resolve root %s: %w", clean, err)
		}
		resolved = append(resolved, filepath.Clean(resolvedPath))
	}
	return &PathGuard{Roots: resolved}, nil
}

// ValidateRoots refuses shared folders that would expose a protected folder. A root is refused when
// it equals or contains a protected folder, or when it is a file system root. Both sides are
// resolved through symlinks first, and comparison is case-insensitive on Windows. It creates nothing.
func ValidateRoots(roots, protected []string) error {
	type guarded struct{ label, resolved string }
	prot := make([]guarded, 0, len(protected))
	for _, p := range protected {
		if p == "" {
			continue
		}
		r, err := resolveAbsolute(p)
		if err != nil {
			return fmt.Errorf("protected folder %s: %w", p, err)
		}
		prot = append(prot, guarded{label: p, resolved: r})
	}
	for _, root := range roots {
		resolved, err := resolveAbsolute(root)
		if err != nil {
			return fmt.Errorf("shared folder %s: %w", root, err)
		}
		if filepath.Dir(resolved) == resolved {
			return fmt.Errorf("shared folder %s would expose the whole file system; choose a more specific folder", root)
		}
		for _, p := range prot {
			if within(resolved, p.resolved) {
				return fmt.Errorf("shared folder %s would expose %s; choose a more specific folder", root, p.label)
			}
		}
	}
	return nil
}

// resolveAbsolute cleans p, requires it to be absolute, and resolves symlinks in its existing part.
func resolveAbsolute(p string) (string, error) {
	if !filepath.IsAbs(p) {
		return "", fmt.Errorf("must be an absolute path: %s", p)
	}
	return resolveExisting(filepath.Clean(p))
}

// CheckPath accepts either kind: absolute values go through CheckAbsPath, all others through
// CheckRelPath. The empty string is allowed.
func (g *PathGuard) CheckPath(p string) error {
	if p == "" {
		return nil
	}
	if isAbsolute(p) {
		return g.CheckAbsPath(p)
	}
	return g.CheckRelPath(p)
}

// CheckAbsPath requires p to be absolute and inside a root. The empty string is allowed.
func (g *PathGuard) CheckAbsPath(p string) error {
	if p == "" {
		return nil
	}
	if !isAbsolute(p) {
		return fmt.Errorf("%w: must be absolute: %s", ErrPathOutsideRoots, p)
	}
	if hasDotDotElement(p) {
		return outside(p)
	}
	if runtime.GOOS == "windows" && (strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, "//")) {
		return outside(p)
	}

	resolved, err := resolveExisting(filepath.Clean(p))
	if err != nil {
		return outside(p)
	}
	for _, root := range g.Roots {
		if within(root, resolved) {
			return nil
		}
	}
	return outside(p)
}

// CheckRelPath requires p to be a local relative path with no ".." element. The empty string is allowed.
func (g *PathGuard) CheckRelPath(p string) error {
	if p == "" {
		return nil
	}
	if isAbsolute(p) || hasDotDotElement(p) || !filepath.IsLocal(p) {
		return outside(p)
	}
	if runtime.GOOS == "windows" && (filepath.VolumeName(p) != "" || strings.HasPrefix(p, `\`) || strings.HasPrefix(p, "/")) {
		return outside(p)
	}
	return nil
}

// CheckArgs validates the path arguments listed for method in table, then walks every argument and
// checks string values under the known path keys. JSON null is treated like "".
func (g *PathGuard) CheckArgs(method string, args []json.RawMessage, table PathArgs) error {
	for _, pa := range table[method] {
		if pa.Index < 0 || pa.Index >= len(args) {
			continue
		}
		var v any
		if err := json.Unmarshal(args[pa.Index], &v); err != nil {
			return fmt.Errorf("path guard: invalid JSON in arg %d: %w", pa.Index, err)
		}
		if v == nil {
			continue
		}
		s, ok := v.(string)
		if !ok {
			return fmt.Errorf("%w: expected path string at arg %d", ErrPathOutsideRoots, pa.Index)
		}
		checkPath := s
		if pa.FileRef {
			checkPath = fileRefLineSuffix.ReplaceAllString(s, "")
		}
		if err := g.checkKind(checkPath, pa.Relative); err != nil {
			return err
		}
	}
	for _, raw := range args {
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			return fmt.Errorf("path guard: invalid JSON arg: %w", err)
		}
		if err := g.checkNested(v); err != nil {
			return err
		}
	}
	return nil
}

func (g *PathGuard) checkKind(p string, relative bool) error {
	if relative {
		return g.CheckRelPath(p)
	}
	return g.CheckAbsPath(p)
}

func (g *PathGuard) checkNested(v any) error {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			nk := normalizeKey(k)
			if s, ok := val.(string); ok && pathArgKeys[nk] {
				if err := g.checkKind(s, relativeKeys[nk]); err != nil {
					return err
				}
			}
			if err := g.checkNested(val); err != nil {
				return err
			}
		}
	case []any:
		for _, val := range t {
			if err := g.checkNested(val); err != nil {
				return err
			}
		}
	}
	return nil
}

// isAbsolute reports whether p is absolute, treating Windows rooted and volume-relative forms as not absolute.
func isAbsolute(p string) bool {
	return filepath.IsAbs(p)
}

// hasDotDotElement reports whether any element of p is "..". It runs before cleaning so that
// lexical collapse cannot hide a traversal through a symlink. Backslash is a separator on Windows only.
func hasDotDotElement(p string) bool {
	seps := "/"
	if runtime.GOOS == "windows" {
		seps = `/\`
	}
	for _, el := range strings.FieldsFunc(p, func(r rune) bool { return strings.ContainsRune(seps, r) }) {
		if el == ".." {
			return true
		}
	}
	return false
}

func outside(p string) error {
	return fmt.Errorf("%w: %s", ErrPathOutsideRoots, p)
}

// resolveExisting resolves symlinks in the longest existing prefix of an absolute, cleaned path
// and re-appends the non-existing remainder.
func resolveExisting(p string) (string, error) {
	rest := ""
	cur := p
	for {
		if _, err := os.Lstat(cur); err == nil {
			resolvedPath, err := filepath.EvalSymlinks(cur)
			if err != nil {
				return "", err
			}
			if rest == "" {
				return filepath.Clean(resolvedPath), nil
			}
			return filepath.Join(resolvedPath, rest), nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p, nil
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

// within reports whether p equals root or lies beneath it, using filepath.Rel containment.
func within(root, p string) bool {
	if runtime.GOOS == "windows" {
		root = strings.ToLower(root)
		p = strings.ToLower(p)
	}
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return !filepath.IsAbs(rel)
}

// RootsContain reports whether p lies inside one of roots, by the same rule as PathGuard.CheckAbsPath. Unlike
// NewPathGuard it creates nothing: a root that does not exist is skipped, so it contains nothing.
func RootsContain(roots []string, p string) bool {
	guard := &PathGuard{}
	for _, r := range roots {
		if _, err := os.Stat(r); err != nil {
			continue
		}
		resolved, err := resolveAbsolute(r)
		if err != nil {
			continue
		}
		guard.Roots = append(guard.Roots, resolved)
	}
	return len(guard.Roots) > 0 && guard.CheckAbsPath(p) == nil
}
