import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import { WorkspaceService } from './services.gen';
import type { WikiBuildSnapshot } from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import type {
  AskResult as WikiAskResult,
  BuildResult as WikiBuildResult,
  Manifest as WikiManifest,
  PageContent as WikiPageContent,
  Provenance as WikiProvenance,
  SearchResult as WikiSearchResult,
  StatusResult as WikiStatusResult,
} from '../../../bindings/github.com/ur-wesley/fabrik/cli/internal/wiki/models';
import { repoPathKey } from '../repo';
import { WORKSPACE_MOCK_HANDLERS } from './mock/mock-workspace';
import { callResult, requireNonNull } from './runtime';

export const WIKI_EVENT_BUILD_PROGRESS = 'wiki-build-progress' as const;

export type WikiBuildStage =
  | 'graph'
  | 'planning'
  | 'outline'
  | 'writing'
  | 'indexing'
  | 'site'
  | 'done'
  | 'error'
  | 'cancelled';

export type WikiPageStatus =
  | 'queued'
  | 'writing'
  | 'done'
  | 'cached'
  | 'failed'
  | 'updated'
  | 'reanchored'
  | 'kept';

export interface WikiBuildProgressEvent {
  run_id: string;
  repo_path: string;
  stage: WikiBuildStage;
  // The resolved build mode: 'ai' or 'deterministic' (auto and quick builds report what ran).
  mode?: string;
  provider?: string;
  model?: string;
  total_pages: number;
  completed_pages: number;
  current_slug?: string;
  current_title?: string;
  activity?: string;
  elapsed_ms: number;
  error?: string;
  pages?: readonly { slug: string; title: string; parent_slug?: string }[];
  page_status?: WikiPageStatus;
  warning?: string;
  pages_written?: number;
  pages_cached?: number;
  pages_failed?: number;
  pages_updated?: number;
  pages_reanchored?: number;
  pages_kept?: number;
}

const WIKI_STAGES = new Set<string>([
  'graph',
  'planning',
  'outline',
  'writing',
  'indexing',
  'site',
  'done',
  'error',
  'cancelled',
]);

export function isWikiBuildStage(raw: string): raw is WikiBuildStage {
  return WIKI_STAGES.has(raw);
}

const WIKI_PAGE_STATUSES = new Set<string>([
  'queued',
  'writing',
  'done',
  'cached',
  'failed',
  'updated',
  'reanchored',
  'kept',
]);

export function isWikiPageStatus(raw: string): raw is WikiPageStatus {
  return WIKI_PAGE_STATUSES.has(raw);
}

export function isWikiBuildProgressEvent(raw: unknown): raw is WikiBuildProgressEvent {
  if (typeof raw !== 'object' || raw === null) {
    return false;
  }
  const runId: unknown = Reflect.get(raw, 'run_id');
  const repoPath: unknown = Reflect.get(raw, 'repo_path');
  const stage: unknown = Reflect.get(raw, 'stage');
  return (
    typeof runId === 'string' &&
    typeof repoPath === 'string' &&
    typeof stage === 'string' &&
    WIKI_STAGES.has(stage)
  );
}

// Decides whether a wiki progress event belongs to the build the GUI is tracking.
// A known run id is authoritative (events from other runs are rejected even for the
// same repo); without one, compare normalized repo paths, since Go emits forward-slash
// paths while the GUI holds backslash Windows paths.
export function matchesWikiBuild(ev: WikiBuildProgressEvent, repo: string, runId: string): boolean {
  if (runId !== '') {
    return ev.run_id === runId;
  }
  return repoPathKey(ev.repo_path) === repoPathKey(repo);
}

export interface WikiBuildOptions {
  readonly mode?: string;
  readonly provider?: string;
  readonly model?: string;
  readonly fresh?: boolean;
}

export interface WikiStartBuildOptions {
  readonly provider: string;
  readonly model: string;
  readonly mode?: string;
  readonly fresh?: boolean;
  readonly replan?: boolean;
}

export type {
  WikiAskResult,
  WikiBuildResult,
  WikiManifest,
  WikiPageContent,
  WikiProvenance,
  WikiSearchResult,
  WikiStatusResult,
};

