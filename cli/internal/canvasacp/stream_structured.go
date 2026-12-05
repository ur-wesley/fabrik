package canvasacp

import (
	"encoding/json"
	"strings"
)

// structuredFieldSizeCap caps Edit/Exec string fields at 16 KiB (rune-safe).
const structuredFieldSizeCap = 16384

// classifyToolKind maps normalized tool names across Claude, OpenCode, Cursor
// and Antigravity to ACP ToolKind constants.
func classifyToolKind(tool string) string {
	n := normalizeArtifactToolName(tool)
	// Strip Cursor nested wrapper suffixes: readToolCall -> read.
	// normalizeArtifactToolName already lowercases.
	for _, suffix := range []string{"_tool_call", "toolcall", "tool_call"} {
		if strings.HasSuffix(n, suffix) && len(n) > len(suffix) {
			n = strings.TrimSuffix(n, suffix)
			break
		}
	}
	n = strings.TrimSpace(n)
	switch n {
	case "read", "read_file", "view", "view_file", "cat", "open", "show", "show_file",
		"display", "viewfile", "readfile", "open_file":
		return ToolKindRead
	case "edit", "edit_file", "write", "write_file", "write_to_file", "create", "create_file",
		"multi_edit", "multiedit", "strreplace", "str_replace", "str_replace_editor",
		"replace", "replace_file_content", "multi_replace_file_content",
		"patch", "apply_patch", "notebook_edit", "notebookedit", "notebook":
		return ToolKindEdit
	case "delete", "delete_file", "remove", "rm", "unlink", "trash", "remove_file":
		return ToolKindDelete
	case "move", "rename", "mv", "relocate", "move_file", "rename_file":
		return ToolKindMove
	case "search", "grep", "glob", "find", "ls", "list", "list_files", "list_dir",
		"websearch", "web_search", "code_search", "codesearch", "query", "rg",
		"glob_search", "grep_search", "search_files", "listfiles":
		return ToolKindSearch
	case "bash", "sh", "shell", "exec", "execute", "run", "terminal", "command",
		"run_command", "runcommand", "run_in_terminal", "cmd", "commandline",
		"bashoutput", "shellout", "run_shell":
		return ToolKindExecute
	case "fetch", "curl", "wget", "webfetch", "web_fetch", "http", "http_get",
		"fetch_url", "web_fetch_url", "httprequest", "urlfetch":
		return ToolKindFetch
	case "think", "thinking", "plan", "todo", "todos", "todowrite", "todo_write",
		"updatetodos", "update_todos", "update_steps", "update_focus", "focus",
		"reflect", "memory", "notebook_think":
		return ToolKindThink
	default:
		// Substring fallbacks for provider-specific compound names.
		if strings.Contains(n, "todowrite") || strings.Contains(n, "todo_write") ||
			strings.Contains(n, "updatetodos") || strings.Contains(n, "update_steps") ||
			strings.Contains(n, "update_focus") {
			return ToolKindThink
		}
		if strings.Contains(n, "mcp") || strings.Contains(n, "canvas_") {
			return ToolKindOther
		}
		if strings.Contains(n, "bash") || strings.Contains(n, "shell") ||
			strings.Contains(n, "terminal") || strings.Contains(n, "exec") ||
			strings.Contains(n, "command") {
			// Avoid misclassifying question/permission flows.
			if n == "askuserquestion" || n == "question" {
				return ToolKindOther
			}
			return ToolKindExecute
		}
		if strings.Contains(n, "grep") || strings.Contains(n, "glob") ||
			strings.Contains(n, "search") || strings.Contains(n, "find") {
			return ToolKindSearch
		}
		if strings.Contains(n, "edit") || strings.Contains(n, "write") ||
			strings.Contains(n, "patch") || strings.Contains(n, "replace") ||
			strings.Contains(n, "strreplace") {
			return ToolKindEdit
		}
		if strings.Contains(n, "read") || strings.Contains(n, "view") || strings.Contains(n, "cat") {
			return ToolKindRead
		}
		if strings.Contains(n, "fetch") || strings.Contains(n, "curl") || strings.Contains(n, "wget") {
			return ToolKindFetch
		}
		return ToolKindOther
	}
}

