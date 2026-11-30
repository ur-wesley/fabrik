package graph

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Import-aware resolution (spec 2.3):
// order per file: (1) exact qualified (pkg.Sym), (2) aliased import,
// (3) same package/module, (4) barrel re-export (TS one hop),
// (5) qualified-name fallback across repo.

type importMap struct {
	repo            string
	goModule        string
	byDir           map[string][]string
	byName          map[string][]string
	byPkg           map[string][]string
	byNS            map[string][]string
	symInFile       map[string]map[string]bool
	pkgOf           map[string]string
	goPkg           map[string]string
	fileAliasTarget map[string]map[string]string
	fileSymKind     map[string]map[string][]string
	symRet          map[string]string
	tsAlias         map[string]string
	tsReExport      map[string][]string
	pyPkg           map[string]bool
	rsMod           map[string][]string
}

// tsconfigPaths is the parsed subset of tsconfig.json compilerOptions.paths
// (+ baseUrl): pattern prefix -> target dir. Only prefix* patterns.
type tsconfigPaths map[string]string

func buildImportMap(repo string, indexed []string) importMap {
	extracts := make(map[string]fileExtract, len(indexed))
	for _, rel := range indexed {
		lang := langForPath(rel)
		switch lang {
		case "go", "typescript", "tsx", "javascript", "jsx", "python", "rust",
			"java", "kotlin", "c_sharp":
		default:
			continue
		}
		src, err := os.ReadFile(filepath.Join(repo, rel))
		if err != nil {
			continue
		}
		extracts[rel] = parseFile(rel, lang, src)
	}
	return buildImportMapFromExtracts(repo, indexed, extracts)
}

// loadTSAliases reads tsconfig.json (repo root) baseUrl/paths.
// Failure -> empty map + warn string returned to caller (never fails).
func loadTSAliases(repo string) (map[string]string, string) {
	out := map[string]string{}
	p := filepath.Join(repo, "tsconfig.json")
	data, err := os.ReadFile(p)
	if err != nil {
		return out, ""
	}
	var cfg struct {
		CompilerOptions struct {
			BaseURL string              `json:"baseUrl"`
			Paths   map[string][]string `json:"paths"`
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

// resolveTSPath handles relative, path-alias, and bare specifiers.
func resolveTSPath(repo, rel, spec string, m importMap) string {
	if spec == "" {
		return ""
	}
	if strings.HasPrefix(spec, ".") {
		dir := filepath.ToSlash(filepath.Dir(rel))
		return closestTSFile(repo, filepath.ToSlash(filepath.Join(dir, spec)))
	}
	for prefix, dir := range m.tsAlias {
		if strings.HasPrefix(spec, prefix) {
			return closestTSFile(repo, dir+"/"+strings.TrimPrefix(spec, prefix))
		}
	}
	base := lastSeg(spec)
	for _, files := range m.byDir {
		for _, f := range files {
			if strings.HasSuffix(f, "/"+base+".ts") || strings.HasSuffix(f, "/"+base+".tsx") {
				return f
			}
		}
	}
	return ""
}

func closestTSFile(repo, cand string) string {
	cand = strings.Trim(cand, "/")
	for _, ext := range []string{"", ".ts", ".tsx", ".js", ".jsx", "/index.ts", "/index.tsx", "/index.js"} {
		p := cand + ext
		if st, err := os.Stat(filepath.Join(repo, filepath.FromSlash(p))); err == nil && !st.IsDir() {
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
	for _, cand := range []string{joined + ".rs", joined + "/mod.rs", "src/" + joined + ".rs", "src/" + joined + "/mod.rs"} {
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
	var rel string
	if m.goModule != "" && strings.HasPrefix(imp, m.goModule) {
		rel = strings.TrimPrefix(strings.TrimPrefix(imp, m.goModule), "/")
	} else if strings.Contains(imp, "/") {
		for _, p := range m.byDir {
			for _, f := range p {
				if strings.HasSuffix(f, imp+".go") || strings.Contains(f, imp) {
					return f
				}
			}
		}
	}
	if rel == "" {
		return ""
	}
	if files := m.byDir[rel]; len(files) > 0 {
		return pickFile(files)
	}
	candidate := rel + ".go"
	for dir, files := range m.byDir {
		for _, f := range files {
			if f == candidate || strings.HasSuffix(f, "/"+candidate) {
				return f
			}
		}
		if dir == rel || strings.HasSuffix(dir, "/"+rel) {
			return pickFile(files)
		}
	}
	return ""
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

// --- call resolution with tiers ---

type callScope struct {
	byFile    map[string][]string
	byName    map[string][]string
	file      string
	fe        fileExtract
	impMap    importMap
	recvTypes map[string]string // var -> type short name in caller scope
}
