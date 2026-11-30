import { createEffect, createSignal, For, Index, on, Show, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { Button } from '../../../components/ui/button';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '../../../components/ui/dropdown-menu';
import { FastTip } from '../../../components/ui/action-tooltip';
import { IconButton } from '../../../components/ui/icon-button';
import { cn } from '../../../lib/utils';
import {
  GATE_LABEL,
  MODE_LABEL,
  skipConfirmMessage,
  skipNeedsConfirm,
  type FlowMode,
  type FlowView,
  type GateId,
  type GateNote,
  type GatePolicy,
  type GateResolution,
  type GateView,
} from './flow-gates';
import type { AutopilotPending } from './use-flow-autopilot';

export interface FlowStageBarProps {
  readonly view: FlowView;
  readonly pending: AutopilotPending | null;
  readonly busy: boolean;
  readonly onNext: () => void;
  readonly onCancelAuto: () => void;
  readonly onMode: (m: FlowMode | null) => void;
  readonly onPolicy: (g: GateId, p: GatePolicy | null) => void;
  readonly onSkip: (g: GateId) => void;
  readonly onMarkDone: (g: GateId) => void;
  readonly onReopen: (g: GateId) => void;
  readonly notes: readonly GateNote[];
  readonly onOpenCanvas: () => void;
  readonly onOpenTracker: () => void;
  /** True when the thread has a plan root, so "Show on Canvas" can act. */
  readonly hasRoot: boolean;
  /** True when the thread has runs or jobs, so "Open Tracker" can act. */
  readonly hasRuns: boolean;
  /** Hides the build flow bar for this thread (overflow menu). */
  readonly onHide: () => void;
  /** Opens the Why panel on the current gate (driven by `/why`). */
  readonly whyOpen?: boolean;
}

interface GatePillProps {
  readonly gate: GateView;
  readonly onPolicy: (g: GateId, p: GatePolicy | null) => void;
  readonly onMarkDone: (g: GateId) => void;
  readonly onRequestSkip: (g: GateView) => void;
  readonly onReopen: (g: GateId) => void;
  readonly onWhy: (g: GateId) => void;
}

const FLOW_MODES: readonly FlowMode[] = ['manual', 'guided', 'autopilot'];
const GATE_POLICIES: readonly GatePolicy[] = ['auto', 'ask', 'skip'];
/** Radio value for "follow the mode" in the policy menu. */
const MODE_POLICY_VALUE = 'mode';
const SKIP_ICON = 'i-mdi-debug-step-over';

const RESOLUTION_ICON: Readonly<Record<GateResolution, string>> = {
  auto: 'i-mdi-lightning-bolt',
  ask: 'i-mdi-hand-back-right-outline',
  block: 'i-mdi-alert-octagon-outline',
  skip: SKIP_ICON,
};

const POLICY_LABEL: Readonly<Record<GatePolicy, string>> = {
  auto: 'Auto',
  ask: 'Ask',
  skip: 'Skip',
};

const HISTORY_ACTION_LABEL: Readonly<Record<GateNote['action'], string>> = {
  auto: 'Auto-run',
  skipped: 'Skipped',
  done: 'Marked done',
  reopened: 'Reopened',
};

function isFlowMode(value: string): value is FlowMode {
  return (FLOW_MODES as readonly string[]).includes(value);
}

function isGatePolicy(value: string): value is GatePolicy {
  return (GATE_POLICIES as readonly string[]).includes(value);
}

function pillIcon(gate: GateView): string | null {
  if (gate.status === 'done') {
    return 'i-mdi-check';
  }
  if (gate.status === 'skipped') {
    return SKIP_ICON;
  }
  if (gate.status === 'current' && gate.resolution !== null) {
    return RESOLUTION_ICON[gate.resolution];
  }
  return null;
}

function pillClass(gate: GateView): string {
  const base = 'inline-flex shrink-0 items-center gap-1 rounded-pill px-2 py-0.5 whitespace-nowrap';
  switch (gate.status) {
    case 'current':
      return cn(
        base,
        'bg-accent/14 font-medium ring-1 ring-accent/25',
        gate.resolution === 'block'
          ? 'text-danger ring-danger/30 bg-danger/12'
          : 'text-accent-text',
      );
    case 'done':
      return cn(base, 'text-muted/75');
    case 'skipped':
      return cn(base, 'text-muted/70 italic');
    default:
      return cn(base, 'text-muted/45');
  }
}

const REVERSIBILITY_LABEL: Readonly<Record<'type1' | 'type2', string>> = {
  type1: 'Type-1 (one-way)',
  type2: 'Type-2 (reversible)',
};

/** Human label for a verdict's reversibility; empty when the verdict carries none. */
function reversibilityLabel(reversibility: '' | 'type1' | 'type2'): string {
  return reversibility === '' ? '' : ` · ${REVERSIBILITY_LABEL[reversibility]}`;
}

function formatTime(at: string): string {
  const date = new Date(at);
  return Number.isNaN(date.getTime())
    ? at
    : date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
}

/** One gate in the stage row: a status pill that opens the gate menu. */
function GatePill(props: GatePillProps): JSX.Element {
  const isCurrent = (): boolean => props.gate.status === 'current';
  const isPast = (): boolean => props.gate.status === 'done' || props.gate.status === 'skipped';
  const isOpen = (): boolean => isCurrent() || props.gate.status === 'pending';

  const onPolicyChange = (value: string): void => {
    if (value === MODE_POLICY_VALUE) {
      props.onPolicy(props.gate.id, null);
    } else if (isGatePolicy(value)) {
      props.onPolicy(props.gate.id, value);
    }
  };

  return (
    <DropdownMenuRoot placement="bottom-start">
      <DropdownMenuTrigger
        class={pillClass(props.gate)}
        aria-current={isCurrent() ? 'step' : undefined}
      >
        <Show when={pillIcon(props.gate)}>
          {(icon) => <span class={cn(icon(), 'size-3')} aria-hidden="true" />}
        </Show>
        {props.gate.label}
        <Show when={props.gate.overridden}>
          <span class="size-1.5 rounded-pill bg-accent" aria-hidden="true" />
        </Show>
      </DropdownMenuTrigger>
      <DropdownMenuContent class="min-w-48">
        <Show when={isPast()}>
          <DropdownMenuItem iconClass="i-mdi-undo" onSelect={() => props.onReopen(props.gate.id)}>
            Go back here
          </DropdownMenuItem>
        </Show>
        <Show when={isOpen()}>
          <DropdownMenuItem
            iconClass="i-mdi-check"
            onSelect={() => props.onMarkDone(props.gate.id)}
          >
            Mark done
          </DropdownMenuItem>
          <DropdownMenuItem iconClass={SKIP_ICON} onSelect={() => props.onRequestSkip(props.gate)}>
            Skip
          </DropdownMenuItem>
        </Show>
        <DropdownMenuSeparator />
        <DropdownMenuRadioGroup
          value={props.gate.overridden ? props.gate.policy : MODE_POLICY_VALUE}
          onChange={onPolicyChange}
        >
          <For each={GATE_POLICIES}>
            {(policy) => (
              <DropdownMenuRadioItem value={policy}>{POLICY_LABEL[policy]}</DropdownMenuRadioItem>
            )}
          </For>
          <DropdownMenuRadioItem value={MODE_POLICY_VALUE}>Mode default</DropdownMenuRadioItem>
        </DropdownMenuRadioGroup>
        <DropdownMenuSeparator />
        <DropdownMenuItem
          iconClass="i-mdi-help-circle-outline"
          onSelect={() => props.onWhy(props.gate.id)}
        >
          Why?
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenuRoot>
  );
}

/**
 * Stage row under the chat header: mode chip, gate pills with menus, the next action or the
 * auto-advance countdown, and inline Why and history panels.
 */
export function FlowStageBar(props: FlowStageBarProps): JSX.Element {
  const [whyGate, setWhyGate] = createSignal<GateId | null>(null);
  const [historyOpen, setHistoryOpen] = createSignal(false);

  createEffect(
    on(
      () => props.whyOpen,
      (open) => {
        if (open === true) {
          setWhyGate(props.view.current ?? 'ship');
        }
      },
    ),
  );

  const currentView = (): GateView | null =>
    props.view.gates.find((g) => g.id === props.view.current) ?? null;
  const blockedView = (): GateView | null => {
    const current = currentView();
    return current !== null && current.resolution === 'block' ? current : null;
  };
  const blockMessage = (): string | null => {
    const current = blockedView();
    if (current === null) {
      return null;
    }
    const check = current.verdict?.checks.find((c) => !c.ok && c.severity === 'block');
    return check?.message ?? current.verdict?.reasons[0] ?? 'Blocked';
  };
  const whyView = (): GateView | null => {
    const id = whyGate();
    return id === null ? null : (props.view.gates.find((g) => g.id === id) ?? null);
  };

  const requestSkip = (gate: GateView): void => {
    const reversibility = gate.verdict?.reversibility;
    if (skipNeedsConfirm(gate.id, reversibility)) {
      toast.warning(skipConfirmMessage(reversibility), {
        action: { label: 'Skip anyway', onClick: () => props.onSkip('verify') },
      });
      return;
    }
    props.onSkip(gate.id);
  };

  const toggleWhy = (gate: GateId): void => {
    setWhyGate(whyGate() === gate ? null : gate);
  };

  return (
    <div class="flex shrink-0 flex-col border-b border-line-subtle bg-sunken/45 text-meta">
      <div class="flex items-center gap-2 px-3 py-1.5">
        <div class="flex min-w-0 flex-1 items-center gap-1 overflow-x-auto">
          <Index each={props.view.gates}>
            {(gate, index) => (
              <>
                <Show when={index > 0}>
                  <span class="shrink-0 text-muted/35" aria-hidden="true">
                    ›
                  </span>
                </Show>
                <GatePill
                  gate={gate()}
                  onPolicy={props.onPolicy}
                  onMarkDone={props.onMarkDone}
                  onRequestSkip={requestSkip}
                  onReopen={props.onReopen}
                  onWhy={toggleWhy}
                />
              </>
            )}
          </Index>
        </div>
        <div class="flex shrink-0 items-center gap-1">
          <Show
            when={props.pending}
            fallback={
              <Show when={props.view.next !== null}>
                <Show when={blockMessage()}>
                  {(message) => <span class="max-w-56 truncate text-danger">{message()}</span>}
                </Show>
                <Button
                  type="button"
                  size="sm"
                  variant="primary"
                  disabled={props.busy || blockedView() !== null}
                  onClick={() => props.onNext()}
                >
                  {props.view.next?.label}
                </Button>
              </Show>
            }
          >
            {(pending) => (
              <>
                <span class="inline-flex items-center gap-1 whitespace-nowrap text-accent-text">
                  ⚡ {GATE_LABEL[pending().gate]} in {pending().secondsLeft}s
                </span>
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  onClick={() => props.onCancelAuto()}
                >
                  Cancel
                </Button>
              </>
            )}
          </Show>
          <Show when={props.hasRoot}>
            <IconButton
              label="Show on Canvas"
              icon="i-mdi-graph-outline"
              size="sm"
              onClick={() => props.onOpenCanvas()}
            />
          </Show>
          <Show when={props.hasRuns}>
            <IconButton
              label="Open Tracker"
              icon="i-mdi-format-list-checks"
              size="sm"
              onClick={() => props.onOpenTracker()}
            />
          </Show>
          <DropdownMenuRoot placement="bottom-end">
            <FastTip label="Flow options">
              <DropdownMenuTrigger
                aria-label="Flow options"
                class="flex size-7 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg focus:outline-none"
              >
                <span class="i-mdi-dots-horizontal size-4" aria-hidden="true" />
              </DropdownMenuTrigger>
            </FastTip>
            <DropdownMenuContent class="min-w-48">
              <div class="px-2 py-1 text-muted">Mode: {MODE_LABEL[props.view.mode]}</div>
              <DropdownMenuRadioGroup
                value={props.view.mode}
                onChange={(value) => {
                  if (isFlowMode(value)) {
                    props.onMode(value);
                  }
                }}
              >
                <For each={FLOW_MODES}>
                  {(mode) => (
                    <DropdownMenuRadioItem value={mode}>{MODE_LABEL[mode]}</DropdownMenuRadioItem>
                  )}
                </For>
              </DropdownMenuRadioGroup>
              <DropdownMenuItem iconClass="i-mdi-restore" onSelect={() => props.onMode(null)}>
                Use default
              </DropdownMenuItem>
              <DropdownMenuSeparator />
              <Show when={props.notes.length > 0}>
                <DropdownMenuItem
                  iconClass="i-mdi-history"
                  onSelect={() => setHistoryOpen(!historyOpen())}
                >
                  Stage history
                </DropdownMenuItem>
              </Show>
              <DropdownMenuItem iconClass="i-mdi-eye-off-outline" onSelect={() => props.onHide()}>
                Hide build flow
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenuRoot>
        </div>
      </div>
      <Show when={whyView()}>
        {(gate) => (
          <div class="mx-3 mb-1.5 rounded-control border border-line bg-panel px-3 py-2 text-muted">
            <div class="mb-1 flex items-center justify-between gap-2">
              <span class="font-medium text-fg">Why {GATE_LABEL[gate().id]}?</span>
              <IconButton
                label="Close Why"
                icon="i-mdi-close"
                size="sm"
                onClick={() => setWhyGate(null)}
              />
            </div>
            <Show when={gate().verdict} fallback={<p>No verdict yet for this gate.</p>}>
              {(verdict) => (
                <div class="flex flex-col gap-1">
                  <p>
                    {verdict().verdict} · confidence {Math.round(verdict().confidence)}%
                    {reversibilityLabel(verdict().reversibility)} · {verdict().model}
                  </p>
                  <ul class="flex list-disc flex-col gap-0.5 pl-4">
                    <For each={verdict().reasons}>{(reason) => <li>{reason}</li>}</For>
                  </ul>
                  <For each={verdict().checks.filter((c) => !c.ok)}>
                    {(check) => (
                      <p class={check.severity === 'block' ? 'text-danger' : 'text-muted'}>
                        {check.message}
                      </p>
                    )}
                  </For>
                </div>
              )}
            </Show>
          </div>
        )}
      </Show>
      <Show when={historyOpen()}>
        <div class="mx-3 mb-1.5 max-h-40 overflow-y-auto rounded-control border border-line bg-panel px-3 py-2">
          <Show
            when={props.notes.length > 0}
            fallback={<p class="text-muted">No stage history yet.</p>}
          >
            <ol class="flex flex-col gap-1">
              <For each={[...props.notes].toReversed()}>
                {(note) => (
                  <li class="flex min-w-0 gap-2">
                    <span class="shrink-0 text-muted">{formatTime(note.at)}</span>
                    <span class="shrink-0 font-medium text-fg">{GATE_LABEL[note.gate]}</span>
                    <span class="shrink-0 text-muted">{HISTORY_ACTION_LABEL[note.action]}</span>
                    <span class="min-w-0 truncate text-muted">{note.reason}</span>
                  </li>
                )}
              </For>
            </ol>
          </Show>
        </div>
      </Show>
    </div>
  );
}
