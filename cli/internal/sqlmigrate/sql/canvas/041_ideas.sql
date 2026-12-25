-- Ideas: distraction-free sheets whose paragraphs are nodes of one mind map.
-- Machine-local on purpose: none of these tables may appear in sync_snapshot.go.

CREATE TABLE IF NOT EXISTS idea_sheets (
  id TEXT PRIMARY KEY,
  revision INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS ideas (
  id TEXT PRIMARY KEY,
  sheet_id TEXT NOT NULL REFERENCES idea_sheets(id) ON DELETE CASCADE,
  position INTEGER NOT NULL DEFAULT 0,
  body TEXT NOT NULL,
  -- revision counts body changes; an AI answer applies only to the revision it was asked about.
  revision INTEGER NOT NULL DEFAULT 1,
  private INTEGER NOT NULL DEFAULT 0,
  label TEXT NOT NULL DEFAULT '',
  concepts_json TEXT NOT NULL DEFAULT '[]',
  x REAL,
  y REAL,
  pinned INTEGER NOT NULL DEFAULT 0,
  ai_status TEXT NOT NULL DEFAULT 'pending' CHECK (ai_status IN ('pending', 'done', 'failed')),
  ai_attempts INTEGER NOT NULL DEFAULT 0,
  ai_next_at TEXT NOT NULL DEFAULT '',
  question TEXT NOT NULL DEFAULT '',
  dismissed_questions_json TEXT NOT NULL DEFAULT '[]',
  promoted_kind TEXT NOT NULL DEFAULT '',
  promoted_ref TEXT NOT NULL DEFAULT '',
  visited_at TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  deleted_at TEXT
);
CREATE INDEX IF NOT EXISTS ideas_sheet ON ideas(sheet_id, position);
CREATE INDEX IF NOT EXISTS ideas_ai_pending ON ideas(ai_status, updated_at);

CREATE TABLE IF NOT EXISTS idea_tags (
  idea_id TEXT NOT NULL REFERENCES ideas(id) ON DELETE CASCADE,
  -- tag is trimmed and lower-case; removed rows stay so the AI never re-adds them.
  tag TEXT NOT NULL,
  source TEXT NOT NULL CHECK (source IN ('user', 'ai')),
  removed INTEGER NOT NULL DEFAULT 0,
  position INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (idea_id, tag)
);
CREATE INDEX IF NOT EXISTS idea_tags_tag ON idea_tags(tag);

CREATE TABLE IF NOT EXISTS idea_links (
  a_id TEXT NOT NULL REFERENCES ideas(id) ON DELETE CASCADE,
  b_id TEXT NOT NULL REFERENCES ideas(id) ON DELETE CASCADE,
  state TEXT NOT NULL CHECK (state IN ('own', 'suggested', 'rejected')),
  relation TEXT NOT NULL DEFAULT '',
  reason TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  PRIMARY KEY (a_id, b_id),
  CHECK (a_id < b_id)
);
CREATE INDEX IF NOT EXISTS idea_links_b ON idea_links(b_id);

CREATE TABLE IF NOT EXISTS idea_ai_runs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  started_at TEXT NOT NULL,
  idea_count INTEGER NOT NULL,
  error TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idea_ai_runs_started ON idea_ai_runs(started_at);

CREATE TABLE IF NOT EXISTS idea_settings (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  ai_enabled INTEGER NOT NULL DEFAULT 1,
  notice_seen INTEGER NOT NULL DEFAULT 0,
  provider TEXT NOT NULL DEFAULT '',
  model TEXT NOT NULL DEFAULT '',
  daily_limit INTEGER NOT NULL DEFAULT 100
);
INSERT OR IGNORE INTO idea_settings (id) VALUES (1);