// getFirstStringCaseVaried returns the first non-empty string value for keys,
// trying exact keys first (getJSONString is case-sensitive).
func getFirstStringCaseVaried(m map[string]json.RawMessage, keys ...string) string {
	if len(m) == 0 {
		return ""
	}
	if s := getJSONString(m, keys...); s != "" {
		return s
	}
	// Fallback: case-insensitive scan.
	lower := make(map[string]string, len(keys))
	for _, k := range keys {
		lower[strings.ToLower(k)] = k
	}
	for mk, rv := range m {
		if _, ok := lower[strings.ToLower(mk)]; !ok {
			continue
		}
		var s string
		if err := json.Unmarshal(rv, &s); err == nil && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

func getToolPath(m map[string]json.RawMessage) string {
	return getFirstStringCaseVaried(m,
		"Path", "file_path", "filePath", "path", "file", "filename", "filepath",
		"TargetFile", "target_file", "destination", "uri", "notebook", "File",
		"FilePath", "file_name", "fileName")
}

func parseToolInt(m map[string]json.RawMessage, keys ...string) (int, bool) {
	for _, k := range keys {
		raw, ok := m[k]
		if !ok {
			continue
		}
		if f, ok := parseTimeNumber(raw); ok {
			return int(f), true
		}
	}
	// Case-insensitive fallback.
	lower := map[string]bool{}
	for _, k := range keys {
		lower[strings.ToLower(k)] = true
	}
	for mk, raw := range m {
		if !lower[strings.ToLower(mk)] {
			continue
		}
		if f, ok := parseTimeNumber(raw); ok {
			return int(f), true
		}
	}
	return 0, false
}

func capStructuredString(s string) (string, bool) {
	r := []rune(s)
	if len(r) <= structuredFieldSizeCap {
		return s, false
	}
	return string(r[:structuredFieldSizeCap]), true
}

func isEditLikeTool(normalized string) bool {
	switch normalized {
	case "edit", "edit_file", "write", "write_file", "write_to_file", "create_file",
		"multi_edit", "multiedit", "strreplace", "str_replace", "str_replace_editor",
		"replace", "replace_file_content", "multi_replace_file_content",
		"patch", "apply_patch", "notebook_edit", "notebookedit":
		return true
	default:
		return false
	}
}

func normalizeForEditMatch(tool string) string {
	n := normalizeArtifactToolName(tool)
	for _, suffix := range []string{"_tool_call", "toolcall", "tool_call"} {
		if strings.HasSuffix(n, suffix) && len(n) > len(suffix) {
			n = strings.TrimSuffix(n, suffix)
			break
		}
	}
	return n
}

// extractToolEdit builds a structured edit event from provider tool inputs.
// metaDiff carries a provider-supplied diff (e.g. OpenCode metadata.diff or
// Cursor apply_patch payload); when empty and old/new text exists a unified
// diff is synthesized.
func extractToolEdit(tool string, input map[string]json.RawMessage, metaDiff string) *ToolEditEvent {
	n := normalizeForEditMatch(tool)
	editLike := isEditLikeTool(n)
	if !editLike {
		// Substring fallback so namespaced variants still match.
		ln := strings.ToLower(n)
		if strings.Contains(ln, "edit") || strings.Contains(ln, "write") ||
			strings.Contains(ln, "patch") || strings.Contains(ln, "replace") ||
			strings.Contains(ln, "strreplace") || strings.Contains(ln, "notebook") {
			editLike = true
		}
	}
	if !editLike {
		return nil
	}
	path := getToolPath(input)
	// Antigravity edit_file may carry the file path under Target* keys when no
	// explicit path key exists; only treat Target as a path when it looks like
	// one (short, single-line, with a path separator or extension).
	if path == "" {
		if t := getFirstStringCaseVaried(input, "TargetFile", "Target", "target"); t != "" {
			if looksLikePath(t) {
				path = strings.TrimSpace(t)
			}
		}
	}

	oldText, newText := extractEditOldNew(input)
	startLine, _ := parseToolInt(input, "StartLine", "start_line", "startLine", "line", "Line", "line_number", "LineNumber", "offset", "Offset")
	// offset is 0-based in some providers; keep raw value (omitempty hides 0).

	operation := "update"
	switch n {
	case "write", "write_file", "write_to_file", "create_file", "create":
		operation = "create"
	}

	metaDiff = strings.TrimSpace(metaDiff)
	var diff string
	var adds, dels int
	if metaDiff != "" {
		diff = metaDiff
		adds, dels = countDiffLines(diff)
	} else {
		if strings.TrimSpace(oldText) == "" && strings.TrimSpace(newText) == "" {
			return nil
		}
		diff, adds, dels = buildUnifiedDiff(path, oldText, newText, startLine)
	}
	if path == "" && strings.TrimSpace(oldText) == "" && strings.TrimSpace(newText) == "" && strings.TrimSpace(diff) == "" {
		return nil
	}
	ev := &ToolEditEvent{
		Path:      strings.TrimSpace(path),
		Operation: operation,
		Adds:      adds,
		Dels:      dels,
		StartLine: startLine,
	}
	var truncated bool
	if diff != "" {
		if c, cut := capStructuredString(diff); cut {
			diff = c
			truncated = true
		}
		ev.Diff = diff
	}
	if oldText != "" {
		if c, cut := capStructuredString(oldText); cut {
			oldText = c
			truncated = true
		}
		ev.OldText = oldText
	}
	if newText != "" {
		if c, cut := capStructuredString(newText); cut {
			newText = c
			truncated = true
		}
		ev.NewText = newText
	}
	ev.Truncated = truncated
	return ev
}

func looksLikePath(s string) bool {
	t := strings.TrimSpace(s)
	if t == "" || strings.Contains(t, "\n") || len([]rune(t)) > 512 {
		return false
	}
	if strings.Contains(t, "/") || strings.Contains(t, "\\") {
		return true
	}
	// Single filename with extension.
	if strings.Contains(t, ".") && !strings.Contains(t, " ") {
		return true
	}
	return false
}

func extractEditOldNew(input map[string]json.RawMessage) (string, string) {
	if len(input) == 0 {
		return "", ""
	}
	// Multi-edit batches: "edits" / "Edits" arrays.
	if raw, ok := firstKeyRaw(input, "edits", "Edits", "EDITS"); ok && len(raw) > 0 {
		if olds, news, ok := extractEditsArray(raw); ok {
			return strings.Join(olds, "\n"), strings.Join(news, "\n")
		}
	}
	oldText := getFirstStringCaseVaried(input,
		"old_string", "oldString", "old_text", "OldText", "oldText",
		"TargetContent", "target_content", "Target", "target",
		"Original", "original", "oldContent", "old_content", "OldContent")
	newText := getFirstStringCaseVaried(input,
		"new_string", "newString", "new_text", "NewText", "newText",
		"ReplacementContent", "replacement_content", "Replacement", "replacement",
		"NewContent", "newContent", "new_content", "content", "Content", "text", "Text")
	// If Target looked like a path and was used as path, don't reuse it as old text.
	if path := getToolPath(input); path != "" {
		if t := getFirstStringCaseVaried(input, "Target", "target"); t != "" && t == path && oldText == path {
			oldText = ""
		}
	}
	return oldText, newText
}

func firstKeyRaw(m map[string]json.RawMessage, keys ...string) (json.RawMessage, bool) {
	for _, k := range keys {
		if raw, ok := m[k]; ok && len(raw) > 0 {
			return raw, true
		}
	}
	lower := map[string]bool{}
	for _, k := range keys {
		lower[strings.ToLower(k)] = true
	}
	for mk, raw := range m {
		if lower[strings.ToLower(mk)] && len(raw) > 0 {
			return raw, true
		}
	}
	return nil, false
}

func extractEditsArray(raw json.RawMessage) ([]string, []string, bool) {
	var arr []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &arr); err != nil || len(arr) == 0 {
		return nil, nil, false
	}
	var olds, news []string
	for _, em := range arr {
		o := getFirstStringCaseVaried(em,
			"old_string", "oldString", "old_text", "Target", "TargetContent", "target_content", "target")
		n := getFirstStringCaseVaried(em,
			"new_string", "newString", "new_text", "Replacement", "ReplacementContent", "replacement_content", "replacement")
		if o == "" && n == "" {
			continue
		}
		olds = append(olds, o)
		news = append(news, n)
	}
	if len(olds) == 0 && len(news) == 0 {
		return nil, nil, false
	}
	return olds, news, true
}

func countDiffLines(diff string) (adds, dels int) {
	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---") || strings.HasPrefix(line, "@@") {
			continue
		}
		if strings.HasPrefix(line, "+") {
			adds++
		} else if strings.HasPrefix(line, "-") {
			dels++
		}
	}
	return adds, dels
}

