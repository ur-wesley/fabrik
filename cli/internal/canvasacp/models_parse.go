package canvasacp

import (
	"encoding/json"
	"fmt"
	"strings"
)

// DefaultOpenCodeModels is the static fallback list returned by
// OpenCodeAdapter.ListModels when the opencode binary is not on PATH
// (CI machines, plain unit tests). It keeps tests offline-safe and the
// model picker usable without a local install.
//
// NOTE: fallback only — live IDs come from plain `opencode models`
// (opencode v2.3.0: one provider/model per line, no --format flag).
// These entries only illustrate the real provider/model shape.
//
//nolint:gochecknoglobals // curated model catalog, intentionally package-level and read-only.
var DefaultOpenCodeModels = []ModelInfo{
	{ID: "anthropic/claude-sonnet-4", Label: "anthropic/claude-sonnet-4"},
	{ID: "openai/gpt-5-mini", Label: "openai/gpt-5-mini"},
}

// openCodeModelJSON is one tolerant model row: opencode may spell the
// identifier id|model|name and the display string label|name.
type openCodeModelJSON struct {
	ID            string `json:"id"`
	Model         string `json:"model"`
	Name          string `json:"name"`
	Label         string `json:"label"`
	ContextWindow int    `json:"context_window"`
	ContextCamel  int    `json:"contextWindow"`
	MaxOutput     int    `json:"max_output"`
	MaxTokens     int    `json:"max_tokens"`
	Limit         struct {
		Context int `json:"context"`
		Output  int `json:"output"`
	} `json:"limit"`
}

func (m openCodeModelJSON) info() (ModelInfo, bool) {
	id := m.ID
	if id == "" {
		id = m.Model
	}
	if id == "" {
		id = m.Name
	}
	if strings.TrimSpace(id) == "" {
		return ModelInfo{}, false
	}
	label := m.Label
	if label == "" {
		label = m.Name
	}
	if label == "" {
		label = id
	}
	cw := m.ContextWindow
	if cw <= 0 {
		cw = m.ContextCamel
	}
	if cw <= 0 {
		cw = m.Limit.Context
	}
	mo := m.MaxOutput
	if mo <= 0 {
		mo = m.MaxTokens
	}
	if mo <= 0 {
		mo = m.Limit.Output
	}
	return ModelInfo{ID: id, Label: label, ContextWindow: cw, MaxOutput: mo}, true
}

// parseModelsOutput accepts a bare JSON array (objects or plain id
// strings), an envelope carrying the array under models|data, or plain
// CLI output: one provider/model ID per line (opencode v2.3.0) or
// `id - label` rows (cursor-agent 2026.11+).
func parseModelsOutput(out string) ([]ModelInfo, error) {
	s := strings.TrimSpace(out)
	if s == "" {
		return nil, fmt.Errorf("empty models output")
	}
	if models, ok := tryModelList([]byte(s)); ok {
		return models, nil
	}
	var env struct {
		Models json.RawMessage `json:"models"`
		Data   json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal([]byte(s), &env); err == nil {
		for _, raw := range []json.RawMessage{env.Models, env.Data} {
			if len(raw) == 0 {
				continue
			}
			if models, ok := tryModelList(raw); ok {
				return models, nil
			}
		}
	}
	if models := parsePlainModelLines(s); len(models) > 0 {
		return models, nil
	}
	return nil, fmt.Errorf("unrecognized models output")
}

// parsePlainModelLines parses `opencode models` / `cursor-agent models` / `agy models`
// output. OpenCode: one provider/model ID per line. Cursor-agent: `id -
// label` per line. Antigravity (`agy`): `id\tlabel` per line.
// Help/usage banners and flag errors are skipped.
func parsePlainModelLines(s string) []ModelInfo {
	var out []ModelInfo
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if id, label, ok := strings.Cut(line, "\t"); ok {
			id = strings.TrimSpace(id)
			label = strings.TrimSpace(label)
			if validModelSlug(id) && label != "" {
				out = append(out, ModelInfo{ID: id, Label: label})
				continue
			}
		}
		if id, label, ok := strings.Cut(line, " - "); ok {
			id = strings.TrimSpace(id)
			label = strings.TrimSpace(label)
			if validModelSlug(id) && label != "" {
				out = append(out, ModelInfo{ID: id, Label: label})
				continue
			}
		}
		if strings.ContainsAny(line, " \t") {
			continue
		}
		lower := strings.ToLower(line)
		switch {
		case strings.HasPrefix(lower, "usage"),
			strings.HasPrefix(lower, "options:"),
			strings.HasPrefix(lower, "commands:"),
			strings.HasPrefix(lower, "flags:"),
			strings.HasPrefix(lower, "examples"),
			strings.HasPrefix(lower, "available"),
			strings.HasPrefix(lower, "error"),
			strings.Contains(lower, "unrecognized flag"),
			strings.Contains(lower, "unknown option"),
			strings.HasPrefix(line, "-"),
			strings.HasPrefix(line, "#"):
			continue
		}
		out = append(out, ModelInfo{ID: line, Label: line})
	}
	return out
}

