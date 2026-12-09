ALTER TABLE canvas_acp_sessions ADD COLUMN thread_kind TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_acp_sessions ADD COLUMN parent_session_id TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_acp_sessions ADD COLUMN build_status TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_canvas_acp_sessions_parent ON canvas_acp_sessions(parent_session_id);
