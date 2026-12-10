package canvasacp

import (
	"encoding/json"
	"strings"
)

// extractTodosFromTool recognizes todo-write tools across providers and
// returns normalized TodoItems.
func extractTodosFromTool(tool string, input map[string]json.RawMessage) ([]TodoItem, bool) {
	n := normalizeForEditMatch(tool)
	switch n {
	case "todowrite", "todo_write", "todo", "todos", "updatetodos", "update_todos",
		"update_steps", "task_update", "set_tasks":
		// recognized below
	default:
		ln := strings.ToLower(n)
		if !strings.Contains(ln, "todo") && !strings.Contains(ln, "update_steps") {
			return nil, false
		}
	}
	if len(input) == 0 {
		return nil, false
	}
	// Antigravity update_steps: steps: [{title, status}].
	if raw, ok := firstKeyRaw(input, "steps", "Steps"); ok {
		if todos, ok := decodeStepsArray(raw); ok {
			return todos, true
		}
	}
	// Generic: todos / todo / items / tasks arrays.
	for _, key := range []string{"todos", "Todos", "todo", "Todo", "items", "Items", "tasks", "Tasks"} {
		if raw, ok := firstKeyRaw(input, key); ok {
			if todos, ok := decodeTodoArray(raw); ok {
				return todos, true
			}
		}
	}
	return nil, false
}

func decodeStepsArray(raw json.RawMessage) ([]TodoItem, bool) {
	var arr []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &arr); err != nil || len(arr) == 0 {
		return nil, false
	}
	out := make([]TodoItem, 0, len(arr))
	for i, m := range arr {
		content := getFirstStringCaseVaried(m, "title", "Title", "content", "Content", "text", "Text", "task", "Task")
		if strings.TrimSpace(content) == "" {
			continue
		}
		statusRaw := getFirstStringCaseVaried(m, "status", "Status", "state", "State")
		status, cancelled := normalizeTodoStatus(statusRaw)
		id := getFirstStringCaseVaried(m, "id", "ID", "key", "Key")
		if id == "" {
			id = "step-" + itoa(i+1)
		}
		out = append(out, TodoItem{
			ID:        strings.TrimSpace(id),
			Content:   strings.TrimSpace(content),
			Status:    status,
			Cancelled: cancelled,
		})
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

func decodeTodoArray(raw json.RawMessage) ([]TodoItem, bool) {
	var arr []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &arr); err != nil || len(arr) == 0 {
		return nil, false
	}
	out := make([]TodoItem, 0, len(arr))
	for _, m := range arr {
		content := getFirstStringCaseVaried(m, "content", "Content", "title", "Title", "text", "Text", "task", "Task")
		if strings.TrimSpace(content) == "" {
			continue
		}
		statusRaw := getFirstStringCaseVaried(m, "status", "Status", "state", "State")
		status, cancelled := normalizeTodoStatus(statusRaw)
		out = append(out, TodoItem{
			ID:         strings.TrimSpace(getFirstStringCaseVaried(m, "id", "ID", "key", "Key")),
			Content:    strings.TrimSpace(content),
			ActiveForm: strings.TrimSpace(getFirstStringCaseVaried(m, "activeForm", "active_form", "ActiveForm")),
			Status:     status,
			Priority:   strings.TrimSpace(getFirstStringCaseVaried(m, "priority", "Priority")),
			Cancelled:  cancelled,
		})
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

func normalizeTodoStatus(s string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "pending", "todo", "queued", "not_started", "not-started":
		return "pending", false
	case "in_progress", "in-progress", "inprogress", "active", "running", "doing":
		return "in_progress", false
	case "completed", "complete", "done", "finished", "success":
		return "completed", false
	case "cancelled", "canceled", "skipped", "removed":
		return "completed", true
	default:
		return "pending", false
	}
}

// extractFocusFromTool recognizes update_focus tools.
func extractFocusFromTool(tool string, input map[string]json.RawMessage) (string, bool) {
	n := normalizeForEditMatch(tool)
	ln := strings.ToLower(n)
	if ln != "update_focus" && ln != "updatefocus" && ln != "focus" && !strings.Contains(ln, "update_focus") {
		return "", false
	}
	if len(input) == 0 {
		return "", false
	}
	focus := getFirstStringCaseVaried(input, "focus", "Focus", "text", "Text", "content", "Content", "task", "Task")
	if strings.TrimSpace(focus) == "" {
		return "", false
	}
	return strings.TrimSpace(focus), true
}

// decodeTodoKeys finds the first todo array among the known key aliases.
func decodeTodoKeys(obj map[string]json.RawMessage) ([]TodoItem, bool) {
	for _, key := range []string{"todos", "Todos", "todo", "items", "tasks"} {
		raw := obj[key]
		if len(raw) == 0 {
			continue
		}
		if todos, ok := decodeTodoArray(raw); ok {
			return todos, true
		}
	}
	return nil, false
}

// decodeTodoEnvelope decodes a nested todo envelope, which is either an object
// holding a todo array or a bare todo array encoding.
func decodeTodoEnvelope(raw json.RawMessage) ([]TodoItem, bool) {
	var inner map[string]json.RawMessage
	if err := json.Unmarshal(raw, &inner); err != nil {
		return decodeTodoArray(raw)
	}
	if todos, ok := decodeTodoKeys(inner); ok {
		return todos, true
	}
	// properties may itself be a todo array encoding.
	return decodeTodoArray(raw)
}

// decodeOpenCodeTodoUpdated decodes OpenCode SSE todo.updated payloads.
func decodeOpenCodeTodoUpdated(data json.RawMessage) ([]TodoItem, bool) {
	if len(data) == 0 {
		return nil, false
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil, false
	}
	// Top-level todos array, or under properties/data.
	if todos, ok := decodeTodoKeys(obj); ok {
		return todos, true
	}
	for _, key := range []string{"properties", "data", "payload", "todo"} {
		if raw := obj[key]; len(raw) > 0 {
			if todos, ok := decodeTodoEnvelope(raw); ok {
				return todos, true
			}
		}
	}
	return nil, false
}
