package connectors

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var envVarPattern = regexp.MustCompile(`\$\{(?:env:)?([A-Za-z_][A-Za-z0-9_]*)\}`)

// stripJSONC removes // line comments, /* */ block comments, and trailing commas
// outside double-quoted JSON strings so editor configs in JSONC format parse cleanly.
func stripJSONC(raw []byte) []byte {
	out := make([]byte, 0, len(raw))
	inString := false
	escaped := false
	n := len(raw)

	for i := 0; i < n; i++ {
		ch := raw[i]
		if inString {
			out = append(out, ch)
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				inString = false
			}
			continue
		}
		if ch == '"' {
			inString = true
			out = append(out, ch)
			continue
		}
		if ch == '/' && i+1 < n && raw[i+1] == '/' {
			i += 2
			for i < n && raw[i] != '\n' {
				i++
			}
			if i < n && raw[i] == '\n' {
				out = append(out, '\n')
			}
			continue
		}
		if ch == '/' && i+1 < n && raw[i+1] == '*' {
			i += 2
			for i+1 < n && !(raw[i] == '*' && raw[i+1] == '/') {
				if raw[i] == '\n' {
					out = append(out, '\n')
				}
				i++
			}
			if i+1 < n {
				i++
			}
			continue
		}
		if ch == ',' && nextNonSpaceIsClosing(raw, i+1) {
			continue
		}
		out = append(out, ch)
	}
	return out
}

func nextNonSpaceIsClosing(raw []byte, start int) bool {
	for i := start; i < len(raw); i++ {
		switch raw[i] {
		case ' ', '\t', '\r', '\n':
			continue
		case '/', '}':
			if raw[i] == '}' {
				return true
			}
			// Skip comments between comma and closing bracket.
			if i+1 < len(raw) && raw[i+1] == '/' {
				i += 2
				for i < len(raw) && raw[i] != '\n' {
					i++
				}
				continue
			}
			if i+1 < len(raw) && raw[i+1] == '*' {
				i += 2
				for i+1 < len(raw) && !(raw[i] == '*' && raw[i+1] == '/') {
					i++
				}
				i++
				continue
			}
			return false
		case ']':
			return true
		default:
			return false
		}
	}
	return false
}

// expandConfigVars expands ${workspaceFolder}, ${env:VAR}, and ${VAR} placeholders
// when matching environment variables exist, leaving unknown placeholders intact so
// ValidateServer can report unresolved variables explicitly.
func expandConfigVars(srv *DiscoveredServer, repoRoot string) {
	rep := func(v string, cleanPath bool) string {
		if !strings.Contains(v, "${") {
			return v
		}
		out := v
		if repoRoot != "" {
			out = strings.ReplaceAll(out, "${workspaceFolder}", repoRoot)
		}
		out = envVarPattern.ReplaceAllStringFunc(out, func(match string) string {
			sub := envVarPattern.FindStringSubmatch(match)
			if len(sub) < 2 {
				return match
			}
			val, ok := os.LookupEnv(sub[1])
			if !ok {
				return match
			}
			return val
		})
		if cleanPath && !strings.Contains(out, "${") && !strings.Contains(out, "://") {
			return filepath.Clean(out)
		}
		return out
	}

	for i := range srv.Command {
		srv.Command[i] = rep(srv.Command[i], strings.ContainsAny(srv.Command[i], `/\`))
	}
	srv.URL = rep(srv.URL, false)
	for k, v := range srv.Env {
		srv.Env[k] = rep(v, false)
	}
	for k, v := range srv.Headers {
		srv.Headers[k] = rep(v, false)
	}
}
