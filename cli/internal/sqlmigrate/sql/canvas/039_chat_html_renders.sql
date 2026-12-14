-- Inline HTML pages a chat turn published with chat_render_html: one row per
-- render, scoped to its session so a thread can only read its own pages.

CREATE TABLE IF NOT EXISTS canvas_chat_html_renders (
    id         TEXT PRIMARY KEY,
    session_id TEXT NOT NULL REFERENCES canvas_acp_sessions(id) ON DELETE CASCADE,
    turn_id    TEXT NOT NULL DEFAULT '',
    title      TEXT NOT NULL,
    html       TEXT NOT NULL,
    height     INTEGER NOT NULL,
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_chat_html_renders_session ON canvas_chat_html_renders(session_id, created_at);
