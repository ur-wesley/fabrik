package canvasacp

import (
	"encoding/json"
	"fmt"
	"strings"
)

// rawToDisplayString converts a JSON value to a display string:
// strings unquote, objects prefer text/output/result/summary/content keys,
// otherwise compact JSON.
func rawToDisplayString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return ""
	}
	var str string
	if err := json.Unmarshal(raw, &str); err == nil {
		return str
	}
	if text, isObj := displayJSONObject(raw); isObj {
		return text
	}
	var arr []json.RawMessage
	if err := json.Unmarshal(raw, &arr); err == nil {
		var parts []string
		for _, item := range arr {
			if inner := rawToDisplayString(item); strings.TrimSpace(inner) != "" {
				parts = append(parts, inner)
			}
		}
		return strings.Join(parts, "\n")
	}
	if json.Valid(raw) {
		return s
	}
	return ""
}

// displayJSONObject renders a JSON object via preferred keys, reporting
// whether raw was an object at all.
func displayJSONObject(raw json.RawMessage) (string, bool) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return "", false
	}
	for _, k := range []string{
		"text", "thinking", "reasoning", "output", "result", "summary",
		"content", "message", "detail", "delta",
	} {
		if v, ok := obj[k]; ok {
			if inner := rawToDisplayString(v); strings.TrimSpace(inner) != "" {
				return inner, true
			}
		}
	}
	if len(obj) == 1 {
		for _, v := range obj {
			if inner := rawToDisplayString(v); strings.TrimSpace(inner) != "" {
				return inner, true
			}
		}
	}
	return "", true
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func truncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 1 {
		return string(r[:max])
	}
	return string(r[:max-1]) + "…"
}

func capitalizeTool(name string) string {
	n := strings.TrimSpace(name)
	if n == "" {
		return n
	}
	// Humanize underscores for titles: "canvas_patch" -> "Canvas patch".
	n = strings.ReplaceAll(n, "_", " ")
	if len(n) == 1 {
		return strings.ToUpper(n)
	}
	return strings.ToUpper(n[:1]) + n[1:]
}

func isSubagentTool(name string) bool {
	switch normalizeSubagentToolName(name) {
	case "task", "agent", "subagent", "invoke_subagent", "spawn_agent", "call_agent", "subagent_run":
		return true
	default:
		return false
	}
}

// normalizeSubagentToolName strips common MCP/provider prefixes so
// mcp__fabrik__subagent_run, fabrik_subagent_run, and tools.fabrik.subagent_run
// all normalize to subagent_run.
func normalizeSubagentToolName(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	if i := strings.LastIndex(n, "__"); i >= 0 {
		n = n[i+2:]
	}
	if i := strings.LastIndex(n, "."); i >= 0 {
		n = n[i+1:]
	}
	n = strings.TrimPrefix(n, "fabrik_")
	return strings.TrimSpace(n)
}

func getJSONString(m map[string]json.RawMessage, keys ...string) string {
	if len(m) == 0 {
		return ""
	}
	for _, k := range keys {
		raw, ok := m[k]
		if !ok {
			continue
		}
		var s string
		if err := json.Unmarshal(raw, &s); err == nil {
			if strings.TrimSpace(s) != "" {
				return s
			}
			continue
		}
		t := strings.TrimSpace(string(raw))
		if t == "" || t == "null" || t == "{}" || t == "[]" || t == `""` {
			continue
		}
		var v any
		if err := json.Unmarshal(raw, &v); err == nil {
			switch vv := v.(type) {
			case float64:
				if vv == float64(int64(vv)) {
					return fmt.Sprintf("%d", int64(vv))
				}
				return fmt.Sprintf("%v", vv)
			case bool:
				if vv {
					return "true"
				}
				return "false"
			}
		}
	}
	return ""
}

func parseInputMap(raw json.RawMessage) map[string]json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err == nil {
		return m
	}
	var str string
	if err := json.Unmarshal(raw, &str); err == nil {
		if strings.TrimSpace(str) == "" {
			return nil
		}
		return map[string]json.RawMessage{"description": raw}
	}
	return nil
}

func detectAgent(tool string, input map[string]json.RawMessage) string {
	if agent := detectAgentFromInput(tool, input); agent != "" {
		return agent
	}
	if isSubagentTool(tool) {
		return "subagent"
	}
	return ""
}

