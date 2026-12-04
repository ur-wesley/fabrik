package graph

import (
	"strings"

	gts "github.com/odvcencio/gotreesitter"
)

// Python extraction (spec 2.2): module funcs/classes, methods with self ->
// member, field writes to self.x -> field nodes + member edges, decorators
// @app.route/@router.get -> route nodes + references, attribute + bare calls,
// imports incl. relative (leading dots), aliased imports.
func extractPy(bt *gts.BoundTree, n *gts.Node, typ string, fe *fileExtract, cx extractCtx) extractCtx {
	switch typ {
	case "comment":
		addPendingComment(bt, n, fe)
	case "function_definition":
		return extractPyFunc(bt, n, fe, cx)
	case "class_definition":
		return extractPyClass(bt, n, fe, cx)
	case "decorated_definition":
		return extractPyDecorated(bt, n, fe, cx)
	case "assignment", "annotated_assignment", "augmented_assignment":
		pyAssignment(bt, n, fe, cx)
	case "import_statement":
		pyImport(bt, n, fe, false)
	case "import_from_statement":
		pyImport(bt, n, fe, true)
	case "call":
		extractPyCall(bt, n, fe)
	case "attribute":
		extractPyAttr(bt, n, fe, cx)
	}
	return cx
}

func pyFuncKind(name string) string {
	if isTestName(name) {
		return "test"
	}
	return "func"
}

func pyMethodKind(name string) string {
	if isTestName(name) {
		return "test"
	}
	return "method"
}

func addPyFuncSymbol(
	bt *gts.BoundTree, n *gts.Node, fe *fileExtract, name, kind, parent string,
) {
	rt := pyReturnType(bt, btField(bt, n, "return_type"))
	addSymbol(fe, extractedSymbol{
		Name: name, Short: lastSeg(name), Kind: kind, Parent: parent,
		Signature: oneLine("def " + lastSeg(name) + btText(bt, btField(bt, n, "parameters")) + pyRetSuffix(rt)),
		Doc:       takeDoc(fe, line1(n)), Line: line1(n), EndLine: endLine(n), ReturnType: baseType(rt),
	})
	if b := baseType(rt); b != "" {
		fe.RetTypes[name] = b
	}
}

func extractPyFunc(bt *gts.BoundTree, n *gts.Node, fe *fileExtract, cx extractCtx) extractCtx {
	name := btText(bt, btField(bt, n, "name"))
	if name == "" {
		return cx
	}
	if cx.Class != "" {
		q := cx.Class + "." + name
		addPyFuncSymbol(bt, n, fe, q, pyMethodKind(name), cx.Class)
		cx.Func = q
	} else {
		addPyFuncSymbol(bt, n, fe, name, pyFuncKind(name), "")
		cx.Func = name
	}
	pyScanBodyForVars(bt, n, fe, cx.Func)
	return cx
}

func extractPyClass(bt *gts.BoundTree, n *gts.Node, fe *fileExtract, cx extractCtx) extractCtx {
	name := btText(bt, btField(bt, n, "name"))
	if name == "" {
		return cx
	}
	addSymbol(fe, extractedSymbol{
		Name: name, Short: name, Kind: "class",
		Signature: oneLine("class " + name + btText(bt, btField(bt, n, "superclasses"))),
		Doc:       takeDoc(fe, line1(n)), Line: line1(n), EndLine: endLine(n),
	})
	extractPySupers(bt, n, fe, name)
	cx.Class = name
	cx.Func = ""
	return cx
}

func extractPySupers(bt *gts.BoundTree, n *gts.Node, fe *fileExtract, name string) {
	sup := btField(bt, n, "superclasses")
	if sup == nil {
		return
	}
	for i := 0; i < sup.NamedChildCount(); i++ {
		c := sup.NamedChild(i)
		if b := baseType(lastSeg(btText(bt, c))); b != "" {
			fe.Struct = append(fe.Struct, extractedEdge{From: name, To: b, Kind: "inherits", Line: line1(n)})
		}
	}
}

