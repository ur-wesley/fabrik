import { Show, createMemo, splitProps, type JSX } from 'solid-js';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models.js';
import { ActionBar, type ActionBarItem } from '../../components/ui/action-bar';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { SelectField } from '../../components/ui/select';
import { cn } from '../../lib/utils';
import { isChatAvailable } from '../../lib/embed';
import type { CanvasChatAgentId, CanvasThought } from '../../types/canvas';
import type { SwarmTarget } from './graph-swarm-links';
import { SwarmRunMenu } from './swarm-run-menu';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export const STAGE_KINDS: readonly { readonly value: string; readonly label: string }[] = [
  { value: 'root', label: 'Root' },
  { value: 'idea', label: 'Idea' },
  { value: 'note', label: 'Note' },
  { value: 'discuss', label: 'Discuss' },
  { value: 'decision', label: 'Decision' },
  { value: 'feature', label: 'Feature' },
  { value: 'spec', label: 'Spec' },
  { value: 'task', label: 'Task' },
  { value: 'thread', label: 'Thread' },
  { value: 'build', label: 'Build' },
  { value: 'verify', label: 'Verify' },
  { value: 'context', label: 'Context' },
  { value: 'constraint', label: 'Constraint' },
];

export function isSplittableKind(kind: string): boolean {
  return kind === 'feature' || kind === 'spec' || kind === 'root' || kind === 'idea';
}

export function isFormableToFeature(kind: string): boolean {
  return kind === 'note' || kind === 'idea' || kind === 'root' || kind === 'discuss';
}

export function isTaskKind(kind: string): boolean {
  return kind === 'task' || kind === 'todo-draft' || kind === 'build';
}

export interface InspectorHeaderActionsProps {
  readonly thought: CanvasThought;
  readonly kind: string;
  readonly editing: boolean;
  readonly confirming: boolean;
  readonly linkedSessionCount: number;
  readonly primarySessionId: string | null;
  readonly splitOpen: boolean;
  readonly hasChildren?: boolean;
  readonly jobs?: readonly CanvasQueueJob[];
  readonly onConvertKind?: (thoughtId: string, nextKind: string) => void | Promise<void>;
  readonly onToggleEdit: () => void;
  readonly onUpdateThought?: (id: string, title: string, body: string) => void | Promise<void>;
  readonly onDelete?: (thoughtId: string) => void;
  readonly onRequestDelete: () => void;
  readonly onOpenChat?: (
    thoughtId: string,
    opts?: { readonly sessionId?: string | null; readonly agent?: CanvasChatAgentId },
  ) => void;
  readonly onSpinDiscuss?: (thoughtId: string) => void;
  readonly onToggleSplit: () => void;
  readonly onOpenRollup: () => void;
  readonly onMaterialize?: (thoughtId: string) => void;
  readonly onEnqueue?: (thoughtId: string) => void;
  readonly onOpenGantt?: (thoughtId: string) => void;
  readonly swarmTargets?: readonly SwarmTarget[];
  readonly onRunWithSwarm?: (agentRef: string) => void;
}

/**
 * Header title/stage/edit/delete bar and contextual action strip for NodeInspectorBody.
 */
