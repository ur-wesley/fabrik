package graph

import (
	"sort"
	"strings"

	gts "github.com/odvcencio/gotreesitter"
)

// Shared extraction helpers: doc comments, symbol interning, fallback
// line-scan extractor, legacy JVM/C# walkers (kept, enriched with signature
// + doc + endline).

// pendingComments accumulates contiguous comment blocks during the walk.
// takeDoc consumes the block directly above a symbol line.
var pendingDocKey = struct{}{}

func addPendingComment(bt *gts.BoundTree, n *gts.Node, fe *fileExtract) {
	txt := cleanComment(btText(bt, n))
	if txt == "" {
		return
	}
	fe.docBuf = append(fe.docBuf, commentSpan{Text: txt, StartLine: line1(n), EndLine: endLine(n)})
}

func takeDoc(fe *fileExtract, startLine int) string {
	doc := commentDoc(nil, fe.docBuf, startLine)
	// consume comments above this line (contiguous scan keeps only older).
	var keep []commentSpan
	for _, c := range fe.docBuf {
		if c.EndLine >= startLine {
			continue
		}
		if c.EndLine < startLine-1-5 {
			continue
		}
		keep = append(keep, c)
	}
	fe.docBuf = keep
	return doc
}

// addSymbol appends, preserving walk order; finalizeExtract sorts.
func addSymbol(fe *fileExtract, s extractedSymbol) {
	if s.Name == "" {
		return
	}
	s.Signature = capStr(s.Signature, 500)
	s.Doc = capStr(s.Doc, 1000)
	if s.EndLine < s.Line {
		s.EndLine = s.Line
	}
	fe.Symbols = append(fe.Symbols, s)
}

// namedLeafText finds the first named child of type want under a wrapper.
func namedLeafText(bt *gts.BoundTree, n *gts.Node, wrapper, want string) string {
	_ = wrapper
	return firstNamedText(bt, n, want)
}

func firstNamedOf(bt *gts.BoundTree, n *gts.Node, want string) *gts.Node {
	if n == nil {
		return nil
	}
	for i := 0; i < n.NamedChildCount(); i++ {
		if c := n.NamedChild(i); bt.NodeType(c) == want {
			return c
		}
	}
	return nil
}

func firstNamedText(bt *gts.BoundTree, n *gts.Node, want string) string {
	if c := firstNamedOf(bt, n, want); c != nil {
		return btText(bt, c)
	}
	return ""
}

// collectNamed gathers descendant texts of given types (bounded walk).
func collectNamed(bt *gts.BoundTree, n *gts.Node, want map[string]bool) []string {
	var out []string
	var walk func(x *gts.Node, depth int)
	walk = func(x *gts.Node, depth int) {
		if x == nil || depth > 4 {
			return
		}
		if want[bt.NodeType(x)] {
			if t := btText(bt, x); t != "" && !strings.ContainsAny(t, " \t\n(){};=") {
				out = append(out, t)
				return
			}
		}
		for i := 0; i < x.NamedChildCount(); i++ {
			walk(x.NamedChild(i), depth+1)
		}
	}
	walk(n, 0)
	return out
}

// enclosingSym maps a call line to the innermost symbol started above it.
func enclosingSym(syms []extractedSymbol, line int) string {
	best := ""
	bestLine := -1
	for _, s := range syms {
		if s.Line <= line && s.Line > bestLine {
			bestLine = s.Line
			best = s.Name
		}
	}
	return best
}

// enclosingSymbolByLine maps a call line to the innermost symbol started
// above it (kept for the legacy parse test).

// nodeFullText + lineOfNode: helpers for decorator/route paths where the
// BoundTree is not threaded. They re-derive text via stored spans is not
// possible, so callers pass text directly; these are tiny adapters.
func lineOfNode(dec *gts.Node) int {
	if dec == nil {
		return 0
	}
	return int(dec.StartPoint().Row) + 1
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
