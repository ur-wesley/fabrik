package graph

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	gts "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars"
)

// Symbol kinds (spec section 1.2). Node rows store the short bare name in
// `name`; the stable qualified name (Receiver.Method, Class.method, Type.field)
// lives in the node id (sym:<path>:<Qualified>).
type extractedSymbol struct {
	Name       string
	Short      string
	Kind       string
	Parent     string
	Signature  string
	Doc        string
	ReturnType string
	Line       int
	EndLine    int
}

// extractedImport is one (path, local-name) binding. TS/TSX/JS/JSX named
// imports and Python from-imports fan out to one row per bound name so the
// resolver can map alias -> target file without re-parsing.
type extractedImport struct {
	Raw      string // original spec text (dedup key for edges)
	Path     string // normalized module path (quotes stripped)
	Alias    string // local name ("" for side-effect/blank)
	Orig     string // original exported name ("" when same as alias)
	Kind     string // default|named|namespace|sideeffect|blank|dot|glob|relative|absolute
	RelLevel int    // python leading dots (0 = absolute)
}

type extractedCall struct {
	Name      string // short callee (last segment)
	Qualified string // full textual callee (pkg.Sym, recv.Method, a.b.c)
	Receiver  string // receiver expression text (var name / type / namespace)
	Line      int
	IsNew     bool // constructor invocation (new X / X::new) -> references
	IsMacro   bool // rust macro invocation -> references, never calls
	IsRoute   bool // set for JSX component usages (still calls edges)
}

// extractedEdge carries structural relations whose target is a textual type
// name resolved in the second build pass (spec 2.2/2.3).
type extractedEdge struct {
	From string // qualified symbol name (same file)
	To   string // target type short name (textual)
	Kind string // inherits|implements|member
	Line int
}

// extractedRef is a weak structural mention resolved in the second pass:
// macro invocations, type mentions, route-handler bindings, field reads.
type extractedRef struct {
	From string // qualified symbol name (same file)
	To   string // target short name (textual)
	Line int
}

// extractedRoute feeds the routes table (static literals only).
type extractedRoute struct {
	Method    string
	Pattern   string
	Handler   string // qualified handler symbol name (same file)
	Framework string
	Line      int
}

type fileExtract struct {
	VarTypes  map[string]map[string]string
	RetTypes  map[string]string
	Warn      string
	Package   string
	Calls     []extractedCall
	Refs      []extractedRef
	Routes    []extractedRoute
	ReExports []string
	Struct    []extractedEdge
	Imports   []extractedImport
	docBuf    []commentSpan
	Symbols   []extractedSymbol
	OK        bool
}

const (
	graphParseMemoryBudgetBytes = 32 << 20
	graphParseTimeoutMicros     = 2_000_000
)

//nolint:gochecknoglobals // bounded per-language parser pools shared across parse workers.
var (
	boundedPoolsMu sync.RWMutex
	boundedPools   = map[string]*gts.ParserPool{}
)

func boundedParserPool(name string, lang *gts.Language) *gts.ParserPool {
	boundedPoolsMu.RLock()
	pp, ok := boundedPools[name]
	boundedPoolsMu.RUnlock()
	if ok && pp.Language() == lang {
		return pp
	}
	boundedPoolsMu.Lock()
	defer boundedPoolsMu.Unlock()
	if pp, ok = boundedPools[name]; ok && pp.Language() == lang {
		return pp
	}
	pp = gts.NewParserPool(
		lang,
		gts.WithParserPoolMemoryBudgetBytes(graphParseMemoryBudgetBytes),
		gts.WithParserPoolTimeoutMicros(graphParseTimeoutMicros),
	)
	boundedPools[name] = pp
	return pp
}

