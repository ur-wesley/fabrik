package t3engine

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

// MapTurnItemToPatchEvents maps one t3code turn item to Fabrik PatchEvent(s).
// The mapping is pure and deterministic; nested canvasacp payload structs are
// populated via the shared JSON tags so this package never imports cli/internal.
func MapTurnItemToPatchEvents(item ProjectionTurnItem) []canvasapi.PatchEvent {
	typ := strings.ToLower(strings.TrimSpace(item.Type))
	ts := mapUnixMillis(item)
	switch typ {
	case "assistant_message":
		ev := canvasapi.PatchEvent{
			Kind:   "text",
			Status: mapMessageStatus(item),
			Reply:  item.Text,
			TS:     ts,
		}
		return []canvasapi.PatchEvent{ev}

	case "reasoning":
		ev := canvasapi.PatchEvent{
			Kind:   "thinking",
			Status: mapMessageStatus(item),
			Detail: item.Text,
			TS:     ts,
		}
		return []canvasapi.PatchEvent{ev}

	case "proposed_plan":
		ev := canvasapi.PatchEvent{
			Kind:   "text",
			Status: mapMessageStatus(item),
			Title:  "Proposed plan",
			Reply:  item.Markdown,
			Detail: item.PlanID,
			Tool:   "proposed_plan",
			TaskID: item.PlanID,
			TS:     ts,
		}
		return []canvasapi.PatchEvent{ev}

	case "todo_list":
		todos := make([]map[string]any, 0, len(item.Steps))
		for _, step := range item.Steps {
			todos = append(todos, map[string]any{
				"id":      step.ID,
				"content": step.Text,
				"status":  mapTodoStatus(step.Status),
			})
		}
		ev := canvasapi.PatchEvent{
			Kind:   "todos",
			Status: mapTurnItemStatusOr(item, "completed"),
			Title:  "Todo list",
			Detail: item.Explanation,
			TaskID: item.PlanID,
			TS:     ts,
		}
		ev = mapApplyJSONFields(ev, map[string]any{"todos": todos})
		return []canvasapi.PatchEvent{ev}

	case "user_input_request":
		return []canvasapi.PatchEvent{mapUserInputRequestEvent(item, ts)}

	case "approval_request":
		return []canvasapi.PatchEvent{mapApprovalRequestEvent(item, ts)}

	case "command_execution":
		return []canvasapi.PatchEvent{mapCommandExecutionEvent(item, ts)}

	case "file_change":
		return []canvasapi.PatchEvent{mapFileChangeEvent(item, ts)}

	case "file_search":
		return []canvasapi.PatchEvent{mapFileSearchEvent(item, ts)}

	case "web_search":
		return []canvasapi.PatchEvent{mapWebSearchEvent(item, ts)}

	case "dynamic_tool":
		return []canvasapi.PatchEvent{mapDynamicToolEvent(item, ts)}

	case "error":
		title := mapFirstNonEmpty(item.Title, "Error")
		detail := mapFirstNonEmpty(item.Title, "Agent error")
		if item.Failure != nil {
			if item.Title == "" && strings.TrimSpace(item.Failure.Class) != "" {
				title = strings.TrimSpace(item.Failure.Class)
			}
			detail = mapFirstNonEmpty(item.Failure.Message, item.Title, "Agent error")
		}
		return []canvasapi.PatchEvent{{
			Kind:   "error",
			Status: "error",
			Title:  title,
			Detail: detail,
			TS:     ts,
		}}

	case "compaction":
		title := mapFirstNonEmpty(item.Title, "Context compacted")
		detail := strings.TrimSpace(item.Summary)
		if detail == "" && (item.BeforeTokenCount > 0 || item.AfterTokenCount > 0) {
			detail = fmt.Sprintf("%d -> %d tokens", item.BeforeTokenCount, item.AfterTokenCount)
		}
		return []canvasapi.PatchEvent{{
			Kind:              "compaction",
			Status:            mapTurnItemStatusOr(item, "completed"),
			Title:             title,
			Detail:            detail,
			PreCompactTokens:  item.BeforeTokenCount,
			PostCompactTokens: item.AfterTokenCount,
			TS:                ts,
		}}

	case "subagent":
		status := mapTurnItemStatusOr(item, "completed")
		detail := mapFirstNonEmpty(item.Progress, item.Result, item.Prompt)
		if strings.TrimSpace(item.Status) == "" && strings.TrimSpace(item.Result) == "" &&
			strings.TrimSpace(item.CompletedAt) == "" {
			status = "running"
			detail = mapFirstNonEmpty(item.Progress, item.Prompt)
		}
		return []canvasapi.PatchEvent{{
			Kind:   "activity",
			Status: status,
			Title:  mapFirstNonEmpty(item.Title, "Subagent"),
			Detail: mapTruncateRunes(detail, 500),
			Tool:   "subagent",
			TaskID: item.SubagentID,
			TS:     ts,
		}}

	case "system_notice":
		return []canvasapi.PatchEvent{{
			Kind:   "activity",
			Status: "info",
			Title:  mapFirstNonEmpty(item.Title, item.Level, "Notice"),
			Detail: item.Message,
			TS:     ts,
		}}

	case "run_interrupt_request":
		return []canvasapi.PatchEvent{{
			Kind:   "activity",
			Status: "running",
			Title:  mapFirstNonEmpty(item.Title, "Stop requested"),
			Detail: item.Message,
			TS:     ts,
		}}

	case "run_interrupt_result":
		return []canvasapi.PatchEvent{{
			Kind:   "activity",
			Status: "completed",
			Title:  mapFirstNonEmpty(item.Title, "Stopped"),
			Detail: item.Message,
			TS:     ts,
		}}

	case "checkpoint":
		detail := fmt.Sprintf("%d files changed", len(item.Files))
		if len(item.Files) == 0 {
			detail = ""
		}
		return []canvasapi.PatchEvent{{
			Kind:   "activity",
			Status: "completed",
			Title:  mapFirstNonEmpty(item.Title, "Checkpoint"),
			Detail: detail,
			TaskID: item.CheckpointID,
			TS:     ts,
		}}

	case "notification":
		return []canvasapi.PatchEvent{{
			Kind:   "activity",
			Status: "info",
			Title:  mapFirstNonEmpty(item.Title, "Notification"),
			Detail: mapFirstNonEmpty(item.Summary, item.Detail, item.Message),
			TS:     ts,
		}}

	case "handoff":
		return []canvasapi.PatchEvent{{
			Kind:   "activity",
			Status: "completed",
			Title:  mapFirstNonEmpty(item.Title, "Context handoff"),
			Detail: mapFirstNonEmpty(item.Summary, item.Strategy, item.ToModel),
			TS:     ts,
		}}

	case "fork":
		return []canvasapi.PatchEvent{{
			Kind:   "activity",
			Status: "completed",
			Title:  mapFirstNonEmpty(item.Title, "Thread forked"),
			TaskID: item.TargetThreadID,
			TS:     ts,
		}}

	case "thread_created":
		return []canvasapi.PatchEvent{{
			Kind:   "activity",
			Status: "completed",
			Title:  mapFirstNonEmpty(item.Title, "Subthread started"),
			Detail: item.TargetModel,
			TaskID: item.TargetThreadID,
			TS:     ts,
		}}
	}
	return nil
}

