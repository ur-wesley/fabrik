package mcpserver

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/mcpsession"
)

// SessionConfig is the per-session configuration of one MCP session. It lives
// in the leaf package internal/mcpsession so the shared daemon and the code that
// registers sessions on it can speak the type without importing this package.
type SessionConfig = mcpsession.SessionConfig

// sessionConfigKey is the unexported context key holding a SessionConfig.
type sessionConfigKey struct{}

// WithSessionConfig returns a ctx carrying cfg. Every handler called with it
// resolves repository paths and FABRIK_* policy from cfg instead of the
// process globals.
func WithSessionConfig(ctx context.Context, cfg SessionConfig) context.Context {
	return context.WithValue(ctx, sessionConfigKey{}, cfg)
}

// SessionConfigFromContext returns the SessionConfig carried by ctx.
func SessionConfigFromContext(ctx context.Context) (SessionConfig, bool) {
	if ctx == nil {
		return SessionConfig{}, false
	}
	cfg, ok := ctx.Value(sessionConfigKey{}).(SessionConfig)
	return cfg, ok
}

// sessionCwd resolves the session working directory: an explicit Cwd, then the
// session RepoPath, then the process working directory. Bound paths are
// validated against control characters and traversal segments.
func sessionCwd(ctx context.Context) (string, error) {
	if cfg, ok := SessionConfigFromContext(ctx); ok {
		if cwd := strings.TrimSpace(cfg.Cwd); cwd != "" {
			if err := validateSessionPath(cwd); err != nil {
				return "", err
			}
			return cwd, nil
		}
		if repo := strings.TrimSpace(cfg.RepoPath); repo != "" {
			if err := validateSessionPath(repo); err != nil {
				return "", err
			}
			return repo, nil
		}
	}
	return os.Getwd()
}

func validateSessionPath(path string) error {
	for _, r := range path {
		if r == 0 || r < 0x20 || r == 0x7f {
			return fmt.Errorf("fabrik: session path contains control characters")
		}
	}
	for _, seg := range strings.FieldsFunc(path, func(r rune) bool {
		return r == '/' || r == '\\'
	}) {
		if seg == ".." {
			return fmt.Errorf("fabrik: session path contains a traversal segment")
		}
	}
	return nil
}

// sessionConfigOrEnv returns the session config from ctx, or the process
// environment as a standalone fallback.
func sessionConfigOrEnv(ctx context.Context) SessionConfig {
	if cfg, ok := SessionConfigFromContext(ctx); ok {
		return cfg
	}
	return SessionConfigFromEnv()
}

// SessionConfigFromEnv builds a SessionConfig from os.Getwd and the FABRIK_*
// environment. It is what NewServer() uses, so a standalone stdio server keeps
// behaving exactly like the process-global reads it replaces.
func SessionConfigFromEnv() SessionConfig {
	return mcpsession.SessionConfigFromEnv()
}

// ParseToolsSpec parses a FABRIK_MCP_TOOLS style spec: empty means the default
// tool set, "all" means every known tool, otherwise a comma-separated list
// filtered against the known tool table.
func ParseToolsSpec(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return append([]string(nil), defaultTools...)
	}
	if strings.EqualFold(raw, "all") {
		return allTools()
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		name := strings.TrimSpace(part)
		if name == "" {
			continue
		}
		if knownTools[name] {
			out = append(out, name)
		}
	}
	return out
}

// enabledToolNamesForConfig resolves the tool names a server registers for cfg:
// an explicit Tools slice, then a RawTools spec, then the process environment.
func enabledToolNamesForConfig(cfg SessionConfig) []string {
	if len(cfg.Tools) > 0 {
		return append([]string(nil), cfg.Tools...)
	}
	if strings.TrimSpace(cfg.RawTools) != "" {
		return ParseToolsSpec(cfg.RawTools)
	}
	return EnabledToolNames()
}
