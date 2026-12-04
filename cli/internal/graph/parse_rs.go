package graph

import (
	"strings"

	gts "github.com/odvcencio/gotreesitter"
)

// Rust extraction (spec 2.2): free fn + impl methods, struct/enum/trait,
// impl Trait for Type -> implements, inherent impl methods -> member, mod
// tree, use paths incl crate::/super::/self::, macro invocations ->
// references (never calls), qualified Type::method + recv.method calls.
func extractRust(bt *gts.BoundTree, n *gts.Node, typ string, fe *fileExtract, cx extractCtx) extractCtx {
	switch typ {
	case "comment", "line_comment", "block_comment":
		addPendingComment(bt, n, fe)
	case "function_item":
		return extractRustFunc(bt, n, fe, cx)
	case "struct_item":
		return extractRustTypeItem(bt, n, "struct", fe, cx, true)
	case "enum_item":
		return extractRustTypeItem(bt, n, "enum", fe, cx, false)
	case "trait_item":
		cx = extractRustTypeItem(bt, n, "trait", fe, cx, false)
		if body := btField(bt, n, "body"); body != nil && cx.Class != "" {
			rustTraitMethods(bt, body, fe, cx.Class)
		}
	case "impl_item":
		return extractRustImpl(bt, n, fe, cx)
	case "mod_item":
		extractRustMod(bt, n, fe)
	case "use_declaration":
		rustUse(bt, n, fe)
	case "call_expression":
		extractRustCall(bt, n, fe)
	case "macro_invocation":
		extractRustMacro(bt, n, fe, cx)
	case "field_expression":
		if cx.Func != "" {
			if fld := btField(bt, n, "field"); fld != nil {
				if f := btText(bt, fld); f != "" && f != "new" {
					fe.Refs = append(fe.Refs, extractedRef{From: cx.Func, To: f, Line: line1(n)})
				}
			}
		}
	case "struct_expression":
		if cx.Func != "" && n.NamedChildCount() > 0 {
			if b := baseType(btText(bt, n.NamedChild(0))); b != "" {
				fe.Refs = append(fe.Refs, extractedRef{From: cx.Func, To: b, Line: line1(n)})
			}
		}
	case "let_declaration":
		extractRustLetVar(bt, n, fe, cx.Func)
	}
	return cx
}

func extractRustFunc(bt *gts.BoundTree, n *gts.Node, fe *fileExtract, cx extractCtx) extractCtx {
	name := btText(bt, btField(bt, n, "name"))
	if name == "" {
		return cx
	}
	rt := rustReturnType(bt, btField(bt, n, "return_type"))
	q, kind, parent := name, "func", ""
	if cx.Class != "" {
		q, kind, parent = cx.Class+"."+name, "method", cx.Class
	}
	if isTestName(name) {
		kind = "test"
	}
	addSymbol(fe, extractedSymbol{
		Name: q, Short: name, Kind: kind, Parent: parent,
		Signature: oneLine("fn " + name + btText(bt, btField(bt, n, "parameters")) + rustRetSuffix(rt)),
		Doc:       takeDoc(fe, line1(n)), Line: line1(n), EndLine: endLine(n), ReturnType: baseType(rt),
	})
	if b := baseType(rt); b != "" {
		fe.RetTypes[q] = b
	}
	cx.Func = q
	rustScanBodyForVars(bt, n, fe, cx.Func)
	return cx
}

func extractRustTypeItem(
	bt *gts.BoundTree, n *gts.Node, kind string, fe *fileExtract, cx extractCtx, withFields bool,
) extractCtx {
	name := btText(bt, btField(bt, n, "name"))
	if name == "" {
		return cx
	}
	addSymbol(fe, extractedSymbol{
		Name: name, Short: name, Kind: kind,
		Signature: oneLine(btText(bt, n)),
		Doc:       takeDoc(fe, line1(n)), Line: line1(n), EndLine: endLine(n),
	})
	if withFields {
		rustFields(bt, n, fe, name)
		mkMembers(fe, name, line1(n))
	}
	cx.Class = name
	cx.Func = ""
	return cx
}

