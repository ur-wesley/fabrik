import { Collapsible } from '@kobalte/core/collapsible';
import { createEffect, createMemo, createSignal, For, onCleanup, Show, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { TruncateTooltip } from '../ui/action-tooltip';
import type { StreamWorkStep } from './stream-coalescer';
import { stepBadgeClass, SubagentStepDetails } from './stream-step-rows';
import {
  formatElapsed,
  rosterAgentName,
  rosterCounts,
  rosterRowSummary,
  rosterStatus,
  rosterSubtitle,
  rosterTitle,
  stepStartMs,
  subagentProviderIcon,
  subagentProviderLabel,
  type RosterStatus,
} from './subagent-roster';

export interface SubagentRosterCardProps {
  readonly steps: readonly StreamWorkStep[];
  /** ACP provider running the subagents; its brand glyph replaces the generic robot avatar. */
  readonly provider?: string;
  readonly streaming?: boolean;
  readonly actionsDisabled?: boolean;
  readonly onWidgetChatAction?: (prompt: string, mode: 'send' | 'draft') => void;
}

const MAX_AVATARS = 3;

/** Parses "3m 10s" / "55s" / "1.5s" into seconds; unknown text counts as 0. */
function durationSeconds(text: string | undefined): number {
  if (text === undefined) {
    return 0;
  }
  const minutes = /(\d+)m/.exec(text);
  const seconds = /(\d+(?:\.\d+)?)s/.exec(text);
  return Number(minutes?.[1] ?? 0) * 60 + Number(seconds?.[1] ?? 0);
}

function longestDuration(steps: readonly StreamWorkStep[]): string | undefined {
  let best: string | undefined;
  let bestSeconds = -1;
  for (const step of steps) {
    if (step.duration === undefined) {
      continue;
    }
    const seconds = durationSeconds(step.duration);
    if (seconds > bestSeconds) {
      best = step.duration;
      bestSeconds = seconds;
    }
  }
  return best;
}

function statusDotClass(status: RosterStatus): string {
  if (status === 'running') {
    return 'bg-accent animate-pulse';
  }
  if (status === 'error') {
    return 'bg-danger';
  }
  return 'bg-success';
}

function SubagentAvatar(props: {
  readonly provider?: string;
  readonly class?: string;
}): JSX.Element {
  const label = (): string => subagentProviderLabel(props.provider);
  return (
    <span
      title={label()}
      class={cn(
        'flex size-7 shrink-0 items-center justify-center rounded-pill border-2 border-card bg-purple-bg',
        props.class,
      )}
    >
      <span
        class={cn(subagentProviderIcon(props.provider), 'size-4 text-purple')}
        role="img"
        aria-label={label()}
      />
    </span>
  );
}

interface SubagentRosterRowProps {
  readonly step: StreamWorkStep;
  readonly provider?: string;
  readonly now: () => number;
  readonly streaming?: boolean;
  readonly actionsDisabled?: boolean;
  readonly onWidgetChatAction?: (prompt: string, mode: 'send' | 'draft') => void;
}

function SubagentRosterRow(props: SubagentRosterRowProps): JSX.Element {
  const status = (): RosterStatus => rosterStatus(props.step);
  const hasDetails = (): boolean =>
    props.step.children.length > 0 ||
    (props.step.outputBody !== '' ? props.step.outputBody : props.step.body).trim() !== '';
  const rightText = (): string | undefined => {
    if (status() === 'running') {
      const start = stepStartMs(props.step);
      if (start !== undefined) {
        return `Running ${formatElapsed(props.now() - start)}`;
      }
      return props.step.duration === undefined ? 'Running' : `Running ${props.step.duration}`;
    }
    return props.step.duration;
  };

  return (
    <Collapsible disabled={!hasDetails()} class="min-w-0">
      <Collapsible.Trigger
        class={cn(
          'group flex w-full items-start gap-2.5 px-3 py-2 text-left outline-none focus-visible:ring-2 focus-visible:ring-accent',
          hasDetails() ? 'cursor-pointer hover:bg-panel/40' : 'cursor-default',
        )}
      >
        <span class={cn('relative mt-px shrink-0')}>
          <SubagentAvatar provider={props.provider} class="border border-purple/30" />
          <span
            class={cn(
              'absolute -bottom-0.5 -right-0.5 size-2.5 rounded-pill ring-2 ring-card',
              statusDotClass(status()),
            )}
            aria-hidden="true"
          />
        </span>
        <span class={cn('min-w-0 flex-1')}>
          <span class={cn('flex min-w-0 items-center gap-2')}>
            <span class={cn('min-w-0 flex-1')}>
              <TruncateTooltip
                title={props.step.label}
                triggerClass="block truncate text-body-strong text-fg"
              >
                {props.step.label}
              </TruncateTooltip>
            </span>
            <span class={cn('shrink-0 font-mono text-meta')}>@{rosterAgentName(props.step)}</span>
          </span>
          <span class={cn('mt-0.5 block min-w-0')}>
            <TruncateTooltip
              title={rosterRowSummary(props.step)}
              triggerClass="block truncate text-meta"
            >
              {rosterRowSummary(props.step)}
            </TruncateTooltip>
          </span>
        </span>
        <span class={cn('flex shrink-0 items-center gap-2 pt-0.5')}>
          <Show when={rightText() !== undefined}>
            <span
              class={cn(
                'font-mono text-meta tabular-nums',
                status() === 'running' ? 'text-accent-text' : 'text-muted',
              )}
            >
              {rightText()}
            </span>
          </Show>
          <Show when={status() === 'error'}>
            <span
              class={cn(
                'inline-flex items-center rounded-pill border px-1.5 py-px text-meta',
                stepBadgeClass('error'),
              )}
            >
              error
            </span>
          </Show>
          <Show when={hasDetails()}>
            <span
              class={cn(
                'i-mdi-chevron-right size-4 text-muted/60 transition-transform group-hover:text-muted group-data-[expanded]:rotate-90',
              )}
              aria-hidden="true"
            />
          </Show>
        </span>
      </Collapsible.Trigger>
      <Show when={hasDetails()}>
        <Collapsible.Content class={cn('stream-collapsible-content pb-2 pl-[3.25rem] pr-3')}>
          <SubagentStepDetails
            step={props.step}
            streaming={props.streaming}
            actionsDisabled={props.actionsDisabled}
            onWidgetChatAction={props.onWidgetChatAction}
          />
        </Collapsible.Content>
      </Show>
    </Collapsible>
  );
}

export function SubagentRosterCard(props: SubagentRosterCardProps): JSX.Element {
  const [manual, setManual] = createSignal<boolean | null>(null);
  const [now, setNow] = createSignal(Date.now());

  const counts = createMemo(() => rosterCounts(props.steps));
  const anyRunning = (): boolean => counts().running > 0;
  const isOpen = (): boolean => manual() ?? anyRunning();
  const visibleSteps = (): readonly StreamWorkStep[] => props.steps.slice(0, MAX_AVATARS);
  const overflow = (): number => Math.max(0, props.steps.length - MAX_AVATARS);

  createEffect(() => {
    if (!anyRunning()) {
      return;
    }
    setNow(Date.now());
    const timer = setInterval(() => {
      setNow(Date.now());
    }, 1000);
    onCleanup(() => {
      clearInterval(timer);
    });
  });

  const elapsedText = (): string | undefined => {
    if (anyRunning()) {
      const starts = props.steps
        .filter((step) => rosterStatus(step) === 'running')
        .map((step) => stepStartMs(step))
        .filter((ms): ms is number => ms !== undefined);
      if (starts.length === 0) {
        return undefined;
      }
      return formatElapsed(now() - Math.min(...starts));
    }
    return longestDuration(props.steps);
  };

  return (
    <div class={cn('min-w-0 overflow-hidden rounded-card border border-card-line bg-card/60')}>
      <Collapsible
        open={isOpen()}
        onOpenChange={(next: boolean) => {
          setManual(next);
        }}
      >
        <Collapsible.Trigger
          class={cn(
            'group flex w-full cursor-pointer items-center gap-3 px-3 py-2.5 text-left outline-none focus-visible:ring-2 focus-visible:ring-accent',
          )}
        >
          <span class={cn('flex shrink-0 -space-x-2')}>
            <For each={visibleSteps()}>{() => <SubagentAvatar provider={props.provider} />}</For>
            <Show when={overflow() > 0}>
              <span
                class={cn(
                  'flex size-7 shrink-0 items-center justify-center rounded-pill border-2 border-card bg-panel font-mono text-meta',
                )}
              >
                +{overflow()}
              </span>
            </Show>
          </span>
          <span class={cn('min-w-0 flex-1')}>
            <span class={cn('block truncate text-body-strong text-fg')}>
              {rosterTitle(props.steps.length)}
            </span>
            <span
              class={cn(
                'block truncate text-meta',
                anyRunning() ? 'text-accent-text' : 'text-muted',
              )}
            >
              {rosterSubtitle(counts())}
            </span>
          </span>
          <Show when={elapsedText()}>
            {(text) => (
              <span class={cn('shrink-0 font-mono text-meta tabular-nums text-muted')}>
                {text()}
              </span>
            )}
          </Show>
          <span
            class={cn(
              'i-mdi-chevron-down size-4 shrink-0 text-muted/60 transition-transform group-hover:text-muted group-data-[expanded]:rotate-180',
            )}
            aria-hidden="true"
          />
        </Collapsible.Trigger>
        <Collapsible.Content class={cn('stream-collapsible-content')}>
          <div class={cn('divide-y divide-line/60 border-t border-line/60')}>
            <For each={props.steps}>
              {(step) => (
                <SubagentRosterRow
                  step={step}
                  provider={props.provider}
                  now={now}
                  streaming={props.streaming}
                  actionsDisabled={props.actionsDisabled}
                  onWidgetChatAction={props.onWidgetChatAction}
                />
              )}
            </For>
          </div>
        </Collapsible.Content>
      </Collapsible>
      <Show when={props.streaming === true && anyRunning()}>
        <div
          class={cn(
            'flex items-center gap-2 border-t border-line/60 px-3 py-2 text-body text-muted',
          )}
        >
          <span
            class={cn('i-mdi-brain size-4 shrink-0 animate-pulse text-purple')}
            aria-hidden="true"
          />
          <span>
            {counts().running === 1
              ? 'Waiting on a subagent'
              : `Waiting on ${counts().running} subagents`}
          </span>
        </div>
      </Show>
    </div>
  );
}
