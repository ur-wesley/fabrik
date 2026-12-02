import { StatusBadge } from '../../components/ui/status-badge';
import {
  Show,
  createEffect,
  createMemo,
  createSignal,
  onCleanup,
  splitProps,
  type JSX,
} from 'solid-js';
import { Button } from '../../components/ui/button';
import { ComboboxField } from '../../components/ui/combobox';
import { api } from '../../lib/api';
import { buildFlowIssueOptions } from '../../stores/flow-store-helpers';
import type { Issue } from '../../types/issue';
import { Spinner } from '../../components/ui/spinner';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export interface FlowRunControlsProps {
  readonly repoPath: string;
  readonly activeSlug: string | null;
  readonly runStatus: string | null;
  readonly usesIssue: boolean;
  readonly issueId: string;
  readonly onIssueIdChange: (next: string) => void;
  readonly onRun: () => void;
  readonly onCancel?: () => void;
}

export function FlowRunControls(props: FlowRunControlsProps): JSX.Element {
  const perms = useRemotePermissions();
  const [local] = splitProps(props, [
    'repoPath',
    'activeSlug',
    'runStatus',
    'usesIssue',
    'issueId',
    'onIssueIdChange',
    'onRun',
    'onCancel',
  ]);
  const [issues, setIssues] = createSignal<readonly Issue[]>([]);
  const [readyIds, setReadyIds] = createSignal<readonly string[]>([]);

  createEffect(() => {
    const repo = local.repoPath.trim();
    if (!local.usesIssue || repo === '') {
      setIssues([]);
      setReadyIds([]);
      return;
    }
    let cancelled = false;
    onCleanup(() => {
      cancelled = true;
    });
    void Promise.all([api.listIssues(repo), api.readyIssues(repo)]).then(([allRes, readyRes]) => {
      if (cancelled) return;
      if (allRes.isOk()) setIssues(allRes.value);
      if (readyRes.isOk()) setReadyIds(readyRes.value);
    });
  });

  const issueOptions = createMemo(() => buildFlowIssueOptions(issues(), readyIds()));
  const isRunning = () => local.runStatus === 'running';

  return (
    <div class="flex flex-wrap items-center gap-1.5">
      <Show when={local.runStatus}>{(st) => <StatusBadge kind="run" value={st()} />}</Show>
      <Show when={local.usesIssue}>
        <div class="w-56 min-w-0">
          <ComboboxField
            aria-label="Target issue"
            placeholder="Auto (next ready issue)…"
            class="h-7 text-body"
            value={local.issueId}
            options={issueOptions()}
            onChange={local.onIssueIdChange}
          />
        </div>
      </Show>
      <Button
        size="sm"
        variant="primary"
        disabled={!local.activeSlug || isRunning() || !perms.can(Capability.CapRun)}
        title={perms.deniedTitle(Capability.CapRun)}
        onClick={() => local.onRun()}
      >
        <Show when={isRunning()} fallback={<span class="i-mdi-play size-3.5" aria-hidden="true" />}>
          <Spinner size="sm" />
        </Show>
        <span>{isRunning() ? 'Running' : 'Run'}</span>
      </Button>
      <Show when={isRunning() && local.onCancel}>
        <Button size="sm" variant="outline" class="text-danger" onClick={() => local.onCancel?.()}>
          Cancel
        </Button>
      </Show>
    </div>
  );
}
