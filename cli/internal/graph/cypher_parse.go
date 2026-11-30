package graph

import (
	"fmt"
	"strings"
)

type cypherNodePat struct {
	variable string
	kind     string
	name     string
	id       string
	any      bool
}

type cypherParsed struct {
	edge  string
	where string
	a     cypherNodePat
	b     cypherNodePat
	ret   []string
	limit int
	hasB  bool
}

//nolint:gochecknoglobals // lookup table, intentionally package-level.
var cypherWriteKw = []string{
	"CREATE", "SET", "DELETE", "MERGE", "REMOVE",
	"DETACH", "UNWIND", "CALL", "FOREACH", "LOAD",
}

//nolint:gochecknoglobals // lookup table, intentionally package-level.
var cypherEdgeKinds = map[string]bool{
	"calls": true, "references": true, "member": true, "contains": true,
	"imports": true, "inherits": true, "implements": true,
}

func parseCypherLite(query string, limit int) (cypherParsed, error) {
	var p cypherParsed
	upper := strings.ToUpper(query)
	if strings.Contains(query, ";") {
		return p, fmt.Errorf("fabrik: unsupported cypher subset: semicolons rejected")
	}
	for _, kw := range cypherWriteKw {
		if hasCypherWord(upper, kw) {
			return p, fmt.Errorf("fabrik: unsupported cypher subset: write clause %s", kw)
		}
	}
	m, err := consumeWord(strings.TrimSpace(query), "MATCH")
	if err != nil {
		return p, fmt.Errorf("fabrik: unsupported cypher subset: query must start with MATCH")
	}
	nodeSrc, rem, err := balancedParen(strings.TrimSpace(m))
	if err != nil {
		return p, fmt.Errorf("fabrik: unsupported cypher subset: bad node pattern (%w)", err)
	}
	if p.a, err = parseCypherNode(nodeSrc); err != nil {
		return p, err
	}
	rest := strings.TrimSpace(rem)
	if strings.HasPrefix(rest, "-[") {
		if rest, err = parseCypherEdge(&p, rest); err != nil {
			return p, err
		}
	}
	return parseCypherTail(p, rest, limit)
}

func parseCypherEdge(p *cypherParsed, rest string) (string, error) {
	end := strings.Index(rest, "]->")
	if end < 0 {
		return "", fmt.Errorf("fabrik: unsupported cypher subset: bad edge pattern (want -[e:kind]->)")
	}
	edgeSrc := rest[2:end]
	ek := edgeSrc
	if i := strings.Index(edgeSrc, ":"); i >= 0 {
		ek = edgeSrc[i+1:]
	}
	ek = strings.TrimSpace(ek)
	switch {
	case ek == "" || ek == "*":
		p.edge = "*"
	case cypherEdgeKinds[strings.ToLower(ek)]:
		p.edge = strings.ToLower(ek)
	default:
		return "", fmt.Errorf("fabrik: unsupported cypher subset: edge kind %q", ek)
	}
	rest = strings.TrimSpace(rest[end+3:])
	if !strings.HasPrefix(rest, "(") {
		return "", fmt.Errorf("fabrik: unsupported cypher subset: edge must target (b)")
	}
	nodeSrc2, rem2, err := balancedParen(rest)
	if err != nil {
		return "", fmt.Errorf("fabrik: unsupported cypher subset: bad node pattern (%w)", err)
	}
	b, err := parseCypherNode(nodeSrc2)
	if err != nil {
		return "", err
	}
	p.b = b
	p.hasB = true
	return strings.TrimSpace(rem2), nil
}

func parseCypherTail(p cypherParsed, rest string, limit int) (cypherParsed, error) {
	up := strings.ToUpper(rest)
	if strings.HasPrefix(up, "WHERE ") {
		ri := strings.Index(up, "RETURN")
		if ri < 0 {
			return p, fmt.Errorf("fabrik: unsupported cypher subset: WHERE without RETURN")
		}
		p.where = strings.TrimSpace(rest[len("WHERE"):ri])
		rest = strings.TrimSpace(rest[ri:])
		up = strings.ToUpper(rest)
	}
	if !strings.HasPrefix(up, "RETURN ") {
		return p, fmt.Errorf("fabrik: unsupported cypher subset: missing RETURN clause")
	}
	rest = strings.TrimSpace(rest[len("RETURN "):])
	li := strings.Index(strings.ToUpper(rest), "LIMIT")
	if li < 0 {
		return p, fmt.Errorf("fabrik: unsupported cypher subset: LIMIT is mandatory")
	}
	for _, part := range strings.Split(strings.TrimSpace(rest[:li]), ",") {
		v := strings.TrimSpace(part)
		if v == "" {
			continue
		}
		if strings.ContainsAny(v, " (){}[]") {
			return p, fmt.Errorf("fabrik: unsupported cypher subset: bad RETURN item %q", v)
		}
		p.ret = append(p.ret, v)
	}
	if len(p.ret) == 0 {
		return p, fmt.Errorf("fabrik: unsupported cypher subset: empty RETURN")
	}
	limSrc := strings.TrimSpace(rest[li+len("LIMIT"):])
	var n int
	if _, err := fmt.Sscanf(limSrc, "%d", &n); err != nil || n <= 0 {
		return p, fmt.Errorf("fabrik: unsupported cypher subset: bad LIMIT %q", limSrc)
	}
	if n > 200 {
		n = 200
	}
	p.limit = n
	if limit > 0 && limit < p.limit {
		p.limit = limit
	}
	return p, nil
}

