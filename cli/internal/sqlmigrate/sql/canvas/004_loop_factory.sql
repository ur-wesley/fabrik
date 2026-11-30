-- Loop Factory tables (docs/CANVAS.md §5): Drop scratchpad, Discuss
-- outcomes, sequential/parallel execution queue, async Improve items.
-- All tables live in the global canvas sidecar (~/.fabrik/canvas.db).

CREATE TABLE IF NOT EXISTS canvas_drop_items (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES canvas_projects(id) ON DELETE CASCADE,
  board_id TEXT REFERENCES canvas_boards(id) ON DELETE SET NULL,
  body TEXT NOT NULL DEFAULT '',
  kind TEXT NOT NULL DEFAULT 'note',
  source TEXT NOT NULL DEFAULT '',
  tags_json TEXT NOT NULL DEFAULT '[]',
  status TEXT NOT NULL DEFAULT 'unsorted',
  target_thought_id TEXT REFERENCES canvas_thoughts(id) ON DELETE SET NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS canvas_drop_items_project ON canvas_drop_items(project_id);
CREATE INDEX IF NOT EXISTS canvas_drop_items_board ON canvas_drop_items(board_id);
CREATE INDEX IF NOT EXISTS canvas_drop_items_status ON canvas_drop_items(status);

CREATE TABLE IF NOT EXISTS canvas_outcomes (
  id TEXT PRIMARY KEY,
  board_id TEXT NOT NULL REFERENCES canvas_boards(id) ON DELETE CASCADE,
  thought_id TEXT REFERENCES canvas_thoughts(id) ON DELETE CASCADE,
  session_id TEXT REFERENCES canvas_acp_sessions(id) ON DELETE SET NULL,
  summary TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'pending',
  target_thought_id TEXT REFERENCES canvas_thoughts(id) ON DELETE SET NULL,
  mem_obs_id TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS canvas_outcomes_board ON canvas_outcomes(board_id);
CREATE INDEX IF NOT EXISTS canvas_outcomes_thought ON canvas_outcomes(thought_id);
CREATE INDEX IF NOT EXISTS canvas_outcomes_session ON canvas_outcomes(session_id);
CREATE INDEX IF NOT EXISTS canvas_outcomes_status ON canvas_outcomes(status);

CREATE TABLE IF NOT EXISTS canvas_queue_jobs (
  id TEXT PRIMARY KEY,
  board_id TEXT NOT NULL REFERENCES canvas_boards(id) ON DELETE CASCADE,
  repo_path TEXT NOT NULL DEFAULT '',
  thought_id TEXT REFERENCES canvas_thoughts(id) ON DELETE SET NULL,
  issue_id TEXT,
  kind TEXT NOT NULL DEFAULT 'build',
  lane TEXT NOT NULL DEFAULT 'sequential',
  provider TEXT NOT NULL DEFAULT '',
  model TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'queued',
  position INTEGER NOT NULL DEFAULT 0,
  log_text TEXT NOT NULL DEFAULT '',
  diff_text TEXT NOT NULL DEFAULT '',
  tokens_in INTEGER NOT NULL DEFAULT 0,
  tokens_out INTEGER NOT NULL DEFAULT 0,
  error_text TEXT NOT NULL DEFAULT '',
  started_at TEXT,
  finished_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS canvas_queue_jobs_board ON canvas_queue_jobs(board_id);
CREATE INDEX IF NOT EXISTS canvas_queue_jobs_status ON canvas_queue_jobs(status);
CREATE INDEX IF NOT EXISTS canvas_queue_jobs_kind ON canvas_queue_jobs(kind);
CREATE INDEX IF NOT EXISTS canvas_queue_jobs_position ON canvas_queue_jobs(board_id, position);

CREATE TABLE IF NOT EXISTS canvas_improve_items (
  id TEXT PRIMARY KEY,
  board_id TEXT NOT NULL REFERENCES canvas_boards(id) ON DELETE CASCADE,
  repo_path TEXT NOT NULL DEFAULT '',
  category TEXT NOT NULL DEFAULT 'tech-debt',
  title TEXT NOT NULL DEFAULT '',
  rationale TEXT NOT NULL DEFAULT '',
  file_path TEXT NOT NULL DEFAULT '',
  line_start INTEGER NOT NULL DEFAULT 0,
  line_end INTEGER NOT NULL DEFAULT 0,
  code_snippet TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'open',
  root_thought_id TEXT REFERENCES canvas_thoughts(id) ON DELETE SET NULL,
  issue_id TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS canvas_improve_items_board ON canvas_improve_items(board_id);
CREATE INDEX IF NOT EXISTS canvas_improve_items_status ON canvas_improve_items(status);
CREATE INDEX IF NOT EXISTS canvas_improve_items_category ON canvas_improve_items(category);
