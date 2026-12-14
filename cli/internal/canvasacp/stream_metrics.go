package canvasacp

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

func parseTimeNumber(raw json.RawMessage) (float64, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return 0, false
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return f, true
	}
	var i int64
	if err := json.Unmarshal(raw, &i); err == nil {
		return float64(i), true
	}
	var str string
	if err := json.Unmarshal(raw, &str); err == nil {
		str = strings.TrimSpace(str)
		if str == "" {
			return 0, false
		}
		var ff float64
		if _, err := fmt.Sscanf(str, "%f", &ff); err == nil {
			return ff, true
		}
	}
	return 0, false
}

// formatDurationSuffix renders " · 142ms" / " · 1.4s" when end > start > 0.
// Times are assumed to share a millisecond unit (OpenCode state.time).
func formatDurationSuffix(start, end float64) string {
	if !(end > start && start > 0) {
		return ""
	}
	diff := end - start
	if diff <= 0 {
		return ""
	}
	if diff < 1000 {
		return fmt.Sprintf(" · %dms", int(diff))
	}
	return fmt.Sprintf(" · %.1fs", diff/1000)
}

func formatCount(n float64) string {
	if n < 0 {
		n = 0
	}
	if n >= 1000 {
		s := fmt.Sprintf("%.1fk", n/1000)
		return strings.Replace(s, ".0k", "k", 1)
	}
	return fmt.Sprintf("%d", int(n))
}

type tokenMetrics struct {
	in         float64
	out        float64
	think      float64
	cacheRead  float64
	cacheWrite float64
	cacheTTLMS int
	costUSD    float64
}

func parseTokenMetrics(raw json.RawMessage) (tokenMetrics, bool) {
	if len(raw) == 0 {
		return tokenMetrics{}, false
	}
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return tokenMetrics{}, false
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return tokenMetrics{}, false
	}
	num := func(keys ...string) float64 {
		for _, k := range keys {
			if rv, ok := m[k]; ok {
				if f, ok := parseTimeNumber(rv); ok {
					return f
				}
			}
		}
		return 0
	}
	tm := tokenMetrics{
		in:      num("input", "inputTokens", "input_tokens", "prompt_tokens", "promptTokens"),
		out:     num("output", "outputTokens", "output_tokens", "completion_tokens", "completionTokens"),
		think:   num("reasoning", "reasoningTokens", "reasoning_tokens", "thinking", "thinking_tokens"),
		costUSD: num("cost", "cost_usd", "costUSD", "total_cost_usd"),
	}
	if cr, ok := m["cache"]; ok {
		parseCacheMetrics(&tm, cr)
	}
	if cr := num("cacheRead", "cache_read_input_tokens", "cached_input_tokens", "cache_read_tokens"); cr > 0 {
		tm.cacheRead = cr
	}
	if cw := num("cacheWrite", "cache_write_input_tokens", "cache_creation_input_tokens", "cache_write_tokens"); cw > 0 {
		tm.cacheWrite = cw
	}
	if rawCC, ok := m["cache_creation"]; ok {
		tm.cacheTTLMS = parseCacheCreationTTL(rawCC)
	}
	if tm.cacheTTLMS == 0 {
		if cr, ok := m["cache"]; ok {
			tm.cacheTTLMS = parseCacheTTLFromCacheObject(cr)
		}
	}
	if tm.cacheTTLMS == 0 {
		tm.cacheTTLMS = parseCacheCreationTTL(raw)
	}
	if tm.cacheTTLMS == 0 && tm.cacheWrite > 0 {
		tm.cacheTTLMS = 300_000
	}
	return tm, true
}

// parseCacheCreationTTL extracts the cache TTL from Claude's cache_creation
// object (or a usage object carrying the ephemeral fields directly). A 1h
// bucket wins over a 5m bucket.
func parseCacheCreationTTL(raw json.RawMessage) int {
	if len(raw) == 0 {
		return 0
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return 0
	}
	num := func(keys ...string) float64 {
		for _, k := range keys {
			if rv, ok := m[k]; ok {
				if f, ok := parseTimeNumber(rv); ok && f > 0 {
					return f
				}
			}
		}
		return 0
	}
	if num("ephemeral_1h_input_tokens", "ephemeral_1h_tokens", "ephemeral1hInputTokens") > 0 {
		return 3_600_000
	}
	if num("ephemeral_5m_input_tokens", "ephemeral_5m_tokens", "ephemeral5mInputTokens") > 0 {
		return 300_000
	}
	return 0
}

