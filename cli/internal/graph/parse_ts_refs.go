package graph

import (
	"strings"

	gts "github.com/odvcencio/gotreesitter"
)

// tsReturnType extracts `: T` from a type_annotation return_type node.
func tsReturnType(bt *gts.BoundTree, rt *gts.Node) string {
	if rt == nil {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(btText(bt, rt), ":"))
}

// tsNewTarget returns the constructor path of a new_expression.
func tsNewTarget(bt *gts.BoundTree, n *gts.Node) string {
	ctor := btField(bt, n, "constructor")
	if ctor == nil && n.NamedChildCount() > 0 {
		ctor = n.NamedChild(0)
	}
	if ctor == nil {
		return ""
	}
	if name, _ := tsCallee(bt, ctor); name != "" {
		return name
	}
	return lastSeg(btText(bt, ctor))
}

// tsCallee splits TS call functions: identifier | member_expression chains |
// parenthesized.
func tsCallee(bt *gts.BoundTree, fn *gts.Node) (name, recv string) {
	if fn == nil {
		return "", ""
	}
	switch bt.NodeType(fn) {
	case "identifier", "property_identifier", "type_identifier":
		return btText(bt, fn), ""
	case "this":
		return "this", ""
	case "member_expression":
		prop := btText(bt, btField(bt, fn, "property"))
		recv = btText(bt, btField(bt, fn, "object"))
		return prop, recv
	case "parenthesized_expression":
		for i := 0; i < fn.NamedChildCount(); i++ {
			if nm, rc := tsCallee(bt, fn.NamedChild(i)); nm != "" {
				return nm, rc
			}
		}
	case "call_expression":
		return tsCallee(bt, btField(bt, fn, "function"))
	case "new_expression":
		return tsNewTarget(bt, fn), ""
	}
	return "", ""
}

func tsQualified(bt *gts.BoundTree, fn *gts.Node, name string) string {
	if fn != nil && bt.NodeType(fn) == "member_expression" {
		if full := btText(bt, fn); full != "" {
			return full
		}
	}
	return name
}

func tsRecvPath(bt *gts.BoundTree, fn *gts.Node) string {
	if fn == nil || bt.NodeType(fn) != "member_expression" {
		return ""
	}
	return btText(bt, btField(bt, fn, "object"))
}

// tsHeritage handles extends + implements clauses.
func tsHeritage(bt *gts.BoundTree, her *gts.Node, fe *fileExtract, name string, line int) {
	for i := 0; i < her.NamedChildCount(); i++ {
		cl := her.NamedChild(i)
		ct := bt.NodeType(cl)
		val := btText(bt, btField(bt, cl, "value"))
		switch ct {
		case "extends_clause":
			if val == "" {
				val = strings.TrimPrefix(strings.TrimSpace(btText(bt, cl)), "extends ")
			}
			if b := baseType(lastSeg(val)); b != "" {
				fe.Struct = append(fe.Struct, extractedEdge{From: name, To: b, Kind: "inherits", Line: line})
			}
		case "implements_clause":
			rest := strings.TrimPrefix(strings.TrimSpace(btText(bt, cl)), "implements ")
			for _, part := range strings.Split(rest, ",") {
				if b := baseType(lastSeg(strings.TrimSpace(part))); b != "" {
					fe.Struct = append(fe.Struct, extractedEdge{From: name, To: b, Kind: "implements", Line: line})
				}
			}
		}
	}
}

// tsClassMembers emits methods + fields for a class node.
func tsClassMembers(bt *gts.BoundTree, cls *gts.Node, fe *fileExtract, name string, line int) {
	body := btField(bt, cls, "body")
	if body == nil {
		body = firstNamedOf(bt, cls, "class_body")
	}
	addSymbol(fe, extractedSymbol{
		Name: name, Short: name, Kind: "class",
		Signature: oneLine(btText(bt, cls)),
		Doc:       takeDoc(fe, line1(cls)), Line: line1(cls), EndLine: endLine(cls),
	})
	if body == nil {
		return
	}
	for i := 0; i < body.NamedChildCount(); i++ {
		m := body.NamedChild(i)
		switch bt.NodeType(m) {
		case "method_definition":
			tsClassMethod(bt, m, fe, name)
		case "public_field_definition", "field_definition", "property_definition", "property_signature":
			pname := btText(bt, btField(bt, m, "name"))
			if pname == "" {
				continue
			}
			addSymbol(fe, extractedSymbol{
				Name: name + "." + pname, Short: pname, Kind: "field", Parent: name,
				Signature: oneLine(btText(bt, m)), Line: line1(m), EndLine: endLine(m),
			})
		}
	}
	mkMembers(fe, name, line)
}

