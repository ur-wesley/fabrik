# Engineering Spec: Decision & Thinking Canvas Module (decision-canvas)

Status: APPROVED (ready for implementation across C01..C21)
Product & Architecture Doc: docs/CANVAS.md
Targets: cli/internal/sqlmigrate/sql/issues/003_canvas.sql, cli/internal/canvas/*, cli/cmd/fabrik/canvas.go, cli/internal/mcpserver/*, gui/*

---

## 1. SQLite Schema Migration (cli/internal/sqlmigrate/sql/issues/003_canvas.sql)

The Canvas shares .fabrik/issues.db with the Fabrik issue store so that canvas_nodes.issue_id and canvas_edges can sync transactionally with issues and issue_deps. Migration 003_canvas.sql bumps meta.schema_version to 3 and creates six tables:

CREATE TABLE IF NOT EXISTS canvas_boards (
  id TEXT PRIMARY KEY,
  repo TEXT NOT NULL,
  title TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS canvas_branches (
  id TEXT PRIMARY KEY,
  board_id TEXT NOT NULL REFERENCES canvas_boards(id) ON DELETE CASCADE,
  parent_branch_id TEXT,
  name TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'draft', -- draft | candidate | promoted | archived
  decision_node_id TEXT,
  commit_rationale TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS canvas_nodes (
  id TEXT PRIMARY KEY,
  board_id TEXT NOT NULL REFERENCES canvas_boards(id) ON DELETE CASCADE,
  branch_id TEXT NOT NULL REFERENCES canvas_branches(id) ON DELETE CASCADE,
  kind TEXT NOT NULL, -- idea | decision | feature | todo
  title TEXT NOT NULL,
  body TEXT NOT NULL DEFAULT '',
  acceptance TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'draft', -- draft | open | active | done | archived
  x REAL NOT NULL DEFAULT 0,
  y REAL NOT NULL DEFAULT 0,
  issue_id TEXT REFERENCES issues(id) ON DELETE SET NULL,
  mem_obs_id TEXT,
  file_refs_json TEXT NOT NULL DEFAULT '[]',
  meta_json TEXT NOT NULL DEFAULT '{}',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_canvas_nodes_board_branch ON canvas_nodes(board_id, branch_id);
CREATE INDEX IF NOT EXISTS idx_canvas_nodes_issue_id ON canvas_nodes(issue_id);

CREATE TABLE IF NOT EXISTS canvas_edges (
  id TEXT PRIMARY KEY,
  board_id TEXT NOT NULL REFERENCES canvas_boards(id) ON DELETE CASCADE,
  from_node_id TEXT NOT NULL REFERENCES canvas_nodes(id) ON DELETE CASCADE,
  to_node_id TEXT NOT NULL REFERENCES canvas_nodes(id) ON DELETE CASCADE,
  kind TEXT NOT NULL DEFAULT 'leads_to', -- leads_to | blocks | relates | branch_of | implements
  auto_linked INTEGER NOT NULL DEFAULT 0,
  confidence REAL NOT NULL DEFAULT 1.0,
  created_at TEXT NOT NULL,
  UNIQUE(board_id, from_node_id, to_node_id, kind)
);

CREATE TABLE IF NOT EXISTS canvas_decisions (
  node_id TEXT PRIMARY KEY REFERENCES canvas_nodes(id) ON DELETE CASCADE,
  reversibility TEXT NOT NULL DEFAULT 'type2', -- type1 | type2
  info_confidence INTEGER NOT NULL DEFAULT 50, -- 0..100
  working_backwards_json TEXT NOT NULL DEFAULT '{}',
  criteria_json TEXT NOT NULL DEFAULT '[]',
  options_json TEXT NOT NULL DEFAULT '[]',
  selected_branch_id TEXT,
  disagree_and_commit TEXT NOT NULL DEFAULT '',
  decided_by TEXT NOT NULL DEFAULT '',
  decided_at TEXT
);

CREATE TABLE IF NOT EXISTS canvas_chat_messages (
  id TEXT PRIMARY KEY,
  board_id TEXT NOT NULL REFERENCES canvas_boards(id) ON DELETE CASCADE,
  role TEXT NOT NULL, -- user | assistant | system
  body TEXT NOT NULL,
  scope_branch_id TEXT,
  scope_node_ids_json TEXT NOT NULL DEFAULT '[]',
  patch_json TEXT NOT NULL DEFAULT '{}',
  created_at TEXT NOT NULL
);

INSERT INTO meta (name, value) VALUES ('schema_version', '3')
ON CONFLICT(name) DO UPDATE SET value = excluded.value;

---

## 2. Core Go Domain Types & Package Layout (cli/internal/canvas/)

### 2.1 Files in cli/internal/canvas/
- types.go: All domain structs, enums, validation, and JSON serialization.
- store.go: SQLite CRUD for boards, branches, nodes, edges, decisions, and chat messages.
- issue_sync.go: Bidirectional synchronization between canvas_nodes / canvas_edges and Fabrik issues / issue_deps.
- export.go (plus integration in cli/internal/issuestore): Snapshot export/import (.fabrik/export/canvas.jsonl) so fabrik sync persists canvas state.
- classifier.go: Code-graph blast-radius analyzer using .fabrik/graph.db to classify Type-1 vs Type-2 decisions.
- decision.go: Bezos Type-1/Type-2 + 70% confidence rule + Working Backwards validation + Google Trade-Off Matrix scoring.
- branch.go: Branch creation, side-by-side comparison, and PromoteBranch materialization into issues.db + memory.db.
- agent.go: AgentProvider interface + OpenCode CLI/SDK adapter + Cursor CLI/SDK adapter + deterministic FakeAgentProvider.
- sparring.go: Phase 1 Capture & Sparring service grounded in graph.Smart and memory.db.
- decompose.go: Phase 4 Feature/Epic -> Atomic To-Do decomposition & deterministic file_refs auto-linker.
- chat.go: Context-scoped General Chat service with transactional CanvasPatch application.
- handoff.go: Phase 5 Execution Context Packet builder (Lineage + Decision Guardrails + Feature + To-Do + Context360).
- execute.go: Phase 6 Agent Handoff execution, ticket claim, graph detect-changes note attachment, and status back-sync.

### 2.2 Key Domain Structs (types.go)
- Board: {ID, Repo, Title, CreatedAt, UpdatedAt}
- Branch: {ID, BoardID, ParentBranchID, Name, Status (draft|candidate|promoted|archived), DecisionNodeID, CommitRationale, CreatedAt, UpdatedAt}
- FileRef: {Path, SymbolID, Kind, Line, Verified bool}
- Node: {ID, BoardID, BranchID, Kind (idea|decision|feature|todo), Title, Body, Acceptance, Status (draft|open|active|done|archived), X, Y, IssueID, MemObsID, FileRefs []FileRef, Meta map[string]any, CreatedAt, UpdatedAt}
- Edge: {ID, BoardID, FromNodeID, ToNodeID, Kind (leads_to|blocks|relates|branch_of|implements), AutoLinked bool, Confidence float64, CreatedAt}
- WorkingBackwards: {CustomerProblem, PressReleaseHeadline, FAQRisks, ReversalCost}
- TradeoffCriterion: {ID, Name, Weight float64, Description}
- TradeoffOption: {BranchID, Label, Summary, Pros []string, Cons []string, Scores map[string]int, TotalScore float64, BlastRadius *BlastRadiusReport}
- DecisionRecord: {NodeID, Reversibility (type1|type2), InfoConfidence int, WorkingBackwards WorkingBackwards, Criteria []TradeoffCriterion, Options []TradeoffOption, SelectedBranchID, DisagreeAndCommit, DecidedBy, DecidedAt}
- ChatMessage: {ID, BoardID, Role, Body, ScopeBranchID, ScopeNodeIDs []string, Patch *CanvasPatch, CreatedAt}
- CanvasPatch: {UpsertNodes []Node, DeleteNodeIDs []string, UpsertEdges []Edge, DeleteEdgeIDs []string, UpsertBranches []Branch, UpsertDecision *DecisionRecord, Summary string}

---

## 3. Fabrik Ticket & Memory Synchronization (issue_sync.go & branch.go)

### 3.1 Status & Field Mapping
- feature node <-> issues row with kind=feature (or epic when parent of features).
- todo node <-> issues row with kind=task (or bug).
- Status mapping:
  - Canvas draft -> Not yet materialized in issues (lives on an unpromoted draft/candidate branch).
  - Canvas open <-> Issue status=open (with assignee = NULL).
  - Canvas active <-> Issue status=in_progress (or status=open with non-empty started_at / assignee via issue claim).
  - Canvas done <-> Issue status=closed.
  - Canvas archived <-> Branch archived (if an issue was created, closed with reason=Archived branch).
- Field sync: Title, Body, and Acceptance sync bidirectionally on node update or SyncFromIssues(boardID).

### 3.2 Edge <-> issue_deps Sync & Deadlock Prevention (f-baf435c0)
- When two canvas_nodes both have non-null issue_id:
  - A canvas edge with kind=blocks from Node A to Node B maps to issue_deps(blocker_id=A.issue_id, blocked_id=B.issue_id, kind=blocks).
  - A canvas edge with kind=implements or kind=relates maps to issue_deps(..., kind=relates).
- CRITICAL GUARD: Before inserting a kind=blocks row into issue_deps, issue_sync.go checks in-memory reachability across existing blocks edges. If a transitive path already exists between A and B (or would create a cycle), it skips or downgrades redundant transitive blocks edges so issuestore.depWouldCycle is never invoked on a diamond/double-blocks path.

### 3.3 Branch Promotion Semantics (PromoteBranch)
When PromoteBranch(ctx, boardID, decisionNodeID, winningBranchID, disagreeAndCommit, actor) executes:
1. Validates the Decision Gate via decision.go:
   - If reversibility == type1, requires non-empty WorkingBackwards.CustomerProblem, PressReleaseHeadline, and ReversalCost.
   - Requires at least 2 evaluated options in Options or explicit override.
2. Marks winningBranchID as status=promoted and merges/activates its nodes into the active board view.
3. For every feature and todo node on winningBranchID where issue_id IS NULL:
   - Creates a real Fabrik issue in issues (status=open, title, body, acceptance, kind).
   - Updates canvas_nodes.issue_id and sets canvas_nodes.status=open.
4. Materializes directed edges between materialized nodes into issue_deps (using the cycle/redundancy-safe sync).
5. Marks all competing candidate branches under decisionNodeID as status=archived with commit_rationale = disagreeAndCommit, and sets their nodes to status=archived.
6. Writes a durable observation to ~/.fabrik/memory.db via memory store (kind=decision, title=decisionNode.Title, content=formatted Markdown of winning option, trade-offs, rejected options, and disagree-and-commit rationale) and stores the returned observation ID in canvas_nodes.mem_obs_id.

---

## 4. Code-Graph Grounding (.fabrik/graph.db)

### 4.1 Phase 1 Sparring Grounding (sparring.go)
- Extracts keywords/symbols from the user idea node and runs graph.Smart (budget 4000, max 40 nodes) against .fabrik/graph.db plus memory.Search against ~/.fabrik/memory.db.
- Injects matched symbols, Louvain communities, execution processes, and prior architectural decisions into the sparring prompt so the agent grounds its challenge in real repo code.

### 4.2 Phase 3 Blast-Radius Type-1 / Type-2 Classifier (classifier.go)
- AnalyzeBlastRadius(repoPath string, fileRefs []FileRef, text string) (*BlastRadiusReport, error):
  - Queries .fabrik/graph.db for each referenced symbol/file using Impact (depth 3), GodNodes (top 20), and RouteMap.
  - Computes deterministic signals:
    - TouchesGodNode: true if any referenced symbol or direct caller is in GodNodes.
    - CrossCommunityCount: number of distinct Louvain communities in the depth-2 impact set.
    - TouchesPublicRoutes: true if any symbol maps to an HTTP/RPC route in RouteMap.
    - TouchesSchemaOrMigration: true if any file path matches *migrate*, *.sql, schema*, or store.go.
    - ImpactedSymbolsCount: total downstream callers.
  - Classification Rule:
    - Automatically classifies as **type1 (One-Way Door)** if TouchesSchemaOrMigration || TouchesPublicRoutes || TouchesGodNode || CrossCommunityCount >= 3 || ImpactedSymbolsCount >= 25.
    - Otherwise classifies as **type2 (Two-Way Door)**.
  - Seeds the Blast Radius & Coupling criterion score (1..5) in the Google Trade-Off Matrix.

### 4.3 Phase 4 Deterministic Auto-Linker (decompose.go)
- VerifyAndLinkNodes(repoPath string, boardID string, nodes []Node):
  - Validates every FileRef in file_refs_json against .fabrik/graph.db.
  - Drops or marks Verified=false on any non-existent path/symbol.
  - Computes pairwise overlap across todo nodes on the active branch: if Node A and Node B touch the same file, share a direct call edge, or lie on a graph.Trace path of length <= 2, creates an auto-linked canvas_edge (auto_linked=1, confidence=0.6..0.95, kind=relates or blocks).

---

## 5. Agent Adapter (cli/internal/canvas/agent.go)

- AgentMode: sparring | branch | decompose | chat | execute
- AgentRequest: {Mode, RepoPath, BoardID, BranchID, ScopeNodeIDs []string, Prompt, GraphContext, MemoryContext}
- AgentResponse: {Reply string, Questions []string, Patch *CanvasPatch, Provider string}
- AgentProvider interface: { Name() string; Run(ctx context.Context, req AgentRequest) (*AgentResponse, error) }
- Implementations:
  1. OpenCodeProvider: invokes opencode run --format json (or configured OpenCode HTTP/SDK endpoint) with a strict JSON schema prompt returning AgentResponse.
  2. CursorProvider: invokes cursor agent CLI / configured command runner returning AgentResponse.
  3. FakeAgentProvider: deterministic offline implementation used automatically in unit/parity tests or when FABRIK_CANVAS_AGENT=fake.

---

## 6. CLI & MCP Surface

### 6.1 CLI Subcommands (cli/cmd/fabrik/canvas.go)
All commands support --json and --board <id> (defaults to the repo default board, auto-creating main branch on init):
- fabrik canvas init [--title <title>] [--json]
- fabrik canvas show [--board <id>] [--branch <id>] [--json]
- fabrik canvas node <add|update|delete|list> [--kind idea|decision|feature|todo] [--title ...] [--body ...] [--acceptance ...] [--x 0 --y 0] [--file-ref path:symbol] [--json]
- fabrik canvas edge <add|delete|list> --from <id> --to <id> [--kind leads_to|blocks|relates|branch_of|implements] [--json]
- fabrik canvas branch <create|list|compare> --name <name> [--decision <node-id>] [--json]
- fabrik canvas decide --node <decision-node-id> [--reversibility type1|type2] [--confidence 0..100] [--working-backwards <json>] [--criteria <json>] [--options <json>] [--auto-classify] [--json]
- fabrik canvas promote --decision <decision-node-id> --branch <branch-id> --rationale <disagree-and-commit> [--json]
- fabrik canvas decompose --node <feature-or-decision-id> [--provider opencode|cursor|fake] [--auto-link] [--json]
- fabrik canvas chat --prompt <text> [--scope-nodes id1,id2] [--branch <id>] [--apply-patch] [--provider opencode|cursor|fake] [--json]
- fabrik canvas handoff --node <todo-node-id> [--execute] [--provider opencode|cursor|fake] [--json]
- fabrik canvas sync [--board <id>] [--json]

### 6.2 MCP Tools (cli/internal/mcpserver/)
- canvas_state: Load board, branches, nodes, edges, decisions, and recent chat messages.
- canvas_patch: Apply a batch CanvasPatch (nodes, edges, branches, positions) and sync with issues.db.
- canvas_decide: Run code-graph blast-radius classification and update a Decision Gate record.
- canvas_promote: Promote a winning candidate branch, materialize Fabrik issues/deps, archive losing branches, and log to memory.db.
- canvas_decompose: Decompose a promoted feature/concept into atomic To-Do nodes and run deterministic .fabrik/graph.db auto-linking.
- canvas_handoff: Build the Execution Context Packet for a To-Do node and optionally claim/dispatch execution.

---

## 7. Wails3 GUI Architecture (gui/)

### 7.1 Service Layer (gui/service.go)
Exposes typed Wails methods shelling out to fabrik canvas ... --json (matching existing service.go pattern) and normalising slices to []:
- GetCanvasState(repo, boardID, branchID string) (*CanvasStateResult, error)
- InitCanvasBoard(repo, title string) (*CanvasBoard, error)
- UpsertCanvasNode(repo string, input CanvasNodeInput) (*CanvasNode, error)
- DeleteCanvasNode(repo, boardID, nodeID string) error
- UpsertCanvasEdge(repo string, input CanvasEdgeInput) (*CanvasEdge, error)
- DeleteCanvasEdge(repo, boardID, edgeID string) error
- CreateCanvasBranch(repo, boardID, decisionNodeID, name string) (*CanvasBranch, error)
- CompareCanvasBranches(repo, boardID, decisionNodeID string) (*CanvasBranchComparison, error)
- EvaluateCanvasDecision(repo string, input CanvasDecisionInput) (*CanvasDecisionRecord, error)
- PromoteCanvasBranch(repo, boardID, decisionNodeID, branchID, rationale string) (*CanvasPromoteResult, error)
- DecomposeCanvasNode(repo, boardID, nodeID, provider string) (*CanvasDecomposeResult, error)
- SendCanvasChat(repo string, input CanvasChatInput) (*CanvasChatResult, error)
- BuildCanvasHandoff(repo, boardID, nodeID string, execute bool, provider string) (*CanvasHandoffPacket, error)
- SyncCanvasIssues(repo, boardID string) (*CanvasStateResult, error)

### 7.2 SolidJS Frontend Components (gui/frontend/src/features/canvas/)
- Navigation: Update AppScreen union in gui/frontend/src/components/layout/header-bar.tsx to board | canvas | memory | lookup | settings and add the Canvas tab.
- canvas-view.tsx: Top-level screen coordinating active board, branch bar, infinite canvas viewport, decision gate inspector, chat drawer, and handoff modal.
- canvas-viewport.tsx: Hardware-accelerated HTML5/SVG pan-and-zoom infinite canvas (drag nodes to update x,y, drag port handles to connect directed edges, multi-select box/Shift+click to scope chat, minimap & zoom controls).
- canvas-node-card.tsx: Distinct visual cards for Idea (violet bulb), Decision Gate (amber Type-1/Type-2 door badge + confidence bar), Feature (cyan epic/feature badge + issue ID), and To-Do (emerald/blue live status badge open|active|done, acceptance checklist count, verified file_refs pills).
- canvas-branch-bar.tsx: Top bar showing active branch (main vs candidate/promoted/archived branches), + Branch Concept action, and side-by-side branch comparison toggle.
- canvas-decision-gate.tsx: Dedicated inspector panel implementing the Jeff Bezos + Google rubric:
  - Type-1 (One-Way Door) vs Type-2 (Two-Way Door) indicator with .fabrik/graph.db blast-radius breakdown (God-nodes, communities, routes, schema touches).
  - 0..100% Info Confidence slider with the 70% Type-2 Fast-Path indicator.
  - Working Backwards (Customer Problem, Press Release Headline, FAQ Risks, Reversal Cost) form for Type-1 doors.
  - Google Trade-Off Matrix table comparing candidate branches across weighted criteria.
  - Promote Winner & Disagree-and-Commit action button.
- canvas-chat-drawer.tsx: Right-hand drawer displaying scoped node/branch pills, Socratic Sparring quick-actions (Challenge Idea, Propose 2 Branches, Decompose into To-Dos, Auto-Link Code Graph), chat history, and 1-click CanvasPatch preview/apply.
- canvas-handoff-modal.tsx: Displays the full Execution Context Packet (Root Idea -> Decision Guardrails -> Feature -> To-Do Acceptance -> Context360 code snippets) with Copy Context Packet, Dispatch to OpenCode, and Dispatch to Cursor buttons.

---

## 8. Proposed Fabrik Issues (21 Atomic Tickets across 7 Phases)

- Epic: Decision & Thinking Canvas Module (Fabrik Ticket + Graph + Agent Canvas)
- Phase 1 (Storage & Core): C01 -> C02 -> C03 -> C04 -> C05
- Phase 2 (Decision Engine): C06 -> C07 -> C08
- Phase 3 (Agent Backend & Auto-Linker): C09 -> C10 -> C11 -> C12
- Phase 4 (Execution Handoff & Live Back-Sync): C13 -> C14
- Phase 5 (CLI & MCP): C15 -> C16
- Phase 6 (Wails3 GUI): C17 -> C18 -> C19 -> C20 -> C21

### Landed Fabrik Issue IDs
- **Epic**: f-daea4cb3 -- Decision & Thinking Canvas Module (Fabrik Ticket + Graph + Agent Canvas)
- **C01**: f-8eb97b0b -- C01: SQLite migration 003_canvas.sql for boards, branches, nodes, edges, decisions, chat (READY)
- **C02**: f-7e22ec8e -- C02: Core domain types & validation in cli/internal/canvas/types.go (blocked by f-8eb97b0b)
- **C03**: f-dc4e7592 -- C03: Canvas store CRUD in cli/internal/canvas/store.go for boards, nodes, and directed edges (blocked by f-7e22ec8e)
- **C04**: f-98061023 -- C04: Bidirectional sync between canvas_nodes/canvas_edges and Fabrik issues/issue_deps (blocked by f-dc4e7592)
- **C05**: f-8fbef24c -- C05: Snapshot export/import extension in .fabrik/export/ for canvas state (blocked by f-98061023)
- **C06**: f-b4411334 -- C06: Code-graph blast-radius analyzer in cli/internal/canvas/classifier.go (Type-1 vs Type-2 doors) (blocked by f-8fbef24c)
- **C07**: f-086f4e9f -- C07: Decision Gate store & rubric engine in cli/internal/canvas/decision.go (blocked by f-b4411334)
- **C08**: f-edc1a5cd -- C08: Branching & Promotion engine in cli/internal/canvas/branch.go (blocked by f-086f4e9f)
- **C09**: f-e54b5b39 -- C09: Agent provider interface & OpenCode/Cursor runner adapter in cli/internal/canvas/agent.go (blocked by f-edc1a5cd)
- **C10**: f-930fba59 -- C10: Phase 1 Capture & Sparring service in cli/internal/canvas/sparring.go (blocked by f-e54b5b39)
- **C11**: f-bd98f591 -- C11: Phase 4 Decomposition & Deterministic Auto-Linker in cli/internal/canvas/decompose.go (blocked by f-930fba59)
- **C12**: f-e4c2246f -- C12: Scoped General Chat service in cli/internal/canvas/chat.go (blocked by f-bd98f591)
- **C13**: f-85131c27 -- C13: Execution Context Packet builder in cli/internal/canvas/handoff.go (blocked by f-e4c2246f)
- **C14**: f-8c0071ad -- C14: Agent Handoff & Live Back-Sync in cli/internal/canvas/execute.go (blocked by f-85131c27)
- **C15**: f-fc07847b -- C15: fabrik canvas CLI subcommands in cli/cmd/fabrik/canvas.go (blocked by f-8c0071ad)
- **C16**: f-84165df4 -- C16: MCP server tools for Canvas in cli/internal/mcpserver/ (blocked by f-fc07847b)
- **C17**: f-e9ee9c63 -- C17: gui/service.go Canvas methods, Wails bindings, and frontend types/canvas.ts + lib/api.ts (blocked by f-84165df4)
- **C18**: f-e29905a0 -- C18: HeaderBar canvas tab + Infinite Canvas viewport & typed node cards in gui (blocked by f-e9ee9c63)
- **C19**: f-6546dd36 -- C19: Branch switcher bar & Google/Bezos Decision Gate UI panel in gui (blocked by f-e29905a0)
- **C20**: f-d71bab33 -- C20: Context-scoped General Chat drawer in gui (canvas-chat-drawer.tsx) (blocked by f-6546dd36)
- **C21**: f-39171a4f -- C21: Execution Handoff modal & live ticket status sync on canvas (canvas-handoff-modal.tsx) (blocked by f-d71bab33)