// parseCacheTTLFromCacheObject looks for a nested cache_creation object inside
// the generic cache payload.
func parseCacheTTLFromCacheObject(raw json.RawMessage) int {
	if len(raw) == 0 {
		return 0
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return 0
	}
	if cc, ok := m["cache_creation"]; ok {
		return parseCacheCreationTTL(cc)
	}
	return 0
}

// parseCacheMetrics folds cache read/write signals from a cache payload
// into tm. A non-object payload is probed as a bare read number.
func parseCacheMetrics(tm *tokenMetrics, cr json.RawMessage) {
	var cm map[string]json.RawMessage
	if err := json.Unmarshal(cr, &cm); err != nil {
		if f, ok := parseTimeNumber(cr); ok {
			tm.cacheRead = f
		}
		return
	}
	for _, k := range []string{"read", "readTokens", "input", "hits"} {
		if rv, ok := cm[k]; ok {
			if f, ok := parseTimeNumber(rv); ok && f > 0 {
				tm.cacheRead = f
				break
			}
		}
	}
	for _, k := range []string{"write", "writeTokens", "creation", "cache_creation_input_tokens"} {
		if rv, ok := cm[k]; ok {
			if f, ok := parseTimeNumber(rv); ok && f > 0 {
				tm.cacheWrite = f
				break
			}
		}
	}
}

func applyUsageToPatchEvent(ev *PatchEvent, raw json.RawMessage, extraCost float64) bool {
	tm, ok := parseTokenMetrics(raw)
	if !ok {
		if extraCost > 0 {
			ev.CostUSD = extraCost
			return true
		}
		return false
	}
	if extraCost > 0 && tm.costUSD <= 0 {
		tm.costUSD = extraCost
	}
	tokIn := int(tm.in + tm.cacheRead + tm.cacheWrite)
	tokOut := int(tm.out + tm.think)
	ev.TokensIn = tokIn
	ev.TokensOut = tokOut
	ev.ContextTokens = tokIn
	ev.ReasoningTokens = int(tm.think)
	ev.CacheReadTokens = int(tm.cacheRead)
	ev.CacheWriteTokens = int(tm.cacheWrite)
	if tm.cacheTTLMS > 0 {
		ev.PromptCacheTTLMS = tm.cacheTTLMS
		ev.PromptCacheExpiresAt = time.Now().UTC().
			Add(time.Duration(tm.cacheTTLMS) * time.Millisecond).
			Format(time.RFC3339)
	}
	if tm.costUSD > 0 {
		ev.CostUSD = tm.costUSD
	}
	return tokIn > 0 || tokOut > 0 || tm.costUSD > 0
}

// claudeAutoCompactThreshold returns the token count at which Claude Code
// auto-compacts: the effective context window minus a 33k headroom. An explicit
// auto-compact window above the headroom wins; otherwise 200k (or 1M for the
// 1m-context variants) is used.
func claudeAutoCompactThreshold(modelID string, autoCompactWindow int) int {
	if autoCompactWindow > 33_000 {
		return autoCompactWindow - 33_000
	}
	window := 200_000
	id := strings.ToLower(strings.TrimSpace(modelID))
	if strings.Contains(id, "[1m]") || strings.Contains(id, "-1m") {
		window = 1_000_000
	}
	return window - 33_000
}

// formatTokensDetail renders e.g. "in 1.2k · out 240 · think 85".
func formatTokensDetail(raw json.RawMessage) string {
	tm, ok := parseTokenMetrics(raw)
	if !ok {
		return ""
	}
	var parts []string
	if tm.in > 0 {
		parts = append(parts, "in "+formatCount(tm.in))
	}
	if tm.out > 0 {
		parts = append(parts, "out "+formatCount(tm.out))
	}
	if tm.think > 0 {
		parts = append(parts, "think "+formatCount(tm.think))
	}
	if tm.cacheRead > 0 {
		parts = append(parts, "cache "+formatCount(tm.cacheRead))
	}
	if tm.cacheWrite > 0 {
		parts = append(parts, "write "+formatCount(tm.cacheWrite))
	}
	return strings.Join(parts, " · ")
}
