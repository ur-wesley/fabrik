package graph

import (
	"strings"
)

// resolve_tail.go: receiver-type helpers for resolve_calls.go
// (field tracking + cheap return-type tracking, spec 2.3).

// receiverType resolves the call receiver to a type short name via
// VarTypes (constructor/factory bindings) + RetTypes (factory return types).
func receiverType(rel, callerQ string, c extractedCall, fe fileExtract, idx *resolveIndex) string {
	recv := strings.TrimSpace(c.Receiver)
	if recv == "" || callerQ == "" {
		return recvTypeFromQualified(c.Qualified)
	}
	// this/self -> caller type.
	if recv == "this" || recv == "self" {
		return callerType(callerQ, idx)
	}
	if ty, ok := varBoundType(fe, callerQ, recv, idx); ok {
		return ty
	}
	// recv names a known type directly (Class.method, Type::assoc).
	if _, ok := idx.typeNames[recv]; ok {
		return recv
	}
	if seg := lastSeg(recv); isTypeName(idx, seg) {
		return seg
	}
	// Capitalized receiver in static position -> type.
	if seg := lastSeg(recv); isCapitalized(seg) {
		return seg
	}
	return ""
}

func isTypeName(idx *resolveIndex, seg string) bool {
	_, ok := idx.typeNames[seg]
	return ok
}

func varBoundType(
	fe fileExtract, callerQ, recv string, idx *resolveIndex,
) (string, bool) {
	m := fe.VarTypes[callerQ]
	if m == nil {
		return "", false
	}
	ty, ok := m[recv]
	if !ok {
		return "", false
	}
	return resolveVarType(ty, fe, idx)
}

func resolveVarType(ty string, fe fileExtract, idx *resolveIndex) (string, bool) {
	if strings.HasPrefix(ty, "call:") {
		return resolveCallRetType(strings.TrimPrefix(ty, "call:"), fe, idx)
	}
	if strings.HasPrefix(ty, "alias:") {
		return "", true
	}
	return ty, true
}

func resolveCallRetType(name string, fe fileExtract, idx *resolveIndex) (string, bool) {
	if rt, ok := fe.RetTypes[name]; ok {
		return rt, true
	}
	if rt, ok := idx.retTypes[name]; ok {
		return rt, true
	}
	return "", true
}

func recvTypeFromQualified(q string) string {
	if strings.Contains(q, "::") {
		parts := strings.Split(q, "::")
		if len(parts) >= 2 {
			if b := baseType(parts[len(parts)-2]); b != "" {
				return b
			}
		}
	}
	if strings.Contains(q, ".") {
		head := q[:strings.LastIndex(q, ".")]
		if !strings.ContainsAny(head, "() ") {
			if seg := lastSeg(head); isCapitalized(seg) {
				return seg
			}
		}
	}
	return ""
}

func callerType(callerQ string, idx *resolveIndex) string {
	_ = idx
	if i := strings.LastIndex(callerQ, "."); i >= 0 {
		return callerQ[:i]
	}
	return ""
}
