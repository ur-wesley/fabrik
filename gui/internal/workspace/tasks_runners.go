package workspace

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
	"gopkg.in/yaml.v3"
)

var (
	justRecipeRe = regexp.MustCompile(`^([a-zA-Z][a-zA-Z0-9_-]*)(?:\s+[^:]*)?:(?:[^=]|$)`)
	justDocRe    = regexp.MustCompile(`^\[doc\(["'](.+)["']\)\]$`)
	makeTargetRe = regexp.MustCompile(`^([a-zA-Z0-9][a-zA-Z0-9_.-]*)\s*:(?:[^=]|$)`)
)

func parseMiseTasks(c *taskCollector, d taskDir) {
	candidates := []string{"mise.toml", ".mise.toml", "mise.local.toml"}
	if d.rel == "" {
		candidates = append(candidates, ".config/mise.toml", ".mise/config.toml")
	}
	for _, relCfg := range candidates {
		abs := filepath.Join(d.abs, filepath.FromSlash(relCfg))
		if !fileExists(abs) {
			continue
		}
		parseMiseTOMLFile(c, d, abs, joinRelPath(d.rel, relCfg))
	}

	taskDirs := []string{"mise/tasks", ".mise/tasks"}
	if d.rel == "" {
		taskDirs = append(taskDirs, ".config/mise/tasks")
	}
	for _, td := range taskDirs {
		parseMiseScriptDir(c, d, td)
	}
}

func parseMiseTOMLFile(c *taskCollector, d taskDir, absPath, srcRel string) {
	data, err := os.ReadFile(absPath) //nolint:gosec // walk-discovered task file
	if err != nil {
		return
	}
	var doc struct {
		Tasks map[string]any `toml:"tasks"`
	}
	if _, err := toml.Decode(string(data), &doc); err != nil {
		return
	}
	for name, rawVal := range doc.Tasks {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		item := RepoTaskItem{
			Name:       name,
			Runner:     "mise",
			RunnerBin:  "mise",
			Command:    "mise run " + name,
			SourceFile: srcRel,
			WorkingDir: d.rel,
		}
		switch v := rawVal.(type) {
		case string:
			item.RawCommand = v
		case map[string]any:
			hide, hideOK := v["hide"].(bool)
			if hideOK && hide {
				continue
			}
			item.Description = stringField(v, "description")
			item.Alias = stringSliceOrStrFirst(v["alias"])
			item.Depends = extractMiseDepends(v["depends"])
			item.RawCommand = extractMiseRun(v["run"])
			if item.RawCommand == "" && len(item.Depends) > 0 {
				item.RawCommand = "depends: " + strings.Join(item.Depends, ", ")
			}
		default:
			continue
		}
		c.add(item, "")
	}
}

func parseMiseScriptDir(c *taskCollector, d taskDir, relTaskDir string) {
	absTaskDir := filepath.Join(d.abs, filepath.FromSlash(relTaskDir))
	entries, err := os.ReadDir(absTaskDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		name := entry.Name()
		full := filepath.Join(absTaskDir, name)
		desc := readMiseScriptDescription(full)
		c.add(RepoTaskItem{
			Name:        name,
			Runner:      "mise",
			RunnerBin:   "mise",
			Command:     "mise run " + name,
			RawCommand:  joinRelPath(relTaskDir, name),
			Description: desc,
			SourceFile:  joinRelPath(d.rel, joinRelPath(relTaskDir, name)),
			WorkingDir:  d.rel,
		}, "")
	}
}

func readMiseScriptDescription(path string) string {
	data, err := os.ReadFile(path) //nolint:gosec // walk-discovered script path
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	for i, line := range lines {
		if i > 20 {
			break
		}
		trimmed := strings.TrimSpace(line)
		if idx := strings.Index(trimmed, "description="); idx >= 0 && strings.Contains(trimmed, "MISE") {
			val := strings.TrimSpace(trimmed[idx+len("description="):])
			return strings.Trim(val, `"'`)
		}
	}
	return ""
}

func extractMiseRun(val any) string {
	switch r := val.(type) {
	case string:
		return r
	case []any:
		var parts []string
		for _, el := range r {
			if s, ok := el.(string); ok && strings.TrimSpace(s) != "" {
				parts = append(parts, strings.TrimSpace(s))
			}
		}
		return strings.Join(parts, " && ")
	default:
		return ""
	}
}

