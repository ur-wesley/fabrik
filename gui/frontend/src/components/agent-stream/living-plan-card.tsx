import { For, Show, createMemo, createSignal, splitProps, untrack, type JSX } from 'solid-js';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { useRemotePermissions } from '../../features/environments/use-remote-permissions';
import type { AgentStreamEvent } from './agent-stream-console';
import { Badge } from '../ui/badge';
import { Button } from '../ui/button';
import { CollapsibleContent, CollapsibleRoot, CollapsibleTrigger } from '../ui/collapsible';
import { FastTip, TruncateTip } from '../ui/action-tooltip';
import { IconButton } from '../ui/icon-button';
import { StatusDot } from '../ui/status-dot';
import { runStatusTone } from '../../lib/status-tone';
import { cn } from '../../lib/utils';

export type LivingPlanTaskStatus = 'pending' | 'in_progress' | 'completed';

export interface LivingPlanTask {
  readonly id: string;
  readonly title: string;
  readonly status: LivingPlanTaskStatus;
  readonly dependsOn?: readonly string[];
  readonly acceptance?: string;
}

export interface LivingPlan {
  readonly title: string;
  readonly summary?: string;
  readonly tasks: readonly LivingPlanTask[];
  readonly acceptanceHint?: string;
}

export interface LivingPlanCardProps {
  readonly plan: LivingPlan;
  readonly busy?: boolean;
  readonly disabled?: boolean;
  readonly disabledReason?: string;
  readonly minimized?: boolean;
  readonly defaultMinimized?: boolean;
  readonly onMinimizedChange?: (minimized: boolean) => void;
  readonly onDismiss?: () => void;
  readonly onBuildInNewChat?: () => void;
  readonly onBuildHere?: () => void;
  readonly onSyncToCanvas?: () => void;
  readonly onAcceptPlan?: () => void;
  readonly onAcceptAndBuild?: () => void;
  readonly onFocusMiniCanvas?: () => void;
}

function taskStatusLabel(status: LivingPlanTaskStatus): string {
  if (status === 'in_progress') {
    return 'In progress';
  }
  return status === 'completed' ? 'Done' : 'Pending';
}

function taskStatusIcon(status: LivingPlanTaskStatus): string {
  if (status === 'completed') {
    return 'i-mdi-check-circle-outline';
  }
  return status === 'in_progress' ? 'i-mdi-progress-clock' : 'i-mdi-checkbox-blank-circle-outline';
}

function taskStatusText(status: LivingPlanTaskStatus): string {
  if (status === 'completed') {
    return 'text-success';
  }
  return status === 'in_progress' ? 'text-accent-text' : 'text-muted';
}

/**
 * Single compact inline card for a thread's draft/active plan: ordered tasks
 * with status badges, dependency pills and an acceptance hint, plus 1-click
 * Build in new chat / Build here / Sync to Canvas actions.
 */
