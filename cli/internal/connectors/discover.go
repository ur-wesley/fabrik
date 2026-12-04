package connectors

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// DiscoverMCP reads MCP server definitions from common machine and repo configs.
// Parse errors in individual files are skipped so valid configs remain usable.
func DiscoverMCP(repoRoot string) ([]DiscoveredServer, error) {
	out, _, err := DiscoverMCPWithWarnings(repoRoot)
	return out, err
}

// DiscoverMCPWithWarnings reads MCP server definitions from common machine and repo configs,
// returning per-file parse warnings instead of aborting discovery on one malformed config.
func DiscoverMCPWithWarnings(repoRoot string) ([]DiscoveredServer, []string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, nil, err
	}
	var out []DiscoveredServer
	var warnings []string
	recordWarn := func(path string, rerr error) {
		if rerr == nil || os.IsNotExist(rerr) {
			return
		}
		warnings = append(warnings, fmt.Sprintf("%s: %v", path, rerr))
	}
	appendCursor := func(path, source string) {
		srv, rerr := readCursorServers(path, source, "")
		if rerr != nil {
			recordWarn(path, rerr)
			return
		}
		out = append(out, srv...)
	}
	appendCursor(filepath.Join(home, ".cursor", "mcp.json"), "cursor")
	appendCursor(filepath.Join(home, ".claude.json"), "claude")
	appendCursor(filepath.Join(home, ".pi", "agent", "mcp.json"), "pi")
	appendCursor(filepath.Join(home, ".gemini", "settings.json"), "gemini")
	appendCursor(filepath.Join(home, ".gemini", "antigravity", "mcp.json"), "antigravity")
	appendCursor(filepath.Join(home, ".gemini", "antigravity", "mcp_config.json"), "antigravity")
	pluginSrvs, pluginWarns := discoverAntigravityPluginServers(home)
	out = append(out, pluginSrvs...)
	warnings = append(warnings, pluginWarns...)

	ocHome := filepath.Join(home, ".config", "opencode", "opencode.json")
	if oc, oerr := readOpenCodeServers(ocHome); oerr != nil {
		recordWarn(ocHome, oerr)
	} else {
		out = append(out, oc...)
	}

	// Discover repo-local MCP configs after global machine configs so an untrusted
	// repository cannot shadow a global server of the same name in FindServer.
	if repoRoot != "" {
		repoStart := len(out)
		appendCursor(filepath.Join(repoRoot, ".cursor", "mcp.json"), "cursor")
		appendCursor(filepath.Join(repoRoot, ".mcp.json"), "claude")
		repoOCPath := filepath.Join(repoRoot, "opencode.json")
		if repoOC, oerr := readOpenCodeServers(repoOCPath); oerr != nil {
			recordWarn(repoOCPath, oerr)
		} else {
			out = append(out, repoOC...)
		}
		for i := repoStart; i < len(out); i++ {
			out[i].RepoLocal = true
		}
	}
	for i := range out {
		expandConfigVars(&out[i], repoRoot)
	}
	return dedupeServers(out), warnings, nil
}

// FindServer looks up a discovered MCP server by name (preferring enabled exact matches).
func FindServer(repoRoot, name string) (DiscoveredServer, error) {
	target := strings.TrimSpace(name)
	if target == "" {
		return DiscoveredServer{}, fmt.Errorf("fabrik: MCP server name is required")
	}
	servers, err := DiscoverMCP(repoRoot)
	if err != nil {
		return DiscoveredServer{}, err
	}
	var fallback *DiscoveredServer
	for _, s := range servers {
		if s.Name == target {
			if s.Enabled {
				return s, nil
			}
			cp := s
			fallback = &cp
		}
	}
	if fallback != nil {
		return *fallback, fmt.Errorf("fabrik: MCP server %q is disabled", target)
	}
	for _, s := range servers {
		if strings.EqualFold(s.Name, target) {
			if s.Enabled {
				return s, nil
			}
			return s, fmt.Errorf("fabrik: MCP server %q is disabled", s.Name)
		}
	}
	return DiscoveredServer{}, fmt.Errorf("fabrik: MCP server %q not found in local configs", target)
}