func extractPyDecorated(bt *gts.BoundTree, n *gts.Node, fe *fileExtract, cx extractCtx) extractCtx {
	// decorators -> route detection; handler is the inner definition.
	dec, def := pyDecoratedParts(bt, n)
	for _, d := range dec {
		if route, ok := pyRoute(bt, d, fe); ok {
			// handler qualified after walking def; record with
			// placeholder resolved by caller order: use decorator name.
			_ = route
			fe.Routes = append(fe.Routes, route)
		}
	}
	if def == nil {
		return cx
	}
	// Walk the inner definition with current context; then bind
	// pending routes to the handler symbol just added.
	before := len(fe.Symbols)
	walkExtract(bt, def, "python", fe, cx)
	if len(fe.Symbols) <= before {
		return cx
	}
	bindPyRoutes(fe, before, line1(n))
	return cx
}

func bindPyRoutes(fe *fileExtract, before, line int) {
	handler := fe.Symbols[len(fe.Symbols)-1]
	for i := range fe.Routes {
		if fe.Routes[i].Handler != "" || fe.Routes[i].Line != line {
			continue
		}
		fe.Routes[i].Handler = handler.Name
		if handler.Line == 0 {
			continue
		}
		addSymbol(fe, extractedSymbol{
			Name: handler.Name + "@route", Short: handler.Short + "@route", Kind: "route",
			Signature: oneLine(fe.Routes[i].Method + " " + fe.Routes[i].Pattern),
			Line:      line, EndLine: line,
		})
		fe.Refs = append(fe.Refs, extractedRef{From: handler.Name + "@route", To: handler.Name, Line: line})
	}
	_ = before
}

func extractPyCall(bt *gts.BoundTree, n *gts.Node, fe *fileExtract) {
	fn := btField(bt, n, "function")
	name, recv := pyCallee(bt, fn)
	if name == "" {
		return
	}
	fe.Calls = append(fe.Calls, extractedCall{
		Name: name, Qualified: pyQualified(bt, fn, name), Receiver: recv, Line: line1(n),
	})
}

func extractPyAttr(bt *gts.BoundTree, n *gts.Node, fe *fileExtract, cx extractCtx) {
	// self.x reads/writes: fields + member edges handled at assignment;
	// bare reads -> references.
	obj := btText(bt, btField(bt, n, "object"))
	attr := btText(bt, btField(bt, n, "attribute"))
	if obj != "self" || attr == "" || cx.Class == "" || cx.Func == "" {
		return
	}
	fe.Refs = append(fe.Refs, extractedRef{From: cx.Func, To: cx.Class + "." + attr, Line: line1(n)})
}

func isTestName(name string) bool {
	return strings.HasPrefix(name, "Test") || strings.HasPrefix(name, "test_")
}

func pyRetSuffix(rt string) string {
	if rt == "" {
		return ""
	}
	return " -> " + rt
}

func pyReturnType(bt *gts.BoundTree, rt *gts.Node) string {
	if rt == nil {
		return ""
	}
	return strings.Trim(btText(bt, rt), "\"'")
}

func pyCallee(bt *gts.BoundTree, fn *gts.Node) (name, recv string) {
	if fn == nil {
		return "", ""
	}
	switch bt.NodeType(fn) {
	case "identifier":
		return btText(bt, fn), ""
	case "attribute":
		attr := btText(bt, btField(bt, fn, "attribute"))
		recv = btText(bt, btField(bt, fn, "object"))
		return attr, recv
	}
	return "", ""
}

func pyQualified(bt *gts.BoundTree, fn *gts.Node, name string) string {
	if fn == nil {
		return name
	}
	if bt.NodeType(fn) == "attribute" {
		if full := btText(bt, fn); full != "" {
			return full
		}
	}
	return name
}

