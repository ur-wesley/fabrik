import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import type {
  GlobalSyncResult,
  GlobalSyncStatusView,
  ProjectConfig,
  RepoExportResult,
  RepoImportResult,
  RepoSyncResult,
  RepoSyncStatus,
} from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import { ProjectConfigService, SyncService } from './services.gen';
import { PROJECT_SYNC_MOCK_HANDLERS, type MockGlobalSyncStatus } from './mock/mock-project-sync';
import { callResult, requireNonNull } from './runtime';

export type {
  GlobalSyncResult,
  GlobalSyncStatusView,
  ProjectConfig,
  RepoExportResult,
  RepoImportResult,
  RepoSyncResult,
  RepoSyncStatus,
};

export type { MockGlobalSyncStatus };

export const projectConfigApi = {
  projectConfigGet(repo: string): ResultAsync<ProjectConfig, Error> {
    return callResult<ProjectConfig>(
      async () => requireNonNull(await ProjectConfigService.Get(repo), 'ProjectConfig.Get'),
      'ProjectConfig.Get',
      () => PROJECT_SYNC_MOCK_HANDLERS.Get(repo),
    );
  },

  projectConfigSave(repo: string, cfg: ProjectConfig): ResultAsync<ProjectConfig, Error> {
    return callResult<ProjectConfig>(
      async () => requireNonNull(await ProjectConfigService.Save(repo, cfg), 'ProjectConfig.Save'),
      'ProjectConfig.Save',
      () => PROJECT_SYNC_MOCK_HANDLERS.Save(repo, cfg),
    );
  },
};

export const syncApi = {
  syncStatus(repo: string): ResultAsync<RepoSyncStatus, Error> {
    return callResult<RepoSyncStatus>(
      async () => requireNonNull(await SyncService.Status(repo), 'Sync.Status'),
      'Sync.Status',
      () => PROJECT_SYNC_MOCK_HANDLERS.Status(repo),
    );
  },

  syncPull(repo: string): ResultAsync<RepoSyncResult, Error> {
    return callResult<RepoSyncResult>(
      async () => requireNonNull(await SyncService.Pull(repo), 'Sync.Pull'),
      'Sync.Pull',
      () => PROJECT_SYNC_MOCK_HANDLERS.Pull(repo),
    );
  },

  syncPush(repo: string): ResultAsync<RepoSyncResult, Error> {
    return callResult<RepoSyncResult>(
      async () => requireNonNull(await SyncService.Push(repo), 'Sync.Push'),
      'Sync.Push',
      () => PROJECT_SYNC_MOCK_HANDLERS.Push(repo),
    );
  },

  syncNow(repo: string): ResultAsync<RepoSyncResult, Error> {
    return callResult<RepoSyncResult>(
      async () => requireNonNull(await SyncService.Sync(repo), 'Sync.Sync'),
      'Sync.Sync',
      () => PROJECT_SYNC_MOCK_HANDLERS.Sync(repo),
    );
  },

  syncImport(repo: string): ResultAsync<RepoImportResult, Error> {
    return callResult<RepoImportResult>(
      async () => requireNonNull(await SyncService.Import(repo), 'Sync.Import'),
      'Sync.Import',
      () => PROJECT_SYNC_MOCK_HANDLERS.Import(repo),
    );
  },

  syncExport(repo: string): ResultAsync<RepoExportResult, Error> {
    return callResult<RepoExportResult>(
      async () => requireNonNull(await SyncService.Export(repo), 'Sync.Export'),
      'Sync.Export',
      () => PROJECT_SYNC_MOCK_HANDLERS.Export(repo),
    );
  },

  syncGlobalStatus(): ResultAsync<GlobalSyncStatusView, Error> {
    return callResult<GlobalSyncStatusView>(
      async () => requireNonNull(await SyncService.GlobalStatus(), 'Sync.GlobalStatus'),
      'Sync.GlobalStatus',
      () => PROJECT_SYNC_MOCK_HANDLERS.GlobalStatus(),
    );
  },

  syncGlobalInit(remote: string, dir: string): ResultAsync<GlobalSyncStatusView, Error> {
    return callResult<GlobalSyncStatusView>(
      async () => requireNonNull(await SyncService.GlobalInit(remote, dir), 'Sync.GlobalInit'),
      'Sync.GlobalInit',
      () => PROJECT_SYNC_MOCK_HANDLERS.GlobalInit(remote, dir),
    );
  },

  syncGlobalPull(): ResultAsync<GlobalSyncResult, Error> {
    return callResult<GlobalSyncResult>(
      async () => requireNonNull(await SyncService.GlobalPull(), 'Sync.GlobalPull'),
      'Sync.GlobalPull',
      () => PROJECT_SYNC_MOCK_HANDLERS.GlobalPull(),
    );
  },

  syncGlobalPush(): ResultAsync<GlobalSyncResult, Error> {
    return callResult<GlobalSyncResult>(
      async () => requireNonNull(await SyncService.GlobalPush(), 'Sync.GlobalPush'),
      'Sync.GlobalPush',
      () => PROJECT_SYNC_MOCK_HANDLERS.GlobalPush(),
    );
  },

  syncGlobalNow(): ResultAsync<GlobalSyncResult, Error> {
    return callResult<GlobalSyncResult>(
      async () => requireNonNull(await SyncService.GlobalSync(), 'Sync.GlobalSync'),
      'Sync.GlobalSync',
      () => PROJECT_SYNC_MOCK_HANDLERS.GlobalSync(),
    );
  },
};
