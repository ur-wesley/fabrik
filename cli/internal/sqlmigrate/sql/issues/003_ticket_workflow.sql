ALTER TABLE issues ADD COLUMN parent_id TEXT;
ALTER TABLE issues ADD COLUMN labels TEXT NOT NULL DEFAULT '[]';
ALTER TABLE issues ADD COLUMN reporter TEXT;

CREATE INDEX IF NOT EXISTS issues_parent_id_idx ON issues(parent_id);
CREATE INDEX IF NOT EXISTS issues_status_idx ON issues(status);

INSERT INTO meta (name, value) VALUES ('schema_version', '3')
ON CONFLICT(name) DO UPDATE SET value = excluded.value;