func buildQuestionRequestMap(item ProjectionTurnItem, threadID string) (string, map[string]any) {
	title := "Question"
	if len(item.Questions) == 1 {
		title = mapFirstNonEmpty(item.Questions[0].Header, item.Questions[0].Question, title)
	}
	fields := make([]map[string]any, 0, len(item.Questions))
	for i, q := range item.Questions {
		key := mapFirstNonEmpty(q.ID, q.Header, fmt.Sprintf("q%d", i))
		fieldType := "text"
		options := make([]map[string]any, 0, len(q.Options))
		if len(q.Options) > 0 {
			fieldType = "select"
			if q.MultiSelect != nil && *q.MultiSelect {
				fieldType = "multiselect"
			}
			for _, opt := range q.Options {
				value := mapFirstNonEmpty(opt.Value, opt.Label)
				option := map[string]any{
					"value": value,
					"label": mapFirstNonEmpty(opt.Label, value),
				}
				if strings.TrimSpace(opt.Description) != "" {
					option["description"] = opt.Description
				}
				options = append(options, option)
			}
		}
		field := map[string]any{
			"key":         key,
			"title":       mapFirstNonEmpty(q.Header, q.Question),
			"description": q.Question,
			"type":        fieldType,
		}
		if len(options) > 0 {
			field["options"] = options
		}
		if q.Required != nil {
			field["required"] = *q.Required
		} else {
			field["required"] = true
		}
		if q.AllowCustomAnswer != nil {
			field["custom"] = *q.AllowCustomAnswer
		}
		if strings.TrimSpace(q.InitialAnswer) != "" {
			field["default"] = q.InitialAnswer
		}
		fields = append(fields, field)
	}
	request := map[string]any{
		"id":     item.RequestID,
		"title":  title,
		"fields": fields,
	}
	if sid := mapFirstNonEmpty(item.ThreadID, threadID); sid != "" {
		request["session_id"] = sid
	}
	return title, request
}

