CREATE TABLE IF NOT EXISTS canvas_chat_turn_policy (
  session_id TEXT PRIMARY KEY REFERENCES canvas_acp_sessions(id) ON DELETE CASCADE,
  turn_id TEXT NOT NULL,
  message_id TEXT NOT NULL,
  policy TEXT NOT NULL CHECK(policy IN ('read','tools','execute'))
);