export function LivingPlanCard(props: LivingPlanCardProps): JSX.Element {
  const [local] = splitProps(props, [
    'plan',
    'busy',
    'disabled',
    'disabledReason',
    'minimized',
    'defaultMinimized',
    'onMinimizedChange',
    'onDismiss',
    'onBuildInNewChat',
    'onBuildHere',
    'onSyncToCanvas',
    'onAcceptPlan',
    'onAcceptAndBuild',
    'onFocusMiniCanvas',
  ]);
  const [internalMinimized, setInternalMinimized] = createSignal(
    untrack(() => local.defaultMinimized ?? false),
  );
  const isMinimized = (): boolean => local.minimized ?? internalMinimized();
  const handleOpenChange = (open: boolean): void => {
    const next = !open;
    if (local.minimized === undefined) {
      setInternalMinimized(next);
    }
    local.onMinimizedChange?.(next);
  };
  const perms = useRemotePermissions();
  const canEdit = (): boolean => perms.can(Capability.CapEdit);
  const actionsDisabled = (): boolean =>
    local.busy === true || local.disabled === true || !canEdit();
  const actionsTitle = (): string | undefined =>
    local.disabledReason ?? perms.deniedTitle(Capability.CapEdit);
  const doneCount = createMemo(
    () => local.plan.tasks.filter((task) => task.status === 'completed').length,
  );

  return (
    <div
      data-testid="living-plan-card"
      class="flex flex-col rounded-card border border-card-line bg-card px-2.5 py-1.5 text-card-fg"
    >
      <CollapsibleRoot open={!isMinimized()} onOpenChange={handleOpenChange}>
        <div class="flex items-center gap-1">
          <CollapsibleTrigger
            data-testid="living-plan-toggle"
            aria-label={
              isMinimized() ? `Expand ${local.plan.title}` : `Minimize ${local.plan.title}`
            }
            class="-mx-1 min-w-0 flex-1 px-1 py-0.5 hover:bg-fg/6"
          >
            <span class="i-mdi-format-list-checks size-4 shrink-0 text-accent" aria-hidden="true" />
            <span class="min-w-0 flex-1 truncate text-meta font-semibold text-fg">
              <TruncateTip title={local.plan.title} triggerClass="block truncate">
                {local.plan.title}
              </TruncateTip>
            </span>
            <Badge variant="neutral" dot>
              {doneCount()}/{local.plan.tasks.length} done
            </Badge>
            <span
              class={cn(
                'i-mdi-chevron-down size-4 shrink-0 text-muted transition-transform duration-fast',
                !isMinimized() && 'rotate-180',
              )}
              aria-hidden="true"
            />
          </CollapsibleTrigger>
          <Show when={local.onDismiss !== undefined}>
            <IconButton
              label="Dismiss plan"
              icon="i-mdi-close"
              size="sm"
              onClick={() => local.onDismiss?.()}
            />
          </Show>
        </div>
        <CollapsibleContent data-testid="living-plan-body">
          <div class="flex flex-col gap-1.5 pt-1.5 pb-1">
            <Show when={(local.plan.summary ?? '').trim() !== ''}>
              <p class="whitespace-pre-wrap break-words text-meta leading-relaxed text-muted">
                {local.plan.summary ?? ''}
              </p>
            </Show>
            <ul class="flex max-h-56 flex-col divide-y divide-line/60 overflow-y-auto">
              <For each={local.plan.tasks}>
                {(task) => (
                  <li class="flex items-start gap-1.5 py-1">
                    <span
                      class={cn(
                        taskStatusIcon(task.status),
                        'mt-0.5 size-3.5 shrink-0',
                        taskStatusText(task.status),
                      )}
                      aria-hidden="true"
                    />
                    <span class="min-w-0 flex-1">
                      <span class="flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-0.5">
                        <span class="min-w-0 flex-1 truncate text-body text-fg">
                          <TruncateTip title={task.title} triggerClass="block truncate">
                            {task.title}
                          </TruncateTip>
                        </span>
                        <Badge variant={task.status === 'completed' ? 'success' : 'neutral'}>
                          {taskStatusLabel(task.status)}
                        </Badge>
                      </span>
                      <Show when={(task.dependsOn ?? []).length > 0}>
                        <span class="mt-0.5 flex flex-wrap items-center gap-1">
                          <span
                            class="i-mdi-link-variant size-3 shrink-0 text-muted"
                            aria-hidden="true"
                          />
                          <For each={task.dependsOn ?? []}>
                            {(dep) => (
                              <span class="inline-flex max-w-32 items-center rounded-pill border border-line bg-panel px-1.5 py-px text-code text-muted">
                                <TruncateTip title={dep} triggerClass="block truncate">
                                  {dep}
                                </TruncateTip>
                              </span>
                            )}
                          </For>
                        </span>
                      </Show>
                      <Show when={(task.acceptance ?? '').trim() !== ''}>
                        <span class="mt-0.5 block truncate text-meta text-muted">
                          <TruncateTip title={task.acceptance ?? ''} triggerClass="block truncate">
                            {(task.acceptance ?? '').trim()}
                          </TruncateTip>
                        </span>
                      </Show>
                    </span>
                  </li>
                )}
              </For>
            </ul>
            <Show when={(local.plan.acceptanceHint ?? '').trim() !== ''}>
              <p class="flex items-start gap-1.5 text-meta text-muted">
                <span
                  class="i-mdi-shield-check-outline mt-0.5 size-3.5 shrink-0"
                  aria-hidden="true"
                />
                <span class="min-w-0 flex-1 break-words">
                  {(local.plan.acceptanceHint ?? '').trim()}
                </span>
              </p>
            </Show>
            <div class="flex flex-wrap items-center gap-1.5 pt-0.5">
              <Show
                when={local.onBuildInNewChat !== undefined || local.onAcceptAndBuild !== undefined}
              >
                <FastTip label={actionsTitle() ?? 'Spawn an isolated Build thread from this plan'}>
                  <Button
                    variant="primary"
                    size="sm"
                    disabled={actionsDisabled()}
                    title={actionsTitle()}
                    onClick={() => (local.onBuildInNewChat ?? local.onAcceptAndBuild)?.()}
                  >
                    <span class="i-mdi-source-branch-plus size-3.5" aria-hidden="true" />
                    <span>Build in new chat</span>
                  </Button>
                </FastTip>
              </Show>
              <Show when={local.onBuildHere !== undefined}>
                <FastTip label={actionsTitle() ?? 'Implement the plan inline in this thread'}>
                  <Button
                    variant="secondary"
                    size="sm"
                    disabled={actionsDisabled()}
                    title={actionsTitle()}
                    onClick={() => local.onBuildHere?.()}
                  >
                    <span class="i-mdi-hammer-wrench size-3.5" aria-hidden="true" />
                    <span>Build here</span>
                  </Button>
                </FastTip>
              </Show>
              <Show
                when={
                  local.onSyncToCanvas !== undefined ||
                  local.onAcceptPlan !== undefined ||
                  local.onFocusMiniCanvas !== undefined
                }
              >
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={actionsDisabled()}
                  onClick={() =>
                    (local.onSyncToCanvas ?? local.onAcceptPlan ?? local.onFocusMiniCanvas)?.()
                  }
                >
                  <span class="i-mdi-graph-outline size-3.5" aria-hidden="true" />
                  <span>Sync to Canvas</span>
                </Button>
              </Show>
            </div>
            <Show when={!canEdit()}>
              <p class="flex items-center gap-1.5 text-meta text-muted">
                <StatusDot tone={runStatusTone('waiting_human')} />
                <span>
                  Plan actions need edit permission
                  {perms.machineName() !== '' ? ` on ${perms.machineName()}` : ''}.
                </span>
              </p>
            </Show>
          </div>
        </CollapsibleContent>
      </CollapsibleRoot>
    </div>
  );
}

