-- Persisted quota window snapshots for pacing/projection and history trends.

CREATE TABLE IF NOT EXISTS canvas_quota_snapshots (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  provider_id TEXT NOT NULL,
  window_label TEXT NOT NULL,
  percent_left INTEGER NOT NULL,
  resets_at TEXT,
  window_seconds INTEGER NOT NULL DEFAULT 0,
  captured_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS canvas_quota_snapshots_provider_window
  ON canvas_quota_snapshots(provider_id, window_label, captured_at);
