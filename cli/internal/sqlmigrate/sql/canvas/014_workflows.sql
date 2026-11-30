-- Fabrik Flow Studio: portable workflow blueprints, runs, step telemetry, MCP cache.

CREATE TABLE IF NOT EXISTS canvas_workflows (
  id TEXT PRIMARY KEY,
  project_id TEXT REFERENCES canvas_projects(id) ON DELETE CASCADE,
  slug TEXT NOT NULL,
  title TEXT NOT NULL DEFAULT '',
  description TEXT NOT NULL DEFAULT '',
  scope TEXT NOT NULL DEFAULT 'repo',
  yaml_path TEXT NOT NULL DEFAULT '',
  definition_json TEXT NOT NULL DEFAULT '{}',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  UNIQUE(slug, project_id)
);

CREATE INDEX IF NOT EXISTS canvas_workflows_project ON canvas_workflows(project_id);
CREATE INDEX IF NOT EXISTS canvas_workflows_slug ON canvas_workflows(slug);

CREATE TABLE IF NOT EXISTS canvas_workflow_runs (
  id TEXT PRIMARY KEY,
  workflow_id TEXT NOT NULL REFERENCES canvas_workflows(id) ON DELETE CASCADE,
  board_id TEXT REFERENCES canvas_boards(id) ON DELETE SET NULL,
  repo_path TEXT NOT NULL DEFAULT '',
  trigger_kind TEXT NOT NULL DEFAULT 'manual',
  trigger_ref TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'queued',
  current_node_id TEXT NOT NULL DEFAULT '',
  context_json TEXT NOT NULL DEFAULT '{}',
  tokens_in INTEGER NOT NULL DEFAULT 0,
  tokens_out INTEGER NOT NULL DEFAULT 0,
  started_at TEXT,
  finished_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS canvas_workflow_runs_workflow ON canvas_workflow_runs(workflow_id);
CREATE INDEX IF NOT EXISTS canvas_workflow_runs_status ON canvas_workflow_runs(status);

CREATE TABLE IF NOT EXISTS canvas_workflow_step_runs (
  id TEXT PRIMARY KEY,
  run_id TEXT NOT NULL REFERENCES canvas_workflow_runs(id) ON DELETE CASCADE,
  node_id TEXT NOT NULL DEFAULT '',
  node_kind TEXT NOT NULL DEFAULT '',
  title TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'pending',
  attempt INTEGER NOT NULL DEFAULT 0,
  queue_job_id TEXT,
  session_id TEXT,
  input_json TEXT NOT NULL DEFAULT '{}',
  output_json TEXT NOT NULL DEFAULT '{}',
  diff_text TEXT NOT NULL DEFAULT '',
  error_text TEXT NOT NULL DEFAULT '',
  tokens_in INTEGER NOT NULL DEFAULT 0,
  tokens_out INTEGER NOT NULL DEFAULT 0,
  started_at TEXT,
  finished_at TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS canvas_workflow_step_runs_run ON canvas_workflow_step_runs(run_id);

CREATE TABLE IF NOT EXISTS canvas_mcp_connectors (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  transport TEXT NOT NULL DEFAULT 'stdio',
  command_json TEXT NOT NULL DEFAULT '{}',
  url TEXT NOT NULL DEFAULT '',
  env_json TEXT NOT NULL DEFAULT '{}',
  source TEXT NOT NULL DEFAULT 'custom',
  enabled INTEGER NOT NULL DEFAULT 1,
  cached_tools_json TEXT NOT NULL DEFAULT '[]',
  updated_at TEXT NOT NULL,
  UNIQUE(name)
);