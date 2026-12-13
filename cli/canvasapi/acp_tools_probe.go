package canvasapi

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/connectors"
)

const (
	mcpProbeTimeout        = 8 * time.Second
	mcpProbeTTL            = 20 * time.Second
	maxConcurrentMCPProbes = 4
)

type mcpProbeResult struct {
	Error      string
	ProbeState string
	Available  bool
}

type mcpProbeCacheEntry struct {
	checkedAt time.Time
	result    mcpProbeResult
}

type mcpProbeFlight struct {
	done chan struct{}
	res  mcpProbeResult
}

//nolint:gochecknoglobals // probe cache is intentionally process-wide and mutex-guarded.
var (
	mcpProbeMu       sync.Mutex
	mcpProbeCache    = map[string]mcpProbeCacheEntry{}
	mcpProbeInflight = map[string]*mcpProbeFlight{}
	mcpHealthProber  = defaultMCPHealthProber
)

func clearMCPProbeCache() {
	mcpProbeMu.Lock()
	defer mcpProbeMu.Unlock()
	mcpProbeCache = map[string]mcpProbeCacheEntry{}
}

func defaultMCPHealthProber(ctx context.Context, srv connectors.DiscoveredServer) error {
	if os.Getenv("FABRIK_CANVAS_FAKE") == "1" {
		if strings.EqualFold(srv.Name, "fabrik") {
			return nil
		}
		return connectors.ValidateServer(srv)
	}
	return connectors.ProbeServer(ctx, srv)
}

// evictMCPProbeCache removes cached MCP probes for serverName (all servers when empty).
func evictMCPProbeCache(serverName string) {
	name := strings.ToLower(strings.TrimSpace(serverName))
	if name == "" {
		clearMCPProbeCache()
		return
	}
	prefix := name + "|"
	mcpProbeMu.Lock()
	defer mcpProbeMu.Unlock()
	for key := range mcpProbeCache {
		if strings.HasPrefix(key, prefix) {
			delete(mcpProbeCache, key)
		}
	}
}

func summarizeMCPError(err error) string {
	if err == nil {
		return ""
	}
	line := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(err.Error(), "\r", " "), "\n", " "))
	for strings.Contains(line, "  ") {
		line = strings.ReplaceAll(line, "  ", " ")
	}
	const maxLen = 140
	runes := []rune(line)
	if len(runes) > maxLen {
		return strings.TrimSpace(string(runes[:maxLen-1])) + "…"
	}
	return line
}

func mcpServerCacheKey(srv connectors.DiscoveredServer) string {
	return strings.Join([]string{
		strings.ToLower(strings.TrimSpace(srv.Name)),
		strings.TrimSpace(srv.Transport),
		strings.TrimSpace(srv.URL),
		strings.Join(srv.Command, "\x00"),
	}, "|")
}

func getCachedMCPProbe(srv connectors.DiscoveredServer) (mcpProbeResult, bool) {
	key := mcpServerCacheKey(srv)
	now := time.Now()
	mcpProbeMu.Lock()
	defer mcpProbeMu.Unlock()
	entry, ok := mcpProbeCache[key]
	if !ok || now.Sub(entry.checkedAt) >= mcpProbeTTL {
		return mcpProbeResult{}, false
	}
	return entry.result, true
}

func hasCachedMCPProbe(srv connectors.DiscoveredServer) bool {
	_, ok := getCachedMCPProbe(srv)
	return ok
}

func probeMCPWithCache(ctx context.Context, srv connectors.DiscoveredServer) mcpProbeResult {
	key := mcpServerCacheKey(srv)
	now := time.Now()
	mcpProbeMu.Lock()
	if entry, ok := mcpProbeCache[key]; ok && now.Sub(entry.checkedAt) < mcpProbeTTL {
		mcpProbeMu.Unlock()
		return entry.result
	}
	if flight, ok := mcpProbeInflight[key]; ok {
		mcpProbeMu.Unlock()
		select {
		case <-flight.done:
			return flight.res
		case <-ctx.Done():
			return mcpProbeResult{
				Available:  false,
				ProbeState: "unavailable",
				Error:      summarizeMCPError(ctx.Err()),
			}
		}
	}
	flight := &mcpProbeFlight{done: make(chan struct{})}
	mcpProbeInflight[key] = flight
	mcpProbeMu.Unlock()

	probeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), mcpProbeTimeout)
	defer cancel()

	var res mcpProbeResult
	if err := mcpHealthProber(probeCtx, srv); err != nil {
		res = mcpProbeResult{
			Available:  false,
			ProbeState: "unavailable",
			Error:      summarizeMCPError(err),
		}
	} else {
		res = mcpProbeResult{Available: true, ProbeState: "ready"}
	}

	mcpProbeMu.Lock()
	mcpProbeCache[key] = mcpProbeCacheEntry{result: res, checkedAt: time.Now()}
	delete(mcpProbeInflight, key)
	flight.res = res
	close(flight.done)
	mcpProbeMu.Unlock()
	return res
}