func parseCypherNode(src string) (cypherNodePat, error) {
	var n cypherNodePat
	s := strings.TrimSpace(src)
	if !strings.HasPrefix(s, "(") || !strings.HasSuffix(s, ")") {
		return n, fmt.Errorf("fabrik: unsupported cypher subset: bad node pattern %q", src)
	}
	inner := strings.TrimSpace(s[1 : len(s)-1])
	if inner == "" {
		return n, fmt.Errorf("fabrik: unsupported cypher subset: empty node pattern")
	}
	props := ""
	if i := strings.Index(inner, "{"); i >= 0 {
		j := strings.LastIndex(inner, "}")
		if j < 0 {
			return n, fmt.Errorf("fabrik: unsupported cypher subset: bad props in %q", src)
		}
		props = strings.TrimSpace(inner[i+1 : j])
		inner = strings.TrimSpace(inner[:i])
	}
	if i := strings.Index(inner, ":"); i >= 0 {
		n.variable = strings.TrimSpace(inner[:i])
		n.kind = strings.TrimSpace(inner[i+1:])
	} else {
		n.variable = strings.TrimSpace(inner)
	}
	if n.variable == "" {
		return n, fmt.Errorf("fabrik: unsupported cypher subset: node needs a variable")
	}
	n.any = n.kind == ""
	if props == "" {
		return n, nil
	}
	for _, kv := range splitProps(props) {
		parts := strings.SplitN(kv, ":", 2)
		if len(parts) != 2 {
			return n, fmt.Errorf("fabrik: unsupported cypher subset: bad prop %q", kv)
		}
		k := strings.TrimSpace(parts[0])
		v := strings.Trim(strings.TrimSpace(parts[1]), `"'`)
		switch strings.ToLower(k) {
		case "name":
			n.name = v
		case "id":
			n.id = v
		default:
			return n, fmt.Errorf("fabrik: unsupported cypher subset: prop %q (only name/id)", k)
		}
	}
	return n, nil
}

func splitProps(s string) []string {
	var out []string
	var inQ byte
	cur := ""
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inQ != 0 {
			cur += string(c)
			if c == inQ {
				inQ = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			inQ = c
			cur += string(c)
			continue
		}
		if c == ',' {
			out = append(out, strings.TrimSpace(cur))
			cur = ""
			continue
		}
		cur += string(c)
	}
	if strings.TrimSpace(cur) != "" {
		out = append(out, strings.TrimSpace(cur))
	}
	return out
}

func balancedParen(s string) (string, string, error) {
	if !strings.HasPrefix(s, "(") {
		return "", "", fmt.Errorf("want (")
	}
	depth := 0
	var inQ byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inQ != 0 {
			if c == inQ {
				inQ = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			inQ = c
			continue
		}
		switch c {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return s[:i+1], s[i+1:], nil
			}
		}
	}
	return "", "", fmt.Errorf("unbalanced parens")
}

func consumeWord(s, word string) (string, error) {
	up := strings.ToUpper(s)
	if !strings.HasPrefix(up, word) {
		return "", fmt.Errorf("want %s", word)
	}
	rest := s[len(word):]
	if rest != "" && isCypherWordChar(rest[0]) {
		return "", fmt.Errorf("want %s", word)
	}
	return rest, nil
}

func hasCypherWord(upper, word string) bool {
	for i := 0; i+len(word) <= len(upper); i++ {
		if upper[i:i+len(word)] != word {
			continue
		}
		before := i > 0 && isCypherWordChar(upper[i-1])
		after := i+len(word) < len(upper) && isCypherWordChar(upper[i+len(word)])
		if !before && !after {
			return true
		}
	}
	return false
}

func isCypherWordChar(c byte) bool {
	return c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
