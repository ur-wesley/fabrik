package graph

import (
	"strings"

	gts "github.com/odvcencio/gotreesitter"
)

// rustUse records use paths: scoped_identifier chains, use_as_clause,
// scoped_use_list fan-out, glob.
func rustUse(bt *gts.BoundTree, n *gts.Node, fe *fileExtract) {
	arg := btField(bt, n, "argument")
	if arg == nil && n.NamedChildCount() > 0 {
		arg = n.NamedChild(0)
	}
	if arg == nil {
		return
	}
	fe.Imports = append(fe.Imports, expandRustUse(bt, arg, "")...)
}

func expandRustUse(bt *gts.BoundTree, n *gts.Node, prefix string) []extractedImport {
	var out []extractedImport
	typ := bt.NodeType(n)
	switch typ {
	case "scoped_identifier":
		path := rustScopedPath(bt, n)
		out = append(out, extractedImport{Raw: "use " + path, Path: path, Alias: lastSeg(path), Kind: "absolute"})
	case "use_as_clause":
		path := btText(bt, btField(bt, n, "path"))
		alias := btText(bt, btField(bt, n, "alias"))
		out = append(out, extractedImport{Raw: "use " + path, Path: path, Alias: alias, Kind: "named"})
	case "scoped_use_list":
		base := rustScopedPath(bt, btField(bt, n, "path"))
		if list := btField(bt, n, "list"); list != nil {
			for i := 0; i < list.NamedChildCount(); i++ {
				c := list.NamedChild(i)
				if bt.NodeType(c) == "identifier" {
					nm := btText(bt, c)
					out = append(out, extractedImport{
						Raw: "use " + base + "::" + nm, Path: base + "::" + nm,
						Alias: nm, Orig: nm, Kind: "named",
					})
					continue
				}
				out = append(out, expandRustUse(bt, c, base+"::")...)
			}
		}
	case "identifier":
		nm := btText(bt, n)
		out = append(out, extractedImport{Raw: "use " + prefix + nm, Path: prefix + nm, Alias: nm, Kind: "absolute"})
	case "self":
		out = append(out, extractedImport{Raw: "use " + prefix + "self", Path: prefix + "self", Kind: "relative"})
	case "super", "crate":
		out = append(out, extractedImport{Raw: "use " + prefix + typ, Path: prefix + typ, Kind: "relative"})
	case "use_list":
		for i := 0; i < n.NamedChildCount(); i++ {
			out = append(out, expandRustUse(bt, n.NamedChild(i), prefix)...)
		}
	default:
		if txt := btText(bt, n); txt != "" && len(txt) < 200 && !strings.ContainsAny(txt, "{};") {
			out = append(out, extractedImport{Raw: "use " + txt, Path: txt, Alias: lastSeg(txt), Kind: "absolute"})
		}
	}
	return out
}

func rustScopedPath(bt *gts.BoundTree, n *gts.Node) string {
	if n == nil {
		return ""
	}
	return strings.ReplaceAll(btText(bt, n), " ", "")
}

// rustFields emits field symbols for struct_item body.
func rustFields(bt *gts.BoundTree, st *gts.Node, fe *fileExtract, parent string) {
	body := btField(bt, st, "body")
	if body == nil {
		return
	}
	list := body
	if bt.NodeType(body) != "field_declaration_list" {
		list = firstNamedOf(bt, body, "field_declaration_list")
	}
	if list == nil {
		return
	}
	for i := 0; i < list.NamedChildCount(); i++ {
		fd := list.NamedChild(i)
		if bt.NodeType(fd) != "field_declaration" {
			continue
		}
		name := btText(bt, btField(bt, fd, "name"))
		if name == "" {
			continue
		}
		addSymbol(fe, extractedSymbol{
			Name: parent + "." + name, Short: name, Kind: "field", Parent: parent,
			Signature: oneLine(btText(bt, fd)), Line: line1(fd), EndLine: endLine(fd),
		})
	}
}

// rustTraitMethods emits member stubs for trait declarations.
func rustTraitMethods(bt *gts.BoundTree, body *gts.Node, fe *fileExtract, parent string) {
	for i := 0; i < body.NamedChildCount(); i++ {
		m := body.NamedChild(i)
		mt := bt.NodeType(m)
		if mt != "function_signature_item" && mt != "function_item" {
			continue
		}
		name := btText(bt, btField(bt, m, "name"))
		if name == "" {
			continue
		}
		q := parent + "." + name
		rt := rustReturnType(bt, btField(bt, m, "return_type"))
		addSymbol(fe, extractedSymbol{
			Name: q, Short: name, Kind: "method", Parent: parent,
			Signature: oneLine(btText(bt, m)), Line: line1(m), EndLine: endLine(m), ReturnType: baseType(rt),
		})
		fe.Struct = append(fe.Struct, extractedEdge{From: parent, To: q, Kind: "member", Line: line1(m)})
	}
}

// rustImplTypeFallback scans impl_item named children for the Self type when
// fields are unavailable.
func rustImplTypeFallback(bt *gts.BoundTree, n *gts.Node) string {
	for i := 0; i < n.NamedChildCount(); i++ {
		if c := n.NamedChild(i); bt.NodeType(c) == "type_identifier" {
			return btText(bt, c)
		}
	}
	return ""
}

// rustExprType infers `Foo::new()` / `Foo {..}` constructor bindings.
func rustExprType(bt *gts.BoundTree, val *gts.Node) string {
	switch bt.NodeType(val) {
	case "call_expression":
		fn := btField(bt, val, "function")
		if fn != nil && bt.NodeType(fn) == "scoped_identifier" {
			parts := strings.Split(strings.ReplaceAll(btText(bt, fn), " ", ""), "::")
			if len(parts) >= 2 && parts[len(parts)-1] == "new" {
				return parts[len(parts)-2]
			}
		}
	case "struct_expression":
		if val.NamedChildCount() > 0 {
			return baseType(btText(bt, val.NamedChild(0)))
		}
	}
	return ""
}

// rustScanBodyForVars records let PATTERN = ctor bindings.
func rustScanBodyForVars(bt *gts.BoundTree, fn *gts.Node, fe *fileExtract, qname string) {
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
		if bt.NodeType(n) == "let_declaration" {
			extractRustLetVar(bt, n, fe, qname)
			return
		}
		for i := 0; i < n.NamedChildCount(); i++ {
			walk(n.NamedChild(i))
		}
	}
	walk(body)
}