const DEPENDS_KEYS: readonly string[] = [
  'depends_on',
  'blocked_by',
  'depends_on_job_ids',
  'blocked_by_job_id',
  'depends_on_job_id',
];

function readStringArray(record: Record<string, unknown>, key: string): readonly string[] {
  const value: unknown = record[key];
  if (typeof value === 'string') {
    return value.trim() !== '' ? [value.trim()] : [];
  }
  if (Array.isArray(value)) {
    return value
      .filter((entry): entry is string => typeof entry === 'string')
      .map((entry) => entry.trim())
      .filter((entry) => entry !== '');
  }
  return [];
}

function isPlainRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function patchDependencies(rawPatchJSON: string): readonly string[] {
  let parsed: unknown;
  try {
    parsed = JSON.parse(rawPatchJSON);
  } catch {
    return [];
  }
  if (!isPlainRecord(parsed)) {
    return [];
  }
  const out: string[] = [];
  for (const key of DEPENDS_KEYS) {
    for (const dep of readStringArray(parsed, key)) {
      if (!out.includes(dep)) {
        out.push(dep);
      }
    }
  }
  const payload: unknown = parsed['payload'];
  if (isPlainRecord(payload)) {
    for (const key of DEPENDS_KEYS) {
      for (const dep of readStringArray(payload, key)) {
        if (!out.includes(dep)) {
          out.push(dep);
        }
      }
    }
  }
  return out;
}

/**
 * Builds the inline plan from the thread's latest unapplied patch proposals.
 * Returns null when there is nothing draft to show. Each pending patch event
 * becomes one ordered task row; dependency pills are read defensively from
 * the patch payload when present.
 */