func mapUserInputRequestEvent(item ProjectionTurnItem, ts int64) canvasapi.PatchEvent {
	title, request := buildQuestionRequestMap(item, "")
	detail := item.Title
	if detail == "" && len(item.Questions) > 0 {
		detail = item.Questions[0].Question
	}
	ev := canvasapi.PatchEvent{
		Kind:   "question",
		Status: "pending",
		Title:  title,
		Detail: detail,
		Tool:   "question",
		TaskID: item.RequestID,
		TS:     ts,
	}
	return mapApplyJSONFields(ev, map[string]any{"question": request})
}

func buildPermissionRequestMap(item ProjectionTurnItem, threadID string) (string, map[string]any) {
	message := mapFirstNonEmpty(item.Prompt, item.Reason, item.Title)
	action := mapFirstNonEmpty(item.RequestKind, "approval")
	permission := map[string]any{
		"id":      item.RequestID,
		"action":  action,
		"message": message,
	}
	if sid := mapFirstNonEmpty(item.ThreadID, threadID); sid != "" {
		permission["session_id"] = sid
	}
	save := make([]string, 0, len(item.Options))
	for _, opt := range item.Options {
		decision := strings.ToLower(strings.TrimSpace(opt.Decision))
		if decision == "acceptforsession" || decision == "acceptalways" {
			if label := mapFirstNonEmpty(opt.Label, opt.Decision); label != "" {
				save = append(save, label)
			}
		}
	}
	if len(save) > 0 {
		permission["save"] = save
	}
	return message, permission
}

func mapApprovalRequestEvent(item ProjectionTurnItem, ts int64) canvasapi.PatchEvent {
	message, permission := buildPermissionRequestMap(item, "")
	ev := canvasapi.PatchEvent{
		Kind:   "permission",
		Status: "pending",
		Title:  mapFirstNonEmpty(item.Title, "Approval required"),
		Detail: message,
		Tool:   "permission",
		TaskID: item.RequestID,
		TS:     ts,
	}
	return mapApplyJSONFields(ev, map[string]any{"permission": permission})
}

func mapCommandExecutionEvent(item ProjectionTurnItem, ts int64) canvasapi.PatchEvent {
	command := mapRawString(item.Input)
	output := mapRawString(item.Output)
	hasOutput := !mapRawEmpty(item.Output) || item.ExitCode != nil || strings.TrimSpace(item.CompletedAt) != ""
	running := mapToolItemRunning(item, hasOutput)
	kind := "tool_end"
	status := mapCompletionStatus(item)
	if running {
		kind = "tool_start"
		status = "running"
	}
	title := mapFirstNonEmpty(item.Title, item.Description, mapTruncateRunes(command, 80), "Command")
	detail := mapFirstNonEmpty(item.Description, item.Title, command)
	ev := canvasapi.PatchEvent{
		Kind:     kind,
		Status:   status,
		Tool:     "bash",
		ToolKind: "execute",
		Title:    title,
		Detail:   detail,
		TaskID:   item.ID,
		TS:       ts,
	}
	exec := map[string]any{
		"command":   command,
		"output":    output,
		"running":   running,
		"truncated": item.OutputOmitted,
	}
	if item.ExitCode != nil {
		exec["exit_code"] = *item.ExitCode
	}
	return mapApplyJSONFields(ev, map[string]any{"exec": exec})
}

