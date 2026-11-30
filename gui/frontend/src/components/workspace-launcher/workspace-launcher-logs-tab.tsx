import { createEffect, createMemo, createSignal, For, Show, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import {
  ansiSegmentClass,
  extractActionTarget,
  parseAnsiSpans,
  stripAnsiAndControl,
} from '../../lib/launcher';
import { cn, trackSignals } from '../../lib/utils';
import { useQuickReachStore } from '../../stores/quick-reach-store';
import type {
  LauncherRunningProcess,
  QuickReachLog,
  QuickReachStackAction,
} from '../../types/quick-reach';
import { ExposedPortPills } from '../quick-reach/exposed-port-pills';
import { QuickReachIcon } from '../quick-reach/quick-reach-icon';
import { Button } from '../ui/button';
import { EmptyState } from '../ui/empty-state';
import { Input } from '../ui/input';
import { SegmentedControl } from '../ui/segmented-control';
import {
  type AppFilterEntry,
  WorkspaceLauncherLogsAppFilter,
} from './workspace-launcher-logs-app-filter';

export interface WorkspaceLauncherLogsTabProps {
  readonly selectedStackId: string;
  readonly initialActionId?: string;
  readonly repoPath?: string | null;
}

interface LogEntryView {
  readonly run_id: string;
  readonly stack_id: string;
  readonly action_id: string;
  readonly level: string;
  readonly message: string;
  readonly timestamp: string;
}

function formatLogTime(iso: string): string {
  if (iso.trim() === '') {
    return '';
  }
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) {
    return '';
  }
  return d.toLocaleTimeString(undefined, { hour12: false });
}

