package graph

import (
	"strings"

	gts "github.com/odvcencio/gotreesitter"
)

// Go extraction (spec 2.2): package, func/method with receiver + return
// types, struct/interface (+fields, embedding -> inherits, interface methods),
// const/var, imports with alias/dot/blank, selector + bare calls, composite
// literals + factory returns feeding return-type tracking.
func extractGo(bt *gts.BoundTree, n *gts.Node, typ string, fe *fileExtract, cx extractCtx) extractCtx {
	switch typ {
	case "package_clause":
		if pkg := namedLeafText(bt, n, "package_clause", "package_identifier"); pkg != "" {
			fe.Package = pkg
		} else {
			for i := 0; i < n.NamedChildCount(); i++ {
				if c := n.NamedChild(i); bt.NodeType(c) == "package_identifier" {
					fe.Package = btText(bt, c)
					break
				}
			}
		}
	case "comment":
		addPendingComment(bt, n, fe)
	case "function_declaration":
		return extractGoFunc(bt, n, fe, cx)
	case "method_declaration":
		return extractGoMethod(bt, n, fe, cx)
	case "type_declaration":
		extractGoTypes(bt, n, fe)
	case "const_declaration", "var_declaration":
		extractGoVars(bt, n, fe)
	case "import_declaration":
		extractGoImports(bt, n, fe)
	case "call_expression":
		if fn := btField(bt, n, "function"); fn != nil {
			if name, recv := goCallee(bt, fn); name != "" {
				fe.Calls = append(fe.Calls, extractedCall{
					Name: name, Qualified: name, Receiver: recv, Line: line1(n),
				})
			}
		}
	case "composite_literal_expression", "composite_literal":
		if cx.Func == "" {
			break
		}
		t := btText(bt, btField(bt, n, "type"))
		if t == "" && n.NamedChildCount() > 0 {
			t = btText(bt, n.NamedChild(0))
		}
		if b := baseType(t); b != "" {
			fe.Refs = append(fe.Refs, extractedRef{From: cx.Func, To: b, Line: line1(n)})
		}
	case "selector_expression":
		if cx.Func != "" {
			field := btText(bt, btField(bt, n, "field"))
			if field != "" && !strings.ContainsAny(field, "()") {
				fe.Refs = append(fe.Refs, extractedRef{From: cx.Func, To: field, Line: line1(n)})
			}
		}
	}
	return cx
}

func extractGoFunc(bt *gts.BoundTree, n *gts.Node, fe *fileExtract, cx extractCtx) extractCtx {
	name := btText(bt, btField(bt, n, "name"))
	if name == "" {
		return cx
	}
	rt := goReturnType(bt, btField(bt, n, "result"))
	addSymbol(fe, extractedSymbol{
		Name: name, Short: name, Kind: "func",
		Signature: goSig(bt, n, "", name), Doc: takeDoc(fe, line1(n)),
		Line: line1(n), EndLine: endLine(n), ReturnType: baseType(rt),
	})
	if b := baseType(rt); b != "" {
		fe.RetTypes[name] = b
	}
	cx.Func = name
	goScanBodyForVars(bt, n, fe, name)
	return cx
}

func extractGoMethod(bt *gts.BoundTree, n *gts.Node, fe *fileExtract, cx extractCtx) extractCtx {
	recvTy, recvVar := goReceiver(bt, n)
	name := btText(bt, btField(bt, n, "name"))
	if name == "" {
		return cx
	}
	q := name
	if recvTy != "" {
		q = recvTy + "." + name
	}
	rt := goReturnType(bt, btField(bt, n, "result"))
	addSymbol(fe, extractedSymbol{
		Name: q, Short: name, Kind: "method", Parent: recvTy,
		Signature: goSig(bt, n, recvTy, name), Doc: takeDoc(fe, line1(n)),
		Line: line1(n), EndLine: endLine(n), ReturnType: baseType(rt),
	})
	if b := baseType(rt); b != "" {
		fe.RetTypes[q] = b
	}
	cx.Func = q
	cx.Class = recvTy
	cx.Recv = recvVar
	cx.RecvTy = recvTy
	goScanBodyForVars(bt, n, fe, q)
	return cx
}