func mapFileChangeEvent(item ProjectionTurnItem, ts int64) canvasapi.PatchEvent {
	fileName := strings.TrimSpace(item.FileName)
	operation := strings.ToLower(strings.TrimSpace(item.Operation))
	if len(item.Changes) > 0 {
		if fileName == "" {
			fileName = strings.TrimSpace(item.Changes[0].Path)
		}
		if operation == "" {
			operation = strings.ToLower(strings.TrimSpace(item.Changes[0].Operation))
		}
	}
	if operation == "" {
		operation = "edit"
	}
	toolKind := "edit"
	switch operation {
	case "delete":
		toolKind = "delete"
	case "move":
		toolKind = "move"
	}
	hasDiff := strings.TrimSpace(item.DiffStr) != "" || item.Additions != nil ||
		item.Deletions != nil || item.OldStr != "" || item.NewStr != ""
	running := mapToolItemRunning(item, hasDiff)
	kind := "tool_end"
	status := mapCompletionStatus(item)
	if running {
		kind = "tool_start"
		status = "running"
	}
	title := mapFirstNonEmpty(item.Title, mapFileChangeTitle(operation, fileName))
	detail := mapFirstNonEmpty(item.DiffStr, item.FileName)
	ev := canvasapi.PatchEvent{
		Kind:     kind,
		Status:   status,
		Tool:     "edit",
		ToolKind: toolKind,
		Title:    title,
		Detail:   detail,
		TaskID:   item.ID,
		TS:       ts,
	}
	edit := map[string]any{
		"path":      fileName,
		"operation": operation,
	}
	if strings.TrimSpace(item.DiffStr) != "" {
		edit["diff"] = item.DiffStr
	}
	if strings.TrimSpace(item.OldStr) != "" {
		edit["old_text"] = item.OldStr
	}
	if strings.TrimSpace(item.NewStr) != "" {
		edit["new_text"] = item.NewStr
	}
	if item.Additions != nil {
		edit["adds"] = *item.Additions
	}
	if item.Deletions != nil {
		edit["dels"] = *item.Deletions
	}
	ev = mapApplyJSONFields(ev, map[string]any{"edit": edit})
	if fileName != "" {
		ev = mapApplyJSONFields(ev, map[string]any{
			"locations": []map[string]any{{"path": fileName}},
		})
	}
	return ev
}

func mapFileChangeTitle(operation, fileName string) string {
	label := "Edit"
	switch operation {
	case "create":
		label = "Create"
	case "delete":
		label = "Delete"
	case "move":
		label = "Move"
	}
	if strings.TrimSpace(fileName) == "" {
		return label
	}
	return label + " " + fileName
}

func mapFileSearchEvent(item ProjectionTurnItem, ts int64) canvasapi.PatchEvent {
	hasResults := !mapRawEmpty(item.Results)
	running := mapToolItemRunning(item, hasResults)
	kind := "tool_end"
	status := mapCompletionStatus(item)
	if running {
		kind = "tool_start"
		status = "running"
	}
	pattern := strings.TrimSpace(item.Pattern)
	title := mapFirstNonEmpty(item.Title, mapPrefixedTitle("Search", pattern))
	ev := canvasapi.PatchEvent{
		Kind:     kind,
		Status:   status,
		Tool:     "search",
		ToolKind: "search",
		Title:    title,
		Detail:   pattern,
		TaskID:   item.ID,
		TS:       ts,
	}
	return ev
}

func mapWebSearchEvent(item ProjectionTurnItem, ts int64) canvasapi.PatchEvent {
	query := strings.Join(item.Patterns, ", ")
	hasResults := !mapRawEmpty(item.Results)
	running := mapToolItemRunning(item, hasResults)
	kind := "tool_end"
	status := mapCompletionStatus(item)
	if running {
		kind = "tool_start"
		status = "running"
	}
	title := mapFirstNonEmpty(item.Title, mapPrefixedTitle("Web search", query))
	return canvasapi.PatchEvent{
		Kind:     kind,
		Status:   status,
		Tool:     "web_search",
		ToolKind: "fetch",
		Title:    title,
		Detail:   query,
		TaskID:   item.ID,
		TS:       ts,
	}
}

