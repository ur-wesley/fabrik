package scheduler

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/ur-wesley/fabrik/cli/internal/flowcatalog"
)

// FlattenVars recursively flattens JSON values in vars into dot-delimited string pairs.
func FlattenVars(vars map[string]json.RawMessage) map[string]string {
	out := make(map[string]string, len(vars)*2)
	for key, raw := range vars {
		if len(raw) == 0 {
			continue
		}
		var val any
		if err := json.Unmarshal(raw, &val); err != nil {
			out[key] = string(raw)
			continue
		}
		flattenValue(key, val, out)
	}
	return out
}

func flattenValue(prefix string, val any, out map[string]string) {
	if val == nil {
		return
	}
	switch v := val.(type) {
	case string:
		out[prefix] = v
	case bool:
		out[prefix] = strconv.FormatBool(v)
	case float64:
		if v == float64(int64(v)) {
			out[prefix] = strconv.FormatInt(int64(v), 10)
		} else {
			out[prefix] = strconv.FormatFloat(v, 'f', -1, 64)
		}
	case map[string]any:
		for k, child := range v {
			nextKey := k
			if prefix != "" {
				nextKey = prefix + "." + k
			}
			flattenValue(nextKey, child, out)
		}
	case []any:
		parts := make([]string, 0, len(v))
		for idx, item := range v {
			itemKey := fmt.Sprintf("%s.%d", prefix, idx)
			flattenValue(itemKey, item, out)
			if s, ok := item.(string); ok {
				parts = append(parts, s)
			} else if item != nil {
				parts = append(parts, fmt.Sprint(item))
			}
		}
		out[prefix] = strings.Join(parts, ",")
	default:
		out[prefix] = fmt.Sprint(v)
	}
}

// EvaluateIf evaluates a GitHub-Actions-style `if` condition against run vars and failure state.
func EvaluateIf(expr string, vars map[string]json.RawMessage, hasFailed bool) (bool, error) {
	clean := stripExprWrapper(strings.TrimSpace(expr))
	if clean == "" {
		return !hasFailed, nil
	}
	tokens, err := tokenizeExpr(clean)
	if err != nil {
		return false, err
	}
	p := &exprParser{
		tokens:    tokens,
		flat:      FlattenVars(vars),
		hasFailed: hasFailed,
	}
	val, err := p.parseOr()
	if err != nil {
		return false, err
	}
	if p.pos < len(p.tokens) {
		return false, fmt.Errorf("unexpected token %q in condition", p.tokens[p.pos].lit)
	}
	return isTruthy(val), nil
}

func stripExprWrapper(s string) string {
	for _, prefix := range []string{"${{", "{{"} {
		if strings.HasPrefix(s, prefix) && strings.HasSuffix(s, "}}") {
			return strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(s, prefix), "}}"))
		}
	}
	return s
}

type exprTokenKind int

const (
	tokEOF exprTokenKind = iota
	tokIdent
	tokString
	tokLParen
	tokRParen
	tokComma
	tokBang
	tokAnd
	tokOr
	tokEq
	tokNeq
)

type exprToken struct {
	lit  string
	kind exprTokenKind
}

func tokenizeExpr(s string) ([]exprToken, error) {
	var out []exprToken
	for i := 0; i < len(s); {
		ch := s[i]
		if unicode.IsSpace(rune(ch)) {
			i++
			continue
		}
		switch ch {
		case '(':
			out = append(out, exprToken{kind: tokLParen, lit: "("})
			i++
		case ')':
			out = append(out, exprToken{kind: tokRParen, lit: ")"})
			i++
		case ',':
			out = append(out, exprToken{kind: tokComma, lit: ","})
			i++
		case '&', '|', '=', '!':
			tok, next, err := scanOperator(s, i)
			if err != nil {
				return nil, err
			}
			out = append(out, tok)
			i = next
		case '\'', '"':
			tok, next, err := scanStringLiteral(s, i)
			if err != nil {
				return nil, err
			}
			out = append(out, tok)
			i = next
		default:
			tok, next, err := scanBareIdent(s, i)
			if err != nil {
				return nil, err
			}
			out = append(out, tok)
			i = next
		}
	}
	return out, nil
}

// scanOperator tokenizes a two-character operator or a lone '!' at position i.
func scanOperator(s string, i int) (exprToken, int, error) {
	if i+1 < len(s) {
		switch s[i : i+2] {
		case "&&":
			return exprToken{kind: tokAnd, lit: "&&"}, i + 2, nil
		case "||":
			return exprToken{kind: tokOr, lit: "||"}, i + 2, nil
		case "==":
			return exprToken{kind: tokEq, lit: "=="}, i + 2, nil
		case "!=":
			return exprToken{kind: tokNeq, lit: "!="}, i + 2, nil
		}
	}
	if s[i] == '!' {
		return exprToken{kind: tokBang, lit: "!"}, i + 1, nil
	}
	return exprToken{}, 0, fmt.Errorf("unexpected character %q in condition", s[i])
}

