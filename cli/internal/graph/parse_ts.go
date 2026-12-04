package graph

import (
	"strings"

	gts "github.com/odvcencio/gotreesitter"
)

// TS/JS/TSX/JSX extraction (spec 2.2): func/class/interface/enum/const-arrow,
// object + class methods, class properties (fields), `new X` constructor refs,
// member + bare calls, JSX Capitalized components -> calls, import/export
// forms with named/default/namespace, re-export targets.
func extractTS(bt *gts.BoundTree, n *gts.Node, typ string, fe *fileExtract, cx extractCtx) extractCtx {
	switch typ {
	case "comment":
		addPendingComment(bt, n, fe)
	case "function_declaration":
		return extractTSFuncDecl(bt, n, fe, cx)
	case "class_declaration", "class":
		return extractTSClassDecl(bt, n, fe, cx)
	case "interface_declaration", "type_alias_declaration", "enum_declaration", "ambient_declaration":
		return extractTSTypeDecl(bt, n, typ, fe, cx)
	case "method_definition":
		return extractTSMethodDef(bt, n, fe, cx)
	case "public_field_definition", "field_definition", "property_definition":
		extractTSFieldDef(bt, n, fe, cx)
	case "lexical_declaration", "variable_declaration":
		return extractTSVarDecl(bt, n, fe, cx)
	case "assignment_expression":
		extractTSAssignment(bt, n, fe, cx)
	case "import_statement":
		tsImport(bt, n, fe)
	case "export_statement":
		tsExport(bt, n, fe)
		if decl := btField(bt, n, "declaration"); decl != nil {
			walkExtract(bt, decl, "typescript", fe, cx)
		}
		return cx
	case "call_expression":
		extractTSCallExpr(bt, n, fe)
	case "new_expression":
		extractTSNewExpr(bt, n, fe, cx)
	case "jsx_opening_element", "jsx_self_closing_element":
		extractTSJSX(bt, n, fe)
	case "member_expression":
		extractTSMemberRef(bt, n, fe, cx)
	}
	return cx
}

func extractTSFuncDecl(bt *gts.BoundTree, n *gts.Node, fe *fileExtract, cx extractCtx) extractCtx {
	name := btText(bt, btField(bt, n, "name"))
	if name == "" {
		return cx
	}
	rt := tsReturnType(bt, btField(bt, n, "return_type"))
	addSymbol(fe, extractedSymbol{
		Name: name, Short: name, Kind: funcKind(name),
		Signature: oneLine("function " + name + btText(bt, btField(bt, n, "parameters")) + rtSuffix(rt)),
		Doc:       takeDoc(fe, line1(n)), Line: line1(n), EndLine: endLine(n), ReturnType: baseType(rt),
	})
	if b := baseType(rt); b != "" {
		fe.RetTypes[name] = b
	}
	cx.Func = name
	tsScanBodyForVars(bt, n, fe, name)
	return cx
}

func extractTSClassDecl(bt *gts.BoundTree, n *gts.Node, fe *fileExtract, cx extractCtx) extractCtx {
	name := btText(bt, btField(bt, n, "name"))
	if name == "" {
		name = cx.Class
		if name == "" {
			return cx
		}
	}
	tsClassMembers(bt, n, fe, name, line1(n))
	cx.Class = name
	if her := btField(bt, n, "heritage"); her != nil {
		tsHeritage(bt, her, fe, name, line1(n))
	} else if her = firstNamedOf(bt, n, "class_heritage"); her != nil {
		tsHeritage(bt, her, fe, name, line1(n))
	}
	return cx
}

func extractTSTypeDecl(bt *gts.BoundTree, n *gts.Node, typ string, fe *fileExtract, cx extractCtx) extractCtx {
	name := btText(bt, btField(bt, n, "name"))
	if name == "" {
		return cx
	}
	kind := "type"
	switch typ {
	case "interface_declaration":
		kind = "interface"
	case "enum_declaration":
		kind = "enum"
	}
	addSymbol(fe, extractedSymbol{
		Name: name, Short: name, Kind: kind,
		Signature: oneLine(btText(bt, n)),
		Doc:       takeDoc(fe, line1(n)), Line: line1(n), EndLine: endLine(n),
	})
	cx.Class = name
	return cx
}

