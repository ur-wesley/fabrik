package t3engine

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" database/sql driver
)

// metaSchema is the Fabrik-only overlay schema. It lives in
// <dataDir>/t3-meta.db and never touches t3's statev2.sqlite or canvas.db.
const metaSchema = `
CREATE TABLE IF NOT EXISTS t3_thread_meta (
  t3_thread_id      TEXT PRIMARY KEY,
  t3_project_id     TEXT NOT NULL DEFAULT '',
  board_id          TEXT NOT NULL DEFAULT '',
  repo_path         TEXT NOT NULL DEFAULT '',
  scope_json        TEXT NOT NULL DEFAULT '{}',
  tools_config_json TEXT NOT NULL DEFAULT '{}',
  flow_json         TEXT NOT NULL DEFAULT '{}',
  agent             TEXT NOT NULL DEFAULT 'general',
  thinking_level    TEXT NOT NULL DEFAULT 'auto',
  access_mode       TEXT NOT NULL DEFAULT 'full',
  updated_at        TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS t3_thread_issue_links (
  t3_thread_id TEXT NOT NULL,
  issue_id     TEXT NOT NULL,
  repo_path    TEXT NOT NULL DEFAULT '',
  created_at   TEXT NOT NULL,
  PRIMARY KEY (t3_thread_id, issue_id)
);
`

// ThreadMeta is Fabrik's per-thread metadata overlay for a t3code thread.
type ThreadMeta struct {
	T3ThreadID      string `json:"t3_thread_id"`
	T3ProjectID     string `json:"t3_project_id,omitempty"`
	BoardID         string `json:"board_id,omitempty"`
	RepoPath        string `json:"repo_path,omitempty"`
	ScopeJSON       string `json:"scope_json"`
	ToolsConfigJSON string `json:"tools_config_json"`
	FlowJSON        string `json:"flow_json"`
	Agent           string `json:"agent"`
	ThinkingLevel   string `json:"thinking_level"`
	AccessMode      string `json:"access_mode"`
	UpdatedAt       string `json:"updated_at"`
}

// MetaStore is the SQLite-backed Fabrik metadata overlay store.
type MetaStore struct {
	db   *sql.DB
	path string
}

// OpenMetaStore opens (creating if needed) the overlay SQLite database at
// dbPath in WAL mode with a 5s busy timeout.
func OpenMetaStore(dbPath string) (*MetaStore, error) {
	p := strings.TrimSpace(dbPath)
	if p == "" {
		return nil, errors.New("t3engine: meta db path is required")
	}
	if dir := filepath.Dir(p); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("t3engine: create meta db dir: %w", err)
		}
	}
	db, err := sql.Open("sqlite", p)
	if err != nil {
		return nil, fmt.Errorf("t3engine: open meta db: %w", err)
	}
	// One connection keeps the per-connection pragmas (busy_timeout) in force
	// and serializes writes without SQLITE_BUSY races.
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("t3engine: ping meta db: %w", err)
	}
	for _, pragma := range []string{
		"PRAGMA busy_timeout = 5000",
		"PRAGMA journal_mode = WAL",
		"PRAGMA synchronous = NORMAL",
	} {
		if _, err := db.Exec(pragma); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("t3engine: %s: %w", pragma, err)
		}
	}
	if _, err := db.Exec(metaSchema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("t3engine: create meta schema: %w", err)
	}
	return &MetaStore{db: db, path: p}, nil
}

// Close releases the database handle. Safe on a nil store.
func (s *MetaStore) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func metaNow() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func normalizeThreadMeta(meta ThreadMeta) ThreadMeta {
	meta.T3ThreadID = strings.TrimSpace(meta.T3ThreadID)
	meta.T3ProjectID = strings.TrimSpace(meta.T3ProjectID)
	meta.BoardID = strings.TrimSpace(meta.BoardID)
	meta.RepoPath = strings.TrimSpace(meta.RepoPath)
	meta.ScopeJSON = strings.TrimSpace(meta.ScopeJSON)
	if meta.ScopeJSON == "" {
		meta.ScopeJSON = DefaultRepoJSON
	}
	meta.ToolsConfigJSON = strings.TrimSpace(meta.ToolsConfigJSON)
	if meta.ToolsConfigJSON == "" {
		meta.ToolsConfigJSON = DefaultRepoJSON
	}
	meta.FlowJSON = strings.TrimSpace(meta.FlowJSON)
	if meta.FlowJSON == "" {
		meta.FlowJSON = DefaultRepoJSON
	}
	meta.Agent = strings.TrimSpace(meta.Agent)
	if meta.Agent == "" {
		meta.Agent = DefaultAgent
	}
	meta.ThinkingLevel = strings.TrimSpace(meta.ThinkingLevel)
	if meta.ThinkingLevel == "" {
		meta.ThinkingLevel = DefaultThinkingLevel
	}
	meta.AccessMode = strings.TrimSpace(meta.AccessMode)
	if meta.AccessMode == "" {
		meta.AccessMode = DefaultAccessMode
	}
	meta.UpdatedAt = strings.TrimSpace(meta.UpdatedAt)
	if meta.UpdatedAt == "" {
		meta.UpdatedAt = metaNow()
	}
	return meta
}

