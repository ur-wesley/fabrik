import { For, type JSX } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';
import { Switch } from '../../components/ui/switch';
import type { ProjectConfig, RepoSyncStatus } from '../../lib/api';
import { GroupLabel, SettingCard, SettingRow } from './settings-ui';
import { syncBadge, type ProjectSyncAction, type SyncAction } from './project-settings-helpers';

export type ProjectSyncFlag = 'issues' | 'memory' | 'canvas' | 'auto_import' | 'auto_export';

export interface ProjectSyncSectionProps {
  readonly status: RepoSyncStatus | null;
  readonly sync: NonNullable<ProjectConfig['sync']>;
  readonly saving: boolean;
  readonly busy: SyncAction;
  /** Set when the active machine denies git write; it disables pull/push/sync and explains why. */
  readonly gitWriteDenied?: string;
  readonly onToggleFlag: (key: ProjectSyncFlag, value: boolean) => void;
  readonly onBranchChange: (value: string) => void;
  readonly onRunSync: (action: ProjectSyncAction) => void;
}

const SYNC_FLAG_ROWS: readonly {
  readonly key: ProjectSyncFlag;
  readonly label: string;
  readonly hint: string;
  readonly keywords: string;
}[] = [
  {
    key: 'issues',
    label: 'Sync issues',
    hint: 'Share this repository issue tracker through the Fabrik snapshot',
    keywords: 'issues tracker sync git',
  },
  {
    key: 'memory',
    label: 'Sync memory',
    hint: 'Share project memory observations through the Fabrik snapshot',
    keywords: 'memory observations sync git',
  },
  {
    key: 'canvas',
    label: 'Sync canvas',
    hint: 'Share boards and thoughts through the Fabrik snapshot',
    keywords: 'canvas boards thoughts sync git',
  },
  {
    key: 'auto_import',
    label: 'Auto-import after pull',
    hint: 'Hash-gated import of changed .fabrik/export snapshots',
    keywords: 'import pull auto hash',
  },
  {
    key: 'auto_export',
    label: 'Auto-export before push',
    hint: 'Export enabled stores before committing the snapshot',
    keywords: 'export push commit auto',
  },
];

/** Git data sharing card: sync flags, branch, and pull/push/sync actions. */
export function ProjectSyncSection(props: ProjectSyncSectionProps): JSX.Element {
  return (
    <div>
      <div class="mb-2 flex items-center justify-between gap-2">
        <GroupLabel>Git Data Sharing</GroupLabel>
        <Badge
          variant={syncBadge(props.status).variant}
          data-testid="project-sync-status"
          class="shrink-0"
        >
          {syncBadge(props.status).label}
        </Badge>
      </div>
      <SettingCard>
        <For each={SYNC_FLAG_ROWS}>
          {(row) => (
            <SettingRow label={row.label} hint={row.hint} searchKeywords={row.keywords}>
              <Switch
                aria-label={row.label}
                checked={props.sync[row.key]}
                disabled={props.saving}
                onChange={(checked) => props.onToggleFlag(row.key, checked)}
              />
            </SettingRow>
          )}
        </For>
        <SettingRow
          label="Sync branch"
          hint="Optional orphan branch for the snapshot; empty uses the current branch"
          searchKeywords="branch orphan ref sync"
        >
          <Input
            aria-label="Sync branch"
            value={props.sync.branch ?? ''}
            placeholder="current branch"
            disabled={props.saving}
            onChange={(event) => {
              props.onBranchChange(event.currentTarget.value.trim());
            }}
            class="h-8 w-full max-w-48 text-code"
          />
        </SettingRow>
        <SettingRow
          label="Sync now"
          hint={
            props.status?.remote
              ? `${props.status?.remote} · ${props.status?.branch ?? 'current branch'} · ${props.status?.mode ?? 'current_branch'}`
              : 'Run the repository snapshot sync'
          }
          searchKeywords="sync now pull push status remote branch"
        >
          <div class="flex flex-wrap items-center justify-end gap-2">
            <Button
              variant="secondary"
              size="sm"
              disabled={props.saving || props.busy !== '' || props.gitWriteDenied !== undefined}
              title={props.gitWriteDenied}
              onClick={() => {
                props.onRunSync('pull');
              }}
              data-testid="project-pull"
            >
              <span class="i-mdi-arrow-down size-3.5" aria-hidden="true" />
              <span>{props.busy === 'pull' ? 'Pulling…' : 'Pull'}</span>
            </Button>
            <Button
              variant="secondary"
              size="sm"
              disabled={props.saving || props.busy !== '' || props.gitWriteDenied !== undefined}
              title={props.gitWriteDenied}
              onClick={() => {
                props.onRunSync('push');
              }}
              data-testid="project-push"
            >
              <span class="i-mdi-arrow-up size-3.5" aria-hidden="true" />
              <span>{props.busy === 'push' ? 'Pushing…' : 'Push'}</span>
            </Button>
            <Button
              variant="primary"
              size="sm"
              disabled={props.saving || props.busy !== '' || props.gitWriteDenied !== undefined}
              title={props.gitWriteDenied}
              onClick={() => {
                props.onRunSync('sync');
              }}
              data-testid="project-sync-now"
            >
              <span class="i-mdi-sync size-3.5" aria-hidden="true" />
              <span>{props.busy === 'sync' ? 'Syncing…' : 'Sync now'}</span>
            </Button>
          </div>
        </SettingRow>
      </SettingCard>
      <p class="mt-2 px-1 text-meta text-muted" data-testid="project-quickreach-note">
        <span class="i-mdi-lock-outline mr-1 align-[-2px] size-3.5" aria-hidden="true" />
        Quick Reach is local-only and is never synced.
      </p>
    </div>
  );
}
