-- Phase 1A: first-class teammate agents, squads, skills & context receipts.

CREATE TABLE IF NOT EXISTS canvas_agents (
  id TEXT PRIMARY KEY,
  slug TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL DEFAULT '',
  avatar TEXT NOT NULL DEFAULT '',
  description TEXT NOT NULL DEFAULT '',
  instructions TEXT NOT NULL DEFAULT '',
  conversation_starters_json TEXT NOT NULL DEFAULT '[]',
  role TEXT NOT NULL DEFAULT 'teammate' CHECK(role IN ('teammate','lead','system')),
  builtin_template TEXT NOT NULL DEFAULT '',
  provider TEXT NOT NULL DEFAULT '',
  model TEXT NOT NULL DEFAULT '',
  thinking_level TEXT NOT NULL DEFAULT '',
  access_mode TEXT NOT NULL DEFAULT 'full',
  max_concurrent_runs INTEGER NOT NULL DEFAULT 1,
  custom_env_json TEXT NOT NULL DEFAULT '{}',
  extra_args_json TEXT NOT NULL DEFAULT '[]',
  mcp_overrides_json TEXT NOT NULL DEFAULT '{}',
  disabled_local_skills_json TEXT NOT NULL DEFAULT '[]',
  archived_at TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_canvas_agents_slug ON canvas_agents(slug);
CREATE INDEX IF NOT EXISTS idx_canvas_agents_role ON canvas_agents(role);

CREATE TABLE IF NOT EXISTS canvas_skills (
  id TEXT PRIMARY KEY,
  slug TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL DEFAULT '',
  description TEXT NOT NULL DEFAULT '',
  content TEXT NOT NULL DEFAULT '',
  source_kind TEXT NOT NULL DEFAULT 'manual' CHECK(source_kind IN ('manual','local','url','embedded')),
  source_url TEXT NOT NULL DEFAULT '',
  revision TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_canvas_skills_slug ON canvas_skills(slug);

CREATE TABLE IF NOT EXISTS canvas_skill_files (
  id TEXT PRIMARY KEY,
  skill_id TEXT NOT NULL REFERENCES canvas_skills(id) ON DELETE CASCADE,
  rel_path TEXT NOT NULL,
  content TEXT NOT NULL DEFAULT '',
  sha256 TEXT NOT NULL DEFAULT '',
  updated_at TEXT NOT NULL,
  UNIQUE(skill_id, rel_path)
);

CREATE INDEX IF NOT EXISTS idx_canvas_skill_files_skill ON canvas_skill_files(skill_id);

CREATE TABLE IF NOT EXISTS canvas_agent_skills (
  agent_id TEXT NOT NULL REFERENCES canvas_agents(id) ON DELETE CASCADE,
  skill_id TEXT NOT NULL REFERENCES canvas_skills(id) ON DELETE CASCADE,
  enabled INTEGER NOT NULL DEFAULT 1,
  PRIMARY KEY(agent_id, skill_id)
);

CREATE TABLE IF NOT EXISTS canvas_squads (
  id TEXT PRIMARY KEY,
  slug TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL DEFAULT '',
  description TEXT NOT NULL DEFAULT '',
  leader_id TEXT NOT NULL DEFAULT '',
  instructions TEXT NOT NULL DEFAULT '',
  handoff_mode TEXT NOT NULL DEFAULT 'leader' CHECK(handoff_mode IN ('leader','direct')),
  archived_at TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_canvas_squads_slug ON canvas_squads(slug);

CREATE TABLE IF NOT EXISTS canvas_squad_members (
  id TEXT PRIMARY KEY,
  squad_id TEXT NOT NULL REFERENCES canvas_squads(id) ON DELETE CASCADE,
  member_type TEXT NOT NULL CHECK(member_type IN ('agent','human')),
  member_id TEXT NOT NULL,
  role TEXT NOT NULL DEFAULT '',
  UNIQUE(squad_id, member_type, member_id)
);

CREATE INDEX IF NOT EXISTS idx_canvas_squad_members_squad ON canvas_squad_members(squad_id);

CREATE TABLE IF NOT EXISTS canvas_squad_activity (
  id TEXT PRIMARY KEY,
  squad_id TEXT NOT NULL REFERENCES canvas_squads(id) ON DELETE CASCADE,
  issue_id TEXT NOT NULL DEFAULT '',
  repo_path TEXT NOT NULL DEFAULT '',
  run_id TEXT NOT NULL DEFAULT '',
  verdict TEXT NOT NULL DEFAULT 'action' CHECK(verdict IN ('action','no_action','failed','escalated','handoff')),
  reason TEXT NOT NULL DEFAULT '',
  from_member_id TEXT NOT NULL DEFAULT '',
  to_member_id TEXT NOT NULL DEFAULT '',
  round INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_canvas_squad_activity_squad ON canvas_squad_activity(squad_id, created_at);

CREATE TABLE IF NOT EXISTS canvas_run_context_receipts (
  job_id TEXT PRIMARY KEY,
  agent_id TEXT NOT NULL DEFAULT '',
  squad_id TEXT NOT NULL DEFAULT '',
  brief_sha256 TEXT NOT NULL DEFAULT '',
  skills_json TEXT NOT NULL DEFAULT '[]',
  materialized_paths_json TEXT NOT NULL DEFAULT '[]',
  created_at TEXT NOT NULL
);