func tsClassMethod(bt *gts.BoundTree, m *gts.Node, fe *fileExtract, className string) {
	mname := btText(bt, btField(bt, m, "name"))
	if mname == "" || mname == "constructor" {
		if mname == "constructor" {
			fe.RetTypes[className] = className
		}
		return
	}
	q := className + "." + mname
	rt := tsReturnType(bt, btField(bt, m, "return_type"))
	addSymbol(fe, extractedSymbol{
		Name: q, Short: mname, Kind: "method", Parent: className,
		Signature: oneLine(mname + btText(bt, btField(bt, m, "parameters")) + rtSuffix(rt)),
		Doc:       takeDoc(fe, line1(m)), Line: line1(m), EndLine: endLine(m), ReturnType: baseType(rt),
	})
	if b := baseType(rt); b != "" {
		fe.RetTypes[q] = b
	}
	tsScanBodyForVars(bt, m, fe, q)
}

// tsImport handles all TS/JS import forms.
func tsImport(bt *gts.BoundTree, n *gts.Node, fe *fileExtract) {
	src := strings.Trim(btText(bt, btField(bt, n, "source")), `"'`)
	if src == "" {
		return
	}
	clause := btField(bt, n, "clause")
	if clause == nil {
		clause = btField(bt, n, "import_clause")
	}
	if clause == nil {
		fe.Imports = append(fe.Imports, extractedImport{Raw: src, Path: src, Kind: "sideeffect"})
		return
	}
	for i := 0; i < clause.NamedChildCount(); i++ {
		c := clause.NamedChild(i)
		switch bt.NodeType(c) {
		case "identifier":
			fe.Imports = append(fe.Imports, extractedImport{Raw: src, Path: src, Alias: btText(bt, c), Kind: "default"})
		case "named_imports":
			tsNamedImports(bt, c, src, fe)
		case "namespace_import":
			tsNamespaceImport(bt, c, src, fe)
		}
	}
}

func tsNamedImports(bt *gts.BoundTree, c *gts.Node, src string, fe *fileExtract) {
	for j := 0; j < c.NamedChildCount(); j++ {
		spec := c.NamedChild(j)
		if bt.NodeType(spec) != "import_specifier" {
			continue
		}
		nm := orElse(btText(bt, btField(bt, spec, "name")), btText(bt, spec))
		al := orElse(btText(bt, btField(bt, spec, "alias")), nm)
		fe.Imports = append(fe.Imports, extractedImport{Raw: src, Path: src, Alias: al, Orig: nm, Kind: "named"})
	}
}

func tsNamespaceImport(bt *gts.BoundTree, c *gts.Node, src string, fe *fileExtract) {
	alias := ""
	for j := 0; j < c.NamedChildCount(); j++ {
		if k := c.NamedChild(j); bt.NodeType(k) == "identifier" {
			alias = btText(bt, k)
		}
	}
	if alias == "" {
		alias = strings.TrimSpace(strings.TrimPrefix(btText(bt, c), "* as"))
	}
	fe.Imports = append(fe.Imports, extractedImport{Raw: src, Path: src, Alias: alias, Kind: "namespace"})
}

// tsExport handles export forms + re-export targets.
func tsExport(bt *gts.BoundTree, n *gts.Node, fe *fileExtract) {
	if src := btField(bt, n, "source"); src != nil {
		if s := strings.Trim(btText(bt, src), `"'`); s != "" {
			fe.ReExports = append(fe.ReExports, s)
			fe.Imports = append(fe.Imports, extractedImport{Raw: s, Path: s, Kind: "sideeffect"})
		}
	}
}

// tsScanBodyForVars records `const o = new Widget()` and factory bindings.
func tsScanBodyForVars(bt *gts.BoundTree, fn *gts.Node, fe *fileExtract, qname string) {
	if qname == "" {
		return
	}
	body := btField(bt, fn, "body")
	if body == nil {
		body = btField(bt, fn, "statement_block")
	}
	if body == nil {
		return
	}
	var walk func(n *gts.Node)
	walk = func(n *gts.Node) {
		if n == nil {
			return
		}
		recordTSVarDecl(bt, n, fe, qname)
		for i := 0; i < n.NamedChildCount(); i++ {
			walk(n.NamedChild(i))
		}
	}
	walk(body)
}

func recordTSVarDecl(bt *gts.BoundTree, n *gts.Node, fe *fileExtract, qname string) {
	if bt.NodeType(n) != "variable_declarator" {
		return
	}
	name := btText(bt, btField(bt, n, "name"))
	val := btField(bt, n, "value")
	if name == "" || val == nil {
		return
	}
	switch bt.NodeType(val) {
	case "new_expression":
		recordTSNew(bt, val, fe, qname, name)
	case "call_expression":
		recordTSCall(bt, val, fe, qname, name)
	}
}

func recordTSNew(bt *gts.BoundTree, val *gts.Node, fe *fileExtract, qname, name string) {
	ctor := tsNewTarget(bt, val)
	if ctor == "" {
		return
	}
	setTSVarType(fe, qname, name, baseType(ctor))
}

func recordTSCall(bt *gts.BoundTree, val *gts.Node, fe *fileExtract, qname, name string) {
	cn, _ := tsCallee(bt, btField(bt, val, "function"))
	if cn == "" {
		return
	}
	setTSVarType(fe, qname, name, "call:"+cn)
}