// isBuiltinFabrikMCPDuplicate reports whether a discovered server duplicates the
// built-in fabrik MCP server (a `fabrik mcp` stdio command or a fabrik-named entry).
func isBuiltinFabrikMCPDuplicate(srv connectors.DiscoveredServer) bool {
	if strings.EqualFold(strings.TrimSpace(srv.Name), "fabrik") ||
		strings.EqualFold(strings.TrimSpace(srv.Name), "fabrik_fabrik") {
		return true
	}
	if strings.TrimSpace(srv.URL) == "" && len(srv.Command) >= 2 {
		base := strings.ToLower(strings.TrimSpace(filepath.Base(srv.Command[0])))
		if (base == "fabrik" || base == "fabrik.exe") &&
			strings.ToLower(strings.TrimSpace(srv.Command[1])) == "mcp" {
			return true
		}
	}
	return false
}

// dedupeDiscoveredForTools deduplicates servers by case-insensitive name while preferring
// an enabled definition over a disabled one (matching connectors.FindServer semantics).
func dedupeDiscoveredForTools(in []connectors.DiscoveredServer) []connectors.DiscoveredServer {
	indexByKey := make(map[string]int, len(in))
	out := make([]connectors.DiscoveredServer, 0, len(in))
	for _, srv := range in {
		if isBuiltinFabrikMCPDuplicate(srv) {
			continue
		}
		name := strings.TrimSpace(srv.Name)
		key := strings.ToLower(name)
		if name == "" {
			continue
		}
		if idx, exists := indexByKey[key]; exists {
			if !out[idx].Enabled && srv.Enabled {
				out[idx] = srv
			}
			continue
		}
		indexByKey[key] = len(out)
		out = append(out, srv)
	}
	return out
}

func probeOneDiscoveredServer(
	ctx context.Context, srv connectors.DiscoveredServer, cfg ChatToolsConfig, forceServerName string,
) mcpProbeResult {
	explicitEnabled := cfg.MCP[srv.Name]
	isForced := forceServerName != "" && strings.EqualFold(srv.Name, forceServerName)

	// Never auto-dial untrusted repo-local configs on chat open unless explicitly trusted/forced.
	if srv.RepoLocal && !explicitEnabled && !isForced && !hasCachedMCPProbe(srv) {
		if verr := connectors.ValidateServer(srv); verr != nil {
			return mcpProbeResult{
				Available:  false,
				ProbeState: "untrusted",
				Error:      summarizeMCPError(verr),
			}
		}
		return mcpProbeResult{
			Available:  false,
			ProbeState: "untrusted",
			Error:      "Repo-local MCP server — click Trust & Connect to verify",
		}
	}

	// Do not spawn disabled servers during passive discovery; validate statically so users can toggle on.
	if !srv.Enabled && !explicitEnabled && !isForced {
		if verr := connectors.ValidateServer(srv); verr != nil {
			return mcpProbeResult{
				Available:  false,
				ProbeState: "unavailable",
				Error:      summarizeMCPError(verr),
			}
		}
		return mcpProbeResult{
			Available:  true,
			ProbeState: "disabled",
		}
	}

	return probeMCPWithCache(ctx, srv)
}

func buildMCPProbeTargets(repoRoot string, discoveredMCP []connectors.DiscoveredServer) []connectors.DiscoveredServer {
	targets := make([]connectors.DiscoveredServer, 0, len(discoveredMCP)+1)
	fabrikBin := canvasacp.ResolveFabrikMCPBin(repoRoot)
	targets = append(targets, connectors.DiscoveredServer{
		Name:      "fabrik",
		Transport: "stdio",
		Source:    "fabrik",
		Command:   []string{fabrikBin, "mcp"},
		Enabled:   true,
	})
	targets = append(targets, discoveredMCP...)
	return targets
}

