/* oxlint-disable eslint/max-lines -- Workspace API owns desktop, files, git, and overview endpoints in one cohesive module. */
import { fromPromise, type ResultAsync } from '@ur-wesley/ts-prelude/result';
import { Browser } from '@wailsio/runtime';
import {
  ChatService,
  DesktopService,
  FilesService,
  GitService,
  WorkspaceService,
} from './services.gen';
import type {
  EditorInfo,
  FilePreview,
  GitDiffSnapshot,
  GitFilePair,
  ProjectOverview as RawProjectOverview,
  RepoBinaryContent,
  RepoDirListing as RawRepoDirListing,
  RepoFileContent,
  RepoTaskDiscovery as RawRepoTaskDiscovery,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { RepoTaskItem as RawRepoTaskItem } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/workspace/models';
import type {
  AppUpdateStatus,
  CLIStatus,
  CreateWorkspaceProjectResult,
  DirectoryBrowseResult,
  DirectorySuggestions,
  LiveStatus,
  MCPHostRegistration,
  MoveChatSessionResult,
  OpenCodeProject,
  ProjectOverview,
  RTKGainSummary,
  RTKStatus,
  RecentRepo,
  RepoDirListing,
  RepoTaskDiscovery,
  RepoTaskItem,
} from '../../types/workspace';
import { appUpdateApi } from './app-update-api';
import { isRemoteActive } from './env-runtime';
import { gitApi } from './git';
import { CANVAS_CHAT_MOCK_HANDLERS } from './mock/mock-canvas-chat';
// moveChatSessionToProject uses the chat mock; workspace create/clone mocks live in mock-workspace.
import { WORKSPACE_MOCK_HANDLERS } from './mock/mock-workspace';
import { createServerProject } from './server-info';
import {
  callBackend,
  callResult,
  isWailsRuntime,
  requireNonNull,
  toApiError,
  voidMock,
} from './runtime';
import {
  WIKI_EVENT_BUILD_PROGRESS,
  wikiApi,
  type WikiAskResult,
  type WikiBuildOptions,
  type WikiBuildProgressEvent,
  type WikiBuildResult,
  type WikiBuildStage,
  type WikiManifest,
  type WikiPageContent,
  type WikiSearchResult,
  type WikiStartBuildOptions,
  type WikiStatusResult,
} from './wiki';

export { WIKI_EVENT_BUILD_PROGRESS };
export type {
  WikiAskResult,
  WikiBuildOptions,
  WikiBuildProgressEvent,
  WikiBuildResult,
  WikiBuildStage,
  WikiManifest,
  WikiPageContent,
  WikiSearchResult,
  WikiStartBuildOptions,
  WikiStatusResult,
};

function normalizeRepoTaskItem(raw: RawRepoTaskItem): RepoTaskItem {
  return {
    ...raw,
    depends: raw.depends ?? undefined,
  };
}

function normalizeRepoTaskDiscovery(raw: RawRepoTaskDiscovery): RepoTaskDiscovery {
  return {
    repo_path: raw.repo_path,
    tasks: (raw.tasks ?? []).map(normalizeRepoTaskItem),
    runners: raw.runners ?? [],
    generated_at: raw.generated_at,
  };
}

function normalizeProjectOverview(raw: RawProjectOverview): ProjectOverview {
  return {
    ...raw,
    languages: raw.languages ?? [],
    all_languages: raw.all_languages ?? [],
    loc_languages: raw.loc_languages ?? [],
    loc_total: raw.loc_total ?? { files: 0, lines: 0, code: 0, comments: 0, blanks: 0 },
    loc_truncated: raw.loc_truncated ?? false,
    top_dirs: raw.top_dirs ?? [],
    recent_files: raw.recent_files ?? [],
    specs: raw.specs ?? [],
    docs: raw.docs ?? [],
    flows: raw.flows ?? [],
    key_files: raw.key_files ?? [],
    tasks: (raw.tasks ?? []).map(normalizeRepoTaskItem),
    config: {
      agent: raw.config?.agent ?? '',
      apps: raw.config?.apps ?? [],
      skills_count: raw.config?.skills_count ?? 0,
      subagent_count: raw.config?.subagent_count ?? 0,
    },
    git: {
      ...raw.git,
      recent_commits: raw.git?.recent_commits ?? [],
    },
    sibling_repos: raw.sibling_repos ?? [],
  };
}

function normalizeRepoDirListing(raw: RawRepoDirListing): RepoDirListing {
  return {
    repo_path: raw.repo_path,
    rel_dir: raw.rel_dir,
    entries: raw.entries ?? [],
  };
}

export const workspaceApi = {
  getRecentRepos(): ResultAsync<readonly RecentRepo[], Error> {
    return callResult<readonly RecentRepo[]>(
      async () => (await WorkspaceService.GetRecentRepos()) ?? [],
      'GetRecentRepos',
      WORKSPACE_MOCK_HANDLERS.GetRecentRepos,
    );
  },

  discoverRepos(root: string): ResultAsync<readonly RecentRepo[], Error> {
    return callResult<readonly RecentRepo[]>(
      async () => (await WorkspaceService.DiscoverRepos(root)) ?? [],
      'DiscoverRepos',
      WORKSPACE_MOCK_HANDLERS.DiscoverRepos,
    );
  },

  suggestDirectories(
    input: string,
    fallbackRoot = '',
    limit = 25,
  ): ResultAsync<DirectorySuggestions, Error> {
    return callResult<DirectorySuggestions>(
      async () => {
        const res = await WorkspaceService.SuggestDirectories(input, fallbackRoot, limit);
        return {
          normalized_input: res.normalized_input,
          base_dir: res.base_dir,
          exact_exists: res.exact_exists,
          exact_entry: res.exact_entry ?? null,
          entries: res.entries ?? [],
        };
      },
      'SuggestDirectories',
      () => WORKSPACE_MOCK_HANDLERS.SuggestDirectories([input, fallbackRoot, limit]),
    );
  },

  browseDirectories(dir = '', showHidden = false): ResultAsync<DirectoryBrowseResult, Error> {
    return callResult<DirectoryBrowseResult>(
      async () => {
        const res = await WorkspaceService.BrowseDirectories(dir, showHidden);
        return {
          current_dir: res.current_dir,
          parent_dir: res.parent_dir,
          home_dir: res.home_dir,
          quick_places: res.quick_places ?? [],
          entries: res.entries ?? [],
          is_fabrik: res.is_fabrik,
          is_git: res.is_git,
        };
      },
      'BrowseDirectories',
      () => WORKSPACE_MOCK_HANDLERS.BrowseDirectories([dir, showHidden]),
    );
  },

  discoverOpenCodeProjects(): ResultAsync<readonly OpenCodeProject[], Error> {
    return callResult<readonly OpenCodeProject[]>(
      async () => (await WorkspaceService.DiscoverOpenCodeProjects()) ?? [],
      'DiscoverOpenCodeProjects',
      WORKSPACE_MOCK_HANDLERS.DiscoverOpenCodeProjects,
    );
  },

  cloneRepo(url: string, parentDir: string, name: string): ResultAsync<string, Error> {
    return callResult<string>(
      () => WorkspaceService.CloneRepo(url, parentDir, name),
      'CloneRepo',
      () => WORKSPACE_MOCK_HANDLERS.CloneRepo([url, parentDir, name]),
    );
  },

  async defaultProjectsDir(): Promise<string> {
    if (isRemoteActive()) {
      return '';
    }
    const res = await callResult<string>(
      () => WorkspaceService.DefaultProjectsDir(),
      'DefaultProjectsDir',
      WORKSPACE_MOCK_HANDLERS.DefaultProjectsDir,
    );
    return res.isOk() ? res.value.trim() : '';
  },

  async createProject(opts: {
    readonly name: string;
    readonly parentDir?: string;
    readonly title?: string;
    readonly gitInit?: boolean;
    readonly fabrikInit?: boolean;
  }): Promise<CreateWorkspaceProjectResult> {
    const name = opts.name.trim();
    const parentDir = (opts.parentDir ?? '').trim();
    const title = (opts.title ?? '').trim() || name;
    const gitInit = opts.gitInit ?? true;
    const fabrikInit = opts.fabrikInit ?? true;
    if (isRemoteActive()) {
      const res = await createServerProject(name, parentDir, title, gitInit, fabrikInit);
      if (res.isErr()) {
        throw res.error;
      }
      return res.value;
    }
    return callBackend<CreateWorkspaceProjectResult>(
      async () => {
        const res = await WorkspaceService.CreateProject(
          name,
          parentDir,
          title,
          gitInit,
          fabrikInit,
        );
        return {
          path: res.path,
          title: res.title,
          project_id: res.project_id,
          board_id: res.board_id,
          git_initialized: res.git_initialized,
          fabrik_initialized: res.fabrik_initialized,
          warnings: res.warnings ?? undefined,
        };
      },
      'CreateProject',
      () => WORKSPACE_MOCK_HANDLERS.CreateProject([name, parentDir, title, gitInit, fabrikInit]),
    );
  },

  async moveChatSessionToProject(
    sessionId: string,
    repoPath: string,
    switchTo = true,
  ): Promise<MoveChatSessionResult> {
    return callBackend<MoveChatSessionResult>(
      () => ChatService.MoveSessionToProject(sessionId, repoPath, switchTo),
      'MoveSessionToProject',
      () => CANVAS_CHAT_MOCK_HANDLERS.MoveSessionToProject([sessionId, repoPath, switchTo]),
    );
  },

  selectDirectory(initialDir = ''): ResultAsync<string, Error> {
    return callResult<string>(
      () => WorkspaceService.SelectDirectory(initialDir),
      'SelectDirectory',
      WORKSPACE_MOCK_HANDLERS.SelectDirectory,
    );
  },

  normalizeRepoPath(path: string): ResultAsync<string, Error> {
    return callResult<string>(
      () => WorkspaceService.NormalizeRepoPath(path),
      'NormalizeRepoPath',
      () => WORKSPACE_MOCK_HANDLERS.NormalizeRepoPath([path]),
    );
  },

  isFabrikRepo(repo: string): ResultAsync<boolean, Error> {
    return callResult<boolean>(
      () => WorkspaceService.IsFabrikRepo(repo),
      'IsFabrikRepo',
      WORKSPACE_MOCK_HANDLERS.IsFabrikRepo,
    );
  },

  isGitRepo(repo: string): ResultAsync<boolean, Error> {
    return callResult<boolean>(
      () => WorkspaceService.IsGitRepo(repo),
      'IsGitRepo',
      WORKSPACE_MOCK_HANDLERS.IsGitRepo,
    );
  },

  initProject(repo: string, apps: readonly string[] = []): ResultAsync<string, Error> {
    return callResult<string>(
      () => WorkspaceService.InitProject(repo, [...apps]),
      'InitProject',
      WORKSPACE_MOCK_HANDLERS.InitProject,
    );
  },

  liveStatus(repo: string): ResultAsync<LiveStatus, Error> {
    return callResult<LiveStatus>(
      () => WorkspaceService.LiveStatus(repo),
      'LiveStatus',
      () => WORKSPACE_MOCK_HANDLERS.LiveStatus([repo]),
    );
  },

  projectOverview(repo: string): ResultAsync<ProjectOverview, Error> {
    return callResult<ProjectOverview>(
      async () =>
        normalizeProjectOverview(
          requireNonNull(await WorkspaceService.ProjectOverview(repo), 'ProjectOverview'),
        ),
      'ProjectOverview',
      () => WORKSPACE_MOCK_HANDLERS.ProjectOverview([repo]),
    );
  },

  listRepoDir(repo: string, relDir = ''): ResultAsync<RepoDirListing, Error> {
    return callResult<RepoDirListing>(
      async () =>
        normalizeRepoDirListing(
          requireNonNull(await WorkspaceService.ListRepoDir(repo, relDir), 'ListRepoDir'),
        ),
      'ListRepoDir',
      () => WORKSPACE_MOCK_HANDLERS.ListRepoDir([repo, relDir]),
    );
  },

  discoverRepoTasks(repo: string): ResultAsync<RepoTaskDiscovery, Error> {
    return callResult<RepoTaskDiscovery>(
      async () =>
        normalizeRepoTaskDiscovery(
          requireNonNull(await WorkspaceService.DiscoverRepoTasks(repo), 'DiscoverRepoTasks'),
        ),
      'DiscoverRepoTasks',
      () => WORKSPACE_MOCK_HANDLERS.DiscoverRepoTasks([repo]),
    );
  },

  getAppVersion(): ResultAsync<string, Error> {
    return callResult<string>(
      () => WorkspaceService.GetAppVersion(),
      'GetAppVersion',
      WORKSPACE_MOCK_HANDLERS.GetAppVersion,
    );
  },

  checkCLI(): ResultAsync<CLIStatus, Error> {
    return callResult<CLIStatus>(
      async () => {
        const res = await WorkspaceService.CheckCLI();
        return {
          ...res,
          attempted_paths: res.attempted_paths ?? [],
        };
      },
      'CheckCLI',
      WORKSPACE_MOCK_HANDLERS.CheckCLI,
    );
  },

  installOrUpdateCLI(): ResultAsync<CLIStatus, Error> {
    return callResult<CLIStatus>(
      async () => {
        const res = await WorkspaceService.InstallOrUpdateCLI();
        return {
          ...res,
          attempted_paths: res.attempted_paths ?? [],
        };
      },
      'InstallOrUpdateCLI',
      WORKSPACE_MOCK_HANDLERS.CheckCLI,
    );
  },

  selectCLIBinary(): ResultAsync<CLIStatus, Error> {
    return callResult<CLIStatus>(
      async () => {
        const res = await WorkspaceService.SelectCLIBinary();
        return {
          ...res,
          attempted_paths: res.attempted_paths ?? [],
        };
      },
      'SelectCLIBinary',
      WORKSPACE_MOCK_HANDLERS.CheckCLI,
    );
  },

  clearCustomCLIPath(): ResultAsync<CLIStatus, Error> {
    return callResult<CLIStatus>(
      async () => {
        const res = await WorkspaceService.ClearCustomCLIPath();
        return {
          ...res,
          attempted_paths: res.attempted_paths ?? [],
        };
      },
      'ClearCustomCLIPath',
      WORKSPACE_MOCK_HANDLERS.CheckCLI,
    );
  },

  checkAppUpdate(force = false): ResultAsync<AppUpdateStatus, Error> {
    return callResult<AppUpdateStatus>(
      async () => requireNonNull(await DesktopService.CheckAppUpdate(force), 'CheckAppUpdate'),
      'CheckAppUpdate',
      WORKSPACE_MOCK_HANDLERS.CheckAppUpdate,
    );
  },

  checkRTK(): ResultAsync<RTKStatus, Error> {
    return callResult<RTKStatus>(
      async () => WorkspaceService.CheckRTK(),
      'CheckRTK',
      WORKSPACE_MOCK_HANDLERS.CheckRTK,
    );
  },

  installOrUpdateRTK(): ResultAsync<RTKStatus, Error> {
    return callResult<RTKStatus>(
      async () => WorkspaceService.InstallOrUpdateRTK(),
      'InstallOrUpdateRTK',
      WORKSPACE_MOCK_HANDLERS.CheckRTK,
    );
  },

  getRTKGain(repoPath: string): ResultAsync<RTKGainSummary, Error> {
    return callResult<RTKGainSummary>(
      async () => WorkspaceService.GetRTKGain(repoPath),
      'GetRTKGain',
      () => WORKSPACE_MOCK_HANDLERS.GetRTKGain([repoPath]),
    );
  },

  detectEditors(): ResultAsync<readonly EditorInfo[], Error> {
    return callResult<readonly EditorInfo[]>(
      async () => (await DesktopService.DetectEditors()) ?? [],
      'DetectEditors',
      WORKSPACE_MOCK_HANDLERS.DetectEditors,
    );
  },

  openFileInEditor(
    repoPath: string,
    fileRef: string,
    editorPreset: string,
    customCmd: string,
  ): ResultAsync<void, Error> {
    return callResult<void>(
      () => DesktopService.OpenFileInEditor(repoPath, fileRef, editorPreset, customCmd),
      'OpenFileInEditor',
      voidMock,
    );
  },

  revealInExplorer(repoPath: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => DesktopService.RevealInExplorer(repoPath),
      'RevealInExplorer',
      voidMock,
    );
  },

  revealRepoFileInExplorer(repoPath: string, fileRef: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => DesktopService.RevealRepoFileInExplorer(repoPath, fileRef),
      'RevealRepoFileInExplorer',
      voidMock,
    );
  },

  previewRepoFile(
    repoPath: string,
    fileRef: string,
    focusLine: number,
  ): ResultAsync<FilePreview, Error> {
    return callResult<FilePreview>(
      async () =>
        requireNonNull(
          await FilesService.PreviewRepoFile(repoPath, fileRef, focusLine),
          'PreviewRepoFile',
        ),
      'PreviewRepoFile',
      () => WORKSPACE_MOCK_HANDLERS.PreviewRepoFile([repoPath, fileRef, focusLine]),
    );
  },

  readRepoFile(repoPath: string, fileRef: string): ResultAsync<RepoFileContent, Error> {
    return callResult<RepoFileContent>(
      async () =>
        requireNonNull(await FilesService.ReadRepoFile(repoPath, fileRef), 'ReadRepoFile'),
      'ReadRepoFile',
      () => WORKSPACE_MOCK_HANDLERS.ReadRepoFile([repoPath, fileRef]),
    );
  },

  readRepoBinaryFile(repoPath: string, fileRef: string): ResultAsync<RepoBinaryContent, Error> {
    return callResult<RepoBinaryContent>(
      async () =>
        requireNonNull(
          await FilesService.ReadRepoBinaryFile(repoPath, fileRef),
          'ReadRepoBinaryFile',
        ),
      'ReadRepoBinaryFile',
      () => WORKSPACE_MOCK_HANDLERS.ReadRepoBinaryFile([repoPath, fileRef]),
    );
  },

  existingRepoFiles(repoPath: string, fileRefs: readonly string[]): ResultAsync<string[], Error> {
    return callResult<string[]>(
      async () => (await FilesService.ExistingRepoFiles(repoPath, [...fileRefs])) ?? [],
      'ExistingRepoFiles',
      () => WORKSPACE_MOCK_HANDLERS.ExistingRepoFiles([repoPath, fileRefs]),
    );
  },

  gitGetDiff(
    repoPath: string,
    scope: string,
    ignoreWhitespace: boolean,
  ): ResultAsync<GitDiffSnapshot, Error> {
    return callResult<GitDiffSnapshot>(
      async () =>
        requireNonNull(await GitService.GetDiff(repoPath, scope, ignoreWhitespace), 'GitGetDiff'),
      'GitGetDiff',
      () => WORKSPACE_MOCK_HANDLERS.GitGetDiff([repoPath, scope, ignoreWhitespace]),
    );
  },

  gitGetFilePair(
    repoPath: string,
    filePath: string,
    scope: string,
  ): ResultAsync<GitFilePair, Error> {
    return callResult<GitFilePair>(
      async () =>
        requireNonNull(await GitService.GetFilePair(repoPath, filePath, scope), 'GitGetFilePair'),
      'GitGetFilePair',
      () => WORKSPACE_MOCK_HANDLERS.GitGetFilePair([repoPath, filePath, scope]),
    );
  },

  gitStageFile(repoPath: string, filePath: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => GitService.StageFile(repoPath, filePath),
      'GitStageFile',
      voidMock,
    );
  },

  gitUnstageFile(repoPath: string, filePath: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => GitService.UnstageFile(repoPath, filePath),
      'GitUnstageFile',
      voidMock,
    );
  },

  gitDiscardFile(repoPath: string, filePath: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => GitService.DiscardFile(repoPath, filePath),
      'GitDiscardFile',
      voidMock,
    );
  },

  gitApplyPatch(
    repoPath: string,
    patch: string,
    cached: boolean,
    reverse: boolean,
  ): ResultAsync<void, Error> {
    return callResult<void>(
      () => GitService.ApplyPatch(repoPath, patch, cached, reverse),
      'GitApplyPatch',
      voidMock,
    );
  },

  openExternalURL(rawURL: string): ResultAsync<boolean, Error> {
    return fromPromise(
      (async () => {
        if (isWailsRuntime()) {
          try {
            await Browser.OpenURL(rawURL);
            return true;
          } catch {
            // Fall through to backend OpenExternalURL RPC.
          }
          return callBackend<boolean>(
            async () => {
              await DesktopService.OpenExternalURL(rawURL);
              return true;
            },
            'OpenExternalURL',
            () => true,
          );
        }
        window.open(rawURL, '_blank', 'noopener,noreferrer');
        return true;
      })(),
      toApiError,
    );
  },

  getMCPHostStatus(repoPath: string): ResultAsync<readonly MCPHostRegistration[], Error> {
    return callResult<readonly MCPHostRegistration[]>(
      async () => (await WorkspaceService.GetMCPHostStatus(repoPath)) ?? [],
      'GetMCPHostStatus',
      () => WORKSPACE_MOCK_HANDLERS.GetMCPHostStatus([repoPath]),
    );
  },

  registerFabrikMCP(
    selectedApps: readonly string[],
    repoPath: string,
  ): ResultAsync<readonly MCPHostRegistration[], Error> {
    return callResult<readonly MCPHostRegistration[]>(
      async () => (await WorkspaceService.RegisterFabrikMCP([...selectedApps], repoPath)) ?? [],
      'RegisterFabrikMCP',
      () => WORKSPACE_MOCK_HANDLERS.RegisterFabrikMCP([selectedApps, repoPath]),
    );
  },

  ...wikiApi,
  ...gitApi,
  ...appUpdateApi,
};
