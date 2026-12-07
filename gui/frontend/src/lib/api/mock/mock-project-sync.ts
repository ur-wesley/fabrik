import type {
  GlobalSyncResult,
  ProjectConfig,
  RepoExportResult,
  RepoImportResult,
  RepoSyncResult,
  RepoSyncStatus,
} from '../../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';

export type MockGlobalSyncStatus = {
  enabled: boolean;
  dir: string;
  remote: string;
  branch: string;
  include: string[];
  repo_exists: boolean;
  dirty: boolean;
};

export function defaultProjectConfig(): ProjectConfig {
  return {
    sync: {
      issues: true,
      memory: true,
      canvas: false,
      auto_import: true,
      auto_export: true,
      branch: '',
    },
    wiki: {
      dir: '.fabrik/wiki',
      mode: 'auto',
      site: true,
      root_llms_txt: false,
    },
    session: {
      auto_lock: true,
      auto_commit: false,
    },
    project: {
      agent: '',
      apps: [],
      skills: [],
      subagents: [],
      models: {},
      tools: {},
    },
    lead: {
      type: '',
      id: '',
      auto_triage_unassigned: false,
    },
    workflow: {
      handoffs: [],
    },
  };
}

const mockConfigs = new Map<string, ProjectConfig>();
let mockGlobal: MockGlobalSyncStatus = {
  enabled: false,
  dir: 'AppData/io.w4y.fabrik/global-sync',
  remote: '',
  branch: 'main',
  include: ['memory', 'canvas', 'flows'],
  repo_exists: false,
  dirty: false,
};

function configFor(repo: string): ProjectConfig {
  const existing = mockConfigs.get(repo);
  if (existing !== undefined) {
    return existing;
  }
  const fresh = defaultProjectConfig();
  mockConfigs.set(repo, fresh);
  return fresh;
}

function repoStatus(repo: string): RepoSyncStatus {
  const cfg = configFor(repo);
  const enabled = [
    cfg.sync.issues ? 'issues' : '',
    cfg.sync.memory ? 'memory' : '',
    cfg.sync.canvas ? 'canvas' : '',
  ].filter((entry) => entry !== '');
  return {
    repo_root: repo,
    remote: 'origin',
    branch: 'main',
    mode: cfg.sync.branch ? 'sync_branch' : 'current_branch',
    sync_branch: cfg.sync.branch,
    has_remote: true,
    dirty: false,
    enabled,
  };
}

function repoResult(_repo: string): RepoSyncResult {
  return {
    remote: 'origin',
    branch: 'main',
    mode: 'current_branch',
    pulled: true,
    pushed: true,
    committed: true,
    import: {
      imported: [],
      skipped: [],
      issues: 0,
      issues_present: 0,
      observations: 0,
      observations_present: 0,
      canvas: 0,
      workflows: 0,
      no_op: true,
    },
    export: { wrote: [], issues: 0, observations: 0, canvas: 0, workflows: 0 },
  };
}

function globalResult(): GlobalSyncResult {
  return {
    pulled: true,
    pushed: true,
    committed: true,
    imported: ['memory', 'canvas', 'flows'],
    exported: ['memory', 'canvas', 'flows'],
    observations: 0,
    canvas: 0,
    flows: 0,
  };
}

export const PROJECT_SYNC_MOCK_HANDLERS = {
  Get(repo: string): ProjectConfig {
    return structuredClone(configFor(repo));
  },
  Save(repo: string, cfg: ProjectConfig): ProjectConfig {
    const next = structuredClone(cfg);
    mockConfigs.set(repo, next);
    return structuredClone(next);
  },
  Status(repo: string): RepoSyncStatus {
    return repoStatus(repo);
  },
  Pull(repo: string): RepoSyncResult {
    return repoResult(repo);
  },
  Push(repo: string): RepoSyncResult {
    return repoResult(repo);
  },
  Sync(repo: string): RepoSyncResult {
    return repoResult(repo);
  },
  Import(_repo: string): RepoImportResult {
    return {
      imported: [],
      skipped: [],
      issues: 0,
      issues_present: 0,
      observations: 0,
      observations_present: 0,
      canvas: 0,
      workflows: 0,
      no_op: true,
    };
  },
  Export(_repo: string): RepoExportResult {
    return { wrote: [], issues: 0, observations: 0, canvas: 0, workflows: 0 };
  },
  GlobalStatus(): MockGlobalSyncStatus {
    return structuredClone(mockGlobal);
  },
  GlobalInit(remote: string, dir: string): MockGlobalSyncStatus {
    mockGlobal = {
      ...mockGlobal,
      enabled: true,
      remote: remote.trim() === '' ? mockGlobal.remote : remote.trim(),
      dir: dir.trim() === '' ? mockGlobal.dir : dir.trim(),
      repo_exists: true,
    };
    return structuredClone(mockGlobal);
  },
  GlobalPull(): GlobalSyncResult {
    return globalResult();
  },
  GlobalPush(): GlobalSyncResult {
    return globalResult();
  },
  GlobalSync(): GlobalSyncResult {
    return globalResult();
  },
};

export function resetProjectSyncMockForTest(): void {
  mockConfigs.clear();
  mockGlobal = {
    enabled: false,
    dir: 'AppData/io.w4y.fabrik/global-sync',
    remote: '',
    branch: 'main',
    include: ['memory', 'canvas', 'flows'],
    repo_exists: false,
    dirty: false,
  };
}