func probeOneServerFast(srv connectors.DiscoveredServer, cfg ChatToolsConfig) mcpProbeResult {
	if cached, ok := getCachedMCPProbe(srv); ok {
		return cached
	}
	isFabrik := strings.EqualFold(srv.Name, "fabrik")
	if res, handled := probeDisabledStatus(srv, cfg, isFabrik); handled {
		return res
	}
	if isFabrik && os.Getenv("FABRIK_CANVAS_FAKE") == "1" {
		return mcpProbeResult{Available: true, ProbeState: "configured"}
	}
	if verr := connectors.ValidateServer(srv); verr != nil {
		return mcpProbeResult{
			Available:  false,
			ProbeState: "unavailable",
			Error:      summarizeMCPError(verr),
		}
	}
	return mcpProbeResult{Available: true, ProbeState: "configured"}
}

// probeDisabledStatus reports the untrusted/disabled result for a non-Fabrik
// server that is repo-local, disabled, or unconfigured.
func probeDisabledStatus(
	srv connectors.DiscoveredServer,
	cfg ChatToolsConfig,
	isFabrik bool,
) (mcpProbeResult, bool) {
	if isFabrik {
		return mcpProbeResult{}, false
	}
	explicitEnabled := cfg.MCP[srv.Name]
	if srv.RepoLocal && !explicitEnabled {
		return probeRepoLocalUntrusted(srv), true
	}
	if !srv.Enabled && !explicitEnabled {
		return probeDisabledServer(srv), true
	}
	return mcpProbeResult{}, false
}

func probeRepoLocalUntrusted(srv connectors.DiscoveredServer) mcpProbeResult {
	if verr := connectors.ValidateServer(srv); verr != nil {
		return mcpProbeResult{Available: false, ProbeState: "untrusted", Error: summarizeMCPError(verr)}
	}
	return mcpProbeResult{
		Available:  false,
		ProbeState: "untrusted",
		Error:      "Repo-local MCP server — click Trust & Connect to verify",
	}
}

func probeDisabledServer(srv connectors.DiscoveredServer) mcpProbeResult {
	if verr := connectors.ValidateServer(srv); verr != nil {
		return mcpProbeResult{Available: false, ProbeState: "unavailable", Error: summarizeMCPError(verr)}
	}
	return mcpProbeResult{Available: true, ProbeState: "disabled"}
}

// resolveMCPProbesFast resolves MCP availability for the send hot path without
// spawning blocking probe subprocesses when the probe cache is cold.
func resolveMCPProbesFast(
	repoRoot string,
	discoveredMCP []connectors.DiscoveredServer,
	cfg ChatToolsConfig,
) map[string]mcpProbeResult {
	targets := buildMCPProbeTargets(repoRoot, discoveredMCP)
	out := make(map[string]mcpProbeResult, len(targets))
	for _, srv := range targets {
		out[strings.ToLower(strings.TrimSpace(srv.Name))] = probeOneServerFast(srv, cfg)
	}
	return out
}

func probeAllMCPServers(
	ctx context.Context,
	repoRoot string,
	discoveredMCP []connectors.DiscoveredServer,
	cfg ChatToolsConfig,
	forceServerName string,
) map[string]mcpProbeResult {
	targets := buildMCPProbeTargets(repoRoot, discoveredMCP)

	out := make(map[string]mcpProbeResult, len(targets))
	sem := make(chan struct{}, maxConcurrentMCPProbes)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, srv := range targets {
		wg.Add(1)
		go func(target connectors.DiscoveredServer) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				mu.Lock()
				out[strings.ToLower(strings.TrimSpace(target.Name))] = mcpProbeResult{
					Available:  false,
					ProbeState: "unavailable",
					Error:      summarizeMCPError(ctx.Err()),
				}
				mu.Unlock()
				return
			}
			var res mcpProbeResult
			if strings.EqualFold(target.Name, "fabrik") {
				res = probeMCPWithCache(ctx, target)
			} else {
				if forceServerName != "" && !strings.EqualFold(target.Name, forceServerName) {
					res = probeOneServerFast(target, cfg)
				} else {
					res = probeOneDiscoveredServer(ctx, target, cfg, forceServerName)
				}
			}
			mu.Lock()
			out[strings.ToLower(strings.TrimSpace(target.Name))] = res
			mu.Unlock()
		}(srv)
	}
	wg.Wait()
	return out
}
