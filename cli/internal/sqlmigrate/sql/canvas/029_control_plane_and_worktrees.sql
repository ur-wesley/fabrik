-- Wave 1 control plane: change outbox, delegated tasks, worktree/auto-continue
-- columns on sessions, origin tracking on queue jobs, idempotent chat queue.

CREATE TABLE IF NOT EXISTS canvas_changes (
  seq INTEGER PRIMARY KEY AUTOINCREMENT,
  board_id TEXT NOT NULL,
  entity TEXT NOT NULL,
  entity_id TEXT NOT NULL,
  op TEXT NOT NULL,
  payload_json TEXT NOT NULL DEFAULT '{}',
  at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_canvas_changes_board_seq
  ON canvas_changes(board_id, seq);

CREATE TABLE IF NOT EXISTS canvas_delegated_tasks (
  id TEXT PRIMARY KEY,
  parent_session_id TEXT NOT NULL,
  parent_turn_id TEXT NOT NULL DEFAULT '',
  child_session_id TEXT NOT NULL,
  board_id TEXT NOT NULL,
  agent TEXT NOT NULL,
  provider TEXT NOT NULL,
  model TEXT NOT NULL,
  isolation TEXT NOT NULL DEFAULT 'shared',
  worktree_path TEXT NOT NULL DEFAULT '',
  worktree_branch TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL,
  summary TEXT NOT NULL DEFAULT '',
  error_text TEXT NOT NULL DEFAULT '',
  delivered_generation INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_canvas_delegated_parent
  ON canvas_delegated_tasks(parent_session_id, status);

ALTER TABLE canvas_queue_jobs ADD COLUMN origin_session_id TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_queue_jobs ADD COLUMN origin_turn_id TEXT NOT NULL DEFAULT '';

ALTER TABLE canvas_acp_sessions ADD COLUMN worktree_path TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_acp_sessions ADD COLUMN worktree_branch TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_acp_sessions ADD COLUMN base_branch TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_acp_sessions ADD COLUMN auto_continue INTEGER NOT NULL DEFAULT 1;
ALTER TABLE canvas_acp_sessions ADD COLUMN auto_continue_count INTEGER NOT NULL DEFAULT 0;

ALTER TABLE canvas_chat_queue ADD COLUMN source TEXT NOT NULL DEFAULT 'user';
ALTER TABLE canvas_chat_queue ADD COLUMN dedupe_key TEXT NOT NULL DEFAULT '';

CREATE UNIQUE INDEX IF NOT EXISTS idx_canvas_chat_queue_dedupe
  ON canvas_chat_queue(session_id, dedupe_key) WHERE dedupe_key != '';
