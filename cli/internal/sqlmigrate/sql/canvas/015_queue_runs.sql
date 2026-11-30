-- Batch orchestration metadata for sequential build/verify queue jobs.

ALTER TABLE canvas_queue_jobs ADD COLUMN run_id TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_queue_jobs ADD COLUMN depends_on_job_id TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_queue_jobs ADD COLUMN step_index INTEGER NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS canvas_queue_jobs_run ON canvas_queue_jobs(board_id, run_id, status);