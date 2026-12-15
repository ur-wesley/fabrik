package usage

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/memory"
)

const maxHookPayloadBytes = 1 << 20

type hookPayload map[string]any

func Hook(ctx context.Context, host, event string, r io.Reader) error {
	host = strings.TrimSpace(strings.ToLower(host))
	if host == "" {
		return fmt.Errorf("fabrik: usage hook host is required")
	}
	if !validHosts[host] {
		return fmt.Errorf("fabrik: invalid usage hook host %q", host)
	}
	event = strings.TrimSpace(event)
	if event == "" {
		return fmt.Errorf("fabrik: usage hook event is required")
	}

	body, err := io.ReadAll(io.LimitReader(r, maxHookPayloadBytes+1))
	if err != nil {
		return fmt.Errorf("fabrik: usage hook stdin: %w", err)
	}
	if len(body) > maxHookPayloadBytes {
		return fmt.Errorf("fabrik: usage hook stdin exceeds %d bytes", maxHookPayloadBytes)
	}
	var raw hookPayload
	if len(bytes.TrimSpace(body)) > 0 {
		if jerr := json.Unmarshal(body, &raw); jerr != nil {
			return fmt.Errorf("fabrik: usage hook JSON: %w", jerr)
		}
	}
	if raw == nil {
		raw = hookPayload{}
	}

	if isSessionStart(event) {
		if _, err := memory.SessionStart(ctx, host); err != nil {
			return err
		}
	}

	ev, ok, err := mapHookEvent(host, event, raw)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	ev.Host = host
	ev.Actor = host
	return Record(ctx, ev)
}

func isSessionStart(event string) bool {
	switch strings.ToLower(event) {
	case "sessionstart", "session_start":
		return true
	default:
		return false
	}
}

func mapHookEvent(host, event string, raw hookPayload) (Event, bool, error) {
	e := strings.ToLower(event)
	switch e {
	case "sessionstart", "session_start", "sessionend", "session_end", "session_shutdown":
		return Event{}, false, nil
	case "beforesubmitprompt", "before_submit_prompt", "preinvocation":
		if host == "antigravity" && e == "preinvocation" {
			if n, ok := raw["invocation_number"].(float64); ok && n > 0 {
				return Event{}, false, nil
			}
		}
		preview := stringField(raw, "prompt", "text", "content", "message")
		return Event{
			Kind:        "question",
			Preview:     preview,
			HostSession: stringField(raw, "conversation_id", "session_id", "sessionId"),
		}, true, nil
	case "posttooluse", "post_tool_use", "tool_execution_end":
		if skipFabrikMCP(raw) {
			return Event{}, false, nil
		}
		name := stringField(raw, "tool_name", "toolName", "name")
		status := "ok"
		if raw["error"] != nil || strings.EqualFold(stringField(raw, "status"), "error") {
			status = "error"
		}
		return Event{
			Kind:        "tool",
			Name:        name,
			Status:      status,
			DurationMs:  intField(raw, "duration_ms", "durationMs"),
			HostSession: stringField(raw, "conversation_id", "session_id", "sessionId"),
		}, true, nil
	case "posttoolusefailure", "post_tool_use_failure":
		if skipFabrikMCP(raw) {
			return Event{}, false, nil
		}
		return Event{
			Kind:        "tool",
			Name:        stringField(raw, "tool_name", "toolName", "name"),
			Status:      "error",
			HostSession: stringField(raw, "conversation_id", "session_id", "sessionId"),
		}, true, nil
	case "subagentstart", "subagent_start", "agent_start":
		return Event{
			Kind:        "agent",
			Name:        stringField(raw, "subagent_type", "subagentType", "agent", "name"),
			HostSession: stringField(raw, "conversation_id", "session_id", "sessionId"),
		}, true, nil
	case "subagentstop", "subagent_stop", "stop", "turn_end":
		kind := "agent"
		if e == "turn_end" {
			kind = "turn"
		}
		return Event{
			Kind:        kind,
			Name:        stringField(raw, "subagent_type", "subagentType", "agent", "name"),
			HostSession: stringField(raw, "conversation_id", "session_id", "sessionId"),
		}, true, nil
	default:
		return Event{}, false, nil
	}
}

func skipFabrikMCP(raw hookPayload) bool {
	server := strings.ToLower(stringField(raw, "mcp_server", "mcpServer", "server"))
	if server == "fabrik" || server == "user-fabrik" {
		return true
	}
	tool := strings.ToLower(stringField(raw, "tool_name", "toolName", "name"))
	if strings.HasPrefix(tool, "fabrik_") || strings.HasPrefix(tool, "issue_") ||
		strings.HasPrefix(tool, "mem_") || strings.HasPrefix(tool, "graph_") {
		return true
	}
	return false
}

func stringField(raw hookPayload, keys ...string) string {
	for _, k := range keys {
		if v, ok := raw[k]; ok {
			switch t := v.(type) {
			case string:
				return strings.TrimSpace(t)
			}
		}
	}
	return ""
}

func intField(raw hookPayload, keys ...string) int {
	for _, k := range keys {
		if v, ok := raw[k]; ok {
			switch t := v.(type) {
			case float64:
				return int(t)
			case int:
				return t
			}
		}
	}
	return 0
}
