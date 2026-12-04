-- Chat artifact index: one row per file produced or edited by a chat turn,
-- upserted per (session_id, path) with a revision counter.

CREATE TABLE IF NOT EXISTS canvas_chat_artifacts (
    id                TEXT PRIMARY KEY,
    session_id        TEXT NOT NULL REFERENCES canvas_acp_sessions(id) ON DELETE CASCADE,
    message_id        TEXT NOT NULL DEFAULT '',
    kind              TEXT NOT NULL,
    title             TEXT NOT NULL DEFAULT '',
    summary           TEXT NOT NULL DEFAULT '',
    path              TEXT NOT NULL DEFAULT '',
    abs_path          TEXT NOT NULL DEFAULT '',
    scope             TEXT NOT NULL DEFAULT 'repo',
    mime_type         TEXT NOT NULL DEFAULT '',
    request_feedback  INTEGER NOT NULL DEFAULT 0,
    revision          INTEGER NOT NULL DEFAULT 1,
    created_at        TEXT NOT NULL,
    updated_at        TEXT NOT NULL,
    UNIQUE(session_id, path)
);
CREATE INDEX IF NOT EXISTS idx_chat_artifacts_session ON canvas_chat_artifacts(session_id, updated_at DESC);
