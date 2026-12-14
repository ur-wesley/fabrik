-- graph schema v3 (single source of truth, spec smart-lookup section 1).
--
-- Breaking change: v1/v2 databases (graph_nodes/graph_edges/graph_files
-- via sqlmigrate) are NOT migrated. Open() refuses them with:
--   graph schema vX unsupported, run: fabrik graph build --fresh
-- and `graph build --fresh` deletes graph.db* and rebuilds from this file.
--
-- Table names are intentionally unprefixed (nodes/edges/files/...).
-- Columns stay permissive (no CHECK on kind/confidence): the v3.0 indexer
-- still emits legacy 'symbol' node kinds and graphify imports carry
-- foreign edge kinds ('defined_in') and confidences ('imported').
-- The parser issue (tree-sitter resolvers) migrates writers to the full
-- spec kind/confidence sets.

PRAGMA journal_mode=WAL;
PRAGMA synchronous=NORMAL;

CREATE TABLE IF NOT EXISTS meta (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

-- schema_version = '3'. Written on greenfield create; last_build (unix
-- seconds, UTC) is refreshed by every successful Build.
INSERT OR IGNORE INTO meta (key, value) VALUES ('schema_version', '3');

CREATE TABLE IF NOT EXISTS nodes (
  id TEXT PRIMARY KEY,
  kind TEXT NOT NULL,
  path TEXT NOT NULL DEFAULT '',
  name TEXT NOT NULL DEFAULT '',
  signature TEXT NOT NULL DEFAULT '',
  lang TEXT NOT NULL DEFAULT '',
  line INTEGER NOT NULL DEFAULT 0,
  endline INTEGER NOT NULL DEFAULT 0,
  doc TEXT NOT NULL DEFAULT '',
  community INTEGER,
  pagerank REAL NOT NULL DEFAULT 0,
  godnode INTEGER NOT NULL DEFAULT 0,
  x REAL NOT NULL DEFAULT 0,
  y REAL NOT NULL DEFAULT 0,
  -- Return base type for cheap receiver narrowing (spec 2.3). Persisted
  -- so incremental rebuilds can rebuild the resolve index from the DB
  -- without re-parsing unchanged files (spec section 5).
  ret TEXT NOT NULL DEFAULT '',
  -- Pre-dedup qualified symbol name (spec 1.2: overload collisions get a
  -- :line suffix in id). The resolve index keys pre-dedup names (both
  -- colliding extracts share one key), so incremental rebuilds must
  -- recover the original key from the store, not the suffixed id.
  qname TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_nodes_path ON nodes(path);
CREATE INDEX IF NOT EXISTS idx_nodes_name ON nodes(name);
CREATE INDEX IF NOT EXISTS idx_nodes_kind ON nodes(kind);
CREATE INDEX IF NOT EXISTS idx_nodes_community ON nodes(community);
-- Hot read paths: case-insensitive symbol lookup (resolveSymbolID) never
-- table-scans the node list.
CREATE INDEX IF NOT EXISTS idx_nodes_name_lower ON nodes(lower(name)) WHERE kind != 'file';

CREATE TABLE IF NOT EXISTS edges (
  src TEXT NOT NULL,
  dst TEXT NOT NULL,
  kind TEXT NOT NULL,
  confidence TEXT NOT NULL DEFAULT 'extracted',
  weight REAL NOT NULL DEFAULT 1.0,
  candidates INTEGER NOT NULL DEFAULT 1,
  line INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (src, dst, kind)
);

CREATE INDEX IF NOT EXISTS idx_edges_dst_kind ON edges(dst, kind);
CREATE INDEX IF NOT EXISTS idx_edges_src_kind ON edges(src, kind);

-- Ambiguous-edge candidate list: dst on edges is the best guess,
-- candidates counts rows here.
CREATE TABLE IF NOT EXISTS edge_candidates (
  src TEXT NOT NULL,
  dst TEXT NOT NULL,
  kind TEXT NOT NULL,
  candidate_id TEXT NOT NULL,
  score REAL NOT NULL DEFAULT 0,
  PRIMARY KEY (src, dst, kind, candidate_id)
);

-- Path purges delete candidate rows by destination too.
CREATE INDEX IF NOT EXISTS idx_edge_candidates_dst ON edge_candidates(dst);

CREATE TABLE IF NOT EXISTS files (
  path TEXT PRIMARY KEY,
  lang TEXT NOT NULL DEFAULT '',
  mtime INTEGER NOT NULL DEFAULT 0,
  size INTEGER NOT NULL DEFAULT 0,
  hash TEXT NOT NULL DEFAULT '',
  dirty INTEGER NOT NULL DEFAULT 0,
  -- Package/namespace clause (Go package, JVM package, C# namespace)
  -- captured at persist time so incremental classify can do scope-tier
  -- test resolution from stored per-File edges alone (spec section 5).
  pkg TEXT NOT NULL DEFAULT ''
);

-- Per-file import bindings captured at persist time (spec section 5):
-- one row per local name -> resolved target. target is a repo-relative
-- path for in-repo imports, 'ext:<pkg>' for external ones, and
-- kind='reexport' rows record TS barrel re-exports (one hop). Lets the
-- incremental path rebuild the import map from the DB without re-parsing
-- unchanged files; no-op builds read no source at all.
CREATE TABLE IF NOT EXISTS file_imports (
  path TEXT NOT NULL,
  alias TEXT NOT NULL DEFAULT '',
  orig TEXT NOT NULL DEFAULT '',
  target TEXT NOT NULL DEFAULT '',
  kind TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (path, alias, target)
);

-- BM25 index over symbol nodes; rebuilt from nodes by Build
-- (never hand-edited). Porter stemming, spec section 3.1. node_id is the
-- owning nodes.id (UNINDEXED: stored for seed mapping, never searched).
CREATE VIRTUAL TABLE IF NOT EXISTS fts_symbols USING fts5(
  name, signature, doc, path, node_id UNINDEXED,
  tokenize="porter unicode61"
);

-- Char-3-gram fallback index over lowercased symbol short names,
-- rebuilt from nodes by Build (spec section 3.2).
CREATE TABLE IF NOT EXISTS trigrams (
  symbol_id TEXT NOT NULL,
  trigram TEXT NOT NULL,
  PRIMARY KEY (symbol_id, trigram)
);
CREATE INDEX IF NOT EXISTS idx_trigrams_trigram ON trigrams(trigram);

-- Community detection output (spec section 3.4, filled by later issue).
CREATE TABLE IF NOT EXISTS communities (
  id INTEGER PRIMARY KEY,
  label TEXT NOT NULL DEFAULT '',
  size INTEGER NOT NULL DEFAULT 0,
  cohesion REAL NOT NULL DEFAULT 0,
  godnode_id TEXT NOT NULL DEFAULT '',
  x REAL NOT NULL DEFAULT 0,
  y REAL NOT NULL DEFAULT 0
);

-- Entry-point flows (spec section 3.5, filled by later issue).
CREATE TABLE IF NOT EXISTS processes (
  id TEXT PRIMARY KEY,
  kind TEXT NOT NULL,
  entry TEXT NOT NULL,
  label TEXT NOT NULL DEFAULT '',
  steps TEXT NOT NULL DEFAULT '[]'
);

CREATE TABLE IF NOT EXISTS process_members (
  process_id TEXT NOT NULL,
  node_id TEXT NOT NULL,
  ord INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (process_id, node_id)
);

-- Smart lookups batch-fetch the processes owning a node id.
CREATE INDEX IF NOT EXISTS idx_process_members_node ON process_members(node_id);

-- Static route table feeding route_map (spec section 4.7).
CREATE TABLE IF NOT EXISTS routes (
  path_pattern TEXT NOT NULL,
  method TEXT NOT NULL DEFAULT '',
  handler_id TEXT NOT NULL DEFAULT '',
  framework TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (path_pattern, method)
);

-- Append-only diagnostics, capped at 1000 rows (spec section 1.4).
CREATE TABLE IF NOT EXISTS query_log (
  ts INTEGER NOT NULL,
  query TEXT NOT NULL DEFAULT '',
  tool TEXT NOT NULL DEFAULT '',
  ms INTEGER NOT NULL DEFAULT 0,
  hits INTEGER NOT NULL DEFAULT 0
);