export function InspectorHeaderActions(props: InspectorHeaderActionsProps): JSX.Element {
  const perms = useRemotePermissions();
  const [local] = splitProps(props, [
    'thought',
    'kind',
    'editing',
    'confirming',
    'linkedSessionCount',
    'primarySessionId',
    'splitOpen',
    'hasChildren',
    'jobs',
    'onConvertKind',
    'onToggleEdit',
    'onUpdateThought',
    'onDelete',
    'onRequestDelete',
    'onOpenChat',
    'onSpinDiscuss',
    'onToggleSplit',
    'onOpenRollup',
    'onMaterialize',
    'onEnqueue',
    'onOpenGantt',
    'swarmTargets',
    'onRunWithSwarm',
  ]);

  const nodeActionItems = createMemo<readonly ActionBarItem[]>(() => {
    const items: ActionBarItem[] = [];
    if (local.onOpenChat !== undefined && isChatAvailable()) {
      items.push({
        id: 'chat',
        label: local.linkedSessionCount > 0 ? 'Open Chat' : 'Start Chat',
        tooltip: 'Open chat for this node',
        icon: 'i-mdi-forum-outline',
        variant: 'primary',
        priority: 'primary',
        collapseLabel: 'never',
        group: 'primary',
        onClick: () =>
          local.onOpenChat?.(local.thought.id, {
            sessionId: local.primarySessionId,
            agent: isSplittableKind(local.kind) ? 'architect' : 'canvas',
          }),
      });
    }
    if (local.onSpinDiscuss !== undefined) {
      items.push({
        id: 'discuss',
        label: '+ Discuss',
        tooltip: 'Discuss this node',
        icon: 'i-mdi-call-split',
        variant: 'ghost',
        group: 'shape',
        onClick: () => local.onSpinDiscuss?.(local.thought.id),
      });
    }
    if (isFormableToFeature(local.kind) && local.onConvertKind !== undefined) {
      items.push({
        id: 'form-feature',
        label: 'Form Feature',
        tooltip: 'Form into Feature',
        icon: 'i-mdi-star-four-points',
        iconClass: 'text-success',
        variant: 'ghost',
        group: 'shape',
        onClick: () => void local.onConvertKind?.(local.thought.id, 'feature'),
      });
    }
    if (isSplittableKind(local.kind)) {
      items.push({
        id: 'split-tasks',
        label: 'Split Tasks',
        tooltip: 'Split into tasks',
        icon: 'i-mdi-source-branch',
        variant: 'ghost',
        active: local.splitOpen,
        group: 'shape',
        onClick: () => local.onToggleSplit(),
      });
    }
    if (local.kind === 'discuss' || local.kind === 'thread') {
      items.push({
        id: 'roll-up',
        label: 'Roll up',
        tooltip: 'Roll up',
        icon: 'i-mdi-call-merge',
        variant: 'ghost',
        group: 'shape',
        onClick: () => local.onOpenRollup(),
      });
    }
    if (
      (isTaskKind(local.kind) || local.kind === 'feature' || local.kind === 'spec') &&
      local.onMaterialize !== undefined
    ) {
      items.push({
        id: 'materialize',
        label: (local.thought.issue_id ?? '') !== '' ? 'Sync Issues' : 'Materialize Issues',
        tooltip: 'Materialize Issues',
        icon: 'i-mdi-checkbox-marked-outline',
        variant: 'ghost',
        group: 'build',
        onClick: () => local.onMaterialize?.(local.thought.id),
      });
    }
    if (
      (local.kind === 'idea' ||
        local.kind === 'feature' ||
        local.kind === 'spec' ||
        local.kind === 'task' ||
        local.kind === 'todo-draft' ||
        local.kind === 'note' ||
        local.kind === 'root' ||
        local.kind === 'build') &&
      local.onEnqueue !== undefined
    ) {
      items.push({
        id: 'build',
        label: 'Build',
        tooltip: 'Start a new Build chat for this card',
        icon: 'i-mdi-hammer-wrench',
        variant: 'ghost',
        group: 'build',
        onClick: () => local.onEnqueue?.(local.thought.id),
      });
    }
    if (
      (isSplittableKind(local.kind) ||
        local.hasChildren === true ||
        (local.jobs ?? []).length > 0) &&
      local.onOpenGantt !== undefined
    ) {
      items.push({
        id: 'gantt',
        label: 'Build Gantt',
        tooltip: 'Open Build Integration Gantt',
        icon: 'i-mdi-chart-gantt',
        iconClass: 'text-accent',
        variant: 'ghost',
        group: 'build',
        onClick: () => local.onOpenGantt?.(local.thought.id),
      });
    }
    return items;
  });

  return (
    <>
      <div class="flex shrink-0 items-center gap-2 border-b border-line px-3 py-2">
        <TruncateTooltip
          title={local.thought.title !== '' ? local.thought.title : local.thought.id}
          triggerClass="min-w-0 flex-1 truncate text-body-strong text-fg"
        >
          {local.thought.title !== '' ? local.thought.title : local.thought.id}
        </TruncateTooltip>
        <Show when={local.onConvertKind !== undefined}>
          <SelectField
            size="sm"
            aria-label="Node stage"
            title="Node stage"
            value={local.kind}
            onChange={(next) => {
              void local.onConvertKind?.(local.thought.id, next);
            }}
            options={[...STAGE_KINDS]}
            class="w-28 px-1.5 text-body capitalize"
          />
        </Show>
        <Show when={local.onUpdateThought !== undefined}>
          <IconButton
            size="md"
            icon="i-mdi-pencil-outline"
            label="Edit node"
            disabled={!perms.can(Capability.CapEdit)}
            title={perms.deniedTitle(Capability.CapEdit)}
            class="shrink-0"
            onClick={() => local.onToggleEdit()}
          />
        </Show>
        <Show when={local.onDelete !== undefined}>
          <FastTip label={local.confirming ? 'Click again to confirm' : 'Delete node'}>
            <Button
              size="sm"
              variant="outline"
              aria-label={local.confirming ? 'Confirm delete node' : 'Delete node'}
              disabled={!perms.can(Capability.CapEdit)}
              title={perms.deniedTitle(Capability.CapEdit)}
              onClick={() => local.onRequestDelete()}
              class={cn(
                'shrink-0 gap-1 text-body',
                local.confirming
                  ? 'border-danger/50 bg-danger-bg text-danger hover:border-danger/50'
                  : 'border-line text-muted hover:bg-panel hover:text-fg',
              )}
            >
              <span class="i-mdi-trash-can-outline size-3.5" aria-hidden="true" />
              {local.confirming ? 'Confirm' : 'Delete'}
            </Button>
          </FastTip>
        </Show>
      </div>

      <Show when={nodeActionItems().length > 0}>
        <ActionBar
          variant="bar"
          layout="overflow"
          joined
          density="md"
          compactBelow={0}
          aria-label="Node actions"
          overflowLabel="More node actions"
          items={nodeActionItems()}
          class="bg-panel/30 py-1.5"
          trailing={
            <Show
              when={(local.swarmTargets?.length ?? 0) > 0 && local.onRunWithSwarm !== undefined}
            >
              <SwarmRunMenu
                targets={local.swarmTargets ?? []}
                onRunWithSwarm={(agentRef) => local.onRunWithSwarm?.(agentRef)}
                label="Run with"
                triggerClass="text-meta gap-1 border-line bg-panel hover:text-fg"
              />
            </Show>
          }
        />
      </Show>
    </>
  );
}