func extractGoTypes(bt *gts.BoundTree, n *gts.Node, fe *fileExtract) {
	for i := 0; i < n.NamedChildCount(); i++ {
		spec := n.NamedChild(i)
		if bt.NodeType(spec) != "type_spec" {
			continue
		}
		tname := btText(bt, btField(bt, spec, "name"))
		ttype := btField(bt, spec, "type")
		if tname == "" || ttype == nil {
			continue
		}
		tt := bt.NodeType(ttype)
		kind := "type"
		var parents []string
		switch tt {
		case "struct_type":
			kind = "struct"
			goStructFields(bt, ttype, fe, tname)
			parents = goEmbedded(bt, ttype)
		case "interface_type":
			kind = "interface"
			goInterfaceMethods(bt, ttype, fe, tname)
		}
		addSymbol(fe, extractedSymbol{
			Name: tname, Short: tname, Kind: kind,
			Signature: oneLine("type " + tname + " " + btText(bt, ttype)), Doc: takeDoc(fe, line1(spec)),
			Line: line1(spec), EndLine: endLine(spec),
		})
		for _, p := range parents {
			fe.Struct = append(fe.Struct, extractedEdge{From: tname, To: p, Kind: "inherits", Line: line1(spec)})
		}
		if tt == "struct_type" {
			mkMembers(fe, tname, line1(spec))
		}
	}
}

func extractGoVars(bt *gts.BoundTree, n *gts.Node, fe *fileExtract) {
	for i := 0; i < n.NamedChildCount(); i++ {
		spec := n.NamedChild(i)
		st := bt.NodeType(spec)
		if st != "const_spec" && st != "var_spec" {
			continue
		}
		kind := "const"
		if st == "var_spec" {
			kind = "var"
		}
		names := collectNamed(bt, spec, map[string]bool{
			"identifier": true, "field_identifier": true,
		})
		if len(names) > 0 {
			addSymbol(fe, extractedSymbol{
				Name: names[0], Short: names[0], Kind: kind,
				Signature: oneLine(btText(bt, spec)), Doc: takeDoc(fe, line1(spec)),
				Line: line1(spec), EndLine: endLine(spec),
			})
		}
	}
}

func extractGoImports(bt *gts.BoundTree, n *gts.Node, fe *fileExtract) {
	for i := 0; i < n.NamedChildCount(); i++ {
		list := n.NamedChild(i)
		switch bt.NodeType(list) {
		case "import_spec":
			addGoImport(bt, list, fe)
		case "import_spec_list":
			for j := 0; j < list.NamedChildCount(); j++ {
				if c := list.NamedChild(j); bt.NodeType(c) == "import_spec" {
					addGoImport(bt, c, fe)
				}
			}
		}
	}
}

func addGoImport(bt *gts.BoundTree, spec *gts.Node, fe *fileExtract) {
	raw := strings.Trim(strings.Trim(btText(bt, btField(bt, spec, "path")), `"`), "`")
	if raw == "" {
		return
	}
	nameNode := btField(bt, spec, "name")
	alias := btText(bt, nameNode)
	kind := "absolute"
	if nameNode != nil {
		switch bt.NodeType(nameNode) {
		case "dot":
			kind = "dot"
		case "blank_identifier":
			kind = "blank"
		case "package_identifier", "identifier":
			kind = "named"
		}
	}
	fe.Imports = append(fe.Imports, extractedImport{Raw: raw, Path: raw, Alias: alias, Kind: kind})
}

func goReceiver(bt *gts.BoundTree, n *gts.Node) (string, string) {
	recv := btField(bt, n, "receiver")
	if recv == nil {
		return "", ""
	}
	decl := firstNamedOf(bt, recv, "parameter_declaration")
	if decl == nil {
		return "", ""
	}
	return strings.TrimLeft(btText(bt, btField(bt, decl, "type")), "*"), btText(bt, btField(bt, decl, "name"))
}

func goReturnType(bt *gts.BoundTree, res *gts.Node) string {
	if res == nil {
		return ""
	}
	return strings.TrimSpace(strings.Trim(btText(bt, res), "()"))
}

func goSig(bt *gts.BoundTree, n *gts.Node, recv, name string) string {
	params := btText(bt, btField(bt, n, "parameters"))
	if res := btField(bt, n, "result"); res != nil {
		params += " " + btText(bt, res)
	}
	if recv != "" {
		return oneLine("func (" + recv + ") " + name + params)
	}
	return oneLine("func " + name + params)
}

func goCallee(bt *gts.BoundTree, fn *gts.Node) (name, recv string) {
	switch bt.NodeType(fn) {
	case "identifier":
		return btText(bt, fn), ""
	case "selector_expression":
		return btText(bt, btField(bt, fn, "field")), btText(bt, btField(bt, fn, "operand"))
	case "parenthesized_expression":
		for i := 0; i < fn.NamedChildCount(); i++ {
			if nm, rc := goCallee(bt, fn.NamedChild(i)); nm != "" {
				return nm, rc
			}
		}
	}
	return "", ""
}

