CREATE TABLE IF NOT EXISTS schema_migrations (
  version INTEGER PRIMARY KEY,
  filename TEXT NOT NULL,
  applied_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS canvas_projects (
  id TEXT PRIMARY KEY,
  title TEXT NOT NULL DEFAULT '',
  repo_path TEXT,
  last_opened_at TEXT NOT NULL,
  created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS canvas_projects_last_opened ON canvas_projects(last_opened_at DESC);

CREATE TABLE IF NOT EXISTS canvas_boards (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL REFERENCES canvas_projects(id) ON DELETE CASCADE,
  title TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS canvas_boards_project ON canvas_boards(project_id);

CREATE TABLE IF NOT EXISTS canvas_branches (
  id TEXT PRIMARY KEY,
  board_id TEXT NOT NULL REFERENCES canvas_boards(id) ON DELETE CASCADE,
  parent_branch_id TEXT REFERENCES canvas_branches(id) ON DELETE SET NULL,
  name TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'draft',
  commit_rationale TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS canvas_branches_board ON canvas_branches(board_id);

CREATE TABLE IF NOT EXISTS canvas_thoughts (
  id TEXT PRIMARY KEY,
  board_id TEXT NOT NULL REFERENCES canvas_boards(id) ON DELETE CASCADE,
  branch_id TEXT REFERENCES canvas_branches(id) ON DELETE SET NULL,
  kind TEXT NOT NULL DEFAULT 'idea',
  title TEXT NOT NULL DEFAULT '',
  body TEXT NOT NULL DEFAULT '',
  issue_id TEXT,
  issue_repo TEXT,
  file_refs_json TEXT NOT NULL DEFAULT '[]',
  meta_json TEXT NOT NULL DEFAULT '{}',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS canvas_thoughts_board ON canvas_thoughts(board_id);
CREATE INDEX IF NOT EXISTS canvas_thoughts_branch ON canvas_thoughts(branch_id);

CREATE TABLE IF NOT EXISTS canvas_layout (
  thought_id TEXT PRIMARY KEY REFERENCES canvas_thoughts(id) ON DELETE CASCADE,
  x REAL NOT NULL DEFAULT 0,
  y REAL NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS canvas_edges (
  id TEXT PRIMARY KEY,
  board_id TEXT NOT NULL REFERENCES canvas_boards(id) ON DELETE CASCADE,
  from_id TEXT NOT NULL REFERENCES canvas_thoughts(id) ON DELETE CASCADE,
  to_id TEXT NOT NULL REFERENCES canvas_thoughts(id) ON DELETE CASCADE,
  kind TEXT NOT NULL DEFAULT 'relates',
  auto_linked INTEGER NOT NULL DEFAULT 0,
  confidence REAL NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS canvas_edges_board ON canvas_edges(board_id);

CREATE TABLE IF NOT EXISTS canvas_decisions (
  thought_id TEXT PRIMARY KEY REFERENCES canvas_thoughts(id) ON DELETE CASCADE,
  reversibility TEXT NOT NULL DEFAULT '',
  info_confidence INTEGER NOT NULL DEFAULT 0,
  working_backwards_json TEXT NOT NULL DEFAULT '{}',
  criteria_json TEXT NOT NULL DEFAULT '[]',
  options_json TEXT NOT NULL DEFAULT '[]',
  selected_branch_id TEXT REFERENCES canvas_branches(id) ON DELETE SET NULL,
  disagree_and_commit TEXT NOT NULL DEFAULT '',
  decided_by TEXT NOT NULL DEFAULT '',
  decided_at TEXT
);

CREATE TABLE IF NOT EXISTS canvas_acp_sessions (
  id TEXT PRIMARY KEY,
  board_id TEXT NOT NULL REFERENCES canvas_boards(id) ON DELETE CASCADE,
  provider TEXT NOT NULL DEFAULT '',
  model TEXT NOT NULL DEFAULT '',
  scope_json TEXT NOT NULL DEFAULT '{}',
  created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS canvas_acp_sessions_board ON canvas_acp_sessions(board_id);

CREATE TABLE IF NOT EXISTS canvas_chat_messages (
  id TEXT PRIMARY KEY,
  session_id TEXT NOT NULL REFERENCES canvas_acp_sessions(id) ON DELETE CASCADE,
  role TEXT NOT NULL DEFAULT '',
  body TEXT NOT NULL DEFAULT '',
  patch_json TEXT,
  created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS canvas_chat_messages_session ON canvas_chat_messages(session_id);