func mapPrefixedTitle(prefix, value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return prefix
	}
	return prefix + ": " + value
}

func mapDynamicToolEvent(item ProjectionTurnItem, ts int64) canvasapi.PatchEvent {
	toolName := mapFirstNonEmpty(item.ToolName, "tool")
	hasOutput := !mapRawEmpty(item.Output)
	running := mapToolItemRunning(item, hasOutput)
	kind := "tool_end"
	status := mapCompletionStatus(item)
	if running {
		kind = "tool_start"
		status = "running"
	}
	detail := mapTruncateRunes(mapRawString(item.Input), 500)
	if !running && hasOutput {
		detail = mapTruncateRunes(mapRawString(item.Output), 500)
	}
	return canvasapi.PatchEvent{
		Kind:     kind,
		Status:   status,
		Tool:     toolName,
		ToolKind: "other",
		Title:    mapFirstNonEmpty(item.Title, toolName),
		Detail:   detail,
		TaskID:   item.ID,
		TS:       ts,
	}
}

func mapMessageStatus(item ProjectionTurnItem) string {
	if strings.TrimSpace(item.Status) != "" {
		return mapNormalizeStatus(item.Status, "completed")
	}
	if item.Streaming != nil {
		if *item.Streaming {
			return "running"
		}
		return "completed"
	}
	return "completed"
}

func mapTurnItemStatusOr(item ProjectionTurnItem, fallback string) string {
	if strings.TrimSpace(item.Status) == "" {
		return fallback
	}
	return mapNormalizeStatus(item.Status, fallback)
}

func mapNormalizeStatus(raw, fallback string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "pending":
		return "pending"
	case "running", "in_progress", "progress", "waiting", "starting", "preparing":
		return "running"
	case "completed", "complete", "done", "finish", "succeeded", "success":
		return "completed"
	case "failed", "failure", "error":
		return "failed"
	case "cancelled", "canceled", "interrupted":
		return "cancelled"
	case "idle", "info":
		return fallback
	default:
		return fallback
	}
}

func mapToolItemRunning(item ProjectionTurnItem, hasOutput bool) bool {
	switch strings.ToLower(strings.TrimSpace(item.Status)) {
	case "pending", "running", "in_progress", "waiting", "starting", "preparing":
		return true
	case "completed", "failed", "error", "cancelled", "canceled", "interrupted", "idle":
		return false
	}
	if strings.TrimSpace(item.CompletedAt) != "" || hasOutput {
		return false
	}
	return true
}

func mapCompletionStatus(item ProjectionTurnItem) string {
	status := "completed"
	if strings.TrimSpace(item.Status) != "" {
		status = mapNormalizeStatus(item.Status, "completed")
	}
	if status == "failed" {
		return "failed"
	}
	if item.OutputIndicatesFailure {
		return "failed"
	}
	if item.ExitCode != nil && *item.ExitCode != 0 {
		return "failed"
	}
	return status
}

func mapTodoStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "running", "in_progress", "active":
		return "in_progress"
	case "completed", "done":
		return "completed"
	default:
		return "pending"
	}
}

func mapRawEmpty(raw json.RawMessage) bool {
	trimmed := strings.TrimSpace(string(raw))
	return trimmed == "" || trimmed == "null"
}

func mapRawString(raw json.RawMessage) string {
	if mapRawEmpty(raw) {
		return ""
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err == nil {
			return s
		}
	}
	return trimmed
}

func mapUnixMillis(item ProjectionTurnItem) int64 {
	for _, raw := range []string{item.UpdatedAt, item.StartedAt, item.CompletedAt} {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if parsed, err := time.Parse(time.RFC3339Nano, raw); err == nil {
			return parsed.UnixMilli()
		}
		if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
			return parsed.UnixMilli()
		}
	}
	return 0
}
