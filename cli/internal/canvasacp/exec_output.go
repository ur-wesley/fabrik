package canvasacp

import (
	"encoding/json"
	"strings"
)

// execUsage carries the token totals an exec driver turn reported.
type execUsage struct {
	In  int
	Out int
}

// merge folds a later usage report into u, keeping the running maximum so a
// final cumulative line wins over per-step lines.
func (u execUsage) merge(next execUsage) execUsage {
	return execUsage{In: max(u.In, next.In), Out: max(u.Out, next.Out)}
}

// execLineResult is one decoded stdout line from an exec turn: the events it
// produced plus any usage totals it carried.
type execLineResult struct {
	Events []PatchEvent
	Usage  execUsage
}

// parseExecLine decodes a single stdout line from an exec driver. Shapes that
// are unknown, unrelated (session metadata, echoed user messages) or not JSON at
// all yield no events, so an unexpected line never breaks the stream.
//
// Recognized shapes:
//
//	{"type":"message","role":"assistant","content":[{"type":"text","text":"..."}]}
//	{"type":"tool_call","name":"shell","status":"running|completed", ...}
//	{"type":"result","usage":{"input_tokens":10,"output_tokens":5}}
func parseExecLine(line string) execLineResult {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "{") {
		return execLineResult{}
	}
	var entry map[string]any
	if err := json.Unmarshal([]byte(trimmed), &entry); err != nil || len(entry) == 0 {
		return execLineResult{}
	}
	res := execLineResult{Usage: execUsageFromEntry(entry)}
	if events := execMessageEvents(entry); len(events) > 0 {
		res.Events = events
		return res
	}
	res.Events = execToolEvents(entry)
	return res
}

// execMessageEvents turns an assistant message entry into text events. Only
// assistant messages count: the driver also echoes the user prompt back.
func execMessageEvents(entry map[string]any) []PatchEvent {
	if !isExecMessageType(execEntryString(entry, "type", "kind")) {
		return nil
	}
	if role := strings.ToLower(execEntryString(entry, "role")); role != "" && role != "assistant" {
		return nil
	}
	if text, ok := entry["content"].(string); ok {
		if strings.TrimSpace(text) == "" {
			return nil
		}
		return []PatchEvent{{Kind: EventKindText, Reply: text}}
	}
	parts, ok := entry["content"].([]any)
	if !ok {
		return nil
	}
	events := make([]PatchEvent, 0, len(parts))
	for _, raw := range parts {
		part, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if typ := strings.ToLower(execEntryString(part, "type", "kind")); typ != "" && typ != "text" {
			continue
		}
		text := execEntryString(part, "text", "content")
		if text == "" {
			continue
		}
		events = append(events, PatchEvent{Kind: EventKindText, Reply: text})
	}
	return events
}

// isExecMessageType reports whether an entry type carries assistant text.
func isExecMessageType(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "message", "assistant", "assistant_message", "model_message":
		return true
	default:
		return false
	}
}

// execToolEvents turns a tool-ish entry into start/end events. The shape is
// driver-specific, so only a name plus a coarse running/finished state are read.
func execToolEvents(entry map[string]any) []PatchEvent {
	name := execEntryString(entry, "tool", "tool_name", "toolName", "name")
	if name == "" {
		return nil
	}
	kind := strings.ToLower(execEntryString(entry, "type", "kind"))
	if !isExecToolType(kind) && entry["tool"] == nil && entry["tool_name"] == nil {
		return nil
	}
	event := PatchEvent{
		Kind:   EventKindToolStart,
		Status: StatusRunning,
		Tool:   name,
		Title:  name,
		Detail: execEntryString(entry, "title", "detail", "command"),
	}
	if execToolFinished(kind, strings.ToLower(execEntryString(entry, "status", "state"))) {
		event.Kind = EventKindToolEnd
		event.Status = StatusCompleted
	}
	return []PatchEvent{event}
}

// isExecToolType reports whether an entry type denotes a tool call.
func isExecToolType(kind string) bool {
	switch kind {
	case "tool", "tool_call", "tool_use", "tool_invoke", "tool_result",
		"tool_call_start", "tool_call_end", "tool_call_result":
		return true
	default:
		return false
	}
}

// execToolFinished reports whether a tool entry denotes a completed call.
func execToolFinished(kind, status string) bool {
	switch kind {
	case "tool_result", "tool_call_end", "tool_call_result":
		return true
	}
	switch status {
	case "completed", "complete", "done", "finish", "finished", "success", "succeeded", "ok":
		return true
	default:
		return false
	}
}

// execUsageFromEntry reads token totals from an entry: a nested usage object or
// flat token fields, whichever the driver emits.
func execUsageFromEntry(entry map[string]any) execUsage {
	usage := execUsage{}
	if nested, ok := entry["usage"].(map[string]any); ok {
		usage = execUsage{
			In:  execEntryInt(nested, "input_tokens", "prompt_tokens", "tokens_in"),
			Out: execEntryInt(nested, "output_tokens", "completion_tokens", "tokens_out"),
		}
	}
	return execUsage{
		In:  max(usage.In, execEntryInt(entry, "tokens_in", "input_tokens")),
		Out: max(usage.Out, execEntryInt(entry, "tokens_out", "output_tokens")),
	}
}

// execEntryString returns the first non-empty string value among keys.
func execEntryString(entry map[string]any, keys ...string) string {
	for _, key := range keys {
		if v, ok := entry[key].(string); ok && strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// execEntryInt returns the first positive number among keys.
func execEntryInt(entry map[string]any, keys ...string) int {
	for _, key := range keys {
		if v, ok := entry[key].(float64); ok && v > 0 {
			return int(v)
		}
	}
	return 0
}
