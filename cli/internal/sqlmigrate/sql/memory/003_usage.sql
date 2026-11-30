CREATE TABLE IF NOT EXISTS usage_events (
  id VARCHAR(32) PRIMARY KEY,
  created_at VARCHAR(32) NOT NULL,
  host VARCHAR(32) NOT NULL,
  project VARCHAR(1024) NOT NULL DEFAULT '',
  session_id VARCHAR(32),
  host_session VARCHAR(128) NOT NULL DEFAULT '',
  kind VARCHAR(16) NOT NULL,
  name VARCHAR(128) NOT NULL DEFAULT '',
  status VARCHAR(8) NOT NULL DEFAULT 'ok',
  duration_ms INTEGER NOT NULL DEFAULT 0,
  bytes_in INTEGER NOT NULL DEFAULT 0,
  bytes_out INTEGER NOT NULL DEFAULT 0,
  preview VARCHAR(512) NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS usage_events_session ON usage_events(session_id);
CREATE INDEX IF NOT EXISTS usage_events_project ON usage_events(project);
CREATE INDEX IF NOT EXISTS usage_events_host_created ON usage_events(host, created_at);
