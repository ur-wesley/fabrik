-- Portable sync metadata for the canvas sidecar: project keys, deleted_at
-- tombstones on shareable tables, updated_at on layout/decisions, and the
-- imported-snapshot hash gate. Runtime/chat/queue/connector tables are
-- intentionally NOT represented here.

ALTER TABLE canvas_projects ADD COLUMN project_key TEXT NOT NULL DEFAULT '';

ALTER TABLE canvas_boards ADD COLUMN deleted_at TEXT;
ALTER TABLE canvas_branches ADD COLUMN deleted_at TEXT;
ALTER TABLE canvas_thoughts ADD COLUMN deleted_at TEXT;
ALTER TABLE canvas_edges ADD COLUMN deleted_at TEXT;
ALTER TABLE canvas_drop_items ADD COLUMN deleted_at TEXT;
ALTER TABLE canvas_outcomes ADD COLUMN deleted_at TEXT;
ALTER TABLE canvas_improve_items ADD COLUMN deleted_at TEXT;

ALTER TABLE canvas_decisions ADD COLUMN updated_at TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_layout ADD COLUMN updated_at TEXT NOT NULL DEFAULT '';

UPDATE canvas_decisions SET updated_at = COALESCE(decided_at, '') WHERE updated_at = '';

CREATE TABLE IF NOT EXISTS canvas_sync_state (
  source_key TEXT PRIMARY KEY,
  sha256 TEXT NOT NULL,
  imported_at TEXT NOT NULL
);
