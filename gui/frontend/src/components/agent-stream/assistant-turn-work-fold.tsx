import { createEffect, createSignal, onCleanup, Show, type JSX } from 'solid-js';
import { Badge } from '../ui/badge';
import { CollapsibleContent, CollapsibleRoot, CollapsibleTrigger } from '../ui/collapsible';
import { FastTip, TruncateTooltip } from '../ui/action-tooltip';
import { cn } from '../../lib/utils';
import {
  isErrorStatus,
  isRunningStatus,
  isStepGroup,
  type StreamDisplayItem,
  type StreamWorkStep,
} from './stream-coalescer';
import { classifyWorkStep, formatWorkingDuration, summarizeTurnWorkParts } from './work-summary';

/** Title of the newest running step group's active step, or '' when nothing runs. */
export function latestRunningActivity(parts: readonly StreamDisplayItem[]): string {
  const running = parts.filter(isStepGroup).findLast((group) => group.running);
  return running?.activeTitle.trim() ?? '';
}

export interface RunningWorkSummary {
  readonly runningSubagents: number;
  readonly runningScripts: number;
  readonly activeCommand: string;
}

/** Counts running subagents and running script/command steps across nested step trees. */
export function summarizeRunningWork(parts: readonly StreamDisplayItem[]): RunningWorkSummary {
  let runningSubagents = 0;
  let runningScripts = 0;
  let activeCommand = '';
  const visit = (steps: readonly StreamWorkStep[]): void => {
    for (const step of steps) {
      if (step.stepKind === 'subagent') {
        if (isRunningStatus(step.status)) {
          runningSubagents += 1;
        }
      } else if (
        (step.exec !== undefined || classifyWorkStep(step) === 'command') &&
        (isRunningStatus(step.status) || step.exec?.running === true)
      ) {
        runningScripts += 1;
        const cmd =
          (step.exec?.command ?? '').trim() || step.inputSummary.trim() || step.label.trim();
        if (cmd !== '') {
          activeCommand = cmd;
        }
      }
      visit(step.children);
    }
  };
  for (const group of parts.filter(isStepGroup)) {
    visit(group.steps);
  }
  return { runningSubagents, runningScripts, activeCommand };
}

/** Number of failed steps across all step groups, nested children included. */
export function countFailedSteps(parts: readonly StreamDisplayItem[]): number {
  let failed = 0;
  const visit = (steps: readonly StreamWorkStep[]): void => {
    for (const step of steps) {
      if (isErrorStatus(step.status, step.stepKind)) {
        failed += 1;
      }
      visit(step.children);
    }
  };
  for (const group of parts.filter(isStepGroup)) {
    visit(group.steps);
  }
  return failed;
}

export interface AssistantTurnWorkFoldProps {
  /** The work run this fold covers; only step groups feed the summary and live activity line. */
  readonly parts: readonly StreamDisplayItem[];
  readonly isLive: boolean;
  /** False for a turn that has no work steps yet; the line then shows the timer but cannot expand. */
  readonly hasWork: boolean;
  readonly startedAt?: string;
  readonly endedAt?: string;
  readonly open: boolean;
  readonly onOpenChange: (next: boolean) => void;
  readonly children: JSX.Element;
}

/**
 * One work run folded into a trigger line. The same instance serves the live and finished
 * states, so the open state and the timer never reset when output follows the run.
 */
export function AssistantTurnWorkFold(props: AssistantTurnWorkFoldProps): JSX.Element {
  const [nowIso, setNowIso] = createSignal(new Date().toISOString());

  createEffect(() => {
    if (!props.isLive) {
      return;
    }
    setNowIso(new Date().toISOString());
    const timer = window.setInterval(() => {
      setNowIso(new Date().toISOString());
    }, 1000);
    onCleanup(() => {
      window.clearInterval(timer);
    });
  });

  const liveLabel = (): string => {
    const base = formatWorkingDuration(props.startedAt, nowIso());
    const activity = latestRunningActivity(props.parts);
    return activity === '' ? base : `${base} · ${activity}`;
  };
  const runningSummary = (): RunningWorkSummary =>
    props.isLive
      ? summarizeRunningWork(props.parts)
      : { runningSubagents: 0, runningScripts: 0, activeCommand: '' };
  const failedCount = (): number => countFailedSteps(props.parts);
  const label = (): string =>
    props.isLive
      ? liveLabel()
      : summarizeTurnWorkParts(props.parts, props.startedAt, props.endedAt);

  // The live region only changes when the activity changes, never on each tick of the timer.
  const announcement = (): string => {
    if (!props.isLive) {
      return label();
    }
    const activity = latestRunningActivity(props.parts);
    return activity === '' ? 'Working' : `Working · ${activity}`;
  };

  return (
    <CollapsibleRoot open={props.open} onOpenChange={props.onOpenChange} disabled={!props.hasWork}>
      <FastTip
        label={props.hasWork ? 'Expand details' : 'Working'}
        triggerClass="block w-full min-w-0"
      >
        <CollapsibleTrigger
          class={cn(
            'group flex w-full items-center gap-1.5 rounded-control px-1.5 py-1 text-left text-meta outline-none transition-colors hover:bg-panel/60 hover:text-fg focus-visible:ring-2 focus-visible:ring-accent',
            props.hasWork ? 'cursor-pointer' : 'cursor-default',
          )}
        >
          <Show when={props.isLive}>
            <span
              class="size-1.5 shrink-0 animate-pulse rounded-pill bg-accent"
              aria-hidden="true"
            />
          </Show>
          <Show when={props.hasWork}>
            <span
              class={cn(
                'i-mdi-chevron-down size-3.5 shrink-0 transition-transform group-data-[expanded]:rotate-180',
              )}
              aria-hidden="true"
            />
          </Show>
          <TruncateTooltip
            title={label()}
            triggerClass="min-w-0 flex-1 truncate font-medium tabular-nums text-muted group-hover:text-fg"
          >
            {label()}
          </TruncateTooltip>
          <Show when={runningSummary().runningSubagents > 0}>
            <Badge variant="purple" dot class="shrink-0">
              {runningSummary().runningSubagents === 1
                ? '1 subagent'
                : `${runningSummary().runningSubagents} subagents`}
            </Badge>
          </Show>
          <Show when={runningSummary().runningScripts > 0}>
            <Badge variant="info" dot class="shrink-0">
              {runningSummary().runningScripts === 1
                ? '1 script'
                : `${runningSummary().runningScripts} scripts`}
            </Badge>
          </Show>
          <Show when={failedCount() > 0}>
            <span class="shrink-0 font-medium tabular-nums text-danger">
              · {failedCount()} failed
            </span>
          </Show>
        </CollapsibleTrigger>
      </FastTip>
      <span class="sr-only" role="status" aria-live="polite">
        {announcement()}
      </span>
      <CollapsibleContent class="stream-collapsible-content">
        <div class="max-h-80 overflow-x-hidden overflow-y-auto overscroll-y-contain pt-1 [-ms-overflow-style:none] [scrollbar-width:thin]">
          {props.children}
        </div>
      </CollapsibleContent>
    </CollapsibleRoot>
  );
}
