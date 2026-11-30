package graph

import (
	"strings"

	gts "github.com/odvcencio/gotreesitter"
)

// Legacy JVM/C# walkers (kept for java/kotlin/c_sharp, enriched with
// signature + doc + endline so all 7 spec langs share the node shape).
// These languages are unchanged in scope; the resolver now handles them
// with the same extracted/inferred/ambiguous tiers.

func extractJava(bt *gts.BoundTree, n *gts.Node, typ string, fe *fileExtract) {
	switch typ {
	case "comment", "line_comment", "block_comment":
		addPendingComment(bt, n, fe)
	case "package_declaration":
		extractJavaPackage(bt, n, fe)
	case "class_declaration", "interface_declaration", "enum_declaration", "record_declaration":
		extractJavaClass(bt, n, typ, fe)
	case "method_declaration", "constructor_declaration":
		extractJavaMethod(bt, n, fe)
	case "import_declaration":
		extractJavaImport(bt, n, fe)
	case "method_invocation":
		extractJavaCall(bt, n, fe)
	case "object_creation_expression":
		extractJavaNew(bt, n, fe)
	}
}

func extractJavaPackage(bt *gts.BoundTree, n *gts.Node, fe *fileExtract) {
	// Java grammar: package clause wraps a scoped_identifier (no
	// field "name"); fall back to full clause text.
	name := btText(bt, btField(bt, n, "name"))
	if name == "" {
		name = strings.TrimSpace(btText(bt, n))
		name = strings.TrimPrefix(name, "package")
		name = strings.Trim(strings.TrimSuffix(strings.TrimSpace(name), ";"), " \t\n")
	}
	if name != "" {
		fe.Package = strings.TrimSpace(name)
	}
}

func javaClassName(bt *gts.BoundTree, n *gts.Node) string {
	// Java grammar: class name is the bare identifier child (fields
	// are positional); field "name" may point at the body.
	name := btText(bt, btField(bt, n, "name"))
	if nn := btField(bt, n, "name"); nn != nil {
		if t := bt.NodeType(nn); t != "identifier" && t != "type_identifier" {
			name = ""
		}
	}
	if name != "" {
		return name
	}
	for i := 0; i < n.NamedChildCount(); i++ {
		c := n.NamedChild(i)
		if bt.NodeType(c) == "identifier" || bt.NodeType(c) == "type_identifier" {
			return btText(bt, c)
		}
	}
	return ""
}

func javaClassKind(typ string) string {
	switch typ {
	case "interface_declaration":
		return "interface"
	case "enum_declaration":
		return "enum"
	default:
		return "class"
	}
}

func extractJavaClass(bt *gts.BoundTree, n *gts.Node, typ string, fe *fileExtract) {
	name := javaClassName(bt, n)
	if name == "" {
		return
	}
	addSymbol(fe, extractedSymbol{
		Name: name, Short: name, Kind: javaClassKind(typ),
		Signature: oneLine(btText(bt, n)), Doc: takeDoc(fe, line1(n)),
		Line: line1(n), EndLine: endLine(n),
	})
	extractJavaSupers(bt, n, fe, name)
}

func extractJavaSupers(bt *gts.BoundTree, n *gts.Node, fe *fileExtract, name string) {
	if sup := btField(bt, n, "superclass"); sup != nil {
		if b := baseType(lastSeg(btText(bt, sup))); b != "" {
			fe.Struct = append(fe.Struct, extractedEdge{From: name, To: b, Kind: "inherits", Line: line1(n)})
		}
	}
	if ifs := btField(bt, n, "interfaces"); ifs != nil {
		for i := 0; i < ifs.NamedChildCount(); i++ {
			if b := baseType(lastSeg(btText(bt, ifs.NamedChild(i)))); b != "" {
				fe.Struct = append(fe.Struct, extractedEdge{From: name, To: b, Kind: "implements", Line: line1(n)})
			}
		}
	}
}

func javaMethodName(bt *gts.BoundTree, n *gts.Node) string {
	// Java grammar: method name is the bare identifier child; field
	// "name" is positional.
	name := btText(bt, btField(bt, n, "name"))
	if nn := btField(bt, n, "name"); nn != nil && bt.NodeType(nn) != "identifier" {
		name = ""
	}
	if name != "" {
		return name
	}
	for i := 0; i < n.NamedChildCount(); i++ {
		c := n.NamedChild(i)
		if bt.NodeType(c) == "identifier" {
			return btText(bt, c)
		}
	}
	return ""
}

func extractJavaMethod(bt *gts.BoundTree, n *gts.Node, fe *fileExtract) {
	name := javaMethodName(bt, n)
	if name == "" {
		return
	}
	addSymbol(fe, extractedSymbol{
		Name: name, Short: name, Kind: "method",
		Signature: oneLine(btText(bt, n)), Doc: takeDoc(fe, line1(n)),
		Line: line1(n), EndLine: endLine(n), ReturnType: baseType(btText(bt, btField(bt, n, "type"))),
	})
}

