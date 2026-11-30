ALTER TABLE canvas_acp_sessions ADD COLUMN tokens_in INTEGER NOT NULL DEFAULT 0;
ALTER TABLE canvas_acp_sessions ADD COLUMN tokens_out INTEGER NOT NULL DEFAULT 0;
ALTER TABLE canvas_acp_sessions ADD COLUMN last_turn_at TEXT NOT NULL DEFAULT '';
