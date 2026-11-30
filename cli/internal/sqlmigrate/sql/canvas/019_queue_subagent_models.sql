-- Per-subagent model overrides on queue jobs.
ALTER TABLE canvas_queue_jobs ADD COLUMN subagent_models_json TEXT NOT NULL DEFAULT '{}';
