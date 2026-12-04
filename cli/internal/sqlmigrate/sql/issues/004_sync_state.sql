-- Hash gate for imported issue JSONL snapshots.

CREATE TABLE IF NOT EXISTS sync_state (
  source_key TEXT PRIMARY KEY,
  sha256 TEXT NOT NULL,
  imported_at TEXT NOT NULL
);
