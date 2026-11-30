import { For, Show, createEffect, createSignal, onCleanup, type JSX } from 'solid-js';
import { FastTip, TruncateTooltip } from '../ui/action-tooltip';
import { cn } from '../../lib/utils';
import type { LiveStreamStatus, StreamPhase, SubagentRosterEntry } from './stream-live-status';
import { AgentWorkIndicator } from '../ui/agent-work-indicator';

export interface LiveActivityBarProps {
  readonly status: LiveStreamStatus;
  readonly class?: string;
}

function phaseBadgeClass(phase: StreamPhase): string {
  if (phase === 'thinking' || phase === 'subagent') {
    return 'border-purple/30 bg-purple-bg text-purple';
  }
  if (phase === 'tool') {
    return 'border-accent/30 bg-accent-bg text-accent-text';
  }
  if (phase === 'responding') {
    return 'border-success/30 bg-success-bg text-success';
  }
  return 'border-line bg-panel text-muted';
}

/** Returns null for busy phases, which render an AgentWorkIndicator instead. */
function phaseIconClass(phase: StreamPhase): string | null {
  if (phase === 'thinking') {
    return 'i-mdi-brain animate-pulse text-purple';
  }
  if (phase === 'subagent') {
    return 'i-mdi-robot-outline animate-pulse text-purple';
  }
  if (phase === 'tool') {
    return null;
  }
  if (phase === 'responding') {
    return 'i-mdi-pencil-outline animate-pulse text-success';
  }
  return null;
}

function rosterPillClass(status: SubagentRosterEntry['status']): string {
  if (status === 'error') {
    return 'border-danger/30 bg-danger-bg text-danger';
  }
  if (status === 'done') {
    return 'border-line bg-panel text-muted';
  }
  return 'border-purple/40 bg-purple-bg text-purple';
}

/** Returns null for running subagents, which render an AgentWorkIndicator instead. */
function rosterIconClass(status: SubagentRosterEntry['status']): string | null {
  if (status === 'error') {
    return 'i-mdi-alert-circle-outline text-danger';
  }
  if (status === 'done') {
    return 'i-mdi-check text-success';
  }
  return null;
}

function formatElapsed(ms: number): string {
  const secs = Math.max(0, ms / 1000);
  if (secs < 60) {
    return `${secs.toFixed(1)}s`;
  }
  const mins = Math.floor(secs / 60);
  const rem = Math.floor(secs % 60);
  return `${mins}m ${rem}s`;
}

export function LiveActivityBar(props: LiveActivityBarProps): JSX.Element {
  const [elapsedMs, setElapsedMs] = createSignal(0);

  createEffect(() => {
    if (!props.status.active) {
      setElapsedMs(0);
      return;
    }
    const startedAt = Date.now();
    setElapsedMs(0);
    const timer = window.setInterval(() => {
      setElapsedMs(Date.now() - startedAt);
    }, 200);
    onCleanup(() => {
      window.clearInterval(timer);
    });
  });

  const showDetail = (): boolean => {
    const d = props.status.detail.trim();
    const h = props.status.headline.trim();
    return d !== '' && d.toLowerCase() !== h.toLowerCase();
  };

  return (
    <Show when={props.status.active}>
      <div
        role="status"
        aria-live="polite"
        data-testid="live-activity-bar"
        class={cn(
          'flex flex-col gap-1.5 rounded-floating border border-card-line bg-card px-3 py-2 text-card-fg',
          props.class,
        )}
      >
        <div class="flex flex-wrap items-center gap-2">
          <span
            class={cn(
              'inline-flex shrink-0 items-center gap-1.5 rounded-pill border px-2 py-0.5 text-meta font-medium',
              phaseBadgeClass(props.status.phase),
            )}
          >
            <Show
              when={phaseIconClass(props.status.phase) !== null}
              fallback={<AgentWorkIndicator size="sm" class="shrink-0" />}
            >
              <span
                class={cn('size-3.5 shrink-0', phaseIconClass(props.status.phase))}
                aria-hidden="true"
              />
            </Show>
            <span>{props.status.phaseLabel}</span>
          </span>
          <TruncateTooltip
            title={props.status.headline}
            triggerClass="min-w-0 flex-1 truncate text-body-strong text-fg"
          >
            {props.status.headline}
          </TruncateTooltip>
          <Show when={props.status.stepCount > 0}>
            <span class="shrink-0 rounded-pill border border-line bg-panel px-1.5 py-px text-code tabular-nums text-muted">
              {props.status.stepCount} {props.status.stepCount === 1 ? 'step' : 'steps'}
            </span>
          </Show>
          <Show when={props.status.toolCount > 0}>
            <span class="shrink-0 rounded-pill border border-line bg-panel px-1.5 py-px text-code tabular-nums text-muted">
              {props.status.toolCount} {props.status.toolCount === 1 ? 'tool' : 'tools'}
            </span>
          </Show>
          <Show when={props.status.tokenSummary.trim() !== ''}>
            <span class="hidden shrink-0 text-code tabular-nums text-muted sm:inline">
              {props.status.tokenSummary}
            </span>
          </Show>
          <span class="shrink-0 rounded-pill border border-line bg-panel px-1.5 py-px text-code tabular-nums text-muted">
            {formatElapsed(elapsedMs())}
          </span>
        </div>
        <Show when={showDetail()}>
          <TruncateTooltip
            title={props.status.detail}
            triggerClass="truncate pl-1 text-code text-muted"
          >
            {props.status.detail}
          </TruncateTooltip>
        </Show>
        <Show when={props.status.subagents.length > 0}>
          <div class="flex flex-wrap items-center gap-1.5 pt-0.5">
            <span class="text-meta">Subagents:</span>
            <For each={props.status.subagents}>
              {(agent) => (
                <FastTip label={agent.title} triggerClass="inline-flex shrink-0">
                  <span
                    class={cn(
                      'inline-flex items-center gap-1 rounded-pill border px-2 py-0.5 text-meta font-medium',
                      rosterPillClass(agent.status),
                    )}
                  >
                    <Show
                      when={rosterIconClass(agent.status) !== null}
                      fallback={
                        <AgentWorkIndicator
                          size="xs"
                          class="shrink-0"
                          label={`Subagent @${agent.name} working`}
                        />
                      }
                    >
                      <span
                        class={cn('size-3 shrink-0', rosterIconClass(agent.status))}
                        aria-hidden="true"
                      />
                    </Show>
                    <span class="font-mono">@{agent.name}</span>
                    <Show
                      when={
                        agent.title.trim() !== '' &&
                        agent.title.toLowerCase() !== agent.name.toLowerCase()
                      }
                    >
                      <span class="max-w-36 truncate text-meta opacity-80">· {agent.title}</span>
                    </Show>
                    <Show when={agent.duration !== undefined}>
                      <span class="text-code opacity-75">({agent.duration})</span>
                    </Show>
                  </span>
                </FastTip>
              )}
            </For>
          </div>
        </Show>
      </div>
    </Show>
  );
}