func parseTreeBounded(relPath string, source []byte) (*gts.Tree, *grammars.LangEntry, error) {
	entry := grammars.DetectLanguage(relPath)
	if entry == nil {
		return nil, nil, fmt.Errorf("unsupported file type: %s", relPath)
	}
	lang := entry.Language()
	pp := boundedParserPool(entry.Name, lang)
	var tree *gts.Tree
	var err error
	if entry.TokenSourceFactory != nil {
		ts := entry.TokenSourceFactory(source, lang)
		tree, err = pp.ParseWithTokenSource(source, ts)
	} else {
		tree, err = pp.Parse(source)
	}
	if err != nil {
		if tree != nil {
			tree.Release()
		}
		return nil, entry, fmt.Errorf("parse %s: %w", relPath, err)
	}
	return tree, entry, nil
}

func parseFileBounded(relPath string, source []byte) (*gts.BoundTree, error) {
	tree, _, err := parseTreeBounded(relPath, source)
	if err != nil {
		return nil, err
	}
	return gts.Bind(tree), nil
}

// isCoreExtractLang reports whether a specialized per-language extractor owns
// this language. Everything else is projected through the generic Outliner.
func isCoreExtractLang(lang string) bool {
	switch lang {
	case "go", "rust", "typescript", "tsx", "javascript", "jsx",
		"python", "java", "kotlin", "c_sharp":
		return true
	}
	return false
}

// parseFile parses one source file with tree-sitter (gotreesitter, pure Go).
// Parse failures never fail the build: on error it falls back to the
// line-scan extractor and records Warn (spec 2.1 grammar-missing fallback).
func parseFile(relPath string, lang string, source []byte) fileExtract {
	tree, entry, err := parseTreeBounded(relPath, source)
	if err != nil {
		fe := fallbackExtract(relPath, lang, source)
		fe.Warn = "parse-failure " + relPath + ": " + err.Error()
		fe.OK = false
		return fe
	}
	bt := gts.Bind(tree)
	defer tree.Release()
	root := bt.RootNode()
	if root == nil {
		fe := fallbackExtract(relPath, lang, source)
		fe.Warn = "parse-failure " + relPath + ": empty tree"
		fe.OK = false
		return fe
	}
	fe := fileExtract{OK: !bt.ParseStoppedEarly(), VarTypes: map[string]map[string]string{}, RetTypes: map[string]string{}}
	if bt.ParseStoppedEarly() {
		fe.Warn = "parse-partial " + relPath
	}
	if isCoreExtractLang(lang) {
		walkExtract(bt, root, lang, &fe, extractCtx{})
	} else {
		extractWithOutliner(tree, entry, source, &fe)
	}
	finalizeExtract(&fe)
	return fe
}

// extractCtx carries the enclosing scopes down the tree walk.
type extractCtx struct {
	Class  string // enclosing class/struct/trait/impl type short name
	Func   string // enclosing qualified func name
	Recv   string // method receiver var (go) / self-ish handling per lang
	RecvTy string // receiver type short name
	First  string // first parameter name (python self / rust self detection)
}

func walkExtract(bt *gts.BoundTree, n *gts.Node, lang string, fe *fileExtract, cx extractCtx) {
	if n == nil {
		return
	}
	typ := bt.NodeType(n)
	switch lang {
	case "go":
		cx = extractGo(bt, n, typ, fe, cx)
	case "rust":
		cx = extractRust(bt, n, typ, fe, cx)
	case "typescript", "tsx", "javascript", "jsx":
		cx = extractTS(bt, n, typ, fe, cx)
	case "python":
		cx = extractPy(bt, n, typ, fe, cx)
	case "java":
		extractJava(bt, n, typ, fe)
	case "kotlin":
		extractKotlin(bt, n, typ, fe)
	case "c_sharp":
		extractCSharp(bt, n, typ, fe)
	default:
		return
	}
	for i := 0; i < n.NamedChildCount(); i++ {
		walkExtract(bt, n.NamedChild(i), lang, fe, cx)
	}
}

