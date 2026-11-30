-- Build orchestrator agent selection and per-job usable subagent allowlist.
ALTER TABLE canvas_queue_jobs ADD COLUMN agent TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_queue_jobs ADD COLUMN allowed_subagents_json TEXT NOT NULL DEFAULT '[]';