export function livingPlanFromPatchEvents(events: readonly AgentStreamEvent[]): LivingPlan | null {
  const patches = events.filter(
    (event) => event.kind === 'patch' && (event.rawPatchJSON ?? '').trim() !== '',
  );
  if (patches.length === 0) {
    return null;
  }
  const tasks: LivingPlanTask[] = patches.map((event) => {
    const title = (event.label ?? '').trim() !== '' ? (event.label ?? '').trim() : 'Canvas change';
    const acceptance = (event.body ?? '').trim();
    const dependsOn = patchDependencies(event.rawPatchJSON ?? '');
    return {
      id: event.id,
      title,
      status: 'pending' as const,
      ...(dependsOn.length > 0 ? { dependsOn } : {}),
      ...(acceptance !== '' ? { acceptance } : {}),
    };
  });
  return {
    title:
      patches.length === 1
        ? 'Draft plan · 1 proposed change'
        : `Draft plan · ${patches.length} proposed changes`,
    summary: 'Review the proposed changes, then accept the plan or open it on the mini-canvas.',
    tasks,
  };
}

const PLAN_FENCE_PATTERN = /```\s*(plan|tasks|checklist|todo)\s*\n([\s\S]*?)```/iu;
const FENCED_PLAN_LINE_PATTERN = /^\s*(?:\d+[.)]|[-*+])\s+(?:\[[ xX]\]\s+)?(.+?)\s*$/u;
const UNFENCED_PLAN_LINE_PATTERN =
  /^\s*(?:\d+[.)]\s+(?:\[[ xX]\]\s+)?|[-*+]\s+\[[ xX]\]\s+)(.+?)\s*$/u;
const HORIZONTAL_RULE_PATTERN = /^\s*(?:---+|\*\*\*+|___+)\s*$/u;
const PLAN_HEADING_PATTERN = /^\s*#{1,3}\s+(.+?)\s*$/u;

function planTasksFromLines(
  lines: readonly string[],
  prefix: string,
  pattern: RegExp,
): LivingPlanTask[] {
  const tasks: LivingPlanTask[] = [];
  let idx = 0;
  for (const line of lines) {
    if (HORIZONTAL_RULE_PATTERN.test(line)) continue;
    const match = pattern.exec(line);
    if (match === null) continue;
    const title = (match[1] ?? '').trim();
    if (title === '') continue;
    idx += 1;
    tasks.push({ id: `${prefix}-${idx}`, title, status: 'pending' });
  }
  return tasks;
}

/**
 * Builds an inline plan from a structured markdown plan emitted in Plan mode:
 * a fenced plan/tasks block or an unfenced numbered/checkbox checklist with at
 * least 2 steps. Bold prose like `**Done**:` and stray bullets are ignored.
 */
export function livingPlanFromMarkdownBody(body: string, prefix = 'md-plan'): LivingPlan | null {
  const text = (body ?? '').trim();
  if (text === '') return null;
  const fence = PLAN_FENCE_PATTERN.exec(text);
  const scoped = fence?.[2] ?? text;
  const lines = scoped.split('\n');
  let title = 'Plan from chat';
  for (const line of text.split('\n')) {
    const heading = PLAN_HEADING_PATTERN.exec(line);
    if (heading?.[1] !== undefined && heading[1].trim() !== '') {
      title = heading[1].trim().slice(0, 120);
      break;
    }
  }
  const tasks = planTasksFromLines(
    lines,
    prefix,
    fence !== null ? FENCED_PLAN_LINE_PATTERN : UNFENCED_PLAN_LINE_PATTERN,
  );
  const minTasks = fence !== null ? 1 : 2;
  if (tasks.length < minTasks) return null;
  return { title, tasks };
}

export function livingPlanFromMarkdownEvents(
  events: readonly AgentStreamEvent[],
): LivingPlan | null {
  for (let i = events.length - 1; i >= 0; i -= 1) {
    const event = events[i];
    if (event === undefined || event.kind !== 'text') continue;
    if (event.role === 'user' || event.label === 'You') continue;
    const plan = livingPlanFromMarkdownBody(event.body ?? '', `md-${event.id}`);
    if (plan !== null) return plan;
  }
  return null;
}

export function planMarkdownFromEvents(events: readonly AgentStreamEvent[]): string {
  for (let i = events.length - 1; i >= 0; i -= 1) {
    const event = events[i];
    if (!event || event.kind !== 'text' || event.role === 'user' || event.label === 'You') continue;
    const body = event.body.trim();
    if (livingPlanFromMarkdownBody(body)) return body.slice(0, 12000);
  }
  return '';
}