func extractTSMethodDef(bt *gts.BoundTree, n *gts.Node, fe *fileExtract, cx extractCtx) extractCtx {
	name := btText(bt, btField(bt, n, "name"))
	if name != "" && name != "constructor" {
		parent := cx.Class
		q := name
		if parent != "" {
			q = parent + "." + name
		}
		rt := tsReturnType(bt, btField(bt, n, "return_type"))
		addSymbol(fe, extractedSymbol{
			Name: q, Short: name, Kind: "method", Parent: parent,
			Signature: oneLine(q + btText(bt, btField(bt, n, "parameters")) + rtSuffix(rt)),
			Doc:       takeDoc(fe, line1(n)), Line: line1(n), EndLine: endLine(n), ReturnType: baseType(rt),
		})
		if b := baseType(rt); b != "" {
			fe.RetTypes[q] = b
		}
		cx.Func = q
	} else if name == "constructor" && cx.Class != "" {
		fe.RetTypes[cx.Class] = cx.Class
	}
	tsScanBodyForVars(bt, n, fe, cx.Func)
	return cx
}

func extractTSFieldDef(bt *gts.BoundTree, n *gts.Node, fe *fileExtract, cx extractCtx) {
	name := btText(bt, btField(bt, n, "name"))
	if name == "" {
		return
	}
	parent := cx.Class
	q := name
	if parent != "" {
		q = parent + "." + name
	}
	addSymbol(fe, extractedSymbol{
		Name: q, Short: name, Kind: "field", Parent: parent,
		Signature: oneLine(btText(bt, n)),
		Doc:       takeDoc(fe, line1(n)), Line: line1(n), EndLine: endLine(n),
	})
}

func extractTSVarDecl(bt *gts.BoundTree, n *gts.Node, fe *fileExtract, cx extractCtx) extractCtx {
	for i := 0; i < n.NamedChildCount(); i++ {
		vd := n.NamedChild(i)
		if bt.NodeType(vd) != "variable_declarator" {
			continue
		}
		cx = extractTSDeclarator(bt, vd, fe, cx)
	}
	return cx
}

func extractTSDeclarator(bt *gts.BoundTree, vd *gts.Node, fe *fileExtract, cx extractCtx) extractCtx {
	name := btText(bt, btField(bt, vd, "name"))
	val := btField(bt, vd, "value")
	if name == "" || val == nil {
		return cx
	}
	switch bt.NodeType(val) {
	case "arrow_function", "function_expression", "function":
		rt := tsReturnType(bt, btField(bt, val, "return_type"))
		qret := baseType(rt)
		addSymbol(fe, extractedSymbol{
			Name: name, Short: name, Kind: "func",
			Signature: oneLine("const " + name + " = " + btText(bt, val)),
			Doc:       takeDoc(fe, line1(vd)), Line: line1(vd), EndLine: endLine(vd), ReturnType: qret,
		})
		if qret != "" {
			fe.RetTypes[name] = qret
		}
		cx.Func = name
		tsScanBodyForVars(bt, val, fe, name)
	case "class", "class_declaration":
		addSymbol(fe, extractedSymbol{
			Name: name, Short: name, Kind: "class",
			Signature: oneLine("const " + name + " = " + btText(bt, val)),
			Doc:       takeDoc(fe, line1(vd)), Line: line1(vd), EndLine: endLine(vd),
		})
		cx.Class = name
	case "new_expression":
		ctor := tsNewTarget(bt, val)
		if b := baseType(ctor); b != "" {
			setTSVarType(fe, cx.Func, name, b)
		}
		fe.Refs = append(fe.Refs, extractedRef{From: orElse(cx.Func, name), To: ctor, Line: line1(vd)})
	case "call_expression":
		if cn, _ := tsCallee(bt, btField(bt, val, "function")); cn != "" {
			setTSVarType(fe, cx.Func, name, "call:"+cn)
		}
	case "identifier":
		setTSVarType(fe, cx.Func, name, "alias:"+btText(bt, val))
		addSymbol(fe, extractedSymbol{
			Name: name, Short: name, Kind: "var",
			Signature: oneLine(btText(bt, vd)),
			Doc:       takeDoc(fe, line1(vd)), Line: line1(vd), EndLine: endLine(vd),
		})
	default:
		addSymbol(fe, extractedSymbol{
			Name: name, Short: name, Kind: "var",
			Signature: oneLine(btText(bt, vd)),
			Doc:       takeDoc(fe, line1(vd)), Line: line1(vd), EndLine: endLine(vd),
		})
	}
	return cx
}

