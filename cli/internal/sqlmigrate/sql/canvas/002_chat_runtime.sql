ALTER TABLE canvas_acp_sessions ADD COLUMN provider_session_id TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_chat_messages ADD COLUMN activity_json TEXT;