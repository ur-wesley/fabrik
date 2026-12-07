ALTER TABLE canvas_token_usage_events ADD COLUMN agent_profile_id TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_token_usage_events ADD COLUMN squad_id TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_token_usage_events ADD COLUMN issue_id TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_token_usage_events ADD COLUMN job_id TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_token_usage_events ADD COLUMN duration_ms INTEGER NOT NULL DEFAULT 0;
ALTER TABLE canvas_token_usage_events ADD COLUMN repo_path TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS canvas_token_usage_events_agent_idx ON canvas_token_usage_events(agent_profile_id, created_at);
CREATE INDEX IF NOT EXISTS canvas_token_usage_events_squad_idx ON canvas_token_usage_events(squad_id, created_at);
CREATE INDEX IF NOT EXISTS canvas_token_usage_events_issue_idx ON canvas_token_usage_events(issue_id, created_at);
CREATE TABLE IF NOT EXISTS canvas_triage_snoozes (
  item_key TEXT PRIMARY KEY,
  snoozed_until TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
