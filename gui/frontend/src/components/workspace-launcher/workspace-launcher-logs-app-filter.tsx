import { For, Show, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import type { LauncherRunningProcess } from '../../types/quick-reach';
import { QuickReachIcon } from '../quick-reach/quick-reach-icon';
import { Button } from '../ui/button';

export interface AppFilterEntry {
  readonly id: string;
  readonly name: string;
  readonly kind: string;
  readonly target: string;
  readonly workingDir: string;
  readonly proc: LauncherRunningProcess | undefined;
  readonly logCount: number;
}

export interface WorkspaceLauncherLogsAppFilterProps {
  readonly entries: readonly AppFilterEntry[];
  readonly selectedAppId: string;
  readonly totalLogCount: number;
  readonly repoPath?: string | null;
  readonly onSelect: (appId: string) => void;
}

const CHIP_CLASS =
  'h-control-md max-w-52 gap-1.5 whitespace-nowrap rounded-pill px-2.5 text-meta font-medium transition-fast';

function chipClass(active: boolean): string {
  return cn(
    CHIP_CLASS,
    active
      ? 'border-accent bg-accent-bg text-accent-text'
      : 'border-line bg-panel/60 text-muted hover:text-fg',
  );
}

function PortSummary(props: { readonly proc: LauncherRunningProcess }): JSX.Element {
  const firstPort = (): number | undefined => props.proc.ports?.[0]?.port;
  return (
    <Show
      when={firstPort()}
      fallback={<span class="shrink-0 text-code text-success tnum">#{props.proc.pid}</span>}
    >
      {(portNum) => (
        <span class="shrink-0 text-code text-info tnum">
          :{portNum()}
          <Show when={(props.proc.ports?.length ?? 0) > 1}>
            +{Math.max(0, (props.proc.ports?.length ?? 0) - 1)}
          </Show>
        </span>
      )}
    </Show>
  );
}

/** Single-select app filter chips above the log console ("All Apps" plus one chip per app). */
export function WorkspaceLauncherLogsAppFilter(
  props: WorkspaceLauncherLogsAppFilterProps,
): JSX.Element {
  return (
    <div class="flex shrink-0 flex-wrap items-center gap-1.5">
      <Button
        variant="ghost"
        size="sm"
        aria-pressed={props.selectedAppId === ''}
        onClick={() => props.onSelect('')}
        class={chipClass(props.selectedAppId === '')}
      >
        <span class="i-mdi-layers-outline size-3.5 shrink-0" aria-hidden="true" />
        <span>All Apps</span>
        <span class="tnum opacity-75">({props.totalLogCount})</span>
      </Button>

      <For each={props.entries}>
        {(entry) => {
          const active = (): boolean => props.selectedAppId === entry.id;
          return (
            <Button
              variant="ghost"
              size="sm"
              aria-pressed={active()}
              onClick={() => props.onSelect(entry.id)}
              class={chipClass(active())}
            >
              <span
                class={cn(
                  'size-1.5 shrink-0 rounded-pill',
                  entry.proc !== undefined ? 'bg-success' : 'bg-line',
                )}
                aria-hidden="true"
              />
              <QuickReachIcon
                kind={entry.kind}
                target={entry.target}
                workingDir={entry.workingDir}
                repoPath={props.repoPath}
                class="size-3.5"
              />
              <span class="truncate">{entry.name}</span>
              <Show when={entry.proc}>{(p) => <PortSummary proc={p()} />}</Show>
              <span class="shrink-0 tnum opacity-75">({entry.logCount})</span>
            </Button>
          );
        }}
      </For>
    </div>
  );
}
