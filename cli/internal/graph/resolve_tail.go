package graph

import (
	"sort"
	"strings"
)

// resolve_tail.go: receiver-type helpers for resolve_calls.go
// (field tracking + cheap return-type tracking, spec 2.3).

// receiverType resolves the call receiver to a type short name via
// VarTypes (constructor/factory bindings) + RetTypes (factory return types).
func receiverType(rel, callerQ string, c extractedCall, fe fileExtract, idx *resolveIndex) string {
	recv := strings.TrimSpace(c.Receiver)
	if recv == "" || callerQ == "" {
		if b := recvTypeFromQualified(c.Qualified); b != "" {
			return b
		}
		if b := recvTypeFromQualified(c.Qualified); b == "" && c.Qualified != "" {
			_ = b
		}
		return ""
	}
	// this/self -> caller type.
	if recv == "this" || recv == "self" {
		return callerType(callerQ, idx)
	}
	// local var binding.
	if m := fe.VarTypes[callerQ]; m != nil {
		if ty, ok := m[recv]; ok {
			if strings.HasPrefix(ty, "call:") {
				if rt, ok := fe.RetTypes[strings.TrimPrefix(ty, "call:")]; ok {
					return rt
				}
				if rt, ok := idx.retTypes[strings.TrimPrefix(ty, "call:")]; ok {
					return rt
				}
				return ""
			}
			if strings.HasPrefix(ty, "alias:") {
				return ""
			}
			return ty
		}
	}
	// recv names a known type directly (Class.method, Type::assoc).
	if _, ok := idx.typeNames[recv]; ok {
		return recv
	}
	if _, ok := idx.typeNames[lastSeg(recv)]; ok {
		return lastSeg(recv)
	}
	// Capitalized receiver in static position -> type.
	if isCapitalized(lastSeg(recv)) {
		return lastSeg(recv)
	}
	return ""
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

// sortedDedup sorts + dedups id lists (deterministic output, spec 2.4).
func sortedDedup(ids []string) []string {
	seen := map[string]bool{}
	out := ids[:0]
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}
