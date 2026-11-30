package graph

import (
	"sort"
	"strings"
)

// resolve_calls.go: import-aware call binding with extracted/inferred/
// ambiguous tiers + edge_candidates (spec 2.3). Deterministic: candidates
// sorted by id, best-guess = highest score, tiebreak by id.
//
// Score model (additive, deterministic):
//   +100 same-file symbol
//   +80  alias-bound import target file (exact local name)
//   +60  exact qualified Qualified match (pkg.Sym == symbol qualified)
//   +50  same package/module (go dir / py package / ts same dir)
//   +40  barrel re-export one hop (TS)
//   +30  repo-wide name fallback (single file)
//   +20  receiver-type method match (field tracking / return types)
//   +10  kind preference: func/method > class > type

type resolveOutcome struct {
	dst        string   // best guess ("" when zero candidates)
	confidence string   // extracted|inferred|ambiguous
	candidates []string // all candidates, sorted by id
}

// resolveCall binds one extracted call to symbol ids.
func resolveCall(rel string, c extractedCall, fe fileExtract, idx *resolveIndex, impMap importMap) resolveOutcome {
	// Macro invocations never become calls (spec 2.2): handled as refs only.
	if c.IsMacro {
		return resolveOutcome{}
	}
	callerQ := enclosingSym(fe.Symbols, c.Line)
	recvTy := receiverType(rel, callerQ, c, fe, idx)
	if out, ok := resolveQualifiedStage(rel, c, idx, impMap); ok {
		return out
	}
	if out, ok := resolveAliasedStage(rel, c, idx, impMap, recvTy); ok {
		return out
	}
	if out, ok := resolveRecvTypeStage(rel, c, idx, impMap, recvTy); ok {
		return out
	}
	if out, ok := resolveScopeStage(rel, c, idx, impMap); ok {
		return out
	}
	return resolveFallbackStage(c, idx, impMap, rel)
}

func resolveQualifiedStage(
	rel string, c extractedCall, idx *resolveIndex, impMap importMap,
) (resolveOutcome, bool) {
	// Stage 1: exact qualified match (recv.Type or pkg.Sym).
	// Single-candidate bindings through the import scope are `extracted`
	// (spec 1.3: parser saw the syntactic construct; import scoping is
	// exact, not heuristic). Ambiguous stays ambiguous + candidates.
	if c.Qualified == "" || c.Qualified == c.Name {
		return resolveOutcome{}, false
	}
	if ids := idx.byQualified[c.Qualified]; len(ids) == 1 {
		return single(ids, "extracted"), true
	} else if len(ids) > 1 {
		return ambig(ids, idx), true
	}
	// pkg.Sym where Sym defined in imported file.
	if ids := idx.byShort[c.Name]; len(ids) == 0 {
		return resolveOutcome{}, false
	} else {
		var scoped []scored
		for _, id := range idx.byShort[c.Name] {
			if inImportedFile(id, rel, c, impMap) {
				scoped = append(scoped, scored{id: id, score: 80})
			}
		}
		if len(scoped) == 1 {
			return single([]string{scoped[0].id}, "extracted"), true
		}
		if len(scoped) > 1 {
			return ambig(idsOf(scoped), idx), true
		}
	}
	return resolveOutcome{}, false
}

func resolveAliasedStage(
	rel string, c extractedCall, idx *resolveIndex, impMap importMap, recvTy string,
) (resolveOutcome, bool) {
	// Stage 2: aliased import — receiver namespace maps to a target file.
	// fileAliasTarget keys are local alias names; for default (unaliased)
	// Go imports the key is the target package clause name (fe.Package),
	// recorded below alongside explicit aliases.
	if c.Receiver == "" {
		return resolveOutcome{}, false
	}
	target, ok := impMap.fileAliasTarget[rel][c.Receiver]
	if !ok {
		return resolveNamespaceMethod(c, idx, impMap, rel, recvTy)
	}
	return resolveAliasTarget(target, c, idx, impMap, rel, recvTy)
}

func resolveAliasTarget(
	target string, c extractedCall, idx *resolveIndex, impMap importMap, rel, recvTy string,
) (resolveOutcome, bool) {
	ids := idx.byFileShort[target+":"+c.Name]
	if len(ids) == 1 {
		return single(ids, "extracted"), true
	}
	if len(ids) == 0 {
		return resolveNamespaceMethod(c, idx, impMap, rel, recvTy)
	}
	if recvTy != "" {
		if m := methodOnType(ids, recvTy, idx); m != "" {
			return single([]string{m}, scopeTierCall(rel, m, impMap)), true
		}
	}
	return ambig(ids, idx), true
}