export function WorkspaceLauncherLogsTab(props: WorkspaceLauncherLogsTabProps): JSX.Element {
  const [local] = splitProps(props, ['selectedStackId', 'initialActionId', 'repoPath']);
  const store = useQuickReachStore();

  const [persistedLogs, setPersistedLogs] = createSignal<readonly QuickReachLog[]>([]);
  const [selectedAppId, setSelectedAppId] = createSignal(local.initialActionId ?? '');
  const [logQuery, setLogQuery] = createSignal('');
  const [levelFilter, setLevelFilter] = createSignal<'all' | 'error'>('all');
  let consoleEndRef: HTMLDivElement | undefined;

  const loadPersistedLogs = async (): Promise<void> => {
    const rows = await store.actions.fetchLogs('', local.selectedStackId);
    setPersistedLogs(rows);
  };

  createEffect(() => {
    setSelectedAppId(local.initialActionId ?? '');
  });

  createEffect(() => {
    trackSignals(local.selectedStackId);
    void store.actions.refreshRunning();
    void store.actions.refreshRuns(local.selectedStackId);
    void loadPersistedLogs();
  });

  const mergedLogs = createMemo((): readonly LogEntryView[] => {
    const sid = local.selectedStackId;
    const saved = persistedLogs().filter((l) => sid === '' || l.stack_id === sid);
    const live = store.state.liveLogs().filter((l) => sid === '' || l.stack_id === sid);
    const seen = new Set<string>();
    const out: LogEntryView[] = [];
    for (const row of saved) {
      const k = `${row.run_id}|${row.action_id}|${row.timestamp}|${row.message}`;
      if (!seen.has(k)) {
        seen.add(k);
        out.push(row);
      }
    }
    for (const row of live) {
      const k = `${row.run_id}|${row.action_id}|${row.timestamp}|${row.message}`;
      if (!seen.has(k)) {
        seen.add(k);
        out.push(row);
      }
    }
    return out;
  });

  const stackActions = createMemo((): readonly QuickReachStackAction[] =>
    store.state
      .actions()
      .filter((a) => local.selectedStackId === '' || a.stack_id === local.selectedStackId)
      .toSorted((a, b) => a.sort_order - b.sort_order),
  );

  const runningInScope = createMemo((): readonly LauncherRunningProcess[] =>
    store.state
      .running()
      .filter((r) => local.selectedStackId === '' || r.stack_id === local.selectedStackId),
  );

  const appEntries = createMemo((): readonly AppFilterEntry[] => {
    const logs = mergedLogs();
    const counts = new Map<string, number>();
    for (const row of logs) {
      counts.set(row.action_id, (counts.get(row.action_id) ?? 0) + 1);
    }
    const entries: AppFilterEntry[] = [];
    const seenIds = new Set<string>();

    for (const ac of stackActions()) {
      seenIds.add(ac.id);
      const loc = extractActionTarget(ac);
      entries.push({
        id: ac.id,
        name: ac.name,
        kind: ac.action_type,
        target: loc.target,
        workingDir: loc.workingDir,
        proc: runningInScope().find((r) => r.action_id === ac.id),
        logCount: counts.get(ac.id) ?? 0,
      });
    }
    for (const proc of runningInScope()) {
      if (seenIds.has(proc.action_id)) {
        continue;
      }
      seenIds.add(proc.action_id);
      entries.push({
        id: proc.action_id,
        name: proc.action_name,
        kind: 'binary',
        target: proc.command,
        workingDir: proc.working_dir,
        proc,
        logCount: counts.get(proc.action_id) ?? 0,
      });
    }
    return entries;
  });

  const selectedEntry = createMemo((): AppFilterEntry | undefined => {
    const id = selectedAppId();
    return id === '' ? undefined : appEntries().find((e) => e.id === id);
  });

  const appNameMap = createMemo((): ReadonlyMap<string, string> => {
    const map = new Map<string, string>();
    for (const entry of appEntries()) {
      map.set(entry.id, entry.name);
    }
    return map;
  });

  const visibleLogs = createMemo((): readonly LogEntryView[] => {
    const appId = selectedAppId();
    const q = logQuery().trim().toLowerCase();
    const lvl = levelFilter();
    return mergedLogs().filter((line) => {
      const plain = stripAnsiAndControl(line.message);
      if (plain.trim() === '') {
        return false;
      }
      if (appId !== '' && line.action_id !== appId) {
        return false;
      }
      if (lvl === 'error' && line.level !== 'error') {
        return false;
      }
      if (q !== '' && !plain.toLowerCase().includes(q)) {
        return false;
      }
      return true;
    });
  });

  createEffect(() => {
    const count = visibleLogs().length;
    if (count > 0 && consoleEndRef !== undefined) {
      queueMicrotask(() => {
        consoleEndRef?.scrollIntoView({ block: 'end' });
      });
    }
  });

  const handleCopyVisible = (): void => {
    const text = visibleLogs()
      .map((l) =>
        `${formatLogTime(l.timestamp)} [${l.level}] ${stripAnsiAndControl(l.message)}`.trim(),
      )
      .join('\n');
    void navigator.clipboard
      .writeText(text)
      .then(() => toast.success('Logs copied to clipboard'))
      .catch(() => toast.error('Copy failed'));
  };

  return (
    <div class="flex min-h-0 flex-1 flex-col gap-3 overflow-hidden p-1">
      <WorkspaceLauncherLogsAppFilter
        entries={appEntries()}
        selectedAppId={selectedAppId()}
        totalLogCount={mergedLogs().length}
        repoPath={local.repoPath}
        onSelect={setSelectedAppId}
      />

      <Show
        when={selectedEntry()}
        fallback={
          <Show when={runningInScope().length > 0}>
            <div class="flex shrink-0 flex-wrap items-center gap-1.5">
              <For each={runningInScope()}>
                {(proc) => (
                  <div class="flex items-center gap-2 rounded-card border border-card-line bg-card px-2.5 py-1.5 text-body">
                    <span class="size-2 shrink-0 rounded-pill bg-success" aria-hidden="true" />
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => setSelectedAppId(proc.action_id)}
                      class="h-auto border-transparent px-0 font-medium text-fg hover:bg-transparent hover:text-accent-text hover:underline"
                    >
                      {proc.action_name}
                    </Button>
                    <ExposedPortPills ports={proc.ports} maxVisible={3} />
                    <span class="font-mono text-muted tnum">PID {proc.pid}</span>
                    <Button
                      variant="danger"
                      size="sm"
                      onClick={() => void store.actions.stopProcess(proc.pid)}
                      class="h-6 px-2 text-body"
                    >
                      Stop
                    </Button>
                  </div>
                )}
              </For>
            </div>
          </Show>
        }
      >
        {(entry) => (
          <div class="flex shrink-0 items-center gap-2.5 rounded-floating border border-card-line bg-card px-3 py-2 text-meta">
            <QuickReachIcon
              kind={entry().kind}
              target={entry().target}
              workingDir={entry().workingDir}
              repoPath={local.repoPath}
              class="size-8"
            />
            <div class="min-w-0 flex-1">
              <div class="flex items-center gap-2">
                <p class="truncate font-medium text-fg">{entry().name}</p>
                <Show
                  when={entry().proc}
                  fallback={
                    <span class="shrink-0 rounded-pill border border-line bg-panel px-2 py-0.5 text-meta">
                      Idle
                    </span>
                  }
                >
                  {(p) => (
                    <div class="flex flex-wrap items-center gap-1.5">
                      <span class="inline-flex shrink-0 items-center gap-1 rounded-pill bg-success-bg px-2 py-0.5 text-code text-success tnum">
                        <span class="size-1.5 rounded-pill bg-success" aria-hidden="true" />
                        PID {p().pid}
                      </span>
                      <ExposedPortPills ports={p().ports} maxVisible={6} />
                    </div>
                  )}
                </Show>
              </div>
              <p class="truncate text-code text-muted">
                {entry().proc?.working_dir || entry().workingDir || entry().target}
              </p>
            </div>
            <Show
              when={entry().proc}
              fallback={
                <Show when={local.selectedStackId !== ''}>
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() =>
                      void store.actions.launchStackAction(
                        local.selectedStackId,
                        entry().id,
                        local.repoPath ?? null,
                      )
                    }
                    class="h-7 shrink-0 px-2.5 text-body"
                  >
                    <span class="i-mdi-play size-3.5 text-success" aria-hidden="true" />
                    Start
                  </Button>
                </Show>
              }
            >
              {(p) => (
                <Button
                  variant="danger"
                  size="sm"
                  onClick={() => void store.actions.stopProcess(p().pid)}
                  class="h-7 shrink-0 px-2.5 text-body"
                >
                  <span class="i-mdi-stop size-3.5" aria-hidden="true" />
                  Stop
                </Button>
              )}
            </Show>
          </div>
        )}
      </Show>
      <div class="flex min-h-0 flex-1 flex-col overflow-hidden rounded-floating border border-line bg-base">
        <div class="flex flex-wrap items-center gap-2 border-b border-line bg-panel/40 px-3 py-1.5">
          <Input
            type="search"
            value={logQuery()}
            onInput={(e) => setLogQuery(e.currentTarget.value)}
            placeholder="Filter log lines…"
            aria-label="Filter log lines"
            class="h-7 min-w-36 flex-1 text-body"
          />
          <SegmentedControl
            size="sm"
            aria-label="Filter by level"
            value={levelFilter()}
            onChange={(next) => setLevelFilter(next === 'error' ? 'error' : 'all')}
            options={[
              { value: 'all', label: 'All' },
              { value: 'error', label: 'Errors' },
            ]}
          />
          <Button
            variant="ghost"
            size="sm"
            onClick={handleCopyVisible}
            disabled={visibleLogs().length === 0}
            class="h-7 px-2 text-body"
          >
            Copy
          </Button>
          <Button
            variant="ghost"
            size="sm"
            onClick={() => {
              void store.actions.refreshRunning();
              void loadPersistedLogs();
            }}
            class="h-7 px-2 text-body"
          >
            Reload
          </Button>
          <Button
            variant="ghost"
            size="sm"
            onClick={() => void store.actions.clearRunHistory(local.selectedStackId)}
            class="h-7 px-2 text-body"
          >
            Clear
          </Button>
        </div>

        <div class="min-h-0 flex-1 select-text overflow-y-auto p-3 text-code">
          <Show
            when={visibleLogs().length > 0}
            fallback={
              <EmptyState
                class="h-full"
                icon="i-mdi-console-line"
                title={
                  selectedEntry() !== undefined
                    ? `No stdout/stderr logs recorded for ${selectedEntry()?.name ?? 'this app'}`
                    : 'No logs captured yet'
                }
                hint={
                  selectedEntry() !== undefined
                    ? undefined
                    : 'Start a stack or individual step with Track PID & Logs enabled.'
                }
              />
            }
          >
            <For each={visibleLogs()}>
              {(line) => {
                const appLabel = () => appNameMap().get(line.action_id) ?? '';
                const ts = () => formatLogTime(line.timestamp);
                return (
                  <div
                    class={cn(
                      'flex items-baseline gap-2 whitespace-pre-wrap break-words rounded-control px-1.5 py-0.5 hover:bg-panel/40',
                      line.level === 'error' ? 'bg-danger-bg/20 text-danger' : 'text-fg',
                    )}
                  >
                    <Show when={ts() !== ''}>
                      <span class="shrink-0 text-muted/70 tnum">{ts()}</span>
                    </Show>
                    <Show when={selectedAppId() === '' && appLabel() !== ''}>
                      <span class="shrink-0 rounded-control bg-panel px-1.5 py-px text-body text-accent-text">
                        {appLabel()}
                      </span>
                    </Show>
                    <Show when={line.level === 'error'}>
                      <span class="shrink-0 font-semibold text-danger">[ERR]</span>
                    </Show>
                    <span class="min-w-0 flex-1">
                      <For each={parseAnsiSpans(line.message)}>
                        {(seg) => (
                          <span class={ansiSegmentClass(seg, line.level === 'error')}>
                            {seg.text}
                          </span>
                        )}
                      </For>
                    </span>
                  </div>
                );
              }}
            </For>
            <div
              ref={(el) => {
                consoleEndRef = el;
              }}
            />
          </Show>
        </div>
      </div>
    </div>
  );
}
