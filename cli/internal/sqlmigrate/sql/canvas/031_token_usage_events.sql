-- Per-turn / per-job token usage events for usage insights (time-series).
-- Rows are deltas for one completed chat turn or queue job, never session cumulative totals.
-- tokens_in includes cache_read and cache_write (matches the provider telemetry convention).

CREATE TABLE IF NOT EXISTS canvas_token_usage_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  provider TEXT NOT NULL,
  model TEXT NOT NULL DEFAULT '',
  source TEXT NOT NULL CHECK(source IN ('chat','queue')),
  session_id TEXT NOT NULL DEFAULT '',
  tokens_in INTEGER NOT NULL DEFAULT 0,
  tokens_out INTEGER NOT NULL DEFAULT 0,
  cache_read INTEGER NOT NULL DEFAULT 0,
  cache_write INTEGER NOT NULL DEFAULT 0,
  cost_usd REAL NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS canvas_token_usage_events_created_at
  ON canvas_token_usage_events(created_at);

CREATE INDEX IF NOT EXISTS canvas_token_usage_events_provider_created_at
  ON canvas_token_usage_events(provider, created_at);
