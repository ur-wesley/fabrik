-- Portable sync metadata for observations: per-row updated_at drives
-- last-write-wins merges, and sync_state tracks imported JSONL snapshots.

ALTER TABLE observations ADD COLUMN updated_at VARCHAR(32) NOT NULL DEFAULT '';

UPDATE observations SET updated_at = COALESCE(deleted_at, created_at) WHERE updated_at = '';

CREATE TABLE IF NOT EXISTS sync_state (
  source_key TEXT PRIMARY KEY,
  sha256 TEXT NOT NULL,
  imported_at TEXT NOT NULL
);