// finalizeExtract sorts every output for byte-identical builds (spec 2.4:
// no map iteration in output order).
func finalizeExtract(fe *fileExtract) {
	sort.Slice(fe.Symbols, func(i, j int) bool {
		if fe.Symbols[i].Line != fe.Symbols[j].Line {
			return fe.Symbols[i].Line < fe.Symbols[j].Line
		}
		return fe.Symbols[i].Name < fe.Symbols[j].Name
	})
	sort.Slice(fe.Calls, func(i, j int) bool {
		if fe.Calls[i].Line != fe.Calls[j].Line {
			return fe.Calls[i].Line < fe.Calls[j].Line
		}
		if fe.Calls[i].Qualified != fe.Calls[j].Qualified {
			return fe.Calls[i].Qualified < fe.Calls[j].Qualified
		}
		return fe.Calls[i].Name < fe.Calls[j].Name
	})
	sort.Slice(fe.Imports, func(i, j int) bool {
		if fe.Imports[i].Raw != fe.Imports[j].Raw {
			return fe.Imports[i].Raw < fe.Imports[j].Raw
		}
		return fe.Imports[i].Alias < fe.Imports[j].Alias
	})
	sort.Slice(fe.Struct, func(i, j int) bool {
		if fe.Struct[i].Line != fe.Struct[j].Line {
			return fe.Struct[i].Line < fe.Struct[j].Line
		}
		if fe.Struct[i].From != fe.Struct[j].From {
			return fe.Struct[i].From < fe.Struct[j].From
		}
		return fe.Struct[i].To < fe.Struct[j].To
	})
	sort.Slice(fe.Refs, func(i, j int) bool {
		if fe.Refs[i].Line != fe.Refs[j].Line {
			return fe.Refs[i].Line < fe.Refs[j].Line
		}
		if fe.Refs[i].From != fe.Refs[j].From {
			return fe.Refs[i].From < fe.Refs[j].From
		}
		return fe.Refs[i].To < fe.Refs[j].To
	})
	sort.Slice(fe.Routes, func(i, j int) bool {
		if fe.Routes[i].Line != fe.Routes[j].Line {
			return fe.Routes[i].Line < fe.Routes[j].Line
		}
		if fe.Routes[i].Method != fe.Routes[j].Method {
			return fe.Routes[i].Method < fe.Routes[j].Method
		}
		return fe.Routes[i].Pattern < fe.Routes[j].Pattern
	})
	sort.Strings(fe.ReExports)
}

// --- low-level tree helpers (gotreesitter BoundTree API) ---

func btText(bt *gts.BoundTree, n *gts.Node) string {
	if n == nil {
		return ""
	}
	return bt.NodeText(n)
}

func btField(bt *gts.BoundTree, n *gts.Node, field string) *gts.Node {
	if n == nil {
		return nil
	}
	return bt.ChildByField(n, field)
}

func line1(n *gts.Node) int {
	if n == nil {
		return 0
	}
	return int(n.StartPoint().Row) + 1
}

func endLine(n *gts.Node) int {
	if n == nil {
		return 0
	}
	return int(n.EndPoint().Row) + 1
}

// oneLine normalizes a declaration to one line, capped at 500 chars.
func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 500 {
		s = s[:500]
	}
	return s
}

func capStr(s string, n int) string {
	if len(s) > n {
		s = s[:n]
	}
	return s
}

func isCapitalized(s string) bool {
	if s == "" {
		return false
	}
	c := s[0]
	return c >= 'A' && c <= 'Z'
}

// lastSeg returns the last dot/colon-separated segment: pkg.Sym -> Sym,
// a::b::c -> c, a/b.c -> c.
func lastSeg(s string) string {
	if i := strings.LastIndex(s, "."); i >= 0 {
		s = s[i+1:]
	}
	if i := strings.LastIndex(s, "::"); i >= 0 {
		s = s[i+2:]
	}
	if i := strings.LastIndex(s, "/"); i >= 0 {
		s = s[i+1:]
	}
	return s
}