func extractMiseDepends(val any) []string {
	arr, ok := val.([]any)
	if !ok {
		return nil
	}
	var deps []string
	for _, el := range arr {
		switch d := el.(type) {
		case string:
			if strings.TrimSpace(d) != "" {
				deps = append(deps, strings.TrimSpace(d))
			}
		case map[string]any:
			if taskName := stringField(d, "task"); taskName != "" {
				deps = append(deps, taskName)
			}
		}
	}
	return deps
}

func stringField(m map[string]any, key string) string {
	v, ok := m[key].(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(v)
}

func stringSliceOrStrFirst(val any) string {
	switch v := val.(type) {
	case string:
		return strings.TrimSpace(v)
	case []any:
		for _, el := range v {
			if s, ok := el.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func parseJustTasks(c *taskCollector, d taskDir) {
	abs, name, ok := firstExistingFile(d.abs, "justfile", "Justfile", ".justfile")
	if !ok {
		return
	}
	data, err := os.ReadFile(abs) //nolint:gosec // walk-discovered task file
	if err != nil {
		return
	}
	srcRel := joinRelPath(d.rel, name)
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")

	var pendingComment string
	pendingPrivate := false
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			pendingComment = ""
			pendingPrivate = false
			continue
		}
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			pendingComment = strings.TrimSpace(strings.TrimPrefix(trimmed, "#"))
			continue
		}
		if strings.HasPrefix(trimmed, "[") {
			if strings.Contains(trimmed, "private") {
				pendingPrivate = true
			}
			if m := justDocRe.FindStringSubmatch(trimmed); len(m) == 2 {
				pendingComment = m[1]
			}
			continue
		}
		if strings.Contains(trimmed, ":=") ||
			strings.HasPrefix(trimmed, "alias ") ||
			strings.HasPrefix(trimmed, "set ") ||
			strings.HasPrefix(trimmed, "export ") ||
			strings.HasPrefix(trimmed, "import") ||
			strings.HasPrefix(trimmed, "mod ") {
			pendingComment = ""
			pendingPrivate = false
			continue
		}
		m := justRecipeRe.FindStringSubmatch(line)
		if len(m) < 2 {
			pendingComment = ""
			pendingPrivate = false
			continue
		}
		recipeName := m[1]
		if pendingPrivate || strings.HasPrefix(recipeName, "_") {
			pendingComment = ""
			pendingPrivate = false
			continue
		}
		body := collectJustRecipeBody(lines, i)
		c.add(justRecipeTask(recipeName, body, pendingComment, srcRel, d.rel), "")
		pendingComment = ""
		pendingPrivate = false
	}
}

// collectJustRecipeBody gathers indented recipe lines following lines[i].
func collectJustRecipeBody(lines []string, i int) []string {
	var body []string
	for j := i + 1; j < len(lines); j++ {
		next := lines[j]
		if strings.TrimSpace(next) == "" {
			continue
		}
		if !strings.HasPrefix(next, " ") && !strings.HasPrefix(next, "\t") {
			break
		}
		cmdLine := strings.TrimSpace(next)
		cmdLine = strings.TrimLeft(cmdLine, "@-")
		if cmdLine != "" && !strings.HasPrefix(cmdLine, "#") {
			body = append(body, cmdLine)
		}
	}
	return body
}

// justRecipeTask builds the RepoTaskItem for one just recipe.
func justRecipeTask(recipeName string, body []string, comment, srcRel, rel string) RepoTaskItem {
	return RepoTaskItem{
		Name:        recipeName,
		Runner:      "just",
		RunnerBin:   "just",
		Command:     "just " + recipeName,
		RawCommand:  strings.Join(body, " && "),
		Description: comment,
		SourceFile:  srcRel,
		WorkingDir:  rel,
	}
}

type rawTaskfileDoc struct {
	Tasks map[string]yaml.Node `yaml:"tasks"`
}

type rawTaskfileEntry struct {
	Desc     string `yaml:"desc"`
	Summary  string `yaml:"summary"`
	Label    string `yaml:"label"`
	Cmd      string `yaml:"cmd"`
	Cmds     []any  `yaml:"cmds"`
	Internal bool   `yaml:"internal"`
}

func parseTaskfileTasks(c *taskCollector, d taskDir) {
	abs, name, ok := firstExistingFile(d.abs, "Taskfile.yml", "Taskfile.yaml", "taskfile.yml", "taskfile.yaml")
	if !ok {
		return
	}
	data, err := os.ReadFile(abs) //nolint:gosec // walk-discovered task file
	if err != nil {
		return
	}
	var doc rawTaskfileDoc
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return
	}
	srcRel := joinRelPath(d.rel, name)
	for taskName, node := range doc.Tasks {
		taskName = strings.TrimSpace(taskName)
		if taskName == "" {
			continue
		}
		item := RepoTaskItem{
			Name:       taskName,
			Runner:     "task",
			RunnerBin:  "task",
			Command:    "task " + taskName,
			SourceFile: srcRel,
			WorkingDir: d.rel,
		}
		if node.Kind == yaml.ScalarNode {
			item.RawCommand = node.Value
			c.add(item, "")
			continue
		}
		var entry rawTaskfileEntry
		if err := node.Decode(&entry); err != nil || entry.Internal {
			continue
		}
		item.Description = firstNonEmpty(entry.Desc, entry.Summary, entry.Label)
		item.RawCommand = extractTaskfileCmds(entry)
		c.add(item, "")
	}
}