// scanStringLiteral reads a single- or double-quoted string literal starting at start.
func scanStringLiteral(s string, start int) (exprToken, int, error) {
	quote := s[start]
	i := start + 1
	var buf strings.Builder
	for i < len(s) {
		if s[i] == '\\' && i+1 < len(s) {
			buf.WriteByte(s[i+1])
			i += 2
			continue
		}
		if s[i] == quote {
			return exprToken{kind: tokString, lit: buf.String()}, i + 1, nil
		}
		buf.WriteByte(s[i])
		i++
	}
	return exprToken{}, 0, fmt.Errorf("unterminated string literal in condition")
}

// scanBareIdent reads a bare identifier starting at start until a delimiter.
func scanBareIdent(s string, start int) (exprToken, int, error) {
	i := start
	for i < len(s) {
		if unicode.IsSpace(rune(s[i])) || strings.ContainsRune("(),!=&|", rune(s[i])) {
			break
		}
		i++
	}
	if i == start {
		return exprToken{}, 0, fmt.Errorf("unexpected character %q in condition", s[i])
	}
	return exprToken{kind: tokIdent, lit: s[start:i]}, i, nil
}

type exprParser struct {
	flat      map[string]string
	tokens    []exprToken
	pos       int
	hasFailed bool
}

func (p *exprParser) peek() exprToken {
	if p.pos >= len(p.tokens) {
		return exprToken{kind: tokEOF}
	}
	return p.tokens[p.pos]
}

func (p *exprParser) next() exprToken {
	tok := p.peek()
	if p.pos < len(p.tokens) {
		p.pos++
	}
	return tok
}

func (p *exprParser) parseOr() (any, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tokOr {
		p.next()
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = isTruthy(left) || isTruthy(right)
	}
	return left, nil
}

func (p *exprParser) parseAnd() (any, error) {
	left, err := p.parseEq()
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tokAnd {
		p.next()
		right, err := p.parseEq()
		if err != nil {
			return nil, err
		}
		left = isTruthy(left) && isTruthy(right)
	}
	return left, nil
}

func (p *exprParser) parseEq() (any, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for {
		kind := p.peek().kind
		if kind != tokEq && kind != tokNeq {
			break
		}
		p.next()
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		eq := exprEqual(left, right)
		if kind == tokNeq {
			eq = !eq
		}
		left = eq
	}
	return left, nil
}

func (p *exprParser) parseUnary() (any, error) {
	if p.peek().kind == tokBang {
		p.next()
		v, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return !isTruthy(v), nil
	}
	return p.parsePrimary()
}

func (p *exprParser) parsePrimary() (any, error) {
	tok := p.next()
	switch tok.kind {
	case tokLParen:
		v, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		if p.next().kind != tokRParen {
			return nil, fmt.Errorf("missing ')' in condition")
		}
		return v, nil
	case tokString:
		return tok.lit, nil
	case tokIdent:
		if p.peek().kind == tokLParen {
			return p.parseCall(tok.lit)
		}
		return p.resolveIdent(tok.lit), nil
	case tokEOF, tokRParen, tokComma, tokBang, tokAnd, tokOr, tokEq, tokNeq:
		return nil, fmt.Errorf("unexpected token %q in condition", tok.lit)
	default:
		return nil, fmt.Errorf("unexpected token %q in condition", tok.lit)
	}
}

func (p *exprParser) parseCall(name string) (any, error) {
	p.next() // consume '('
	var args []any
	if p.peek().kind != tokRParen {
		for {
			arg, err := p.parseOr()
			if err != nil {
				return nil, err
			}
			args = append(args, arg)
			if p.peek().kind != tokComma {
				break
			}
			p.next()
		}
	}
	if p.next().kind != tokRParen {
		return nil, fmt.Errorf("missing ')' after %s(", name)
	}
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "always":
		return true, nil
	case "success":
		return !p.hasFailed, nil
	case "failure":
		return p.hasFailed, nil
	case "contains":
		if len(args) != 2 {
			return false, fmt.Errorf("contains() expects 2 arguments")
		}
		return strings.Contains(strings.ToLower(exprString(args[0])), strings.ToLower(exprString(args[1]))), nil
	case "startswith":
		if len(args) != 2 {
			return false, fmt.Errorf("startsWith() expects 2 arguments")
		}
		return strings.HasPrefix(strings.ToLower(exprString(args[0])), strings.ToLower(exprString(args[1]))), nil
	default:
		return nil, fmt.Errorf("unsupported function %q in condition", name)
	}
}