func resolveNamespaceMethod(
	c extractedCall, idx *resolveIndex, impMap importMap, rel, recvTy string,
) (resolveOutcome, bool) {
	// namespace import (ns.fn where ns = file): try type method.
	ids := idx.byShort[c.Name]
	if len(ids) == 0 || recvTy == "" {
		return resolveOutcome{}, false
	}
	m := methodOnType(ids, recvTy, idx)
	if m == "" {
		return resolveOutcome{}, false
	}
	return single([]string{m}, scopeTierCall(rel, m, impMap)), true
}

func resolveRecvTypeStage(
	rel string, c extractedCall, idx *resolveIndex, impMap importMap, recvTy string,
) (resolveOutcome, bool) {
	// Stage 2b: receiver-type method. Field tracking (var -> type via
	// A single same-package method binding is extracted (import-scope
	// exact, spec 1.3); cross-package stays inferred.
	if recvTy == "" {
		return resolveOutcome{}, false
	}
	q := recvTy + "." + c.Name
	if ids := idx.byQualified[q]; len(ids) == 1 {
		return single(ids, scopeTierCall(rel, ids[0], impMap)), true
	} else if len(ids) > 1 {
		return ambig(ids, idx), true
	}
	// Class.X static: recvTy may be a class; method match.
	if ids := idx.byShort[c.Name]; len(ids) > 0 {
		if m := methodOnType(ids, recvTy, idx); m != "" {
			return single([]string{m}, scopeTierCall(rel, m, impMap)), true
		}
	}
	// Bare Type.method without qualifier: same-package singleton binds here.
	if ids := idx.byShort[c.Name]; len(ids) == 1 {
		_, isType := idx.typeNames[recvTy]
		if isType {
			return single(ids, scopeTierCall(rel, ids[0], impMap)), true
		}
	}
	return resolveOutcome{}, false
}

func resolveScopeStage(
	rel string, c extractedCall, idx *resolveIndex, impMap importMap,
) (resolveOutcome, bool) {
	// Stage 3: same file receives extracted; same-package singletons stay scoped-tier.
	if ids := idx.byFileShort[rel+":"+c.Name]; len(ids) == 1 {
		return single(ids, "extracted"), true
	} else if len(ids) > 1 {
		return ambig(ids, idx), true
	}
	if pkgFiles := samePackageFiles(rel, impMap); len(pkgFiles) > 0 {
		var in []string
		for _, f := range pkgFiles {
			in = append(in, idx.byFileShort[f+":"+c.Name]...)
		}
		if len(in) == 1 {
			return single(in, "inferred"), true
		}
		if len(in) > 1 {
			return ambig(in, idx), true
		}
	}
	return resolveOutcome{}, false
}

func resolveFallbackStage(
	c extractedCall, idx *resolveIndex, impMap importMap, rel string,
) resolveOutcome {
	// Stage 4: TS barrel one hop — name exported from a re-exported file.
	if ids := idx.byShort[c.Name]; len(ids) == 1 {
		if isBarrelReachable(rel, ids[0], impMap) {
			return single(ids, "inferred")
		}
	}
	// Stage 5: repo-wide fallback.
	if ids := idx.byShort[c.Name]; len(ids) == 1 {
		// Single repo-wide candidate: inferred (not directly in scope).
		return single(ids, "inferred")
	} else if len(ids) > 1 {
		return ambig(ids, idx)
	}
	return resolveOutcome{}
}

// scopeTier reports extracted when target is in the caller's own package
// scope (same go dir / same JVM package+C# namespace / same file),
// inferred otherwise (import-bound, spec 2.3 stage order).
func scopeTier(rel, target string, impMap importMap) string {
	rl, tl := langForPath(rel), langForPath(target)
	if rl == tl {
		switch rl {
		case "go":
			if filepathDir(rel) == filepathDir(target) {
				return "extracted"
			}
		case "java", "kotlin", "c_sharp":
			if impMap.pkgOf[rel] != "" && impMap.pkgOf[rel] == impMap.pkgOf[target] {
				return "extracted"
			}
		case "typescript", "tsx", "javascript", "jsx", "python", "rust":
			if filepathDir(rel) == filepathDir(target) {
				return "extracted"
			}
		}
	}
	return "inferred"
}

// scopeTierCall tiers one id: extracted when the target file is in the caller's
// package scope, else inferred.
func scopeTierCall(rel, id string, impMap importMap) string {
	w, _, ok := parseSymID(id)
	if !ok {
		return "inferred"
	}
	return scopeTier(rel, w, impMap)
}