// detectAgentFromInput names the subagent from tool input fields, or "" when
// the input carries no agent identity.
func detectAgentFromInput(tool string, input map[string]json.RawMessage) string {
	if len(input) == 0 {
		return ""
	}
	if v := getJSONString(input, "subagent_type", "subagentType"); strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	if v := getJSONString(input, "agent"); strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	if v := getJSONString(input, "role"); strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	if isSubagentTool(tool) {
		if v := getJSONString(input, "type"); strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
		if model := getJSONString(input, "model", "modelID", "model_id"); strings.TrimSpace(model) != "" {
			if provider := getJSONString(input, "provider", "providerID", "provider_id"); strings.TrimSpace(provider) != "" {
				return strings.TrimSpace(provider) + ":" + strings.TrimSpace(model)
			}
			return strings.TrimSpace(model)
		}
	}
	return ""
}

// buildToolTitle synthesizes a crisp human-readable title.
func buildToolTitle(tool, stateTitle, metaTitle string, input map[string]json.RawMessage) string {
	if s := strings.TrimSpace(stateTitle); s != "" && !strings.EqualFold(s, tool) {
		return truncateRunes(s, 200)
	}
	if s := strings.TrimSpace(metaTitle); s != "" && !strings.EqualFold(s, tool) {
		return truncateRunes(s, 200)
	}
	desc := getJSONString(input, "description")
	path := getJSONString(input,
		"path", "filePath", "file_path", "Path", "file", "filename", "filepath",
		"TargetFile", "target_file", "target", "destination", "uri", "notebook")
	pattern := getJSONString(input, "pattern", "query", "search", "term")
	command := getJSONString(input, "command", "cmd", "script")
	prompt := getJSONString(input, "prompt", "task", "goal", "objective")

	if isSubagentTool(tool) {
		return subagentToolTitle(tool, toolTitleHints{
			input:      input,
			desc:       desc,
			prompt:     prompt,
			command:    command,
			path:       path,
			pattern:    pattern,
			stateTitle: stateTitle,
		})
	}
	if path != "" {
		return fmt.Sprintf("%s %s", capitalizeTool(tool), truncateRunes(path, 120))
	}
	if pattern != "" {
		return fmt.Sprintf("%s %s", capitalizeTool(tool), truncateRunes(pattern, 80))
	}
	if command != "" {
		if desc != "" {
			return truncateRunes(desc, 80)
		}
		return truncateRunes(command, 80)
	}
	if desc != "" {
		return truncateRunes(desc, 80)
	}
	if prompt != "" {
		return truncateRunes(prompt, 80)
	}
	if s := strings.TrimSpace(stateTitle); s != "" {
		return s
	}
	return tool
}

// toolTitleHints carries the precomputed title inputs of buildToolTitle.
type toolTitleHints struct {
	input      map[string]json.RawMessage
	desc       string
	prompt     string
	command    string
	path       string
	pattern    string
	stateTitle string
}

// subagentToolTitle renders the title of a task/subagent tool call.
func subagentToolTitle(tool string, h toolTitleHints) string {
	if model := getJSONString(h.input, "model", "modelID", "model_id"); strings.TrimSpace(model) != "" {
		if provider := getJSONString(h.input, "provider", "providerID", "provider_id"); strings.TrimSpace(provider) != "" {
			return truncateRunes(fmt.Sprintf("%s %s:%s", capitalizeTool(tool), provider, model), 120)
		}
		return truncateRunes(fmt.Sprintf("%s %s", capitalizeTool(tool), model), 120)
	}
	if first := firstNonEmpty(h.desc, h.prompt, h.command); first != "" {
		return truncateRunes(first, 80)
	}
	if h.path != "" {
		return fmt.Sprintf("%s %s", capitalizeTool(tool), truncateRunes(h.path, 120))
	}
	if h.pattern != "" {
		return fmt.Sprintf("%s %s", capitalizeTool(tool), truncateRunes(h.pattern, 80))
	}
	if s := strings.TrimSpace(h.stateTitle); s != "" {
		return s
	}
	return tool
}