func buildUnifiedDiff(path, oldText, newText string, startLine int) (string, int, int) {
	oldLines := splitDiffLines(oldText)
	newLines := splitDiffLines(newText)
	// Common prefix.
	prefix := 0
	for prefix < len(oldLines) && prefix < len(newLines) && oldLines[prefix] == newLines[prefix] {
		prefix++
	}
	// Common suffix (non-overlapping with prefix).
	suffix := 0
	for suffix < len(oldLines)-prefix && suffix < len(newLines)-prefix &&
		oldLines[len(oldLines)-1-suffix] == newLines[len(newLines)-1-suffix] {
		suffix++
	}
	midOld := oldLines[prefix : len(oldLines)-suffix]
	midNew := newLines[prefix : len(newLines)-suffix]
	adds := len(midNew)
	dels := len(midOld)
	// Context: up to 3 lines of shared prefix/suffix as space lines.
	ctxBefore := prefix
	if ctxBefore > 3 {
		ctxBefore = 3
	}
	before := oldLines[prefix-ctxBefore : prefix]
	ctxAfter := suffix
	if ctxAfter > 3 {
		ctxAfter = 3
	}
	after := oldLines[len(oldLines)-suffix : len(oldLines)-suffix+ctxAfter]

	start := startLine
	if start <= 0 {
		start = 1
	}
	oldStart := start
	newStart := start
	// Adjust newStart when prefix trimmed: newStart tracks same base.
	_ = newStart
	var b strings.Builder
	if p := strings.TrimSpace(path); p != "" {
		b.WriteString("--- a/" + p + "\n")
		b.WriteString("+++ b/" + p + "\n")
	}
	b.WriteString("@@ -" + itoa(oldStart) + "," + itoa(len(oldLines)) +
		" +" + itoa(newStart) + "," + itoa(len(newLines)) + " @@\n")
	for _, l := range before {
		b.WriteString(" " + l + "\n")
	}
	for _, l := range midOld {
		b.WriteString("-" + l + "\n")
	}
	for _, l := range midNew {
		b.WriteString("+" + l + "\n")
	}
	for _, l := range after {
		b.WriteString(" " + l + "\n")
	}
	return strings.TrimSuffix(b.String(), "\n"), adds, dels
}

func splitDiffLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [32]byte
	pos := len(buf)
	for n > 0 {
		pos--
		buf[pos] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		pos--
		buf[pos] = '-'
	}
	return string(buf[pos:])
}

// extractToolExec builds a structured exec event for shell-like tools.
func extractToolExec(tool string, input map[string]json.RawMessage, output string, exitCode *int, durationMS int, running bool) *ToolExecEvent {
	n := normalizeForEditMatch(tool)
	if !isExecLikeTool(n) {
		return nil
	}
	cmd := getFirstStringCaseVaried(input,
		"command", "cmd", "CommandLine", "command_line", "Command", "script",
		"cmdline", "Cmd", "code", "Code")
	cwd := getFirstStringCaseVaried(input,
		"cwd", "Cwd", "workdir", "Workdir", "working_directory", "workingDirectory",
		"WorkingDirectory", "dir", "directory", "Directory")
	if strings.TrimSpace(cmd) == "" && strings.TrimSpace(output) == "" && exitCode == nil && !running {
		return nil
	}
	ev := &ToolExecEvent{
		Command:    cmd,
		Cwd:        cwd,
		DurationMS: durationMS,
		Running:    running,
	}
	if exitCode != nil {
		c := *exitCode
		ev.ExitCode = &c
	}
	if output != "" {
		if c, cut := capStructuredString(output); cut {
			output = c
			ev.Truncated = true
		}
		ev.Output = output
	}
	return ev
}

