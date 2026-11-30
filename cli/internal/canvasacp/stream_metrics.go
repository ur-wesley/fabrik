package canvasacp

import (
	"encoding/json"
	"fmt"
	"strings"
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
	in        float64
	out       float64
	think     float64
	cacheRead float64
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
		in:    num("input", "inputTokens", "input_tokens", "prompt_tokens", "promptTokens"),
		out:   num("output", "outputTokens", "output_tokens", "completion_tokens", "completionTokens"),
		think: num("reasoning", "reasoningTokens", "reasoning_tokens", "thinking"),
	}
	if cr, ok := m["cache"]; ok {
		var cm map[string]json.RawMessage
		if err := json.Unmarshal(cr, &cm); err == nil {
			for _, k := range []string{"read", "readTokens", "input", "hits"} {
				if rv, ok := cm[k]; ok {
					if f, ok := parseTimeNumber(rv); ok && f > 0 {
						tm.cacheRead = f
						break
					}
				}
			}
		} else if f, ok := parseTimeNumber(cr); ok {
			tm.cacheRead = f
		}
	}
	if cr := num("cacheRead", "cache_read_input_tokens", "cached_input_tokens"); cr > 0 {
		tm.cacheRead = cr
	}
	return tm, true
}

func extractTokenCounts(raw json.RawMessage) (int, int) {
	tm, ok := parseTokenMetrics(raw)
	if !ok {
		return 0, 0
	}
	return int(tm.in + tm.cacheRead), int(tm.out + tm.think)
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
	return strings.Join(parts, " · ")
}