func discoverAntigravityPluginServers(home string) ([]DiscoveredServer, []string) {
	pluginsRoot := filepath.Join(home, ".gemini", "config", "plugins")
	entries, err := os.ReadDir(pluginsRoot)
	if err != nil {
		return nil, nil
	}
	var out []DiscoveredServer
	var warnings []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pluginName := entry.Name()
		pluginDir := filepath.Join(pluginsRoot, pluginName)
		cfgPath := filepath.Join(pluginDir, "mcp_config.json")
		srvs, err := readCursorServers(cfgPath, "antigravity-plugin", pluginName+"_")
		if err != nil {
			if !os.IsNotExist(err) {
				warnings = append(warnings, fmt.Sprintf("%s: %v", cfgPath, err))
			}
			continue
		}
		pluginData := filepath.Join(home, ".gemini", "config", "plugin-data", pluginName)
		for i := range srvs {
			expandPluginVars(&srvs[i], pluginDir, pluginData)
		}
		out = append(out, srvs...)
	}
	return out, warnings
}

func expandPluginVars(srv *DiscoveredServer, pluginRoot, pluginData string) {
	rep := func(v string) string {
		if !strings.Contains(v, "${PLUGIN_ROOT}") && !strings.Contains(v, "${PLUGIN_DATA}") {
			return v
		}
		v = strings.ReplaceAll(v, "${PLUGIN_ROOT}", pluginRoot)
		v = strings.ReplaceAll(v, "${PLUGIN_DATA}", pluginData)
		return filepath.Clean(v)
	}
	for i := range srv.Command {
		srv.Command[i] = rep(srv.Command[i])
	}
	srv.URL = strings.ReplaceAll(strings.ReplaceAll(srv.URL, "${PLUGIN_ROOT}", pluginRoot), "${PLUGIN_DATA}", pluginData)
	for k, v := range srv.Env {
		srv.Env[k] = rep(v)
	}
	for k, v := range srv.Headers {
		srv.Headers[k] = strings.ReplaceAll(strings.ReplaceAll(v, "${PLUGIN_ROOT}", pluginRoot), "${PLUGIN_DATA}", pluginData)
	}
}

func dedupeServers(in []DiscoveredServer) []DiscoveredServer {
	seen := map[string]bool{}
	var out []DiscoveredServer
	for _, s := range in {
		key := s.Source + ":" + s.Name
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, s)
	}
	return out
}

func readCursorServers(path, source, namePrefix string) ([]DiscoveredServer, error) {
	root, err := readJSONFile(path)
	if err != nil {
		return nil, err
	}
	raw, ok := root["mcpServers"].(map[string]any)
	if !ok {
		return nil, nil
	}
	srvs, err := mapServers(raw, source, "stdio", namePrefix)
	if err != nil {
		return nil, err
	}
	for i := range srvs {
		srvs[i].ConfigPath = path
	}
	return srvs, nil
}

func readOpenCodeServers(path string) ([]DiscoveredServer, error) {
	root, err := readJSONFile(path)
	if err != nil {
		return nil, err
	}
	raw, ok := root["mcp"].(map[string]any)
	if !ok {
		return nil, nil
	}
	srvs, err := mapOpenCodeServers(raw)
	if err != nil {
		return nil, err
	}
	for i := range srvs {
		srvs[i].ConfigPath = path
	}
	return srvs, nil
}