// inputSummaryForDetail returns a concise input summary for Detail.
func inputSummaryForDetail(input map[string]json.RawMessage) string {
	if len(input) == 0 {
		return ""
	}
	// chat_render_html carries a whole HTML document. The title names the
	// render; the document itself must never reach a tool step.
	if _, ok := input["html"]; ok {
		if title := getJSONString(input, "title"); title != "" {
			return truncateRunes(title, 200)
		}
		return "HTML render"
	}
	if p := getJSONString(input,
		"path", "filePath", "file_path", "Path", "file", "filename", "filepath",
		"TargetFile", "target_file", "target", "destination", "uri"); p != "" {
		pat := getJSONString(input, "pattern", "query", "search", "term")
		if d := getJSONString(input, "description"); d != "" {
			if pat != "" {
				return truncateRunes(p+" · "+truncateRunes(pat, 120)+" · "+truncateRunes(d, 120), 300)
			}
			return truncateRunes(p+" · "+truncateRunes(d, 120), 300)
		}
		if pat != "" {
			return truncateRunes(p+" · "+truncateRunes(pat, 200), 300)
		}
		return truncateRunes(p, 300)
	}
	if pat := getJSONString(input, "pattern", "query", "search", "term"); pat != "" {
		return truncateRunes(pat, 300)
	}
	if cmd := getJSONString(input, "command", "cmd", "script"); cmd != "" {
		if d := getJSONString(input, "description"); d != "" {
			return truncateRunes(d+" · "+cmd, 300)
		}
		return truncateRunes(cmd, 300)
	}
	if d := getJSONString(input, "description"); d != "" {
		return truncateRunes(d, 300)
	}
	if p := getJSONString(input, "prompt", "task", "goal", "text", "content"); p != "" {
		return truncateRunes(p, 300)
	}
	var pairs []string
	for _, k := range []string{"url", "file", "mode", "filter", "symbol", "cmd", "input"} {
		if v := getJSONString(input, k); v != "" {
			pairs = append(pairs, k+"="+truncateRunes(v, 80))
			if len(pairs) >= 3 {
				break
			}
		}
	}
	if len(pairs) > 0 {
		return truncateRunes(strings.Join(pairs, " "), 300)
	}
	return ""
}

// normalizeArtifactToolName lowercases/trims a tool name and strips common
// provider/MCP prefixes (mcp__fabrik__write_file -> write_file,
// tools.fabrik.canvas_patch -> canvas_patch) so write/edit matching is uniform.
func normalizeArtifactToolName(tool string) string {
	n := strings.ToLower(strings.TrimSpace(tool))
	if n == "" {
		return ""
	}
	if i := strings.LastIndex(n, "__"); i >= 0 {
		n = n[i+2:]
	}
	if i := strings.LastIndex(n, "."); i >= 0 {
		n = n[i+1:]
	}
	return strings.TrimSpace(n)
}

// extractToolWriteArtifact returns an ArtifactEvent for file write/edit tool
// calls, or nil when the tool is not a file-writing tool or carries no path.
// Title is left empty unless explicitly provided via Antigravity
// ArtifactMetadata; canvasapi derives display titles from Markdown headings.
func extractToolWriteArtifact(tool string, input map[string]json.RawMessage) *ArtifactEvent {
	n := normalizeArtifactToolName(tool)
	if n == "" {
		return nil
	}
	var operation string
	switch n {
	case "write", "write_file", "write_to_file", "create_file":
		operation = "create"
	case "edit", "edit_file", "multi_edit", "replace_file_content",
		"multi_replace_file_content", "str_replace_editor", "strreplace",
		"apply_patch", "notebook_edit":
		operation = "update"
	default:
		return nil
	}
	path := getJSONString(input,
		"Path", "file_path", "filePath", "TargetFile", "target_file",
		"path", "file", "filename", "filepath", "destination", "notebook")
	if strings.TrimSpace(path) == "" {
		return nil
	}
	ev := &ArtifactEvent{
		Path:      strings.TrimSpace(path),
		Operation: operation,
	}
	metaRaw, ok := input["ArtifactMetadata"]
	if !ok {
		metaRaw, ok = input["artifact_metadata"]
	}
	if ok && len(metaRaw) > 0 {
		applyArtifactMetadata(ev, metaRaw)
	}
	return ev
}

