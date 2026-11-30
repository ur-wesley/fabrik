import { For, Show, splitProps, type JSX } from 'solid-js';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { ContextMenuRoot, ContextMenuTrigger } from '../../components/ui/context-menu';
import { IconButton } from '../../components/ui/icon-button';
import { cn } from '../../lib/utils';
import {
  portsForKind,
  type FlowNode,
  type FlowNodePosition,
  type WorkflowStepStatus,
} from '../../types/flow';
import { FlowNodeContextMenu } from './flow-node-context-menu';

export interface FlowCardProps {
  readonly node: FlowNode;
  readonly icon?: string;
  readonly fallbackDescription?: string;
  readonly durationMs?: number;
  readonly connectedEdgeCount?: number;
  readonly selected?: boolean;
  readonly status?: WorkflowStepStatus;
  readonly wiringFrom?: boolean;
  readonly zoom?: number;
  readonly tokenLabel?: string;
  readonly onSelect?: (id: string) => void;
  readonly onInspect?: (id: string) => void;
  readonly onDuplicate?: (id: string) => void;
  readonly onDisconnect?: (id: string) => void;
  readonly onCopyId?: (id: string) => void;
  readonly onMove?: (id: string, pos: FlowNodePosition) => void;
  readonly onDelete?: (id: string) => void;
  readonly onStartWire?: (nodeId: string, port: string, clientX: number, clientY: number) => void;
  readonly onBeginClickWire?: (nodeId: string, port: string) => void;
  readonly onCompleteWire?: (nodeId: string, port: string) => void;
}

const CARD_GRID = 16;

function snap(val: number): number {
  return Math.max(16, Math.round(val / CARD_GRID) * CARD_GRID);
}

const statusRing: Record<WorkflowStepStatus, string> = {
  pending: '',
  running: 'animate-pulse border-accent ring-1 ring-accent/50',
  passed: 'border-success',
  failed: 'border-danger',
  waiting_human: 'border-warning ring-2 ring-warning/40',
  skipped: 'opacity-60',
};

const statusBadgeColor: Record<WorkflowStepStatus, string> = {
  pending: 'text-muted',
  running: 'text-accent-text',
  passed: 'text-success',
  failed: 'text-danger',
  waiting_human: 'text-warning',
  skipped: 'text-muted',
};

function portDotClass(port: string): string {
  if (port === 'fail' || port === 'false') return 'border-danger/70 hover:border-danger';
  if (port === 'pass' || port === 'approve' || port === 'true') {
    return 'border-success/70 hover:border-success';
  }
  return 'border-line hover:border-accent';
}

function summarizeNodeConfig(node: FlowNode): string {
  const cfg = node.config;
  if (!cfg) return '';
  if (node.kind === 'control.quality_gate') {
    if (cfg.mode === 'git_hygiene') return 'Git diff & secret hygiene scan';
    if (cfg.auto_detect === true) {
      const profile = typeof cfg.profile === 'string' && cfg.profile ? cfg.profile : 'full';
      return `Auto-detect repo CI (${profile})`;
    }
    if (Array.isArray(cfg.commands) && cfg.commands.length > 0) {
      return `${cfg.commands.length} gate command(s)`;
    }
  }
  if (node.kind === 'fabrik.git_worktree') {
    const op = typeof cfg.op === 'string' ? cfg.op : 'create';
    return op === 'cleanup' ? 'Remove temporary worktree' : 'Isolate HEAD in worktree';
  }
  if (node.kind === 'connector.notify' && typeof cfg.title === 'string' && cfg.title) {
    return cfg.title;
  }
  if (node.kind === 'connector.app_cli' && typeof cfg.command === 'string' && cfg.command) {
    return cfg.command;
  }
  return '';
}