// pyAssignment: self.x = ... -> field node + member edge; x = Ctor() /
// x: T = ... -> VarTypes.
func pyAssignment(bt *gts.BoundTree, n *gts.Node, fe *fileExtract, cx extractCtx) {
	var left *gts.Node
	left = btField(bt, n, "left")
	if left == nil && n.NamedChildCount() > 0 {
		left = n.NamedChild(0)
	}
	if left == nil {
		return
	}
	var target *gts.Node
	if bt.NodeType(left) == "attribute" {
		target = left
	}
	if target != nil {
		obj := btText(bt, btField(bt, target, "object"))
		attr := btText(bt, btField(bt, target, "attribute"))
		if obj == "self" && attr != "" && cx.Class != "" {
			q := cx.Class + "." + attr
			addSymbol(fe, extractedSymbol{
				Name: q, Short: attr, Kind: "field", Parent: cx.Class,
				Signature: oneLine(btText(bt, n)),
				Line:      line1(n), EndLine: endLine(n),
			})
			fe.Struct = append(fe.Struct, extractedEdge{From: cx.Class, To: q, Kind: "member", Line: line1(n)})
			if cx.Func != "" && cx.Func != q {
				fe.Refs = append(fe.Refs, extractedRef{From: cx.Func, To: q, Line: line1(n)})
			}
		}
		return
	}
	// plain name = ... : constructor / factory inference.
	tname := btText(bt, left)
	if tname == "" || cx.Func == "" {
		return
	}
	ty := pyRHSBaseType(bt, n)
	if ty != "" {
		if fe.VarTypes[cx.Func] == nil {
			fe.VarTypes[cx.Func] = map[string]string{}
		}
		fe.VarTypes[cx.Func][tname] = ty
	}
}

// pyRHSBaseType infers the assigned type: call name, type annotation, or "".
func pyRHSBaseType(bt *gts.BoundTree, n *gts.Node) string {
	if rt := btField(bt, n, "type"); rt != nil {
		if b := baseType(btText(bt, rt)); b != "" {
			return b
		}
	}
	// right side: last named child that is a call.
	for i := n.NamedChildCount() - 1; i >= 0; i-- {
		c := n.NamedChild(i)
		if bt.NodeType(c) == "call" {
			fn := btField(bt, c, "function")
			name, _ := pyCallee(bt, fn)
			if name != "" && isCapitalized(name) {
				return name
			}
			return "call:" + name
		}
	}
	return ""
}

// pyDecoratedParts splits decorated_definition into decorators + inner def.
func pyDecoratedParts(bt *gts.BoundTree, n *gts.Node) (dec []*gts.Node, def *gts.Node) {
	for i := 0; i < n.NamedChildCount(); i++ {
		c := n.NamedChild(i)
		switch bt.NodeType(c) {
		case "decorator":
			dec = append(dec, c)
		case "function_definition", "class_definition":
			def = c
		}
	}
	return dec, def
}

// pyRoute detects @app.get("/x") / @router.post(...) / @app.route(...) forms.
// Returns route with Handler unset (bound by caller).
func pyRoute(bt *gts.BoundTree, dec *gts.Node, fe *fileExtract) (extractedRoute, bool) {
	_ = fe
	txt := btText(bt, dec)
	method, pattern := splitPyRoute(txt)
	if method == "" {
		return extractedRoute{}, false
	}
	return extractedRoute{
		Method: method, Pattern: pattern,
		Framework: "flask", Line: lineOfNode(dec),
	}, true
}

func splitPyRoute(txt string) (method, pattern string) {
	t := strings.TrimSpace(strings.TrimPrefix(txt, "@"))
	// app.get("/x") / router.post("...") / app.route("/x", methods=[...]).
	lower := strings.ToLower(t)
	for _, m := range []string{"get", "post", "put", "delete", "patch", "head", "options", "route"} {
		if strings.Contains(lower, "."+m+"(") || strings.HasPrefix(lower, m+"(") {
			method = strings.ToUpper(m)
			break
		}
	}
	if method == "" {
		return "", ""
	}
	if method == "ROUTE" {
		method = "GET"
	}
	// first string literal = pattern.
	inStr := false
	var q byte
	var cur strings.Builder
	for i := 0; i < len(t); i++ {
		c := t[i]
		if !inStr && (c == '"' || c == '\'') {
			inStr = true
			q = c
			cur.Reset()
			continue
		}
		if inStr && c == q {
			return method, cur.String()
		}
		if inStr {
			cur.WriteByte(c)
		}
	}
	return method, ""
}

