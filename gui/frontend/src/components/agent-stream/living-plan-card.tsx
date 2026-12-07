import { For, Show, createMemo, splitProps, type JSX } from 'solid-js';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { useRemotePermissions } from '../../features/environments/use-remote-permissions';
import type { AgentStreamEvent } from './agent-stream-console';
import { Badge } from '../ui/badge';
import { Button } from '../ui/button';
import { FastTip, TruncateTip } from '../ui/action-tooltip';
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
 * Accept Plan / Accept & Build / Focus on Mini-Canvas actions.
 */
export function LivingPlanCard(props: LivingPlanCardProps): JSX.Element {
  const [local] = splitProps(props, [
    'plan',
    'busy',
    'disabled',
    'disabledReason',
    'onAcceptPlan',
    'onAcceptAndBuild',
    'onFocusMiniCanvas',
  ]);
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
      class="flex flex-col gap-1.5 rounded-card border border-card-line bg-card p-2.5 text-card-fg"
    >
      <div class="flex items-center gap-2">
        <span class="i-mdi-format-list-checks size-4 shrink-0 text-accent" aria-hidden="true" />
        <span class="min-w-0 flex-1 truncate text-meta font-semibold text-fg">
          <TruncateTip title={local.plan.title} triggerClass="block truncate">
            {local.plan.title}
          </TruncateTip>
        </span>
        <Badge variant="neutral" dot>
          {doneCount()}/{local.plan.tasks.length} done
        </Badge>
      </div>
      <Show when={(local.plan.summary ?? '').trim() !== ''}>
        <p class="whitespace-pre-wrap break-words text-meta leading-relaxed text-muted">
          {local.plan.summary ?? ''}
        </p>
      </Show>
      <ul class="flex flex-col divide-y divide-line/60">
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
          <span class="i-mdi-shield-check-outline mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
          <span class="min-w-0 flex-1 break-words">{(local.plan.acceptanceHint ?? '').trim()}</span>
        </p>
      </Show>
      <div class="flex flex-wrap items-center gap-1.5 pt-0.5">
        <Show when={local.onAcceptPlan !== undefined}>
          <FastTip label={actionsTitle() ?? 'Apply every proposed change to the canvas'}>
            <Button
              variant="primary"
              size="sm"
              disabled={actionsDisabled()}
              title={actionsTitle()}
              onClick={() => local.onAcceptPlan?.()}
            >
              <span class="i-mdi-check size-3.5" aria-hidden="true" />
              <span>Accept Plan</span>
            </Button>
          </FastTip>
        </Show>
        <Show when={local.onAcceptAndBuild !== undefined}>
          <FastTip label={actionsTitle() ?? 'Accept the plan and enqueue the build'}>
            <Button
              variant="secondary"
              size="sm"
              disabled={actionsDisabled()}
              title={actionsTitle()}
              onClick={() => local.onAcceptAndBuild?.()}
            >
              <span class="i-mdi-hammer-wrench size-3.5" aria-hidden="true" />
              <span>Accept &amp; Build</span>
            </Button>
          </FastTip>
        </Show>
        <Show when={local.onFocusMiniCanvas !== undefined}>
          <Button
            variant="ghost"
            size="sm"
            disabled={local.busy === true || local.disabled === true}
            onClick={() => local.onFocusMiniCanvas?.()}
          >
            <span class="i-mdi-graph-outline size-3.5" aria-hidden="true" />
            <span>Focus on Mini-Canvas</span>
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
