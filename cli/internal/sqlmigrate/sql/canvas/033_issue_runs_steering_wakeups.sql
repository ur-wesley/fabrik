ALTER TABLE canvas_queue_jobs ADD COLUMN agent_profile_id TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_queue_jobs ADD COLUMN squad_id TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_queue_jobs ADD COLUMN is_leader_run INTEGER NOT NULL DEFAULT 0;
ALTER TABLE canvas_queue_jobs ADD COLUMN trigger_kind TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_queue_jobs ADD COLUMN trigger_ref_id TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_queue_jobs ADD COLUMN workflow_step TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_queue_jobs ADD COLUMN session_id TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_queue_jobs ADD COLUMN provider_session_id TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_queue_jobs ADD COLUMN failure_code TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_queue_jobs ADD COLUMN attempt INTEGER NOT NULL DEFAULT 1;
ALTER TABLE canvas_queue_jobs ADD COLUMN max_attempts INTEGER NOT NULL DEFAULT 2;
ALTER TABLE canvas_queue_jobs ADD COLUMN retry_of_job_id TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_queue_jobs ADD COLUMN cache_read INTEGER NOT NULL DEFAULT 0;
ALTER TABLE canvas_queue_jobs ADD COLUMN cache_write INTEGER NOT NULL DEFAULT 0;
ALTER TABLE canvas_queue_jobs ADD COLUMN cost_usd REAL NOT NULL DEFAULT 0;
ALTER TABLE canvas_queue_jobs ADD COLUMN coalesced_comment_ids_json TEXT NOT NULL DEFAULT '[]';
CREATE UNIQUE INDEX IF NOT EXISTS idx_queue_one_queued_per_issue_agent ON canvas_queue_jobs(repo_path, issue_id, agent_profile_id) WHERE status = 'queued' AND issue_id IS NOT NULL AND issue_id != '' AND agent_profile_id != '';
CREATE TABLE IF NOT EXISTS canvas_task_supplements (
  id TEXT PRIMARY KEY,
  job_id TEXT NOT NULL,
  session_id TEXT NOT NULL DEFAULT '',
  comment_id TEXT NOT NULL DEFAULT '',
  body TEXT NOT NULL,
  status TEXT NOT NULL CHECK(status IN ('pending','delivered','read','failed')),
  created_at TEXT NOT NULL,
  read_at TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS canvas_quick_actions (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  target_type TEXT NOT NULL CHECK(target_type IN ('none','agent','squad')),
  target_id TEXT NOT NULL DEFAULT '',
  prompt TEXT NOT NULL,
  archived_at TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS canvas_issue_wakeups (
  id TEXT PRIMARY KEY,
  repo_path TEXT NOT NULL,
  issue_id TEXT NOT NULL,
  agent_id TEXT NOT NULL DEFAULT '',
  squad_id TEXT NOT NULL DEFAULT '',
  kind TEXT NOT NULL,
  trigger_config_json TEXT NOT NULL DEFAULT '{}',
  instruction TEXT NOT NULL DEFAULT '',
  system_rule INTEGER NOT NULL DEFAULT 0,
  enabled INTEGER NOT NULL DEFAULT 1,
  status TEXT NOT NULL DEFAULT 'active',
  fire_count INTEGER NOT NULL DEFAULT 0,
  max_fires INTEGER NOT NULL DEFAULT 0,
  next_fire_at TEXT NOT NULL DEFAULT '',
  expires_at TEXT NOT NULL DEFAULT '',
  on_timeout TEXT NOT NULL DEFAULT 'wake',
  workflow_step TEXT NOT NULL DEFAULT '',
  created_by TEXT NOT NULL DEFAULT '',
  last_fired_at TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS canvas_issue_wakeup_runs (
  id TEXT PRIMARY KEY,
  wakeup_id TEXT NOT NULL,
  job_id TEXT NOT NULL DEFAULT '',
  outcome TEXT NOT NULL DEFAULT 'triggered',
  note TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
