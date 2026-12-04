package memory

import (
	"os"
	"path"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

type CurrentProjectResult struct {
	Project string `json:"project"`
	Source  string `json:"source"`
}

func CurrentProject(cwd string) CurrentProjectResult {
	if cwd == "" {
		if wd, err := os.Getwd(); err == nil {
			cwd = wd
		}
	}
	if root, ok := store.RepoRoot(cwd); ok {
		return CurrentProjectResult{Project: root, Source: "cwd"}
	}
	if v := os.Getenv("FABRIK_PROJECT"); v != "" {
		return CurrentProjectResult{Project: v, Source: "env"}
	}
	return CurrentProjectResult{Source: "none"}
}

// normalizeProjectKey canonicalizes path separators and Windows drive/UNC casing
// so queries like "C:\Arbeit\fabrik" match stored git roots like "C:/Arbeit/fabrik".
func normalizeProjectKey(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	isUNC := strings.HasPrefix(s, `\\`) || strings.HasPrefix(s, "//")
	s = strings.ReplaceAll(s, `\`, "/")
	s = path.Clean(s)
	if isUNC && !strings.HasPrefix(s, "//") {
		s = "/" + s
	}
	if isUNC || (len(s) >= 2 && s[1] == ':' && ((s[0] >= 'A' && s[0] <= 'Z') || (s[0] >= 'a' && s[0] <= 'z'))) {
		s = strings.ToLower(s)
	}
	return s
}

// NormalizeProjectKey exposes the canonical project-key normalization used for
// matching stored project values (separators, drive/UNC casing).
func NormalizeProjectKey(raw string) string {
	return normalizeProjectKey(raw)
}

// matchProjects returns every known stored project value matching query after normalization.
func matchProjects(known []string, query string) []string {
	want := normalizeProjectKey(query)
	if want == "" {
		return nil
	}
	var matched []string
	for _, p := range known {
		if normalizeProjectKey(p) == want {
			matched = append(matched, p)
		}
	}
	return matched
}

// resolveCwdProject maps a working directory to its stored project root,
// defaulting a blank cwd to the process working directory.
func resolveCwdProject(cwd string) (string, error) {
	if cwd == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		cwd = wd
	}
	if root, ok := store.RepoRoot(cwd); ok {
		return root, nil
	}
	return "", nil
}

// allowedFilterColumn returns col when it is a known internal column name and
// falls back to "project" otherwise. Column identifiers in dynamic filter
// clauses must come from this allowlist, never from user input.
func allowedFilterColumn(col string) string {
	switch col {
	case "project", "o.project":
		return col
	default:
		return "project"
	}
}

// projectFilterSQL builds an AND clause and positional args for one or more project strings.
func projectFilterSQL(col string, projects []string) (string, []any) {
	col = allowedFilterColumn(col)
	if len(projects) == 0 {
		return "", nil
	}
	if len(projects) == 1 {
		return " AND " + col + " = ?", []any{projects[0]}
	}
	placeholders := strings.Repeat("?,", len(projects))
	placeholders = placeholders[:len(placeholders)-1]
	args := make([]any, len(projects))
	for i, p := range projects {
		args[i] = p
	}
	return " AND " + col + " IN (" + placeholders + ")", args
}