// stripGeneric cuts <...> and [...] suffixes: Foo[Bar] -> Foo, *Foo -> Foo.
func stripGeneric(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimLeft(s, "*&")
	if i := strings.IndexAny(s, "<[("); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

//nolint:gochecknoglobals // lookup table, intentionally package-level.
var builtinTypes = map[string]bool{
	"int": true, "int8": true, "int16": true, "int32": true, "int64": true,
	"uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true,
	"float32": true, "float64": true, "complex64": true, "complex128": true,
	"string": true, "bool": true, "byte": true, "rune": true, "error": true,
	"any": true, "void": true, "number": true, "boolean": true, "unknown": true,
	"never": true, "null": true, "undefined": true, "None": true, "Self": true,
	"self": true, "i8": true, "i16": true, "i32": true, "i64": true, "u8": true,
	"u16": true, "u32": true, "u64": true, "f32": true, "f64": true,
	"char": true, "str": true, "usize": true, "isize": true, "()": true,
}

// baseType normalizes a raw return-type text to a bindable base type name,
// or "" when builtin/empty/multi.
func baseType(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.Trim(raw, "\"'")
	if raw == "" || strings.Contains(raw, ",") {
		return ""
	}
	if strings.Contains(raw, "|") {
		// union: first non-None/undefined arm wins (cheap, spec 2.3).
		for _, arm := range strings.Split(raw, "|") {
			arm = strings.TrimSpace(arm)
			if arm == "" || arm == "None" || arm == "undefined" || arm == "null" {
				continue
			}
			raw = arm
			break
		}
	}
	// Option<T> / Optional<T> / Promise<T> / Result<T,E>(first inner) unwrap.
	if i := strings.Index(raw, "<"); i >= 0 && strings.HasSuffix(raw, ">") {
		outer := strings.TrimSpace(raw[:i])
		inner := strings.TrimSpace(raw[i+1 : len(raw)-1])
		if idx := strings.Index(inner, ","); idx >= 0 {
			inner = strings.TrimSpace(inner[:idx])
		}
		switch outer {
		case "Option", "Optional", "Promise", "Result", "Vec", "Array", "ReadonlyArray":
			raw = inner
		default:
			raw = outer
		}
	}
	raw = strings.TrimSuffix(raw, "[]")
	raw = strings.TrimSpace(raw)
	raw = strings.TrimLeft(raw, "*&")
	raw = strings.TrimPrefix(raw, "mut ")
	// path: a::b::T or a.b.T -> T
	raw = lastSeg(raw)
	raw = stripGeneric(raw)
	if raw == "" || builtinTypes[raw] {
		return ""
	}
	return raw
}

// commentDoc finds the contiguous comment block directly above startLine.
// lines is the full source split by \n; comments maps 1-based end-line ->
// comment text in file order.
func commentDoc(lines []string, comments []commentSpan, startLine int) string {
	var pick []string
	want := startLine - 1
	for i := len(comments) - 1; i >= 0; i-- {
		if comments[i].EndLine != want {
			if comments[i].EndLine < want {
				break
			}
			continue
		}
		pick = append([]string{comments[i].Text}, pick...)
		want = comments[i].StartLine - 1
	}
	if len(pick) == 0 {
		return ""
	}
	_ = lines
	return capStr(strings.Join(pick, " "), 1000)
}

type commentSpan struct {
	Text      string
	StartLine int
	EndLine   int
}

// cleanComment strips comment markers.
func cleanComment(t string) string {
	t = strings.TrimSpace(t)
	if strings.HasPrefix(t, "/*") {
		t = strings.TrimPrefix(t, "/*")
		t = strings.TrimSuffix(t, "*/")
	}
	lines := strings.Split(t, "\n")
	for i, l := range lines {
		l = strings.TrimSpace(l)
		l = strings.TrimPrefix(l, "//")
		l = strings.TrimPrefix(l, "#")
		l = strings.TrimPrefix(l, "*")
		l = strings.TrimPrefix(l, "///")
		l = strings.TrimPrefix(l, "//")
		lines[i] = strings.TrimSpace(l)
	}
	return strings.Join(lines, " ")
}