func extractRustImpl(bt *gts.BoundTree, n *gts.Node, fe *fileExtract, cx extractCtx) extractCtx {
	trait := btText(bt, btField(bt, n, "trait"))
	implTy := stripGeneric(btText(bt, btField(bt, n, "type")))
	if implTy == "" {
		implTy = stripGeneric(rustImplTypeFallback(bt, n))
	}
	if trait != "" && implTy != "" {
		fe.Struct = append(fe.Struct, extractedEdge{
			From: implTy, To: lastSeg(stripGeneric(trait)), Kind: "implements", Line: line1(n),
		})
	}
	if implTy != "" {
		cx.Class = implTy
	}
	if body := btField(bt, n, "body"); body != nil {
		for i := 0; i < body.NamedChildCount(); i++ {
			m := body.NamedChild(i)
			if bt.NodeType(m) != "function_item" || cx.Class == "" {
				continue
			}
			mname := btText(bt, btField(bt, m, "name"))
			if mname == "" {
				continue
			}
			q := cx.Class + "." + mname
			rt := rustReturnType(bt, btField(bt, m, "return_type"))
			addSymbol(fe, extractedSymbol{
				Name: q, Short: mname, Kind: "method", Parent: cx.Class,
				Signature: oneLine("fn " + mname + btText(bt, btField(bt, m, "parameters")) + rustRetSuffix(rt)),
				Doc:       takeDoc(fe, line1(m)), Line: line1(m), EndLine: endLine(m), ReturnType: baseType(rt),
			})
			if b := baseType(rt); b != "" {
				fe.RetTypes[q] = b
			}
			fe.Struct = append(fe.Struct, extractedEdge{From: cx.Class, To: q, Kind: "member", Line: line1(m)})
			rustScanBodyForVars(bt, m, fe, q)
		}
	}
	cx.Func = ""
	return cx
}

func extractRustMod(bt *gts.BoundTree, n *gts.Node, fe *fileExtract) {
	name := btText(bt, btField(bt, n, "name"))
	if name == "" {
		for i := 0; i < n.NamedChildCount(); i++ {
			if c := n.NamedChild(i); bt.NodeType(c) == "identifier" {
				name = btText(bt, c)
				break
			}
		}
	}
	if name != "" {
		addSymbol(fe, extractedSymbol{
			Name: name, Short: name, Kind: "type",
			Signature: oneLine(btText(bt, n)), Line: line1(n), EndLine: endLine(n),
		})
	}
}

func extractRustCall(bt *gts.BoundTree, n *gts.Node, fe *fileExtract) {
	fn := btField(bt, n, "function")
	name, recv := rustCallee(bt, fn)
	if name == "" {
		return
	}
	fe.Calls = append(fe.Calls, extractedCall{
		Name: name, Qualified: rustQualified(bt, fn, name), Receiver: recv, Line: line1(n),
	})
}

func extractRustMacro(bt *gts.BoundTree, n *gts.Node, fe *fileExtract, cx extractCtx) {
	mac := btText(bt, btField(bt, n, "macro"))
	if mac == "" && n.NamedChildCount() > 0 {
		mac = btText(bt, n.NamedChild(0))
	}
	mac = strings.TrimSuffix(mac, "!")
	if mac != "" && cx.Func != "" {
		fe.Refs = append(fe.Refs, extractedRef{From: cx.Func, To: mac, Line: line1(n)})
	}
}

func extractRustLetVar(bt *gts.BoundTree, n *gts.Node, fe *fileExtract, qname string) {
	if qname == "" {
		return
	}
	pat := btText(bt, btField(bt, n, "pattern"))
	val := btField(bt, n, "value")
	if pat == "" || val == nil {
		return
	}
	if ty := rustExprType(bt, val); ty != "" {
		setTSVarType(fe, qname, strings.TrimSpace(pat), ty)
	}
}

func rustRetSuffix(rt string) string {
	if rt == "" {
		return ""
	}
	return " -> " + rt
}

func rustReturnType(bt *gts.BoundTree, rt *gts.Node) string {
	if rt == nil {
		return ""
	}
	return btText(bt, rt)
}

func rustCallee(bt *gts.BoundTree, fn *gts.Node) (name, recv string) {
	if fn == nil {
		return "", ""
	}
	switch bt.NodeType(fn) {
	case "identifier":
		return btText(bt, fn), ""
	case "field_expression":
		return btText(bt, btField(bt, fn, "field")), btText(bt, btField(bt, fn, "value"))
	case "scoped_identifier":
		return lastSeg(strings.ReplaceAll(btText(bt, fn), " ", "")), ""
	default:
		full := btText(bt, fn)
		if full != "" && !strings.ContainsAny(full, "(){} ") {
			return lastSeg(full), ""
		}
	}
	return "", ""
}

func rustQualified(bt *gts.BoundTree, fn *gts.Node, name string) string {
	if fn == nil {
		return name
	}
	switch bt.NodeType(fn) {
	case "scoped_identifier":
		if full := btText(bt, fn); full != "" {
			return full
		}
	case "field_expression":
		if full := btText(bt, fn); full != "" && len(full) < 200 {
			return full
		}
	}
	return name
}
