package graph

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Import-aware resolution (spec 2.3):
// order per file: (1) exact qualified (pkg.Sym), (2) aliased import,
// (3) same package/module, (4) barrel re-export (TS one hop),
// (5) qualified-name fallback across repo.
//
// Every lookup that used to scan all repo files is backed by an index built
// while the map is populated, so resolution is O(1) hash work plus the
// handful of candidate probes a specifier really has:
//   - byPath: every indexed repo-relative file (replaces os.Stat probes)
//   - tsBase: TS/JS stem -> file (bare specifier fallback)
//   - goStem: go file path suffix (".go" stripped) -> file
//   - goDir:  go directory suffix -> its lexicographically smallest file
//   - bind/rxTarget: resolved-import memo shared between the build's bind
//     pass and the persist pass (no double resolution per import)
type importMap struct {
	goPkg           map[string]string
	fileAliasTarget map[string]map[string]string
	byDir           map[string][]string
	byName          map[string][]string
	byPkg           map[string][]string
	byNS            map[string][]string
	rsMod           map[string][]string
	symInFile       map[string]map[string]bool
	pyPkg           map[string]bool
	pkgOf           map[string]string
	fileSymKind     map[string]map[string][]string
	symRet          map[string]string
	tsAlias         map[string]string
	tsReExport      map[string][]string
	byPath          map[string]struct{}
	tsBase          map[string]string
	goStem          map[string]string
	goDir           map[string]string
	bind            map[string]string
	rxTarget        map[string]string
	repo            string
	goModule        string
}