export function FlowCard(props: FlowCardProps): JSX.Element {
  const [local] = splitProps(props, [
    'node',
    'icon',
    'fallbackDescription',
    'durationMs',
    'connectedEdgeCount',
    'selected',
    'status',
    'wiringFrom',
    'zoom',
    'tokenLabel',
    'onSelect',
    'onInspect',
    'onDuplicate',
    'onDisconnect',
    'onCopyId',
    'onMove',
    'onDelete',
    'onStartWire',
    'onBeginClickWire',
    'onCompleteWire',
  ]);
  const ports = () => portsForKind(local.node.kind);
  const summaryText = (): string => {
    const explicit = local.node.description?.trim();
    if (explicit) return explicit;
    const cfgSummary = summarizeNodeConfig(local.node);
    if (cfgSummary) return cfgSummary;
    return local.fallbackDescription?.trim() ?? '';
  };

  function handlePointerDown(e: PointerEvent): void {
    if (e.button !== 0) {
      return;
    }
    const target = e.target instanceof HTMLElement ? e.target : null;
    if (target?.closest('[data-port-handle]') || target?.closest('[data-node-action]')) {
      return;
    }
    e.stopPropagation();
    local.onSelect?.(local.node.id);
    if (!local.onMove) {
      return;
    }
    const startX = e.clientX;
    const startY = e.clientY;
    const origX = local.node.position.x;
    const origY = local.node.position.y;
    let moved = false;

    const onPointerMove = (ev: PointerEvent): void => {
      const scale = local.zoom || 1;
      const dx = (ev.clientX - startX) / scale;
      const dy = (ev.clientY - startY) / scale;
      if (!moved && Math.abs(ev.clientX - startX) + Math.abs(ev.clientY - startY) < 4) {
        return;
      }
      moved = true;
      local.onMove?.(local.node.id, { x: snap(origX + dx), y: snap(origY + dy) });
    };

    const onPointerUp = (): void => {
      window.removeEventListener('pointermove', onPointerMove);
      window.removeEventListener('pointerup', onPointerUp);
    };

    window.addEventListener('pointermove', onPointerMove);
    window.addEventListener('pointerup', onPointerUp);
  }

  return (
    <ContextMenuRoot>
      <ContextMenuTrigger
        as="div"
        role="button"
        tabIndex={0}
        data-node-id={local.node.id}
        aria-label={local.node.title || local.node.id}
        class={cn(
          'group absolute w-56 cursor-grab select-none rounded-card border border-card-line bg-card p-3 text-left shadow-xs transition-shadow active:cursor-grabbing',
          local.selected ? 'ring-2 ring-accent' : undefined,
          local.status ? statusRing[local.status] : undefined,
        )}
        style={{ left: `${local.node.position.x}px`, top: `${local.node.position.y}px` }}
        onPointerDown={handlePointerDown}
        onClick={(e: MouseEvent) => e.stopPropagation()}
        onContextMenu={() => local.onSelect?.(local.node.id)}
        onPointerUp={() => {
          if (local.wiringFrom && ports().inputs.length > 0) {
            local.onCompleteWire?.(local.node.id, 'in');
          }
        }}
        onKeyDown={(e: KeyboardEvent) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            local.onSelect?.(local.node.id);
          }
        }}
      >
        <Show when={ports().inputs.length > 0}>
          <FastTip label="Input port (in)" triggerClass="absolute -left-2 top-8">
            {/* guard-allow raw-button: port drag handle, not an action button */}
            <button
              type="button"
              data-port-handle="in"
              aria-label="Input port (in)"
              class={cn(
                'size-4 rounded-pill border border-line bg-panel transition-transform hover:scale-125 hover:border-accent',
                local.wiringFrom ? 'border-accent bg-accent/20 ring-2 ring-accent/40' : undefined,
              )}
              onPointerUp={(e) => {
                e.stopPropagation();
                local.onCompleteWire?.(local.node.id, 'in');
              }}
            />
          </FastTip>
        </Show>

        <div class="flex items-start justify-between gap-2">
          <div class="min-w-0 flex-1">
            <div class="flex items-center gap-1 text-meta font-medium">
              <Show when={local.icon}>
                {(ic) => <span class={cn(ic(), 'size-3.5 shrink-0')} aria-hidden="true" />}
              </Show>
              <span class="truncate">{local.node.kind}</span>
            </div>
            <TruncateTooltip
              title={local.node.title || local.node.id}
              triggerClass="block truncate text-body-strong text-fg"
            >
              {local.node.title}
            </TruncateTooltip>
          </div>
          <Show when={local.onDelete && local.selected}>
            <FastTip label="Delete node">
              <IconButton
                data-node-action="delete"
                label="Delete node"
                tooltip={false}
                icon="i-mdi-close size-3"
                size="sm"
                variant="ghost"
                class="rounded-control text-muted hover:bg-danger-bg hover:text-danger"
                onClick={(e) => {
                  e.stopPropagation();
                  local.onDelete?.(local.node.id);
                }}
              />
            </FastTip>
          </Show>
        </div>

        <Show when={summaryText()}>
          {(desc) => (
            <TruncateTooltip
              title={desc()}
              triggerClass="mt-1 block line-clamp-2 text-meta leading-snug"
            >
              {desc()}
            </TruncateTooltip>
          )}
        </Show>

        <Show when={local.status}>
          {(st) => (
            <div
              class={cn(
                'mt-1.5 flex items-center justify-between gap-1 text-label',
                statusBadgeColor[st()],
              )}
            >
              <span>{st().replace('_', ' ')}</span>
              <Show when={local.durationMs}>
                {(dur) => (
                  <Show when={dur() > 0}>
                    <span class="tnum font-mono text-muted lowercase">
                      {dur() >= 1000 ? `${(dur() / 1000).toFixed(1)}s` : `${dur()}ms`}
                    </span>
                  </Show>
                )}
              </Show>
            </div>
          )}
        </Show>

        <Show when={local.node.skills && local.node.skills.length > 0}>
          <div class="mt-2 flex flex-wrap gap-1">
            <For each={local.node.skills ?? []}>
              {(skill) => (
                <span class="rounded-pill border border-line bg-panel px-1.5 text-meta">
                  [{skill}]
                </span>
              )}
            </For>
          </div>
        </Show>

        <Show when={local.tokenLabel}>
          <div class="mt-1 text-meta tabular-nums tnum">{local.tokenLabel}</div>
        </Show>

        <div class="pointer-events-none absolute -right-2 top-5 flex flex-col gap-2">
          <For each={ports().outputs}>
            {(port) => (
              <div class="relative flex items-center">
                <Show when={ports().outputs.length > 1}>
                  <span class="mr-1.5 rounded-control bg-panel/90 px-1 text-meta">{port}</span>
                </Show>
                <FastTip
                  label={`Drag from ${port} port to connect`}
                  triggerClass="pointer-events-auto shrink-0"
                >
                  {/* guard-allow raw-button: port drag handle, not an action button */}
                  <button
                    type="button"
                    data-port-handle={port}
                    aria-label={`Drag from ${port} port to connect`}
                    class={cn(
                      'pointer-events-auto size-4 cursor-crosshair rounded-pill border bg-panel transition-transform hover:scale-125',
                      portDotClass(port),
                    )}
                    onPointerDown={(e) => {
                      e.stopPropagation();
                      local.onStartWire?.(local.node.id, port, e.clientX, e.clientY);
                    }}
                  />
                </FastTip>
              </div>
            )}
          </For>
        </div>
      </ContextMenuTrigger>
      <FlowNodeContextMenu
        nodeId={local.node.id}
        outputs={ports().outputs}
        connectedEdgeCount={local.connectedEdgeCount ?? 0}
        onInspect={local.onInspect}
        onDuplicate={local.onDuplicate}
        onBeginClickWire={local.onBeginClickWire}
        onDisconnect={local.onDisconnect}
        onCopyId={local.onCopyId}
        onDelete={local.onDelete}
      />
    </ContextMenuRoot>
  );
}
