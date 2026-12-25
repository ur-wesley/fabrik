-- Which provider and model answered last for an idea; empty before the first answer.
ALTER TABLE ideas ADD COLUMN ai_provider TEXT NOT NULL DEFAULT '';
ALTER TABLE ideas ADD COLUMN ai_model TEXT NOT NULL DEFAULT '';

-- Offer questions and directions without being asked, when an idea is selected.
ALTER TABLE idea_settings ADD COLUMN auto_nudges INTEGER NOT NULL DEFAULT 0;

-- The latest questions and directions per idea. Machine-local like every idea table.
CREATE TABLE IF NOT EXISTS idea_nudges (
  idea_id TEXT PRIMARY KEY REFERENCES ideas(id) ON DELETE CASCADE,
  -- the idea revision they were written for; older ones are never shown.
  revision INTEGER NOT NULL,
  questions_json TEXT NOT NULL DEFAULT '[]',
  directions_json TEXT NOT NULL DEFAULT '[]',
  provider TEXT NOT NULL DEFAULT '',
  model TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
