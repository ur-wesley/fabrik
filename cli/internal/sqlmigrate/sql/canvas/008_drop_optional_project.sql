-- Make canvas_drop_items.project_id nullable so dropped thoughts are
-- unscoped (global) by default and can be optionally scoped to a project.

CREATE TABLE canvas_drop_items_new (
  id TEXT PRIMARY KEY,
  project_id TEXT REFERENCES canvas_projects(id) ON DELETE SET NULL,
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

INSERT INTO canvas_drop_items_new
  (id, project_id, board_id, body, kind, source, tags_json, status, target_thought_id, created_at, updated_at)
SELECT
  id, NULLIF(TRIM(project_id), ''), board_id, body, kind, source, tags_json, status, target_thought_id, created_at, updated_at
FROM canvas_drop_items;

DROP TABLE canvas_drop_items;
ALTER TABLE canvas_drop_items_new RENAME TO canvas_drop_items;

CREATE INDEX IF NOT EXISTS canvas_drop_items_project ON canvas_drop_items(project_id);
CREATE INDEX IF NOT EXISTS canvas_drop_items_board ON canvas_drop_items(board_id);
CREATE INDEX IF NOT EXISTS canvas_drop_items_status ON canvas_drop_items(status);
