ALTER TABLE issues ADD COLUMN assignee_type TEXT NOT NULL DEFAULT '';
ALTER TABLE issues ADD COLUMN stage INTEGER NOT NULL DEFAULT 0;
CREATE TABLE IF NOT EXISTS issue_comments (
  id TEXT PRIMARY KEY,
  issue_id TEXT NOT NULL,
  thread_id TEXT NOT NULL DEFAULT '',
  author_type TEXT NOT NULL DEFAULT 'human',
  author_id TEXT NOT NULL DEFAULT '',
  author_name TEXT NOT NULL DEFAULT '',
  body TEXT NOT NULL,
  is_note INTEGER NOT NULL DEFAULT 0,
  source_run_id TEXT NOT NULL DEFAULT '',
  mentions_json TEXT NOT NULL DEFAULT '[]',
  delivery_mode TEXT NOT NULL DEFAULT '',
  steer_status TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS issue_comments_issue_id_idx ON issue_comments(issue_id, created_at);
INSERT INTO meta (name, value) VALUES ('schema_version', '5')
ON CONFLICT(name) DO UPDATE SET value = excluded.value;