func extractJavaImport(bt *gts.BoundTree, n *gts.Node, fe *fileExtract) {
	imp := strings.TrimSpace(btText(bt, n))
	imp = strings.TrimPrefix(imp, "import")
	imp = strings.TrimPrefix(imp, "static")
	imp = strings.TrimSpace(imp)
	imp = strings.TrimSuffix(imp, ";")
	imp = strings.TrimSpace(imp)
	if imp != "" {
		fe.Imports = append(fe.Imports, extractedImport{Raw: imp, Path: imp, Kind: "absolute"})
	}
}

func javaInvocationName(bt *gts.BoundTree, n *gts.Node, obj string) string {
	name := btText(bt, btField(bt, n, "name"))
	// Java grammar: field "name" is positional (may hold the
	// argument_list); the method name is the bare identifier child.
	if name != "" && !strings.HasPrefix(strings.TrimSpace(name), "(") {
		return name
	}
	for i := 0; i < n.NamedChildCount(); i++ {
		c := n.NamedChild(i)
		if bt.NodeType(c) == "identifier" && c != btField(bt, n, "object") {
			return btText(bt, c)
		}
	}
	return ""
}

func extractJavaCall(bt *gts.BoundTree, n *gts.Node, fe *fileExtract) {
	obj := btText(bt, btField(bt, n, "object"))
	name := javaInvocationName(bt, n, obj)
	if name == "" {
		return
	}
	qual := name
	if obj != "" {
		qual = obj + "." + name
	}
	fe.Calls = append(fe.Calls, extractedCall{Name: name, Qualified: qual, Receiver: obj, Line: line1(n)})
}

func extractJavaNew(bt *gts.BoundTree, n *gts.Node, fe *fileExtract) {
	ty := btText(bt, btField(bt, n, "type"))
	if ty == "" && n.NamedChildCount() > 0 {
		ty = btText(bt, n.NamedChild(0))
	}
	if b := baseType(lastSeg(ty)); b != "" {
		fe.Calls = append(fe.Calls, extractedCall{Name: b, Qualified: ty, Line: line1(n), IsNew: true})
	}
}

func extractKotlin(bt *gts.BoundTree, n *gts.Node, typ string, fe *fileExtract) {
	switch typ {
	case "comment", "line_comment", "block_comment":
		addPendingComment(bt, n, fe)
	case "package_header":
		for i := 0; i < n.NamedChildCount(); i++ {
			c := n.NamedChild(i)
			if bt.NodeType(c) == "package_identifier" {
				fe.Package = strings.TrimSpace(btText(bt, c))
				break
			}
		}
	case "class_declaration", "object_declaration", "interface_declaration":
		name := btText(bt, btField(bt, n, "name"))
		if name != "" {
			kind := "class"
			if typ == "interface_declaration" {
				kind = "interface"
			}
			addSymbol(fe, extractedSymbol{
				Name: name, Short: name, Kind: kind,
				Signature: oneLine(btText(bt, n)), Doc: takeDoc(fe, line1(n)),
				Line: line1(n), EndLine: endLine(n),
			})
		}
	case "function_declaration":
		name := btText(bt, btField(bt, n, "name"))
		if name != "" {
			addSymbol(fe, extractedSymbol{
				Name: name, Short: name, Kind: "func",
				Signature: oneLine(btText(bt, n)), Doc: takeDoc(fe, line1(n)),
				Line: line1(n), EndLine: endLine(n),
			})
		}
	case "import_header":
		extractKotlinImports(bt, n, fe)
	case "call_expression":
		extractKotlinCall(bt, n, fe)
	}
}

func extractKotlinImports(bt *gts.BoundTree, n *gts.Node, fe *fileExtract) {
	for i := 0; i < n.NamedChildCount(); i++ {
		c := n.NamedChild(i)
		if bt.NodeType(c) == "import_list" {
			extractKotlinImportList(bt, c, fe)
		}
	}
}

func extractKotlinImportList(bt *gts.BoundTree, list *gts.Node, fe *fileExtract) {
	for j := 0; j < list.NamedChildCount(); j++ {
		item := list.NamedChild(j)
		txt := strings.TrimSpace(btText(bt, item))
		txt = strings.TrimPrefix(txt, "import")
		txt = strings.TrimSpace(txt)
		if txt == "" {
			continue
		}
		fe.Imports = append(fe.Imports, extractedImport{Raw: txt, Path: txt, Kind: "absolute"})
	}
}