export const wikiApi = {
  wikiStatus(repoPath: string): ResultAsync<WikiStatusResult, Error> {
    return callResult<WikiStatusResult>(
      async () => requireNonNull(await WorkspaceService.WikiStatus(repoPath), 'WikiStatus'),
      'WikiStatus',
      WORKSPACE_MOCK_HANDLERS.WikiStatus,
    );
  },

  wikiList(repoPath: string): ResultAsync<WikiManifest, Error> {
    return callResult<WikiManifest>(
      async () => requireNonNull(await WorkspaceService.WikiList(repoPath), 'WikiList'),
      'WikiList',
      WORKSPACE_MOCK_HANDLERS.WikiList,
    );
  },

  wikiRead(repoPath: string, slug: string): ResultAsync<WikiPageContent, Error> {
    return callResult<WikiPageContent>(
      async () => requireNonNull(await WorkspaceService.WikiRead(repoPath, slug), 'WikiRead'),
      'WikiRead',
      () => WORKSPACE_MOCK_HANDLERS.WikiRead([repoPath, slug]),
    );
  },

  wikiSearch(repoPath: string, query: string, limit = 15): ResultAsync<WikiSearchResult, Error> {
    return callResult<WikiSearchResult>(
      async () =>
        requireNonNull(await WorkspaceService.WikiSearch(repoPath, query, limit), 'WikiSearch'),
      'WikiSearch',
      () => WORKSPACE_MOCK_HANDLERS.WikiSearch([repoPath, query, limit]),
    );
  },

  wikiBuild(repoPath: string, opts: WikiBuildOptions = {}): ResultAsync<WikiBuildResult, Error> {
    const mode = opts.mode ?? 'auto';
    const provider = opts.provider ?? '';
    const model = opts.model ?? '';
    const fresh = opts.fresh ?? false;
    return callResult<WikiBuildResult>(
      async () =>
        requireNonNull(
          await WorkspaceService.WikiBuild(repoPath, mode, provider, model, fresh),
          'WikiBuild',
        ),
      'WikiBuild',
      WORKSPACE_MOCK_HANDLERS.WikiBuild,
    );
  },

  wikiStartBuild(repoPath: string, opts: WikiStartBuildOptions): ResultAsync<string, Error> {
    const mode = opts.mode ?? 'ai';
    const fresh = opts.fresh ?? false;
    const replan = opts.replan ?? false;
    return callResult<string>(
      async () =>
        requireNonNull(
          await WorkspaceService.WikiStartBuild(
            repoPath,
            opts.provider,
            opts.model,
            mode,
            fresh,
            replan,
          ),
          'WikiStartBuild',
        ),
      'WikiStartBuild',
      WORKSPACE_MOCK_HANDLERS.WikiStartBuild,
    );
  },

  wikiCancelBuild(runId: string): ResultAsync<void, Error> {
    return callResult<void>(
      async () => {
        await WorkspaceService.WikiCancelBuild(runId);
      },
      'WikiCancelBuild',
      WORKSPACE_MOCK_HANDLERS.WikiCancelBuild,
    );
  },

  // Async builds still running in the engine, so a window that opened mid-run can catch up.
  wikiActiveBuilds(): ResultAsync<readonly WikiBuildSnapshot[], Error> {
    return callResult<readonly WikiBuildSnapshot[]>(
      // The engine returns an empty list, never null, when nothing runs.
      async () => (await WorkspaceService.WikiActiveBuilds()) ?? [],
      'WikiActiveBuilds',
      WORKSPACE_MOCK_HANDLERS.WikiActiveBuilds,
    );
  },

  wikiAsk(repoPath: string, question: string): ResultAsync<WikiAskResult, Error> {
    return callResult<WikiAskResult>(
      async () => requireNonNull(await WorkspaceService.WikiAsk(repoPath, question), 'WikiAsk'),
      'WikiAsk',
      () => WORKSPACE_MOCK_HANDLERS.WikiAsk([repoPath, question]),
    );
  },

  wikiExportSite(repoPath: string): ResultAsync<string, Error> {
    return callResult<string>(
      () => WorkspaceService.WikiExportSite(repoPath),
      'WikiExportSite',
      WORKSPACE_MOCK_HANDLERS.WikiExportSite,
    );
  },
};