// Upsert inserts or replaces one thread's overlay row. Expired/empty fields
// are normalized to their documented defaults; issue links are only synced by
// UpdateToolsConfig.
func (s *MetaStore) Upsert(meta ThreadMeta) error {
	if s == nil || s.db == nil {
		return errors.New("t3engine: meta store is not open")
	}
	meta = normalizeThreadMeta(meta)
	if meta.T3ThreadID == "" {
		return errors.New("t3engine: t3 thread id is required")
	}
	_, err := s.db.Exec(`
		INSERT INTO t3_thread_meta (
			t3_thread_id, t3_project_id, board_id, repo_path, scope_json,
			tools_config_json, flow_json, agent, thinking_level, access_mode, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(t3_thread_id) DO UPDATE SET
			t3_project_id = excluded.t3_project_id,
			board_id = excluded.board_id,
			repo_path = excluded.repo_path,
			scope_json = excluded.scope_json,
			tools_config_json = excluded.tools_config_json,
			flow_json = excluded.flow_json,
			agent = excluded.agent,
			thinking_level = excluded.thinking_level,
			access_mode = excluded.access_mode,
			updated_at = excluded.updated_at`,
		meta.T3ThreadID, meta.T3ProjectID, meta.BoardID, meta.RepoPath, meta.ScopeJSON,
		meta.ToolsConfigJSON, meta.FlowJSON, meta.Agent, meta.ThinkingLevel, meta.AccessMode, meta.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("t3engine: upsert thread meta %q: %w", meta.T3ThreadID, err)
	}
	return nil
}

const metaSelectColumns = `
	t3_thread_id, t3_project_id, board_id, repo_path, scope_json,
	tools_config_json, flow_json, agent, thinking_level, access_mode, updated_at`

func scanThreadMeta(scan func(dest ...any) error) (ThreadMeta, error) {
	var m ThreadMeta
	if err := scan(
		&m.T3ThreadID, &m.T3ProjectID, &m.BoardID, &m.RepoPath, &m.ScopeJSON,
		&m.ToolsConfigJSON, &m.FlowJSON, &m.Agent, &m.ThinkingLevel, &m.AccessMode, &m.UpdatedAt,
	); err != nil {
		return ThreadMeta{}, err
	}
	return m, nil
}

// Get returns one thread's overlay metadata. A missing row wraps sql.ErrNoRows.
func (s *MetaStore) Get(threadID string) (ThreadMeta, error) {
	if s == nil || s.db == nil {
		return ThreadMeta{}, errors.New("t3engine: meta store is not open")
	}
	id := strings.TrimSpace(threadID)
	if id == "" {
		return ThreadMeta{}, errors.New("t3engine: t3 thread id is required")
	}
	row := s.db.QueryRow(`SELECT `+metaSelectColumns+` FROM t3_thread_meta WHERE t3_thread_id = ?`, id)
	m, err := scanThreadMeta(row.Scan)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ThreadMeta{}, fmt.Errorf("t3engine: thread meta %q: %w", id, sql.ErrNoRows)
		}
		return ThreadMeta{}, fmt.Errorf("t3engine: get thread meta %q: %w", id, err)
	}
	return m, nil
}