func extractKotlinCall(bt *gts.BoundTree, n *gts.Node, fe *fileExtract) {
	fn := btField(bt, n, "function")
	if fn == nil {
		return
	}
	name, recv := callNameKotlin(bt, fn)
	if name == "" {
		return
	}
	fe.Calls = append(fe.Calls, extractedCall{
		Name: name, Qualified: kotlinQual(name, recv), Receiver: recv, Line: line1(n),
	})
}

func kotlinQual(name, recv string) string {
	if recv == "" || recv == name || strings.HasSuffix(recv, name) {
		if strings.Contains(recv, ".") {
			qual := recv + "." + name
			return strings.TrimPrefix(qual, recv+"."+recv+".")
		}
		return name
	}
	recvShort := recv
	if i := strings.LastIndex(recv, "."); i >= 0 {
		recvShort = recv[i+1:]
	}
	return recvShort + "." + name
}

func callNameKotlin(bt *gts.BoundTree, fn *gts.Node) (string, string) {
	switch bt.NodeType(fn) {
	case "simple_identifier", "identifier":
		return btText(bt, fn), ""
	case "navigation_expression":
		// navigation_expression: object '.' name; receiver = qualifier text.
		name := btText(bt, btField(bt, fn, "name"))
		recv := btText(bt, fn)
		if idx := strings.LastIndex(recv, "."+name); idx >= 0 {
			recv = recv[:idx]
		}
		if name == "" {
			name = lastSeg(recv)
		}
		return name, recv
	case "call_expression":
		inner := btField(bt, fn, "function")
		return callNameKotlin(bt, inner)
	default:
		return "", ""
	}
}

func extractCSharp(bt *gts.BoundTree, n *gts.Node, typ string, fe *fileExtract) {
	switch typ {
	case "comment", "line_comment", "block_comment":
		addPendingComment(bt, n, fe)
	case "file_scoped_namespace_declaration", "namespace_declaration":
		name := btText(bt, btField(bt, n, "name"))
		if name != "" {
			fe.Package = strings.TrimSpace(name)
		}
	case "class_declaration", "interface_declaration", "struct_declaration", "record_declaration", "enum_declaration":
		name := btText(bt, btField(bt, n, "name"))
		if name != "" {
			kind := "class"
			switch typ {
			case "interface_declaration":
				kind = "interface"
			case "enum_declaration":
				kind = "enum"
			case "struct_declaration":
				kind = "struct"
			}
			addSymbol(fe, extractedSymbol{
				Name: name, Short: name, Kind: kind,
				Signature: oneLine(btText(bt, n)), Doc: takeDoc(fe, line1(n)),
				Line: line1(n), EndLine: endLine(n),
			})
		}
	case "method_declaration", "constructor_declaration":
		name := btText(bt, btField(bt, n, "name"))
		if name != "" {
			addSymbol(fe, extractedSymbol{
				Name: name, Short: name, Kind: "method",
				Signature: oneLine(btText(bt, n)), Doc: takeDoc(fe, line1(n)),
				Line: line1(n), EndLine: endLine(n),
			})
		}
	case "using_directive":
		txt := strings.TrimSpace(btText(bt, n))
		txt = strings.TrimPrefix(txt, "using")
		txt = strings.TrimPrefix(txt, "static")
		txt = strings.TrimSpace(txt)
		txt = strings.TrimSuffix(txt, ";")
		txt = strings.TrimSpace(txt)
		if txt != "" && !strings.HasPrefix(txt, "global") {
			fe.Imports = append(fe.Imports, extractedImport{Raw: txt, Path: txt, Kind: "absolute"})
		}
	case "invocation_expression":
		fn := btField(bt, n, "function")
		if fn != nil {
			name, recv := callNameCSharp(bt, fn)
			if name != "" {
				qual := name
				if recv != "" && recv != name {
					qual = recv + "." + name
				}
				fe.Calls = append(fe.Calls, extractedCall{Name: name, Qualified: qual, Receiver: recv, Line: line1(n)})
			}
		}
	case "object_creation_expression":
		ty := btText(bt, btField(bt, n, "type"))
		if b := baseType(lastSeg(ty)); b != "" {
			fe.Calls = append(fe.Calls, extractedCall{Name: b, Qualified: ty, Line: line1(n), IsNew: true})
		}
	}
}

func callNameCSharp(bt *gts.BoundTree, fn *gts.Node) (string, string) {
	switch bt.NodeType(fn) {
	case "identifier":
		return btText(bt, fn), ""
	case "member_access_expression":
		// member_access_expression: expression '.' name; the receiver
		// expression carries the qualifier (Lib), name the method.
		name := btText(bt, btField(bt, fn, "name"))
		recv := ""
		if expr := btField(bt, fn, "expression"); expr != nil {
			recv = btText(bt, expr)
		}
		if recv == "" {
			recv = btText(bt, fn)
		}
		return name, recv
	default:
		return "", ""
	}
}
