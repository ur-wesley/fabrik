-- Per-queued-message remote Git ceiling. Existing rows default to deny because
-- their provenance across a restart is unknown.
ALTER TABLE canvas_chat_queue ADD COLUMN git_write INTEGER NOT NULL DEFAULT 0;
