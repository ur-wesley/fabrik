ALTER TABLE canvas_chat_turn_policy ADD COLUMN agent_turn INTEGER NOT NULL DEFAULT 0;
ALTER TABLE canvas_chat_turn_policy ADD COLUMN git_write INTEGER NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS canvas_agent_actions (
  session_id TEXT NOT NULL REFERENCES canvas_acp_sessions(id) ON DELETE CASCADE,
  message_id TEXT NOT NULL,
  operation TEXT NOT NULL,
  turn_id TEXT NOT NULL,
  action_key TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'in_progress' CHECK(status IN ('in_progress','done')),
  result TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  PRIMARY KEY(session_id, message_id, operation)
);
