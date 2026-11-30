-- Multi-parent DAG dependencies, wave index, failure policy, isolation mode,
-- worktree path, and cascade blocker metadata for Tracker queue jobs.

ALTER TABLE canvas_queue_jobs ADD COLUMN depends_on_job_ids_json TEXT NOT NULL DEFAULT '[]';
ALTER TABLE canvas_queue_jobs ADD COLUMN wave INTEGER NOT NULL DEFAULT 0;
ALTER TABLE canvas_queue_jobs ADD COLUMN fail_policy TEXT NOT NULL DEFAULT 'dag';
ALTER TABLE canvas_queue_jobs ADD COLUMN isolation TEXT NOT NULL DEFAULT 'shared';
ALTER TABLE canvas_queue_jobs ADD COLUMN worktree_path TEXT NOT NULL DEFAULT '';
ALTER TABLE canvas_queue_jobs ADD COLUMN blocked_by_job_id TEXT NOT NULL DEFAULT '';

-- Backfill legacy scalar depends_on_job_id links into depends_on_job_ids_json.
UPDATE canvas_queue_jobs
SET depends_on_job_ids_json = json_array(TRIM(depends_on_job_id))
WHERE TRIM(depends_on_job_id) != '' AND depends_on_job_ids_json = '[]';

CREATE INDEX IF NOT EXISTS canvas_queue_jobs_lane_status ON canvas_queue_jobs(board_id, lane, status);
CREATE INDEX IF NOT EXISTS canvas_queue_jobs_wave ON canvas_queue_jobs(board_id, wave, step_index, position);
