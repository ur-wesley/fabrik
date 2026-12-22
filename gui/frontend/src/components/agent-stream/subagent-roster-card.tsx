import { CollapsibleContent, CollapsibleRoot, CollapsibleTrigger } from '../ui/collapsible';
import { createEffect, createMemo, createSignal, For, onCleanup, Show, type JSX } from 'solid-js';
import { runStatusTone } from '../../lib/status-tone';
import { cn } from '../../lib/utils';
import { AgentGlyph, agentGlyphName, type AgentGlyphName } from '../ui/agent-glyph';
import { StatusDot } from '../ui/status-dot';
import { TruncateTooltip } from '../ui/action-tooltip';
import type { StreamWorkStep } from './stream-coalescer';
import { stepBadgeVariant, SubagentStepDetails } from './stream-step-rows';
import { Badge } from '../ui/badge';
import {
  formatElapsed,
  rosterAgentName,
  rosterCounts,
  rosterRowSummary,
  rosterStatus,
  rosterSubtitle,
  rosterTitle,
  stepStartMs,
  subagentCrossProviderBadge,
  subagentProviderIcon,
  subagentProviderLabel,
  subagentStepProvider,
  type RosterStatus,
} from './subagent-roster';

export interface SubagentRosterCardProps {
  readonly steps: readonly StreamWorkStep[];
  /** ACP provider running the subagents; its brand glyph replaces the generic robot avatar. */
  readonly provider?: string;
  readonly streaming?: boolean;
  readonly actionsDisabled?: boolean;
  readonly chatActionsDisabled?: boolean;
  readonly disabledMcpServers?: ReadonlySet<string>;
  readonly onFrameChatAction?: (prompt: string, mode: 'send' | 'draft') => void;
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

function SubagentAvatar(props: {
  readonly provider?: string;
  /** Subagent name; a known build/canvas agent shows its own glyph instead of the provider icon. */
  readonly agent?: string;
  readonly class?: string;
}): JSX.Element {
  const label = (): string => subagentProviderLabel(props.provider);
  const glyph = (): AgentGlyphName | null => agentGlyphName(props.agent);
  return (
    <span
      title={label()}
      role={glyph() === null ? undefined : 'img'}
      aria-label={glyph() === null ? undefined : `${label()}: ${glyph()}`}
      class={cn(
        'flex size-7 shrink-0 items-center justify-center rounded-pill border-2 border-card bg-purple-bg',
        props.class,
      )}
    >
      <Show
        when={glyph()}
        fallback={
          <span
            class={cn(subagentProviderIcon(props.provider), 'size-4 text-purple')}
            role="img"
            aria-label={label()}
          />
        }
      >
        {(name) => <AgentGlyph name={name()} class="size-4" />}
      </Show>
    </span>
  );
}

interface SubagentRosterRowProps {
  readonly step: StreamWorkStep;
  readonly provider?: string;
  readonly now: () => number;
  readonly streaming?: boolean;
  readonly actionsDisabled?: boolean;
  readonly chatActionsDisabled?: boolean;
  readonly disabledMcpServers?: ReadonlySet<string>;
  readonly onFrameChatAction?: (prompt: string, mode: 'send' | 'draft') => void;
}

function SubagentRosterRow(props: SubagentRosterRowProps): JSX.Element {
  const status = (): RosterStatus => rosterStatus(props.step);
  const provider = (): string | undefined => subagentStepProvider(props.step, props.provider);
  const crossProviderBadge = (): string | undefined =>
    subagentCrossProviderBadge(props.step, props.provider);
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
    <CollapsibleRoot disabled={!hasDetails()} class="min-w-0">
      <CollapsibleTrigger
        class={cn(
          'group flex w-full items-start gap-2.5 px-3 py-2 text-left outline-none focus-visible:ring-2 focus-visible:ring-accent',
          hasDetails() ? 'cursor-pointer hover:bg-panel/40' : 'cursor-default',
        )}
      >
        <span class={cn('relative mt-px shrink-0')}>
          <SubagentAvatar
            provider={provider()}
            agent={rosterAgentName(props.step)}
            class="border border-purple/30"
          />
          <StatusDot
            tone={runStatusTone(status())}
            pulse={status() === 'running'}
            class="absolute -bottom-0.5 -right-0.5 size-2.5 ring-2 ring-card"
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
            <Show when={crossProviderBadge()}>
              <Badge variant="neutral" class="shrink-0">
                {crossProviderBadge()}
              </Badge>
            </Show>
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
            <Badge variant={stepBadgeVariant('error')}>error</Badge>
          </Show>
          <Show when={hasDetails()}>
            <span
              class={cn(
                'i-mdi-chevron-right size-4 text-muted/60 transition-transform duration-fast group-hover:text-muted group-data-[expanded]:rotate-90',
              )}
              aria-hidden="true"
            />
          </Show>
        </span>
      </CollapsibleTrigger>
      <Show when={hasDetails()}>
        <CollapsibleContent class={cn('stream-collapsible-content pb-2 pl-[3.25rem] pr-3')}>
          <SubagentStepDetails
            step={props.step}
            streaming={props.streaming}
            actionsDisabled={props.actionsDisabled}
            chatActionsDisabled={props.chatActionsDisabled}
            disabledMcpServers={props.disabledMcpServers}
            onFrameChatAction={props.onFrameChatAction}
          />
        </CollapsibleContent>
      </Show>
    </CollapsibleRoot>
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
      <CollapsibleRoot
        open={isOpen()}
        onOpenChange={(next: boolean) => {
          setManual(next);
        }}
      >
        <CollapsibleTrigger
          class={cn(
            'group flex w-full cursor-pointer items-center gap-3 px-3 py-2.5 text-left outline-none focus-visible:ring-2 focus-visible:ring-accent',
          )}
        >
          <span class={cn('flex shrink-0 -space-x-2')}>
            <For each={visibleSteps()}>
              {(step) => (
                <SubagentAvatar
                  provider={subagentStepProvider(step, props.provider)}
                  agent={rosterAgentName(step)}
                />
              )}
            </For>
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
            <span class={cn('flex items-center gap-1.5')}>
              <span class={cn('truncate text-body-strong text-fg')}>
                {rosterTitle(props.steps.length)}
              </span>
              <Show when={anyRunning()}>
                <StatusDot tone="accent" pulse class="shrink-0" />
              </Show>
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
              'i-mdi-chevron-down size-4 shrink-0 text-muted/60 transition-transform duration-fast group-hover:text-muted group-data-[expanded]:rotate-180',
            )}
            aria-hidden="true"
          />
        </CollapsibleTrigger>
        <CollapsibleContent class={cn('stream-collapsible-content')}>
          <div class={cn('divide-y divide-line/60 border-t border-line/60')}>
            <For each={props.steps}>
              {(step) => (
                <SubagentRosterRow
                  step={step}
                  provider={props.provider}
                  now={now}
                  streaming={props.streaming}
                  actionsDisabled={props.actionsDisabled}
                  chatActionsDisabled={props.chatActionsDisabled}
                  disabledMcpServers={props.disabledMcpServers}
                  onFrameChatAction={props.onFrameChatAction}
                />
              )}
            </For>
          </div>
        </CollapsibleContent>
      </CollapsibleRoot>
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