func goEmbedded(bt *gts.BoundTree, st *gts.Node) []string {
	list := firstNamedOf(bt, st, "field_declaration_list")
	if list == nil {
		return nil
	}
	var out []string
	for i := 0; i < list.NamedChildCount(); i++ {
		fd := list.NamedChild(i)
		if bt.NodeType(fd) != "field_declaration" || btField(bt, fd, "name") != nil {
			continue
		}
		if b := baseType(lastSeg(btText(bt, btField(bt, fd, "type")))); b != "" {
			out = append(out, b)
		}
	}
	return out
}

func goStructFields(bt *gts.BoundTree, st *gts.Node, fe *fileExtract, parent string) {
	list := firstNamedOf(bt, st, "field_declaration_list")
	if list == nil {
		return
	}
	for i := 0; i < list.NamedChildCount(); i++ {
		fd := list.NamedChild(i)
		nm := btField(bt, fd, "name")
		if bt.NodeType(fd) != "field_declaration" || nm == nil {
			continue
		}
		for _, part := range strings.Split(btText(bt, nm), ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			addSymbol(fe, extractedSymbol{
				Name: parent + "." + part, Short: part, Kind: "field", Parent: parent,
				Signature: oneLine(btText(bt, fd)), Line: line1(fd), EndLine: endLine(fd),
			})
		}
	}
}

func goInterfaceMethods(bt *gts.BoundTree, it *gts.Node, fe *fileExtract, parent string) {
	for i := 0; i < it.NamedChildCount(); i++ {
		m := it.NamedChild(i)
		if bt.NodeType(m) != "method_elem" {
			continue
		}
		if btField(bt, m, "name") == nil {
			target := btText(bt, btField(bt, m, "type"))
			if target == "" {
				target = btText(bt, m)
			}
			if target != "" {
				fe.Struct = append(fe.Struct, extractedEdge{From: parent, To: lastSeg(target), Kind: "inherits", Line: line1(m)})
			}
			continue
		}
		name := btText(bt, btField(bt, m, "name"))
		if name == "" {
			continue
		}
		rt := goReturnType(bt, btField(bt, m, "result"))
		addSymbol(fe, extractedSymbol{
			Name: parent + "." + name, Short: name, Kind: "method", Parent: parent,
			Signature: oneLine(btText(bt, m)), Line: line1(m), EndLine: endLine(m), ReturnType: baseType(rt),
		})
	}
}

// goScanBodyForVars records `x := New()` / `x := pkg.Type{}` constructor
// bindings for field tracking (spec 2.3). Walks the func subtree once.
func goScanBodyForVars(bt *gts.BoundTree, fn *gts.Node, fe *fileExtract, qname string) {
	body := btField(bt, fn, "body")
	if body == nil {
		return
	}
	var walk func(n *gts.Node)
	walk = func(n *gts.Node) {
		if n == nil {
			return
		}
		recordGoShortVar(bt, n, fe, qname)
		for i := 0; i < n.NamedChildCount(); i++ {
			walk(n.NamedChild(i))
		}
	}
	walk(body)
}

func recordGoShortVar(bt *gts.BoundTree, n *gts.Node, fe *fileExtract, qname string) {
	if bt.NodeType(n) != "short_var_declaration" {
		return
	}
	left := btText(bt, btField(bt, n, "left"))
	right := btField(bt, n, "right")
	if left == "" || right == nil {
		return
	}
	ty := goExprType(bt, right)
	if ty == "" {
		return
	}
	for _, v := range strings.Split(left, ",") {
		v = strings.TrimSpace(v)
		if v == "" || v == "_" {
			continue
		}
		setTSVarType(fe, qname, v, ty)
	}
}

func goExprType(bt *gts.BoundTree, right *gts.Node) string {
	expr := right
	if bt.NodeType(right) == "expression_list" && right.NamedChildCount() > 0 {
		expr = right.NamedChild(0)
	}
	switch bt.NodeType(expr) {
	case "call_expression":
		fn := btField(bt, expr, "function")
		if fn == nil {
			return ""
		}
		name, _ := goCallee(bt, fn)
		if name == "new" {
			if args := btField(bt, expr, "arguments"); args != nil && args.NamedChildCount() > 0 {
				return baseType(btText(bt, args.NamedChild(0)))
			}
		}
		return ""
	case "composite_literal", "composite_literal_expression":
		return baseType(btText(bt, btField(bt, expr, "type")))
	case "unary_expression":
		return baseType(btText(bt, expr))
	}
	if t := btText(bt, expr); strings.HasSuffix(t, "{}") || strings.Contains(t, "{") {
		return baseType(t)
	}
	return ""
}

func mkMembers(fe *fileExtract, parent string, line int) {
	for _, s := range fe.Symbols {
		if s.Parent == parent && (s.Kind == "method" || s.Kind == "field") {
			fe.Struct = append(fe.Struct, extractedEdge{From: parent, To: s.Name, Kind: "member", Line: line})
		}
	}
}