// Delete removes a thread's overlay row and all of its issue links. Deleting
// an absent thread is a no-op.
func (s *MetaStore) Delete(threadID string) error {
	if s == nil || s.db == nil {
		return errors.New("t3engine: meta store is not open")
	}
	id := strings.TrimSpace(threadID)
	if id == "" {
		return errors.New("t3engine: t3 thread id is required")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("t3engine: begin delete %q: %w", id, err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM t3_thread_issue_links WHERE t3_thread_id = ?`, id); err != nil {
		return fmt.Errorf("t3engine: delete issue links %q: %w", id, err)
	}
	if _, err := tx.Exec(`DELETE FROM t3_thread_meta WHERE t3_thread_id = ?`, id); err != nil {
		return fmt.Errorf("t3engine: delete thread meta %q: %w", id, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("t3engine: commit delete %q: %w", id, err)
	}
	return nil
}

func (s *MetaStore) listWhere(column, value string) ([]ThreadMeta, error) {
	if s == nil || s.db == nil {
		return []ThreadMeta{}, errors.New("t3engine: meta store is not open")
	}
	v := strings.TrimSpace(value)
	if v == "" {
		return []ThreadMeta{}, nil
	}
	rows, err := s.db.Query(
		`SELECT `+metaSelectColumns+` FROM t3_thread_meta WHERE `+column+` = ? ORDER BY t3_thread_id`,
		v,
	)
	if err != nil {
		return []ThreadMeta{}, fmt.Errorf("t3engine: list thread meta by %s: %w", column, err)
	}
	defer func() { _ = rows.Close() }()
	out := []ThreadMeta{}
	for rows.Next() {
		m, err := scanThreadMeta(rows.Scan)
		if err != nil {
			return []ThreadMeta{}, fmt.Errorf("t3engine: scan thread meta: %w", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return []ThreadMeta{}, fmt.Errorf("t3engine: list thread meta: %w", err)
	}
	return out, nil
}

// ListByBoard returns all thread metadata rows for boardID ordered by thread id.
func (s *MetaStore) ListByBoard(boardID string) ([]ThreadMeta, error) {
	return s.listWhere("board_id", boardID)
}

// ListByRepo returns all thread metadata rows for repoPath ordered by thread id.
func (s *MetaStore) ListByRepo(repoPath string) ([]ThreadMeta, error) {
	return s.listWhere("repo_path", repoPath)
}

// UpdateToolsConfig updates a thread's tools_config_json (creating a default
// metadata row when absent) and re-syncs its linked_issues array into
// t3_thread_issue_links so issue -> thread lookups stay consistent.
func (s *MetaStore) UpdateToolsConfig(threadID, repoPath, toolsConfigJSON string) error {
	if s == nil || s.db == nil {
		return errors.New("t3engine: meta store is not open")
	}
	id := strings.TrimSpace(threadID)
	if id == "" {
		return errors.New("t3engine: t3 thread id is required")
	}
	toolsJSON := strings.TrimSpace(toolsConfigJSON)
	if toolsJSON == "" {
		toolsJSON = DefaultRepoJSON
	}
	if !json.Valid([]byte(toolsJSON)) {
		return fmt.Errorf("t3engine: tools config for %q is not valid JSON", id)
	}
	linked := metaLinkedIssues(toolsJSON)
	repo := strings.TrimSpace(repoPath)

	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("t3engine: begin update tools %q: %w", id, err)
	}
	defer func() { _ = tx.Rollback() }()

	var existingRepo string
	err = tx.QueryRow(`SELECT repo_path FROM t3_thread_meta WHERE t3_thread_id = ?`, id).Scan(&existingRepo)
	now := metaNow()
	effectiveRepo := repo
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if effectiveRepo == "" {
			effectiveRepo = ""
		}
		_, err = tx.Exec(`
			INSERT INTO t3_thread_meta (
				t3_thread_id, t3_project_id, board_id, repo_path, scope_json,
				tools_config_json, flow_json, agent, thinking_level, access_mode, updated_at
			) VALUES (?, '', '', ?, '{}', ?, '{}', ?, ?, ?, ?)`,
			id, effectiveRepo, toolsJSON, DefaultAgent, DefaultThinkingLevel, DefaultAccessMode, now,
		)
	case err != nil:
		return fmt.Errorf("t3engine: load thread meta %q: %w", id, err)
	default:
		if effectiveRepo == "" {
			effectiveRepo = strings.TrimSpace(existingRepo)
		}
		_, err = tx.Exec(`
			UPDATE t3_thread_meta
			SET tools_config_json = ?, repo_path = ?, updated_at = ?
			WHERE t3_thread_id = ?`,
			toolsJSON, effectiveRepo, now, id,
		)
	}
	if err != nil {
		return fmt.Errorf("t3engine: update tools config %q: %w", id, err)
	}

	existingCreated := map[string]string{}
	rows, err := tx.Query(`SELECT issue_id, created_at FROM t3_thread_issue_links WHERE t3_thread_id = ?`, id)
	if err != nil {
		return fmt.Errorf("t3engine: load issue links %q: %w", id, err)
	}
	for rows.Next() {
		var issueID, createdAt string
		if err := rows.Scan(&issueID, &createdAt); err != nil {
			_ = rows.Close()
			return fmt.Errorf("t3engine: scan issue link %q: %w", id, err)
		}
		existingCreated[issueID] = createdAt
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("t3engine: load issue links %q: %w", id, err)
	}
	_ = rows.Close()

	if _, err := tx.Exec(`DELETE FROM t3_thread_issue_links WHERE t3_thread_id = ?`, id); err != nil {
		return fmt.Errorf("t3engine: clear issue links %q: %w", id, err)
	}
	for _, issueID := range linked {
		createdAt := existingCreated[issueID]
		if createdAt == "" {
			createdAt = now
		}
		if _, err := tx.Exec(`
			INSERT INTO t3_thread_issue_links (t3_thread_id, issue_id, repo_path, created_at)
			VALUES (?, ?, ?, ?)`,
			id, issueID, effectiveRepo, createdAt,
		); err != nil {
			return fmt.Errorf("t3engine: insert issue link %q/%q: %w", id, issueID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("t3engine: commit update tools %q: %w", id, err)
	}
	return nil
}

// metaLinkedIssues extracts the linked_issues array from a tools config JSON
// document. Entries may be strings or objects carrying id / issue_id / issueId.
func metaLinkedIssues(raw string) []string {
	var top map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &top); err != nil || top == nil {
		return nil
	}
	rawList, ok := top["linked_issues"]
	if !ok {
		if camel, hasCamel := top["linkedIssues"]; hasCamel {
			rawList = camel
		} else {
			return nil
		}
	}
	trimmedList := bytes.TrimSpace(rawList)
	if len(trimmedList) == 0 || bytes.Equal(trimmedList, []byte("null")) {
		return nil
	}
	var entries []json.RawMessage
	if err := json.Unmarshal(trimmedList, &entries); err != nil {
		return nil
	}
	out := make([]string, 0, len(entries))
	seen := map[string]bool{}
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	for _, entry := range entries {
		trimmed := bytes.TrimSpace(entry)
		if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
			continue
		}
		if trimmed[0] == '"' {
			var s string
			if err := json.Unmarshal(trimmed, &s); err == nil {
				add(s)
			}
			continue
		}
		if trimmed[0] == '{' {
			var obj struct {
				ID           string `json:"id"`
				IssueID      string `json:"issue_id"`
				IssueIDCamel string `json:"issueId"`
			}
			if err := json.Unmarshal(trimmed, &obj); err == nil {
				add(obj.ID)
				add(obj.IssueID)
				add(obj.IssueIDCamel)
			}
		}
	}
	return out
}

// ListThreadsForIssue returns the t3 thread ids linked to issueID. When
// repoPath is non-empty, links are filtered to that repo.
func (s *MetaStore) ListThreadsForIssue(repoPath, issueID string) ([]string, error) {
	if s == nil || s.db == nil {
		return []string{}, errors.New("t3engine: meta store is not open")
	}
	issue := strings.TrimSpace(issueID)
	if issue == "" {
		return []string{}, errors.New("t3engine: issue id is required")
	}
	repo := strings.TrimSpace(repoPath)
	var (
		rows *sql.Rows
		err  error
	)
	if repo == "" {
		rows, err = s.db.Query(`
			SELECT t3_thread_id FROM t3_thread_issue_links
			WHERE issue_id = ? ORDER BY created_at, rowid`, issue)
	} else {
		rows, err = s.db.Query(`
			SELECT t3_thread_id FROM t3_thread_issue_links
			WHERE issue_id = ? AND repo_path = ? ORDER BY created_at, rowid`, issue, repo)
	}
	if err != nil {
		return []string{}, fmt.Errorf("t3engine: list threads for issue %q: %w", issue, err)
	}
	defer func() { _ = rows.Close() }()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return []string{}, fmt.Errorf("t3engine: scan thread for issue %q: %w", issue, err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return []string{}, fmt.Errorf("t3engine: list threads for issue %q: %w", issue, err)
	}
	return out, nil
}

// ListIssuesForThread returns the issue ids linked to threadID in insertion
// order.
func (s *MetaStore) ListIssuesForThread(threadID string) ([]string, error) {
	if s == nil || s.db == nil {
		return []string{}, errors.New("t3engine: meta store is not open")
	}
	id := strings.TrimSpace(threadID)
	if id == "" {
		return []string{}, errors.New("t3engine: t3 thread id is required")
	}
	rows, err := s.db.Query(`
		SELECT issue_id FROM t3_thread_issue_links
		WHERE t3_thread_id = ? ORDER BY rowid`, id)
	if err != nil {
		return []string{}, fmt.Errorf("t3engine: list issues for thread %q: %w", id, err)
	}
	defer func() { _ = rows.Close() }()
	out := []string{}
	for rows.Next() {
		var issueID string
		if err := rows.Scan(&issueID); err != nil {
			return []string{}, fmt.Errorf("t3engine: scan issue for thread %q: %w", id, err)
		}
		out = append(out, issueID)
	}
	if err := rows.Err(); err != nil {
		return []string{}, fmt.Errorf("t3engine: list issues for thread %q: %w", id, err)
	}
	return out, nil
}
