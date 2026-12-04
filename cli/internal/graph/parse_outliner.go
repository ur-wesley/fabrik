package graph

import (
	"strings"
	"sync"

	gts "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars"
)

// Outliner cache. One *gts.Outliner is built per grammar and reused across
// files; an Outliner is safe for concurrent use.
//
//nolint:gochecknoglobals // process-wide cache, guarded by outlinerMu.
var (
	outlinerMu    sync.Mutex
	outlinerCache = map[string]*gts.Outliner{}
	outlinerTried = map[string]bool{}
)

func outlinerFor(entry *grammars.LangEntry) *gts.Outliner {
	if entry == nil || entry.Name == "" {
		return nil
	}
	outlinerMu.Lock()
	defer outlinerMu.Unlock()
	if outlinerTried[entry.Name] {
		return outlinerCache[entry.Name]
	}
	outlinerTried[entry.Name] = true
	query := grammars.ResolveTagsQuery(*entry)
	o, err := gts.NewOutliner(
		entry.Language(),
		query,
		gts.WithOutlineOwnerRules(grammars.OutlineOwnerRules(*entry)),
	)
	if err != nil {
		return nil
	}
	outlinerCache[entry.Name] = o
	return o
}

// extractWithOutliner projects symbols for every non-core tree-sitter
// language through gotreesitter's tags-query Outliner. The ten specialized
// extractors remain untouched; this is the generic fallback that makes Dart
// and the rest of the 206 bundled grammars visible to the code graph.
func extractWithOutliner(tree *gts.Tree, entry *grammars.LangEntry, source []byte, fe *fileExtract) {
	outliner := outlinerFor(entry)
	if outliner != nil {
		symbols, _ := outliner.OutlineTree(tree)
		if len(symbols) > 0 {
			flattenOutline(symbols, "", source, fe)
			scanGenericCallsImports(source, fe)
			return
		}
	}
	// Safety net: when a language has no tags query, or the query yields no
	// declarations, fall back to the bounded line scanner so the file is not
	// silently empty.
	if strings.TrimSpace(string(source)) == "" {
		return
	}
	fallback := fallbackExtract("", entryName(entry), source)
	fe.Symbols = append(fe.Symbols, fallback.Symbols...)
	fe.Imports = append(fe.Imports, fallback.Imports...)
	fe.Calls = append(fe.Calls, fallback.Calls...)
}

func entryName(entry *grammars.LangEntry) string {
	if entry == nil {
		return ""
	}
	return entry.Name
}

// flattenOutline walks the Outliner symbol tree, building the same qualified
// name / Parent shape the specialized extractors emit.
func flattenOutline(symbols []gts.OutlineSymbol, parent string, source []byte, fe *fileExtract) {
	for i := range symbols {
		sym := &symbols[i]
		short := strings.TrimSpace(sym.Name)
		if short == "" {
			continue
		}
		parentName := parent
		if parentName == "" && sym.Owner != "" {
			parentName = sym.Owner
		}
		qualified := short
		if parentName != "" {
			qualified = parentName + "." + short
		}
		kind := outlineKind(sym.Kind, sym.NodeType)
		if parentName != "" && kind == "func" {
			kind = "method"
		}
		addSymbol(fe, extractedSymbol{
			Name:      qualified,
			Short:     short,
			Kind:      kind,
			Parent:    parentName,
			Signature: outlineSignature(source, sym.Range),
			Doc:       outlineDoc(source, sym.Range),
			Line:      int(sym.Range.StartPoint.Row) + 1,
			EndLine:   int(sym.Range.EndPoint.Row) + 1,
		})
		flattenOutline(sym.Children, qualified, source, fe)
	}
}

// outlineKind maps the Outliner's language-neutral kinds onto the graph's
// accepted node-kind set.
func outlineKind(kind, nodeType string) string {
	switch kind {
	case "function":
		return "func"
	case "constructor":
		return "method"
	case "constant":
		return "const"
	case "variable":
		return "var"
	case "record":
		return "struct"
	case "module":
		return "type"
	case "method", "class", "interface", "type", "enum":
		return kind
	}
	switch nodeType {
	case "function_declaration", "function_definition", "function_item", "method_declaration":
		return "func"
	case "class_declaration", "class_definition":
		return "class"
	case "struct_declaration", "struct_definition", "struct_item":
		return "struct"
	case "enum_declaration", "enum_definition", "enum_item":
		return "enum"
	case "interface_declaration":
		return "interface"
	}
	return "func"
}

func outlineSignature(source []byte, r gts.Range) string {
	if len(source) == 0 || r.StartByte >= r.EndByte || int(r.StartByte) >= len(source) {
		return ""
	}
	end := int(r.EndByte)
	if end > len(source) {
		end = len(source)
	}
	text := string(source[int(r.StartByte):end])
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		text = text[:i]
	}
	return oneLine(text)
}

func outlineDoc(source []byte, r gts.Range) string {
	line := int(r.StartPoint.Row) + 1
	if line <= 1 {
		return ""
	}
	lines := strings.Split(string(source), "\n")
	var picked []string
	for i := line - 2; i >= 0 && i >= line-6; i-- {
		text := strings.TrimSpace(lines[i])
		if text == "" {
			if len(picked) == 0 {
				continue
			}
			break
		}
		if !isCommentLine(text) {
			break
		}
		picked = append([]string{cleanComment(text)}, picked...)
	}
	return capStr(strings.Join(picked, " "), 1000)
}

func isCommentLine(text string) bool {
	return strings.HasPrefix(text, "//") || strings.HasPrefix(text, "#") ||
		strings.HasPrefix(text, "*") || strings.HasPrefix(text, "/*") ||
		strings.HasPrefix(text, "///") || strings.HasPrefix(text, "--") ||
		strings.HasPrefix(text, "%")
}

// scanGenericCallsImports adds coarse import and call edges for languages that
// have no specialized walker. Symbol extraction stays with the Outliner.
func scanGenericCallsImports(source []byte, fe *fileExtract) {
	for i, ln := range strings.Split(string(source), "\n") {
		line := i + 1
		if reImportLine.MatchString(ln) {
			text := strings.TrimSpace(ln)
			text = strings.Trim(text, `"' ;`)
			fe.Imports = append(fe.Imports, extractedImport{Raw: text, Path: text, Kind: "absolute"})
			continue
		}
		if m := reCallLine.FindStringSubmatch(ln); m != nil {
			name := lastSeg(m[1])
			if name != "" && !isKeyword(name) {
				fe.Calls = append(fe.Calls, extractedCall{Name: name, Qualified: m[1], Line: line})
			}
		}
	}
}