// pyImport handles import X / import X as Y / from [.]*mod import a[, b].
func pyImport(bt *gts.BoundTree, n *gts.Node, fe *fileExtract, isFrom bool) {
	if !isFrom {
		for i := 0; i < n.NamedChildCount(); i++ {
			c := n.NamedChild(i)
			ct := bt.NodeType(c)
			switch ct {
			case "dotted_name":
				fe.Imports = append(fe.Imports, extractedImport{Raw: btText(bt, c), Path: btText(bt, c), Kind: "absolute"})
			case "aliased_import":
				path := btText(bt, btField(bt, c, "name"))
				alias := btText(bt, btField(bt, c, "alias"))
				fe.Imports = append(fe.Imports, extractedImport{Raw: btText(bt, c), Path: path, Alias: alias, Kind: "named"})
			}
		}
		return
	}
	modNode := btField(bt, n, "module_name")
	modTxt := ""
	relLevel := 0
	if modNode != nil {
		if bt.NodeType(modNode) == "relative_import" {
			relLevel = countDots(btText(bt, modNode))
			// dotted part after prefix.
			for i := 0; i < modNode.NamedChildCount(); i++ {
				if d := modNode.NamedChild(i); bt.NodeType(d) == "dotted_name" {
					modTxt = btText(bt, d)
				}
			}
		} else {
			modTxt = btText(bt, modNode)
		}
	}
	// bare "from . import x": module_name may be "." relative with no dotted.
	if modNode == nil {
		for i := 0; i < n.NamedChildCount(); i++ {
			if c := n.NamedChild(i); bt.NodeType(c) == "relative_import" {
				relLevel = countDots(btText(bt, c))
			}
		}
	}
	for i := 0; i < n.NamedChildCount(); i++ {
		c := n.NamedChild(i)
		ct := bt.NodeType(c)
		kind := "absolute"
		if relLevel > 0 {
			kind = "relative"
		}
		switch ct {
		case "dotted_name":
			nm := btText(bt, c)
			full := nm
			if modTxt != "" {
				full = modTxt + "." + nm
			}
			fe.Imports = append(fe.Imports, extractedImport{
				Raw:  "from " + dots(relLevel) + modTxt + " import " + nm,
				Path: full, Alias: nm, Orig: nm, Kind: kind, RelLevel: relLevel,
			})
		case "aliased_import":
			path := btText(bt, btField(bt, c, "name"))
			alias := btText(bt, btField(bt, c, "alias"))
			full := path
			if modTxt != "" {
				full = modTxt + "." + path
			}
			fe.Imports = append(fe.Imports, extractedImport{
				Raw:  "from " + dots(relLevel) + modTxt + " import " + path,
				Path: full, Alias: alias, Orig: path, Kind: kind, RelLevel: relLevel,
			})
		case "wildcard_import":
			fe.Imports = append(fe.Imports, extractedImport{
				Raw: "from " + modTxt + " import *", Path: modTxt, Kind: "glob", RelLevel: relLevel,
			})
		}
	}
	if modTxt != "" {
		fe.Imports = append(fe.Imports, extractedImport{
			Raw: "mod:" + modTxt, Path: modTxt, Kind: "absolute", RelLevel: relLevel,
		})
	}
}

func countDots(s string) int {
	n := 0
	for _, c := range s {
		if c == '.' {
			n++
		} else {
			break
		}
	}
	return n
}

func dots(n int) string {
	return strings.Repeat(".", n)
}

// pyScanBodyForVars records x = Ctor() / x: T = ... bindings.
func pyScanBodyForVars(bt *gts.BoundTree, fn *gts.Node, fe *fileExtract, qname string) {
	if qname == "" {
		return
	}
	body := btField(bt, fn, "body")
	if body == nil {
		return
	}
	var walk func(n *gts.Node)
	walk = func(n *gts.Node) {
		if n == nil {
			return
		}
		switch bt.NodeType(n) {
		case "assignment", "annotated_assignment":
			pyAssignment(bt, n, fe, extractCtx{Func: qname})
		}
		for i := 0; i < n.NamedChildCount(); i++ {
			walk(n.NamedChild(i))
		}
	}
	walk(body)
}