func validModelSlug(id string) bool {
	if id == "" {
		return false
	}
	for i, r := range id {
		if i == 0 {
			if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
				return false
			}
			continue
		}
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
			r == '.' || r == '_' || r == '/' || r == '-' {
			continue
		}
		return false
	}
	return true
}

func tryModelList(raw json.RawMessage) ([]ModelInfo, bool) {
	var objs []openCodeModelJSON
	if err := json.Unmarshal(raw, &objs); err == nil {
		var out []ModelInfo
		for _, o := range objs {
			if mi, ok := o.info(); ok {
				out = append(out, mi)
			}
		}
		if len(out) > 0 {
			return out, true
		}
	}
	var names []string
	if err := json.Unmarshal(raw, &names); err == nil {
		var out []ModelInfo
		for _, n := range names {
			if strings.TrimSpace(n) != "" {
				out = append(out, ModelInfo{ID: n, Label: n})
			}
		}
		if len(out) > 0 {
			return out, true
		}
	}
	return nil, false
}

// parsePatchEvents converts `opencode run --model <m> --format json`
// (and `cursor-agent -p <prompt> --output-format json --model <m>`)
// stdout into PatchEvents. It tries, in order: a whole-document JSON
// array, one event (or reply-carrying envelope) per line for streamed
// JSON output, a single event object, a generic
// reply/text/message/content/result envelope, and finally wraps the raw
// text as a reply-only event so no agent output is ever lost.
func parsePatchEvents(stdout string) []PatchEvent {
	s := strings.TrimSpace(stdout)
	if s == "" {
		return []PatchEvent{{Reply: "(empty response from provider)"}}
	}
	var arr []PatchEvent
	if err := json.Unmarshal([]byte(s), &arr); err == nil {
		if valid := filterValidPatchEvents(arr); len(valid) > 0 {
			return valid
		}
	}
	if all := parseStdoutLines(s); len(all) > 0 {
		return all
	}
	var single PatchEvent
	if err := json.Unmarshal([]byte(s), &single); err == nil {
		if err := single.Validate(); err == nil {
			return []PatchEvent{single}
		}
	}
	if reply, ok := replyField([]byte(s)); ok {
		return textOrNestedPatches(reply)
	}
	if !strings.HasPrefix(s, "{") && !strings.HasPrefix(s, "[") {
		return []PatchEvent{{Reply: s}}
	}
	return []PatchEvent{{Reply: "(no message text)"}}
}

func filterValidPatchEvents(in []PatchEvent) []PatchEvent {
	out := make([]PatchEvent, 0, len(in))
	for _, ev := range in {
		if err := ev.Validate(); err == nil {
			out = append(out, ev)
		}
	}
	return out
}

// replyField extracts chat text from a generic JSON object, accepting
// reply|text|message|content|result keys (covers opencode envelope
// shapes and the cursor-agent -p --output-format json envelope).
func replyField(raw []byte) (string, bool) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return "", false
	}
	for _, key := range []string{"reply", "text", "message", "content", "result"} {
		rawVal, ok := obj[key]
		if !ok {
			continue
		}
		var str string
		if err := json.Unmarshal(rawVal, &str); err != nil {
			continue
		}
		if strings.TrimSpace(str) != "" {
			return str, true
		}
	}
	return "", false
}