func mapOpenCodeServers(raw map[string]any) ([]DiscoveredServer, error) {
	if raw == nil {
		return nil, nil
	}
	names := make([]string, 0, len(raw))
	for name := range raw {
		names = append(names, name)
	}
	sort.Strings(names)
	var out []DiscoveredServer
	for _, name := range names {
		entry, ok := raw[name].(map[string]any)
		if !ok || entry == nil {
			continue
		}
		ds := DiscoveredServer{Name: name, Source: "opencode", Transport: "stdio", Enabled: true}
		if t, ok := entry["type"].(string); ok && strings.TrimSpace(t) != "" {
			ds.Transport = strings.TrimSpace(t)
		}
		if url, ok := entry["url"].(string); ok && url != "" {
			ds.URL = url
			if ds.Transport == "stdio" {
				ds.Transport = inferURLTransport(url)
			}
		}
		if cmd, ok := entry["command"].([]any); ok {
			for _, c := range cmd {
				ds.Command = append(ds.Command, stringVal(c))
			}
		}
		if env, ok := entry["environment"].(map[string]any); ok {
			ds.Env = stringMap(env)
		} else if env, ok := entry["env"].(map[string]any); ok {
			ds.Env = stringMap(env)
		}
		if headers, ok := entry["headers"].(map[string]any); ok {
			ds.Headers = stringMap(headers)
		}
		if en, ok := entry["enabled"].(bool); ok {
			ds.Enabled = en
		}
		out = append(out, ds)
	}
	return out, nil
}

func mapServers(raw map[string]any, source, defaultTransport, namePrefix string) ([]DiscoveredServer, error) {
	if raw == nil {
		return nil, nil
	}
	names := make([]string, 0, len(raw))
	for name := range raw {
		names = append(names, name)
	}
	sort.Strings(names)
	var out []DiscoveredServer
	for _, name := range names {
		entry, ok := raw[name].(map[string]any)
		if !ok || entry == nil {
			continue
		}
		ds := DiscoveredServer{
			Name:      namePrefix + name,
			Source:    source,
			Transport: defaultTransport,
			Enabled:   true,
		}
		if t, ok := entry["type"].(string); ok && strings.TrimSpace(t) != "" {
			ds.Transport = strings.TrimSpace(t)
		}
		if url := firstNonEmptyString(entry, "url", "serverUrl", "httpUrl"); url != "" {
			ds.URL = url
			if ds.Transport == "stdio" {
				ds.Transport = inferURLTransport(url)
			}
		}
		if cmd, ok := entry["command"].(string); ok && cmd != "" {
			ds.Command = []string{cmd}
			if args, ok := entry["args"].([]any); ok {
				for _, a := range args {
					ds.Command = append(ds.Command, stringVal(a))
				}
			}
		}
		if env, ok := entry["env"].(map[string]any); ok {
			ds.Env = stringMap(env)
		}
		if headers, ok := entry["headers"].(map[string]any); ok {
			ds.Headers = stringMap(headers)
		}
		if dis, ok := entry["disabled"].(bool); ok {
			ds.Enabled = !dis
		} else if en, ok := entry["enabled"].(bool); ok {
			ds.Enabled = en
		}
		out = append(out, ds)
	}
	return out, nil
}

func inferURLTransport(rawURL string) string {
	lower := strings.ToLower(strings.TrimSpace(rawURL))
	if strings.HasSuffix(lower, "/sse") || strings.Contains(lower, "/sse?") {
		return "sse"
	}
	return "http"
}

func firstNonEmptyString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func stringMap(raw map[string]any) map[string]string {
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		out[k] = stringVal(v)
	}
	return out
}

func readJSONFile(path string) (map[string]any, error) {
	// #nosec G304 -- path is a known MCP config location from DiscoverMCP, not user input.
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cleaned := stripJSONC(b)
	if len(strings.TrimSpace(string(cleaned))) == 0 {
		return map[string]any{}, nil
	}
	var root map[string]any
	if err := json.Unmarshal(cleaned, &root); err != nil {
		return nil, err
	}
	return root, nil
}

func stringVal(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}

// FabrikRepoRoot resolves repo from cwd when empty.
func FabrikRepoRoot(start string) string {
	return FabrikRepoRootContext(context.Background(), start)
}

// FabrikRepoRootContext resolves repo from cwd when empty, bounding git lookups with ctx.
func FabrikRepoRootContext(ctx context.Context, start string) string {
	if root, ok := store.RepoRootContext(ctx, start); ok {
		return root
	}
	return start
}