func extractTaskfileCmds(entry rawTaskfileEntry) string {
	if strings.TrimSpace(entry.Cmd) != "" {
		return entry.Cmd
	}
	var parts []string
	for _, raw := range entry.Cmds {
		switch v := raw.(type) {
		case string:
			if strings.TrimSpace(v) != "" {
				parts = append(parts, strings.TrimSpace(v))
			}
		case map[string]any:
			if cmd := stringField(v, "cmd"); cmd != "" {
				parts = append(parts, cmd)
			} else if t := stringField(v, "task"); t != "" {
				parts = append(parts, "task "+t)
			}
		}
	}
	return strings.Join(parts, " && ")
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func parseMakefileTasks(c *taskCollector, d taskDir) {
	abs, name, ok := firstExistingFile(d.abs, "Makefile", "makefile", "GNUmakefile")
	if !ok {
		return
	}
	data, err := os.ReadFile(abs) //nolint:gosec // walk-discovered task file
	if err != nil {
		return
	}
	srcRel := joinRelPath(d.rel, name)
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")

	var pendingComment string
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			pendingComment = ""
			continue
		}
		if strings.HasPrefix(line, "\t") || strings.HasPrefix(line, " ") {
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			pendingComment = strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
			continue
		}
		if isMakeDirectiveOrAssign(trimmed) {
			pendingComment = ""
			continue
		}
		m := makeTargetRe.FindStringSubmatch(line)
		if len(m) < 2 {
			pendingComment = ""
			continue
		}
		target := m[1]
		if strings.HasPrefix(target, ".") || strings.ContainsAny(target, "%$") {
			pendingComment = ""
			continue
		}
		desc := pendingComment
		if idx := strings.Index(line, "##"); idx >= 0 {
			desc = strings.TrimSpace(line[idx+2:])
		}
		var body []string
		for j := i + 1; j < len(lines); j++ {
			next := lines[j]
			if strings.TrimSpace(next) == "" {
				continue
			}
			if !strings.HasPrefix(next, "\t") {
				break
			}
			cmdLine := strings.TrimLeft(strings.TrimSpace(next), "@-")
			if cmdLine != "" && !strings.HasPrefix(cmdLine, "#") {
				body = append(body, cmdLine)
			}
		}
		c.add(RepoTaskItem{
			Name:        target,
			Runner:      "make",
			RunnerBin:   "make",
			Command:     "make " + target,
			RawCommand:  strings.Join(body, " && "),
			Description: desc,
			SourceFile:  srcRel,
			WorkingDir:  d.rel,
		}, "")
		pendingComment = ""
	}
}

func isMakeDirectiveOrAssign(trimmed string) bool {
	directives := []string{
		"ifeq", "ifneq", "ifdef", "ifndef", "else", "endif",
		"include", "-include", "export ", "define ", "endef", "override ",
	}
	for _, prefix := range directives {
		if strings.HasPrefix(trimmed, prefix) {
			return true
		}
	}
	colonIdx := strings.IndexByte(trimmed, ':')
	eqIdx := strings.IndexByte(trimmed, '=')
	return eqIdx >= 0 && (colonIdx < 0 || eqIdx < colonIdx)
}
