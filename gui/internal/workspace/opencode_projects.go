package workspace

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

// Environment overrides for the OpenCode data sources. Both exist for tests.
const (
	openCodeDBFileEnv     = "FABRIK_OPENCODE_DB_FILE"
	openCodeStorageDirEnv = "FABRIK_OPENCODE_STORAGE_DIR"
)

// openCodeProjectRow is one project path read from the OpenCode database or storage.
type openCodeProjectRow struct {
	path    string
	vcs     string
	updated int64
}

// DiscoverOpenCodeProjects lists the projects OpenCode knows about, read from its SQLite database and
// the legacy storage/project JSON files. Paths that no longer exist are dropped, duplicates are merged
// onto the newest timestamp, and the result is ordered newest first.
func (s *Service) DiscoverOpenCodeProjects() ([]OpenCodeProject, error) {
	byKey := make(map[string]OpenCodeProject)
	add := func(row openCodeProjectRow) {
		clean := repopath.CleanAbs(strings.TrimSpace(row.path))
		if clean == "" || filepath.Dir(clean) == clean {
			return
		}
		key := repopath.NormalizeKey(clean)
		if key == "" {
			return
		}
		merged, ok := byKey[key]
		if !ok {
			byKey[key] = OpenCodeProject{Path: clean, VCS: strings.TrimSpace(row.vcs), UpdatedAt: row.updated}
			return
		}
		if row.updated > merged.UpdatedAt {
			merged.UpdatedAt = row.updated
		}
		if merged.VCS == "" {
			merged.VCS = strings.TrimSpace(row.vcs)
		}
		byKey[key] = merged
	}

	for _, dbPath := range openCodeDBFilePaths() {
		for _, row := range readOpenCodeDBProjects(dbPath) {
			add(row)
		}
	}
	for _, dir := range openCodeStorageProjectDirs() {
		for _, row := range readOpenCodeStorageProjects(dir) {
			add(row)
		}
	}

	out := make([]OpenCodeProject, 0, len(byKey))
	for _, project := range byKey {
		if !isDirPath(project.Path) {
			continue
		}
		project.Name = filepath.Base(project.Path)
		project.Parent = filepath.Dir(project.Path)
		project.IsFabrik = repopath.IsFabrikRepo(project.Path)
		project.IsGit = repopath.IsGitRepo(project.Path)
		out = append(out, project)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].UpdatedAt != out[j].UpdatedAt {
			return out[i].UpdatedAt > out[j].UpdatedAt
		}
		li, lj := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if li != lj {
			return li < lj
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// openCodeDBFilePaths returns the OpenCode database candidates for this platform. The test override
// replaces the list entirely.
func openCodeDBFilePaths() []string {
	if p := strings.TrimSpace(os.Getenv(openCodeDBFileEnv)); p != "" {
		return []string{p}
	}
	var paths []string
	if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdg != "" {
		paths = append(paths, filepath.Join(xdg, "opencode", "opencode.db"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Join(home, ".local", "share", "opencode", "opencode.db"))
		if runtime.GOOS == "darwin" {
			paths = append(paths, filepath.Join(home, "Library", "Application Support", "opencode", "opencode.db"))
		}
	}
	if runtime.GOOS == "windows" {
		if appData := strings.TrimSpace(os.Getenv("APPDATA")); appData != "" {
			paths = append(paths, filepath.Join(appData, "opencode", "opencode.db"))
		}
		if localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localAppData != "" {
			paths = append(paths, filepath.Join(localAppData, "opencode", "opencode.db"))
		}
	}
	return paths
}

// openCodeStorageProjectDirs returns the legacy storage/project folders next to each OpenCode data dir.
func openCodeStorageProjectDirs() []string {
	if dir := strings.TrimSpace(os.Getenv(openCodeStorageDirEnv)); dir != "" {
		return []string{dir}
	}
	seen := make(map[string]bool)
	var dirs []string
	for _, dbPath := range openCodeDBFilePaths() {
		dir := filepath.Join(filepath.Dir(dbPath), "storage", "project")
		if seen[dir] {
			continue
		}
		seen[dir] = true
		dirs = append(dirs, dir)
	}
	return dirs
}

// readOpenCodeDBProjects reads the project and session tables of one OpenCode database. A missing
// file, a missing table, or a lock problem yields no rows instead of an error.
func readOpenCodeDBProjects(dbPath string) []openCodeProjectRow {
	info, err := os.Stat(dbPath)
	if err != nil || info.IsDir() {
		return nil
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA query_only = ON"); err != nil {
		return nil
	}
	if _, err := db.Exec("PRAGMA busy_timeout = 2000"); err != nil {
		return nil
	}

	var rows []openCodeProjectRow
	if openCodeTableExists(db, "project") {
		rows = append(rows, queryOpenCodeRows(db,
			`SELECT worktree, COALESCE(vcs, ''), COALESCE(time_updated, 0) FROM project `+
				`WHERE worktree IS NOT NULL AND worktree != ''`, true)...)
	}
	if openCodeTableExists(db, "session") {
		rows = append(rows, queryOpenCodeRows(db,
			`SELECT directory, MAX(COALESCE(time_updated, 0)) FROM session `+
				`WHERE directory IS NOT NULL AND directory != '' GROUP BY directory`, false)...)
	}
	return rows
}

// openCodeTableExists reports whether the database has a table with the given name.
func openCodeTableExists(db *sql.DB, name string) bool {
	var found string
	if err := db.QueryRow("SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?", name).Scan(&found); err != nil {
		return false
	}
	return found != ""
}

// queryOpenCodeRows runs one project query, scanning an optional vcs column between path and timestamp.
func queryOpenCodeRows(db *sql.DB, query string, withVCS bool) []openCodeProjectRow {
	rows, err := db.Query(query)
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()

	var out []openCodeProjectRow
	for rows.Next() {
		row := openCodeProjectRow{}
		if withVCS {
			if err := rows.Scan(&row.path, &row.vcs, &row.updated); err != nil {
				continue
			}
		} else if err := rows.Scan(&row.path, &row.updated); err != nil {
			continue
		}
		out = append(out, row)
	}
	return out
}

// readOpenCodeStorageProjects reads the legacy storage/project/*.json files of one data folder.
func readOpenCodeStorageProjects(dir string) []openCodeProjectRow {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []openCodeProjectRow
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		var payload struct {
			Worktree string `json:"worktree"`
			VCS      string `json:"vcs"`
			Time     struct {
				Updated int64 `json:"updated"`
			} `json:"time"`
		}
		if json.Unmarshal(raw, &payload) != nil {
			continue
		}
		if strings.TrimSpace(payload.Worktree) == "" {
			continue
		}
		out = append(out, openCodeProjectRow{path: payload.Worktree, vcs: payload.VCS, updated: payload.Time.Updated})
	}
	return out
}
