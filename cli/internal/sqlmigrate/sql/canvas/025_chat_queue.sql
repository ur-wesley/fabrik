-- Persisted per-session chat message queue and the session queue pause flag.

CREATE TABLE IF NOT EXISTS canvas_chat_queue (
  id TEXT PRIMARY KEY,
  session_id TEXT NOT NULL REFERENCES canvas_acp_sessions(id) ON DELETE CASCADE,
  body TEXT NOT NULL DEFAULT '',
  attachments_json TEXT NOT NULL DEFAULT '',
  position INTEGER NOT NULL,
  created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS canvas_chat_queue_session_position
  ON canvas_chat_queue(session_id, position);

ALTER TABLE canvas_acp_sessions ADD COLUMN queue_paused INTEGER NOT NULL DEFAULT 0;
