-- Per-turn chat checkpoints (rewind/fork) and the transcript replay flag.

CREATE TABLE IF NOT EXISTS canvas_chat_checkpoints (
  session_id TEXT NOT NULL REFERENCES canvas_acp_sessions(id) ON DELETE CASCADE,
  user_message_id TEXT NOT NULL,
  repo_path TEXT NOT NULL,
  before_sha TEXT NOT NULL,
  after_sha TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  PRIMARY KEY(session_id, user_message_id)
);

ALTER TABLE canvas_acp_sessions ADD COLUMN replay_pending INTEGER NOT NULL DEFAULT 0;