// applyArtifactMetadata copies Antigravity ArtifactMetadata fields onto ev.
func applyArtifactMetadata(ev *ArtifactEvent, metaRaw json.RawMessage) {
	var meta map[string]json.RawMessage
	if err := json.Unmarshal(metaRaw, &meta); err != nil || len(meta) == 0 {
		return
	}
	if s := getJSONString(meta, "Summary", "summary"); s != "" {
		ev.Summary = s
	}
	if t := getJSONString(meta, "Title", "title"); t != "" {
		ev.Title = t
	}
	ev.UserFacing = metaBool(meta, "UserFacing", "user_facing")
	ev.RequestFeedback = metaBool(meta, "RequestFeedback", "request_feedback")
}

// metaBool reads the first truthy bool or "true" string under keys.
func metaBool(meta map[string]json.RawMessage, keys ...string) bool {
	for _, k := range keys {
		raw, ok := meta[k]
		if !ok {
			continue
		}
		var b bool
		if err := json.Unmarshal(raw, &b); err == nil {
			if b {
				return true
			}
			continue
		}
		if s := strings.ToLower(strings.TrimSpace(string(raw))); s == `"true"` || s == "true" {
			return true
		}
	}
	return false
}

// openCodeContentText joins the text parts of an OpenCode v2 content array
// with newlines. Other part types (images, files) are ignored. Null or
// malformed input yields "".
func openCodeContentText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &parts); err != nil {
		return ""
	}
	texts := make([]string, 0, len(parts))
	for _, p := range parts {
		if !strings.EqualFold(strings.TrimSpace(p.Type), "text") {
			continue
		}
		if strings.TrimSpace(p.Text) != "" {
			texts = append(texts, p.Text)
		}
	}
	return strings.Join(texts, "\n")
}

// outputSnippetString truncates output text to ~1000 chars and strips
// internal background subagent boilerplate meant for the LLM.
func outputSnippetString(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if strings.Contains(s, "The subagent is working in the background") {
		if idx := strings.Index(s, "You will receive a <subagent> message"); idx > 0 {
			s = strings.TrimSpace(s[:idx])
		} else if idx := strings.Index(s, "\nDO NOT sleep"); idx > 0 {
			s = strings.TrimSpace(s[:idx])
		}
	}
	return truncateRunes(s, 1000)
}

func decodeProtocolErrorMessage(raw []byte) string {
	var wire struct {
		Text   string `json:"text"`
		Result string `json:"result"`
		Error  struct {
			Message string `json:"message"`
			Data    struct {
				Message string `json:"message"`
			} `json:"data"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return ""
	}
	return firstNonEmpty(wire.Error.Data.Message, wire.Error.Message, wire.Text, wire.Result)
}

func suppressReplyOnProtocolLine(raw []byte) bool {
	var wire struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return false
	}
	switch strings.TrimSpace(wire.Type) {
	case "step_start", "tool_use", "tool_result", "step", "snapshot":
		return true
	default:
		return false
	}
}

func isProtocolNoise(line string) bool {
	var wire struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal([]byte(line), &wire); err != nil {
		return false
	}
	switch strings.TrimSpace(wire.Type) {
	case "step_start", "step_finish", "tool_use", "tool_result", "step", "snapshot":
		return true
	default:
		return false
	}
}

func openCodeTextLine(raw []byte) (string, bool) {
	var wire struct {
		Type string `json:"type"`
		Part struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"part"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return "", false
	}
	if strings.EqualFold(wire.Type, "text") && strings.TrimSpace(wire.Part.Text) != "" {
		return strings.TrimSpace(wire.Part.Text), true
	}
	if strings.TrimSpace(wire.Part.Text) != "" && strings.EqualFold(wire.Part.Type, "text") {
		return strings.TrimSpace(wire.Part.Text), true
	}
	return "", false
}

func parseNestedPatchArray(text string) ([]PatchEvent, bool) {
	s := strings.TrimSpace(text)
	if !strings.HasPrefix(s, "[") {
		return nil, false
	}
	var arr []PatchEvent
	if err := json.Unmarshal([]byte(s), &arr); err != nil {
		return nil, false
	}
	valid := filterValidPatchEvents(arr)
	if len(valid) == 0 {
		return nil, false
	}
	return valid, true
}
