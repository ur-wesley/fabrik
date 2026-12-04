-- Workflow triggers, manual dispatch inputs, trigger payload history, and trigger audit log.

ALTER TABLE canvas_workflows ADD COLUMN enabled INTEGER NOT NULL DEFAULT 0;
ALTER TABLE canvas_workflow_runs ADD COLUMN inputs_json TEXT NOT NULL DEFAULT '{}';
ALTER TABLE canvas_workflow_runs ADD COLUMN trigger_payload_json TEXT NOT NULL DEFAULT '{}';

CREATE TABLE IF NOT EXISTS canvas_workflow_trigger_events (
  id TEXT PRIMARY KEY,
  workflow_id TEXT REFERENCES canvas_workflows(id) ON DELETE CASCADE,
  workflow_slug TEXT NOT NULL DEFAULT '',
  repo_path TEXT NOT NULL DEFAULT '',
  trigger_kind TEXT NOT NULL DEFAULT '',
  event_name TEXT NOT NULL DEFAULT '',
  outcome TEXT NOT NULL DEFAULT '',
  reason TEXT NOT NULL DEFAULT '',
  run_id TEXT NOT NULL DEFAULT '',
  payload_json TEXT NOT NULL DEFAULT '{}',
  created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS canvas_wf_trigger_events_wf ON canvas_workflow_trigger_events(workflow_id, created_at DESC);
CREATE INDEX IF NOT EXISTS canvas_wf_trigger_events_created ON canvas_workflow_trigger_events(created_at DESC);