// loadTSAliases reads tsconfig.json (repo root) baseUrl/paths.
// Failure -> empty map + warn string returned to caller (never fails).
func loadTSAliases(repo string) (map[string]string, string) {
	out := map[string]string{}
	p := filepath.Join(repo, "tsconfig.json")
	//nolint:gosec // G304: p is a repo-joined tsconfig path.
	data, err := os.ReadFile(p)
	if err != nil {
		return out, ""
	}
	var cfg struct {
		CompilerOptions struct {
			Paths   map[string][]string `json:"paths"`
			BaseURL string              `json:"baseUrl"`
		} `json:"compilerOptions"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return out, "tsconfig-unreadable " + p
	}
	base := cfg.CompilerOptions.BaseURL
	if base == "" {
		base = "."
	}
	for pat, targets := range cfg.CompilerOptions.Paths {
		if len(targets) == 0 {
			continue
		}
		prefix := strings.TrimSuffix(pat, "*")
		tgt := strings.TrimSuffix(targets[0], "*")
		out[prefix] = filepath.ToSlash(filepath.Join(base, tgt))
	}
	return out, ""
}

// indexFile registers one indexed file in the lookup indexes.
func (m *importMap) indexFile(rel, lang string) {
	if m.byPath == nil {
		m.byPath = map[string]struct{}{}
	}
	m.byPath[rel] = struct{}{}
	switch lang {
	case "go":
		m.indexGoFile(rel)
	case "typescript", "tsx", "javascript", "jsx":
		m.indexTSFile(rel)
	}
}

func (m *importMap) indexGoFile(rel string) {
	dir := filepath.ToSlash(filepath.Dir(rel))
	m.byDir[dir] = append(m.byDir[dir], rel)
	base := filepath.Base(rel)
	m.byName[strings.TrimSuffix(base, ".go")] = append(m.byName[strings.TrimSuffix(base, ".go")], rel)
	if m.goDir == nil {
		m.goDir = map[string]string{}
	}
	if m.goStem == nil {
		m.goStem = map[string]string{}
	}
	for _, key := range pathSuffixes(dir) {
		m.goDir[key] = minFile(m.goDir[key], rel)
	}
	for _, key := range pathSuffixes(strings.TrimSuffix(rel, ".go")) {
		m.goStem[key] = minFile(m.goStem[key], rel)
	}
}

func (m *importMap) indexTSFile(rel string) {
	if m.tsBase == nil {
		m.tsBase = map[string]string{}
	}
	base := filepath.Base(rel)
	stem := base[:len(base)-len(filepath.Ext(base))]
	m.tsBase[stem] = minFile(m.tsBase[stem], rel)
}

// pathSuffixes expands "a/b/c" to a/b/c, b/c, c for suffix-keyed lookups.
func pathSuffixes(p string) []string {
	if p == "" || p == "." {
		return nil
	}
	segs := strings.Split(p, "/")
	out := make([]string, 0, len(segs))
	for i := range segs {
		out = append(out, strings.Join(segs[i:], "/"))
	}
	return out
}

func minFile(cur, cand string) string {
	if cur == "" || cand < cur {
		return cand
	}
	return cur
}

// resolveFileImport maps one extracted import to a repo-relative file.
// Empty = external (ext:<pkg>) or unresolvable.
func resolveFileImport(repo, rel string, imp extractedImport, m importMap, _ string) string {
	switch langForPath(rel) {
	case "go":
		return resolveGoImport(imp.Path, m)
	case "typescript", "tsx", "javascript", "jsx":
		return resolveTSPath(repo, rel, imp.Path, m)
	case "python":
		return resolvePyImport(repo, rel, imp, m)
	case "rust":
		return resolveRustUse(repo, rel, imp, m)
	case "java", "kotlin":
		return resolveJvmImport(imp.Path, m)
	case "c_sharp":
		return resolveCSharpImport(imp.Path, m)
	}
	return ""
}

// importBindKey identifies one import binding for the resolve memo.
func importBindKey(rel string, imp extractedImport) string {
	return rel + "\x00" + imp.Kind + "\x00" + strconv.Itoa(imp.RelLevel) +
		"\x00" + imp.Path + "\x00" + imp.Alias + "\x00" + imp.Orig
}

// resolveImportTargetCached resolves one import, memoizing the target (even
// an empty one) for the persist pass that runs right after the bind pass.
func resolveImportTargetCached(repo, rel string, imp extractedImport, m importMap, pkg string) string {
	key := importBindKey(rel, imp)
	if m.bind != nil {
		if target, ok := m.bind[key]; ok {
			return target
		}
	}
	target := resolveFileImport(repo, rel, imp, m, pkg)
	if m.bind != nil {
		m.bind[key] = target
	}
	return target
}

// resolveReExportCached resolves one TS barrel re-export spec, memoized.
func resolveReExportCached(m importMap, rel, spec string) string {
	key := rel + "\x00rx\x00" + spec
	if m.rxTarget != nil {
		if target, ok := m.rxTarget[key]; ok {
			return target
		}
	}
	target := resolveTSPath(m.repo, rel, spec, m)
	if m.rxTarget != nil {
		m.rxTarget[key] = target
	}
	return target
}

// resolveTSPath handles relative, path-alias, and bare specifiers.
func resolveTSPath(repo, rel, spec string, m importMap) string {
	if spec == "" {
		return ""
	}
	if strings.HasPrefix(spec, ".") {
		dir := filepath.ToSlash(filepath.Dir(rel))
		return closestTSFile(m, filepath.ToSlash(filepath.Join(dir, spec)))
	}
	for _, prefix := range sortedKeys(m.tsAlias) {
		if strings.HasPrefix(spec, prefix) {
			dir := m.tsAlias[prefix]
			return closestTSFile(m, dir+"/"+strings.TrimPrefix(spec, prefix))
		}
	}
	return m.tsBase[lastSeg(spec)]
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// closestTSFile probes the extension variants of a candidate path against the
// indexed file set instead of issuing an os.Stat syscall per variant.
func closestTSFile(m importMap, cand string) string {
	cand = strings.Trim(cand, "/")
	for _, ext := range []string{"", ".ts", ".tsx", ".js", ".jsx", "/index.ts", "/index.tsx", "/index.js"} {
		p := cand + ext
		if _, ok := m.byPath[p]; ok {
			return p
		}
	}
	return ""
}

// resolvePyImport handles absolute + relative imports against package dirs.
func resolvePyImport(repo, rel string, imp extractedImport, _ importMap) string {
	if imp.Kind == "relative" {
		dir := filepath.ToSlash(filepath.Dir(rel))
		for i := 0; i < imp.RelLevel-1 && dir != "." && dir != ""; i++ {
			dir = filepath.ToSlash(filepath.Dir(dir))
		}
		rest := strings.ReplaceAll(imp.Path, ".", "/")
		if rest == "" {
			rest = "__init__"
		}
		for _, cand := range []string{dir + "/" + rest + ".py", dir + "/" + rest + "/__init__.py"} {
			cand = strings.TrimPrefix(cand, "./")
			if st, err := os.Stat(filepath.Join(repo, filepath.FromSlash(cand))); err == nil && !st.IsDir() {
				return cand
			}
		}
		return ""
	}
	rest := strings.ReplaceAll(imp.Path, ".", "/")
	for _, cand := range []string{rest + ".py", rest + "/__init__.py"} {
		if st, err := os.Stat(filepath.Join(repo, filepath.FromSlash(cand))); err == nil && !st.IsDir() {
			return cand
		}
	}
	return ""
}

// resolveRustUse maps use paths: crate::a::b, super::x, self::x, plain.
func resolveRustUse(repo, rel string, imp extractedImport, _ importMap) string {
	p := strings.ReplaceAll(imp.Path, " ", "")
	if strings.HasPrefix(p, "crate::") {
		return rustFileFor(repo, strings.Split(strings.TrimPrefix(p, "crate::"), "::"))
	}
	if strings.HasPrefix(p, "super::") || strings.HasPrefix(p, "self::") {
		base := rustModPath(rel)
		rest := strings.TrimPrefix(strings.TrimPrefix(p, "super::"), "self::")
		if strings.HasPrefix(p, "super::") && len(base) > 0 {
			base = base[:len(base)-1]
		}
		segs := append(append([]string{}, base...), strings.Split(rest, "::")...)
		return rustFileFor(repo, segs)
	}
	return rustFileFor(repo, strings.Split(p, "::"))
}

func rustModPath(rel string) []string {
	p := strings.TrimSuffix(rel, ".rs")
	p = strings.TrimSuffix(p, "/mod")
	return strings.Split(strings.ReplaceAll(p, "/", "::"), "::")
}

func rustFileFor(repo string, segs []string) string {
	if len(segs) == 0 {
		return ""
	}
	joined := strings.Join(segs, "/")
	cands := []string{joined + ".rs", joined + "/mod.rs", "src/" + joined + ".rs", "src/" + joined + "/mod.rs"}
	for _, cand := range cands {
		if st, err := os.Stat(filepath.Join(repo, filepath.FromSlash(cand))); err == nil && !st.IsDir() {
			return filepath.ToSlash(cand)
		}
	}
	return ""
}

func resolveGoImport(imp string, m importMap) string {
	imp = strings.TrimSpace(imp)
	if imp == "" {
		return ""
	}
	if m.goModule != "" && strings.HasPrefix(imp, m.goModule) {
		rel := strings.TrimPrefix(strings.TrimPrefix(imp, m.goModule), "/")
		if rel == "" {
			return ""
		}
		if files := m.byDir[rel]; len(files) > 0 {
			return pickFile(files)
		}
		// "<rel>.go" file or directory suffix, indexed at populate time.
		if f := m.goStem[rel]; f != "" {
			return f
		}
		return m.goDir[rel]
	}
	if !strings.Contains(imp, "/") {
		return ""
	}
	// Out-of-module import: match the longest indexed path suffix.
	if f := m.goStem[imp]; f != "" {
		return f
	}
	return m.goDir[imp]
}

func pickFile(files []string) string {
	if len(files) == 0 {
		return ""
	}
	best := files[0]
	for _, f := range files[1:] {
		if f < best {
			best = f
		}
	}
	return best
}

func resolveJvmImport(imp string, m importMap) string {
	imp = strings.TrimSpace(imp)
	if imp == "" || strings.HasSuffix(imp, ".*") {
		return ""
	}
	parts := strings.Split(imp, ".")
	typeName := parts[len(parts)-1]
	pkg := strings.Join(parts[:len(parts)-1], ".")
	if pkg == "" {
		for _, rels := range m.byPkg {
			for _, rel := range rels {
				if m.symInFile[rel] != nil && m.symInFile[rel][typeName] {
					return rel
				}
			}
		}
		return ""
	}
	for _, rel := range m.byPkg[pkg] {
		if m.symInFile[rel] != nil && m.symInFile[rel][typeName] {
			return rel
		}
	}
	candidate := strings.ReplaceAll(pkg, ".", "/") + "/" + typeName
	for _, rel := range m.byPkg[pkg] {
		if strings.HasSuffix(rel, candidate+".java") || strings.HasSuffix(rel, candidate+".kt") {
			return rel
		}
	}
	if len(m.byPkg[pkg]) == 1 {
		return m.byPkg[pkg][0]
	}
	return ""
}

func resolveCSharpImport(imp string, m importMap) string {
	imp = strings.TrimSpace(imp)
	if imp == "" {
		return ""
	}
	if files := m.byNS[imp]; len(files) == 1 {
		return files[0]
	}
	return ""
}