func (p *exprParser) resolveIdent(lit string) any {
	switch strings.ToLower(lit) {
	case "true":
		return true
	case "false":
		return false
	}
	if _, err := strconv.ParseFloat(lit, 64); err == nil {
		return lit
	}
	if v, ok := p.flat[lit]; ok {
		return v
	}
	return ""
}

func isTruthy(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		clean := strings.TrimSpace(x)
		return clean != "" && !strings.EqualFold(clean, "false") && clean != "0"
	default:
		return v != nil
	}
}

func exprString(v any) string {
	switch x := v.(type) {
	case bool:
		return strconv.FormatBool(x)
	case string:
		return x
	default:
		return fmt.Sprint(x)
	}
}

func exprEqual(a, b any) bool {
	return strings.EqualFold(exprString(a), exprString(b))
}

func copyVarsMap(src map[string]json.RawMessage) map[string]json.RawMessage {
	out := make(map[string]json.RawMessage, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func shouldRunSkippedBranch(node flowcatalog.PresetNode, vars map[string]json.RawMessage, hasFailed bool) bool {
	if strings.TrimSpace(node.If) == "" {
		return false
	}
	ok, err := EvaluateIf(node.If, copyVarsMap(vars), hasFailed)
	return err == nil && ok
}

func triggerNodeMatchesRun(node flowcatalog.PresetNode, opts WorkflowRunOptions) bool {
	if strings.TrimSpace(opts.TriggerNodeID) != "" {
		return node.ID == strings.TrimSpace(opts.TriggerNodeID)
	}
	want := strings.TrimSpace(opts.TriggerKind)
	if want == "" {
		return true
	}
	got := strings.TrimSpace(node.Kind)
	if got == want {
		return true
	}
	if (got == "trigger.git_hook" && want == "trigger.git_diff") ||
		(got == "trigger.git_diff" && want == "trigger.git_hook") {
		return true
	}
	if got == "trigger.fabrik_event" && (want == "trigger.issue_ready" || want == "trigger.canvas_thought") {
		return true
	}
	if (got == "trigger.issue_ready" || got == "trigger.canvas_thought") && want == "trigger.fabrik_event" {
		return true
	}
	return false
}

func collectWorkflowInputs(def WorkflowDefinition, provided map[string]any) map[string]any {
	out := map[string]any{}
	for _, n := range def.Nodes {
		if n.Kind != "trigger.manual" || n.Config == nil {
			continue
		}
		rawInputs, ok := n.Config["inputs"].([]any)
		if !ok {
			continue
		}
		for _, entry := range rawInputs {
			m, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			name, nameOK := m["name"].(string)
			if !nameOK {
				continue
			}
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			if val, exists := m["default"]; exists && val != nil {
				out[name] = val
			}
		}
	}
	for k, v := range provided {
		out[k] = v
	}
	return out
}

func mergedNodeEnv(node flowcatalog.PresetNode, opts WorkflowRunOptions, flat map[string]string) map[string]string {
	out := map[string]string{
		"FABRIK_FLOW_RUN_ID": opts.RunID,
		"FABRIK_FLOW_DEPTH":  strconv.Itoa(opts.Depth + 1),
	}
	for k, v := range flat {
		if strings.HasPrefix(k, "env.") {
			out[strings.TrimPrefix(k, "env.")] = v
		}
	}
	for k, v := range node.Env {
		out[k] = interpolateBasic(v, flat)
	}
	return out
}

func interpolateBasic(s string, flat map[string]string) string {
	for k, v := range flat {
		s = strings.ReplaceAll(s, "${{"+k+"}}", v)
		s = strings.ReplaceAll(s, "${{ "+k+" }}", v)
		s = strings.ReplaceAll(s, "{{"+k+"}}", v)
		s = strings.ReplaceAll(s, "{{ "+k+" }}", v)
	}
	return s
}

func resolveNodeWorkDir(repoPath, workingDir string) (string, error) {
	base := strings.TrimSpace(repoPath)
	wd := strings.TrimSpace(workingDir)
	if wd == "" {
		return base, nil
	}
	if filepath.IsAbs(wd) {
		return filepath.Clean(wd), nil
	}
	if base == "" {
		return filepath.Clean(wd), nil
	}
	absBase, err := filepath.Abs(base)
	if err != nil {
		return "", err
	}
	joined := filepath.Clean(filepath.Join(absBase, wd))
	rel, err := filepath.Rel(absBase, joined)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("fabrik: working_directory %q escapes repo root", wd)
	}
	return joined, nil
}
