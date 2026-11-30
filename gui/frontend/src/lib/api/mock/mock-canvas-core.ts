import { boolArg, numArg, objArg, rawStrArg, strArg, strProp } from './helpers';

const MOCK_DECIDE_CLASSIFICATION = () => ({
  classification: {
    reversibility: 'type2',
    confidence: 65,
    reasons: ['virtual project; heuristic only'],
    signals: {
      virtual: true,
      grounded: false,
      touches_god_node: false,
      god_ids: [],
      communities_crossed: 0,
      impacted_symbols: 0,
      touches_public_route: false,
      route_handlers: [],
      touches_migration: false,
      migration_paths: [],
      heuristic_type1: [],
      heuristic_type2: [],
    },
  },
  decision: null,
  is_virtual: true,
});

function mockBranch(id: string) {
  return {
    id,
    board_id: 'cb-mock',
    parent_branch_id: null,
    name: 'Mock branch',
    status: 'active',
    commit_rationale: '',
    created_at: new Date().toISOString(),
    updated_at: new Date().toISOString(),
  };
}

export const CANVAS_CORE_MOCK_HANDLERS = {
  CanvasListProjects: () => [
    {
      id: 'cp-demo1',
      title: 'Demo thinking space',
      repo_path: null,
      last_opened_at: new Date().toISOString(),
      created_at: new Date().toISOString(),
    },
  ],
  CanvasGetProject: (args: readonly unknown[]) => ({
    id: strArg(args, 0, 'cp-demo1'),
    title: 'Demo thinking space',
    repo_path: null,
    last_opened_at: new Date().toISOString(),
    created_at: new Date().toISOString(),
  }),
  CanvasTouchProject: (args: readonly unknown[]) => ({
    id: strArg(args, 0, 'cp-demo1'),
    title: 'Demo thinking space',
    repo_path: null,
    last_opened_at: new Date().toISOString(),
    created_at: new Date().toISOString(),
  }),
  CanvasCreateProject: (args: readonly unknown[]) => {
    const repo = rawStrArg(args, 1);
    return {
      id: `cp-mock${Math.floor(Math.random() * 1000)}`,
      title: strArg(args, 0, 'Untitled canvas'),
      repo_path: repo !== '' ? repo : null,
      last_opened_at: new Date().toISOString(),
      created_at: new Date().toISOString(),
    };
  },
  CanvasLinkRepo: (args: readonly unknown[]) => ({
    id: strArg(args, 0, 'cp-demo1'),
    title: 'Demo thinking space',
    repo_path: rawStrArg(args, 1),
    last_opened_at: new Date().toISOString(),
    created_at: new Date().toISOString(),
  }),
  CanvasRenameProject: (args: readonly unknown[]) => ({
    id: strArg(args, 0, 'cp-demo1'),
    title: strArg(args, 1, 'Untitled canvas'),
    repo_path: null,
    last_opened_at: new Date().toISOString(),
    created_at: new Date().toISOString(),
  }),
  CanvasUnlinkRepo: (args: readonly unknown[]) => ({
    id: strArg(args, 0, 'cp-demo1'),
    title: 'Demo thinking space',
    repo_path: null,
    last_opened_at: new Date().toISOString(),
    created_at: new Date().toISOString(),
  }),
  CanvasDeleteProject: () => undefined,
  CanvasListBoards: () => [],
  CanvasGetBoard: (args: readonly unknown[]) => ({
    id: strArg(args, 0, 'cb-mock'),
    project_id: 'cp-demo1',
    title: 'Demo board',
    created_at: new Date().toISOString(),
    updated_at: new Date().toISOString(),
  }),
  CanvasCreateBoard: (args: readonly unknown[]) => ({
    id: `cb-mock${Math.floor(Math.random() * 1000)}`,
    project_id: strArg(args, 0, 'cp-demo1'),
    title: strArg(args, 1, 'Untitled board'),
    created_at: new Date().toISOString(),
    updated_at: new Date().toISOString(),
  }),
  CanvasRenameBoard: (args: readonly unknown[]) => ({
    id: strArg(args, 0, 'cb-mock'),
    project_id: 'cp-demo1',
    title: strArg(args, 1, 'Untitled board'),
    created_at: new Date().toISOString(),
    updated_at: new Date().toISOString(),
  }),
  CanvasDeleteBoard: () => undefined,
  CanvasListThoughts: () => [],
  CanvasListBranches: () => [],
  CanvasListEdges: () => [],
  CanvasListLayout: () => [],
  CanvasUpdateBranch: (args: readonly unknown[]) => ({
    id: strArg(args, 0, 'cbr-mock1'),
    board_id: 'cb-mock',
    parent_branch_id: null,
    name: strArg(args, 1, 'Mock branch'),
    status: strArg(args, 2, 'active'),
    commit_rationale: rawStrArg(args, 3),
    created_at: new Date().toISOString(),
    updated_at: new Date().toISOString(),
  }),
  CanvasSetBranchStatus: (args: readonly unknown[]) => ({
    id: strArg(args, 0, 'cbr-mock1'),
    board_id: 'cb-mock',
    parent_branch_id: null,
    name: 'Mock branch',
    status: strArg(args, 1, 'active'),
    commit_rationale: '',
    created_at: new Date().toISOString(),
    updated_at: new Date().toISOString(),
  }),
  CanvasDeleteBranch: () => undefined,
  CanvasDeleteDecision: () => undefined,
  CanvasGetDecision: () => null,
  CanvasAutoLink: (args: readonly unknown[]) => ({
    thoughts_scanned: 0,
    refs_stripped: 0,
    refs_updated: 0,
    edge_suggestions: 0,
    edges_applied: 0,
    dry_run: boolArg(args, 1),
    virtual: true,
    suggestions: [],
  }),
  CanvasListProjectFiles: (args: readonly unknown[]) => {
    const q = rawStrArg(args, 2).toLowerCase();
    const all = [
      { path: 'docs/CANVAS.md', dir: 'docs', name: 'CANVAS.md' },
      { path: 'cli/canvasapi/files.go', dir: 'cli/canvasapi', name: 'files.go' },
      {
        path: 'cli/internal/canvasacp/runtime.go',
        dir: 'cli/internal/canvasacp',
        name: 'runtime.go',
      },
      {
        path: 'gui/frontend/src/features/chats/chat-composer.tsx',
        dir: 'gui/frontend/src/features/chats',
        name: 'chat-composer.tsx',
      },
    ];
    return q === '' ? all : all.filter((f) => f.path.toLowerCase().includes(q));
  },
  CanvasThinkSplit: () => ({ children: [], edges: [] }),
  CanvasThinkSuggestSplit: () => [
    {
      kind: 'task',
      title: 'Define schema & validation',
      body: 'Add store types and input checks',
    },
    {
      kind: 'task',
      title: 'Wire service & UI action',
      body: 'Connect backend RPC and verification',
    },
  ],
  CanvasThinkCluster: () => ({ clusters: [], positions: [] }),
  CanvasThinkSort: () => [],
  CanvasThinkCompare: () => ({
    board_id: '',
    branch_a: mockBranch('cbr-mock-a'),
    branch_b: mockBranch('cbr-mock-b'),
    added: [],
    removed: [],
    same: [],
  }),
  CanvasThinkMerge: () => ({
    winner: mockBranch('cbr-mock-a'),
    loser: mockBranch('cbr-mock-b'),
    copied: [],
    links: [],
  }),
  CanvasThinkCreateBranch: () => null,
  CanvasThinkApplyEvent: () => '',
  CanvasDecideClassify: MOCK_DECIDE_CLASSIFICATION,
  CanvasDecideClassifyWithModel: MOCK_DECIDE_CLASSIFICATION,
  CanvasDecideScoreOptions: (args: readonly unknown[]) => ({
    model_key: strArg(args, 1, 'local'),
    options: [],
  }),
  CanvasDecideUpsert: (args: readonly unknown[]) => ({
    thought_id: strArg(args, 0, 'ct-mock'),
    reversibility: 'type2',
    info_confidence: 65,
    working_backwards_json: '{}',
    criteria_json: '[]',
    options_json: '[]',
    selected_branch_id: null,
    disagree_and_commit: '',
    decided_by: '',
    decided_at: null,
  }),
  CanvasDecideCommit: (args: readonly unknown[]) => ({
    decision: {
      thought_id: strArg(args, 0, 'ct-mock'),
      reversibility: 'type2',
      info_confidence: 65,
      working_backwards_json: '{}',
      criteria_json: '[]',
      options_json: '[]',
      selected_branch_id: strArg(args, 1, 'cbr-mock'),
      disagree_and_commit: rawStrArg(args, 2),
      decided_by: rawStrArg(args, 3),
      decided_at: new Date().toISOString(),
    },
    totals: [],
  }),
  CanvasPromotePlan: () => ({
    epic_issue_id: '',
    epic_title: 'Mock epic',
    epic_reused: false,
    features: [
      {
        title: 'Mock feature',
        issue_id: '',
        reused: false,
        tasks: [{ title: 'Mock task', issue_id: '', reused: false }],
      },
    ],
    dry_run: true,
    planned_blocks: 2,
  }),
  CanvasPromoteRun: () => ({
    epic_issue_id: 'f-mock1',
    epic_title: 'Mock epic',
    epic_reused: false,
    features: [
      {
        title: 'Mock feature',
        issue_id: 'f-mock2',
        reused: false,
        tasks: [{ title: 'Mock task', issue_id: 'f-mock3', reused: false }],
      },
    ],
    dry_run: false,
    planned_blocks: 2,
  }),
  CanvasMaterializeThought: () => ({
    parent_issue_id: 'f-mock1',
    parent_kind: 'feature',
    parent_title: 'Mock materialized feature',
    parent_reused: false,
    tasks: [{ title: 'Mock task', issue_id: 'f-mock2', reused: false }],
  }),
  CanvasSetPosition: (args: readonly unknown[]) => ({
    thought_id: strArg(args, 0, 'ct-mock'),
    x: numArg(args, 1, 0),
    y: numArg(args, 2, 0),
  }),
  CanvasSetPositions: (args: readonly unknown[]) => {
    const raw: readonly unknown[] = Array.isArray(args[0]) ? args[0] : [];
    return raw.map((entry) => {
      if (typeof entry !== 'object' || entry === null) {
        return { thought_id: 'ct-mock', x: 0, y: 0 };
      }
      const tid: unknown = Reflect.get(entry, 'thought_id');
      const xVal: unknown = Reflect.get(entry, 'x');
      const yVal: unknown = Reflect.get(entry, 'y');
      return {
        thought_id: typeof tid === 'string' ? tid : 'ct-mock',
        x: typeof xVal === 'number' ? xVal : 0,
        y: typeof yVal === 'number' ? yVal : 0,
      };
    });
  },
  CanvasUpdateThought: (args: readonly unknown[]) => {
    const input = objArg(args, 1);
    const branchId = strProp(input, 'BranchID');
    return {
      id: strArg(args, 0, 'ct-mock1'),
      board_id: 'cb-mock',
      branch_id: branchId !== '' ? branchId : null,
      kind: strProp(input, 'Kind', 'note'),
      title: strProp(input, 'Title', 'mock thought'),
      body: strProp(input, 'Body', ''),
      issue_id: null,
      issue_repo: null,
      file_refs_json: strProp(input, 'FileRefsJSON', '[]'),
      meta_json: strProp(input, 'MetaJSON', '{}'),
      created_at: new Date().toISOString(),
      updated_at: new Date().toISOString(),
    };
  },
  CanvasArchiveThought: (args: readonly unknown[]) => {
    const raw = objArg(args, 0);
    const archivedAt =
      raw !== null && Reflect.get(raw, 'archived') === true ? new Date().toISOString() : '';
    return {
      thoughts: [
        {
          id: strProp(raw, 'thought_id', 'ct-mock1'),
          board_id: 'cb-mock',
          branch_id: null,
          kind: 'task',
          title: 'Mock archived thought',
          body: '',
          issue_id: null,
          issue_repo: null,
          file_refs_json: '[]',
          meta_json: '{}',
          archived_at: archivedAt,
          created_at: new Date().toISOString(),
          updated_at: new Date().toISOString(),
        },
      ],
      closed_issues: [],
      archived_chats: 0,
    };
  },
  CanvasMoveThoughtsToBoard: (args: readonly unknown[]) => {
    const raw = args[0];
    const ids = Array.isArray(raw) ? raw.filter((id): id is string => typeof id === 'string') : [];
    const destBoardID = strArg(args, 1, 'cb-mock');
    const now = new Date().toISOString();
    return ids.map((id) => ({
      id,
      board_id: destBoardID,
      branch_id: null,
      kind: 'task',
      title: `Mock moved thought ${id}`,
      body: '',
      issue_id: null,
      issue_repo: null,
      file_refs_json: '[]',
      meta_json: '{}',
      archived_at: '',
      created_at: now,
      updated_at: now,
    }));
  },
  CanvasDeleteThought: () => undefined,
  CanvasDeleteEdge: () => undefined,
};
