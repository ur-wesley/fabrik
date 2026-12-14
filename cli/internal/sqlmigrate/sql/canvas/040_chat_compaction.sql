ALTER TABLE canvas_acp_sessions ADD COLUMN prompt_cache_expires_at TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_acp_sessions ADD COLUMN prompt_cache_ttl_ms INTEGER NOT NULL DEFAULT 0;
ALTER TABLE canvas_acp_sessions ADD COLUMN auto_compact_threshold INTEGER NOT NULL DEFAULT 0;
ALTER TABLE canvas_acp_sessions ADD COLUMN last_compacted_at TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_acp_sessions ADD COLUMN compaction_dismissed INTEGER NOT NULL DEFAULT 0;