func methodOnType(ids []string, recvTy string, idx *resolveIndex) string {
	for _, id := range ids {
		after := id[strings.LastIndex(id, ":")+1:]
		if after == recvTy || strings.HasPrefix(after, recvTy+".") {
			return id
		}
	}
	return ""
}

func inImportedFile(id, rel string, c extractedCall, impMap importMap) bool {
	path, _, ok := parseSymID(id)
	if !ok {
		return false
	}
	for _, t := range impMap.fileAliasTarget[rel] {
		if t == path {
			return true
		}
	}
	if q := c.Qualified; strings.Contains(q, ".") {
		head, _, _ := strings.Cut(q, ".")
		if t, ok := impMap.fileAliasTarget[rel][head]; ok && t == path {
			return true
		}
	}
	return false
}

func samePackageFiles(rel string, impMap importMap) []string {
	lang := langForPath(rel)
	switch lang {
	case "go":
		return impMap.byDir[filepathDir(rel)]
	case "python":
		dir := filepathDir(rel)
		if impMap.pyPkg[dir] {
			var out []string
			for f := range impMap.fileSymKind {
				if filepathDir(f) == dir {
					out = append(out, f)
				}
			}
			sort.Strings(out)
			return out
		}
		return []string{rel}
	case "java", "kotlin", "c_sharp":
		if pkg := impMap.pkgOf[rel]; pkg != "" {
			var out []string
			for f, p := range impMap.pkgOf {
				if p == pkg {
					out = append(out, f)
				}
			}
			sort.Strings(out)
			return out
		}
		return []string{rel}
	default:
		return []string{rel}
	}
}

func filepathDir(rel string) string {
	if i := strings.LastIndex(rel, "/"); i >= 0 {
		return rel[:i]
	}
	return "."
}

func isBarrelReachable(rel, id string, impMap importMap) bool {
	path, _, ok := parseSymID(id)
	if !ok {
		return false
	}
	for _, rxTargets := range impMap.tsReExport {
		for _, t := range rxTargets {
			if t == path {
				return true
			}
		}
	}
	for _, t := range impMap.fileAliasTarget[rel] {
		if t == path {
			return true
		}
	}
	return false
}

type resolveIndex struct {
	byQualified map[string][]string
	byShort     map[string][]string
	byFileShort map[string][]string
	typeNames   map[string]bool
	retTypes    map[string]string
}

func buildResolveIndex(syms []persistSym) *resolveIndex {
	idx := &resolveIndex{
		byQualified: map[string][]string{},
		byShort:     map[string][]string{},
		byFileShort: map[string][]string{},
		typeNames:   map[string]bool{},
		retTypes:    map[string]string{},
	}
	for _, s := range syms {
		idx.byQualified[s.Qualified] = append(idx.byQualified[s.Qualified], s.ID)
		idx.byShort[s.Short] = append(idx.byShort[s.Short], s.ID)
		idx.byFileShort[s.Path+":"+s.Short] = append(idx.byFileShort[s.Path+":"+s.Short], s.ID)
		if s.Kind == "struct" || s.Kind == "class" || s.Kind == "enum" || s.Kind == "trait" || s.Kind == "interface" {
			idx.typeNames[s.Short] = true
		}
		if s.Ret != "" {
			idx.retTypes[s.Qualified] = s.Ret
			idx.retTypes[s.Short] = s.Ret
		}
	}
	for _, m := range []map[string][]string{idx.byQualified, idx.byShort, idx.byFileShort} {
		for k := range m {
			sort.Strings(m[k])
		}
	}
	return idx
}

type scored struct {
	id    string
	score int
}

func idsOf(s []scored) []string {
	out := make([]string, 0, len(s))
	for _, x := range s {
		out = append(out, x.id)
	}
	sort.Strings(out)
	return out
}

func single(ids []string, conf string) resolveOutcome {
	c := append([]string{}, ids...)
	sort.Strings(c)
	return resolveOutcome{dst: c[0], confidence: conf, candidates: c}
}

func ambig(ids []string, idx *resolveIndex) resolveOutcome {
	c := append([]string{}, ids...)
	sort.Strings(c)
	best := c[0]
	bestScore := -1
	for _, id := range c {
		s := 0
		if strings.Contains(id, ":") {
			after := id[strings.LastIndex(id, ":")+1:]
			if strings.Contains(after, ".") {
				s = 20
			}
		}
		if s > bestScore || (s == bestScore && id < best) {
			bestScore = s
			best = id
		}
	}
	_ = idx
	return resolveOutcome{dst: best, confidence: "ambiguous", candidates: c}
}

type persistSym struct {
	ID        string
	Path      string
	Short     string
	Qualified string
	Kind      string
	Sig       string
	Doc       string
	Ret       string
	Line      int
	EndLine   int
}