func isExecLikeTool(n string) bool {
	switch n {
	case "bash", "sh", "shell", "exec", "execute", "run", "terminal", "command",
		"run_command", "runcommand", "run_in_terminal", "cmd", "commandline",
		"bashoutput", "run_shell":
		return true
	default:
		ln := strings.ToLower(n)
		if strings.Contains(ln, "bash") || strings.Contains(ln, "shell") ||
			strings.Contains(ln, "terminal") || strings.Contains(ln, "run_command") ||
			strings.Contains(ln, "runcommand") {
			return true
		}
		if ln == "exec" || ln == "execute" || ln == "command" || ln == "cmd" {
			return true
		}
		return false
	}
}

// extractToolLocations extracts path + line range for read/edit/search tools.
func extractToolLocations(tool string, input map[string]json.RawMessage) []ToolLocation {
	if len(input) == 0 {
		return nil
	}
	kind := classifyToolKind(tool)
	switch kind {
	case ToolKindRead, ToolKindEdit, ToolKindSearch, ToolKindDelete, ToolKindMove:
	default:
		return nil
	}
	// Multi-path inputs.
	if raw, ok := firstKeyRaw(input, "files", "paths", "Files", "Paths"); ok {
		var arr []string
		if err := json.Unmarshal(raw, &arr); err == nil && len(arr) > 0 {
			start, _ := parseToolInt(input, "StartLine", "start_line", "startLine", "offset", "Offset", "line", "Line")
			end, _ := parseToolInt(input, "EndLine", "end_line", "endLine")
			if end == 0 {
				if limit, ok := parseToolInt(input, "limit", "Limit", "count", "num_lines", "NumLines"); ok && limit > 0 {
					if start > 0 {
						end = start + limit
					} else {
						end = limit
					}
				}
			}
			var out []ToolLocation
			for _, p := range arr {
				if strings.TrimSpace(p) == "" {
					continue
				}
				out = append(out, ToolLocation{Path: strings.TrimSpace(p), StartLine: start, EndLine: end})
			}
			if len(out) > 0 {
				return out
			}
		}
	}
	path := getToolPath(input)
	// Grep/search may carry the directory under different keys.
	if path == "" {
		path = getFirstStringCaseVaried(input, "directory", "Directory", "dir", "Dir", "cwd", "Cwd")
	}
	if strings.TrimSpace(path) == "" {
		return nil
	}
	start, _ := parseToolInt(input, "StartLine", "start_line", "startLine", "offset", "Offset", "line", "Line", "line_number", "LineNumber", "from", "From")
	end, _ := parseToolInt(input, "EndLine", "end_line", "endLine", "to", "To")
	if end == 0 {
		if limit, ok := parseToolInt(input, "limit", "Limit", "count", "Count", "num_lines", "NumLines", "max_lines"); ok && limit > 0 {
			if start > 0 {
				end = start + limit - 1
			} else {
				end = limit
			}
		}
	}
	return []ToolLocation{{Path: strings.TrimSpace(path), StartLine: start, EndLine: end}}
}
