-- Persistent in-app notification center inbox (zero localStorage).

CREATE TABLE IF NOT EXISTS canvas_notifications (
  id TEXT PRIMARY KEY,
  dedupe_key TEXT NOT NULL DEFAULT '',
  kind TEXT NOT NULL,
  source TEXT NOT NULL,
  title TEXT NOT NULL DEFAULT '',
  subtitle TEXT NOT NULL DEFAULT '',
  body TEXT NOT NULL DEFAULT '',
  repo_path TEXT NOT NULL DEFAULT '',
  board_id TEXT NOT NULL DEFAULT '',
  screen TEXT NOT NULL DEFAULT 'chats',
  session_id TEXT NOT NULL DEFAULT '',
  job_id TEXT NOT NULL DEFAULT '',
  run_id TEXT NOT NULL DEFAULT '',
  flow_slug TEXT NOT NULL DEFAULT '',
  thought_id TEXT NOT NULL DEFAULT '',
  issue_id TEXT NOT NULL DEFAULT '',
  terminal_session_id TEXT NOT NULL DEFAULT '',
  read_at TEXT NOT NULL DEFAULT '',
  resolved_at TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS canvas_notifications_created ON canvas_notifications(created_at DESC);
CREATE INDEX IF NOT EXISTS canvas_notifications_dedupe ON canvas_notifications(dedupe_key) WHERE dedupe_key != '';
CREATE INDEX IF NOT EXISTS canvas_notifications_unread ON canvas_notifications(read_at, resolved_at);