func extractTSAssignment(bt *gts.BoundTree, n *gts.Node, fe *fileExtract, cx extractCtx) {
	left := btField(bt, n, "left")
	if left == nil || bt.NodeType(left) != "member_expression" {
		return
	}
	obj := btText(bt, btField(bt, left, "object"))
	prop := btText(bt, btField(bt, left, "property"))
	if (obj == "this" || obj == "self") && prop != "" && cx.Class != "" {
		q := cx.Class + "." + prop
		addSymbol(fe, extractedSymbol{
			Name: q, Short: prop, Kind: "field", Parent: cx.Class,
			Signature: oneLine(btText(bt, n)),
			Line:      line1(n), EndLine: endLine(n),
		})
	}
}

func extractTSCallExpr(bt *gts.BoundTree, n *gts.Node, fe *fileExtract) {
	fn := btField(bt, n, "function")
	name, recv := tsCallee(bt, fn)
	if name == "" {
		return
	}
	if recv == "" {
		recv = tsRecvPath(bt, fn)
	}
	fe.Calls = append(fe.Calls, extractedCall{
		Name: name, Qualified: tsQualified(bt, fn, name), Receiver: recv, Line: line1(n),
	})
}

func extractTSNewExpr(bt *gts.BoundTree, n *gts.Node, fe *fileExtract, cx extractCtx) {
	ctor := tsNewTarget(bt, n)
	if ctor == "" {
		return
	}
	fe.Calls = append(fe.Calls, extractedCall{
		Name: ctor, Qualified: ctor, Line: line1(n), IsNew: true,
	})
	if cx.Func != "" {
		fe.Refs = append(fe.Refs, extractedRef{From: cx.Func, To: ctor, Line: line1(n)})
	}
}

func extractTSJSX(bt *gts.BoundTree, n *gts.Node, fe *fileExtract) {
	tag := btText(bt, btField(bt, n, "name"))
	if tag == "" {
		for i := 0; i < n.NamedChildCount(); i++ {
			c := n.NamedChild(i)
			ct := bt.NodeType(c)
			if ct == "identifier" || ct == "nested_identifier" || strings.HasSuffix(ct, "identifier") {
				tag = btText(bt, c)
				break
			}
		}
	}
	base := lastSeg(strings.ReplaceAll(tag, "/", "."))
	if base != "" && isCapitalized(base) {
		fe.Calls = append(fe.Calls, extractedCall{
			Name: base, Qualified: tag, Line: line1(n), IsRoute: true,
		})
	}
}

func extractTSMemberRef(bt *gts.BoundTree, n *gts.Node, fe *fileExtract, cx extractCtx) {
	if cx.Func == "" {
		return
	}
	obj := btField(bt, n, "object")
	if obj == nil || btText(bt, obj) != "this" {
		return
	}
	if prop := btField(bt, n, "property"); prop != nil {
		if p := btText(bt, prop); p != "" {
			fe.Refs = append(fe.Refs, extractedRef{From: cx.Func, To: p, Line: line1(n)})
		}
	}
}

func setTSVarType(fe *fileExtract, scope, name, val string) {
	if scope == "" || val == "" {
		return
	}
	if fe.VarTypes[scope] == nil {
		fe.VarTypes[scope] = map[string]string{}
	}
	fe.VarTypes[scope][name] = val
}

func funcKind(name string) string {
	if isCapitalized(name) {
		return "class"
	}
	return "func"
}

func rtSuffix(rt string) string {
	if rt == "" {
		return ""
	}
	return ": " + rt
}

func orElse(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
