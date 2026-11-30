import { EmptyState } from '../../components/ui/empty-state';
import { type JSX, For, Show } from 'solid-js';
import { toast } from 'solid-sonner';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { IconButton } from '../../components/ui/icon-button';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { SectionLabel } from '../../components/ui/section-label';
import type { CompactNode, EdgeTuple, SmartGroup } from '../../types/graph';
import { CompactNodeTable } from './compact-node-table';
import { compactSubtitle, edgeDst, edgeKind, edgeSrc } from './lookup-columns';
import { SmartSymbolTable } from './smart-symbol-table';

export const RESULT_GRID = 'grid-cols-[minmax(0,1.2fr)_minmax(0,1.5fr)_64px_40px]';
export const LOOKUP_PANEL_BLOCK = 'py-2.5 space-y-1.5';
export const LOOKUP_PANEL_TITLE = 'text-label';
export const LOOKUP_SECTION_LABEL = 'px-2 text-label';

const headerGrid = `grid h-7 sticky top-0 z-10 ${RESULT_GRID} items-center gap-2 bg-base px-2 text-label`;

export function sigPreview(sig: string | undefined): string {
  if (sig === undefined || sig === '') {
    return '';
  }
  return sig.length > 200 ? sig.slice(0, 200) : sig;
}

export function copyAndFocus(id: string, onSelect?: (nodeId: string) => void): void {
  if (onSelect !== undefined) {
    onSelect(id);
  }
  void navigator.clipboard
    .writeText(id)
    .then(() => {
      toast.success('Symbol copied');
    })
    .catch(() => {
      toast.error('Copy failed');
    });
}

export interface LookupNodeCardDescriptor {
  readonly id: string;
  readonly kind: string;
  readonly path: string;
  readonly line: number;
  readonly sig?: string;
  readonly why?: string;
  readonly pr?: number;
  readonly amb?: number;
  readonly community?: number;
  readonly god?: boolean;
  readonly onSelect?: (id: string) => void;
}

export function renderNodeCard(node: LookupNodeCardDescriptor): JSX.Element {
  const clickable = node.onSelect !== undefined;
  const handleClick = (): void => {
    node.onSelect?.(node.id);
  };
  return (
    <Button
      variant="ghost"
      onClick={handleClick}
      disabled={!clickable}
      class="h-row w-full grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto] justify-start gap-2 border-b border-line px-2 text-left"
    >
      <span class="flex min-w-0 items-center gap-1.5">
        <TruncateTooltip
          title={node.id}
          triggerClass="min-w-0 flex-1 truncate text-code text-card-fg"
        >
          {node.id}
        </TruncateTooltip>
        <Show when={(node.pr ?? 0) > 0}>
          <span class="shrink-0 text-code tabular-nums text-muted">
            {(node.pr ?? 0).toFixed(2)}
          </span>
        </Show>
        <Show when={(node.why ?? '') !== ''}>
          <Badge variant="neutral" class="shrink-0">
            {node.why ?? ''}
          </Badge>
        </Show>
        <Show when={(node.amb ?? 0) === 1}>
          <Badge variant="warning" class="shrink-0">
            amb
          </Badge>
        </Show>
        <Show when={node.god === true}>
          <Badge variant="danger" class="shrink-0">
            god
          </Badge>
        </Show>
      </span>
      <TruncateTooltip
        title={node.path !== '' ? `${node.path}:${node.line}` : node.id}
        triggerClass="min-w-0 truncate text-code text-muted"
      >
        {node.path !== '' ? `${node.path}:${node.line}` : node.id}
      </TruncateTooltip>
      <Badge variant="info" class="shrink-0 justify-self-end">
        {node.kind}
      </Badge>
    </Button>
  );
}

export function NodeCard(props: {
  readonly node: CompactNode;
  readonly onSelect?: (id: string) => void;
  readonly god?: boolean;
}): JSX.Element {
  return (
    <Button
      variant="ghost"
      onClick={() => props.onSelect?.(props.node.id)}
      disabled={props.onSelect === undefined}
      class="h-row w-full grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto] justify-start gap-2 border-b border-line px-2 text-left"
    >
      <span class="flex min-w-0 items-center gap-1.5">
        <TruncateTooltip
          title={props.node.id}
          triggerClass="min-w-0 flex-1 truncate text-code text-card-fg"
        >
          {props.node.id}
        </TruncateTooltip>
        <Show when={props.god === true}>
          <Badge variant="danger" class="shrink-0">
            god
          </Badge>
        </Show>
      </span>
      <TruncateTooltip
        title={compactSubtitle(props.node)}
        triggerClass="min-w-0 truncate text-code text-muted"
      >
        {compactSubtitle(props.node)}
      </TruncateTooltip>
      <Badge variant="info" class="shrink-0 justify-self-end">
        {props.node.kind}
      </Badge>
    </Button>
  );
}

function edgeRow(edge: EdgeTuple, peer: string, onSelect?: (id: string) => void): JSX.Element {
  const jump = (): void => {
    if (peer !== '' && onSelect !== undefined) {
      onSelect(peer);
    }
  };
  return (
    <Button
      variant="ghost"
      size="sm"
      onClick={jump}
      disabled={peer === '' || onSelect === undefined}
      class="h-row w-full justify-between gap-2 border-b border-line px-2 text-left text-body"
    >
      <TruncateTooltip
        title={peer || '(unresolved)'}
        triggerClass="min-w-0 flex-1 truncate text-code text-card-fg"
      >
        {peer || '(unresolved)'}
      </TruncateTooltip>
      <Badge variant="neutral" class="shrink-0">
        {edgeKind(edge)}
      </Badge>
    </Button>
  );
}

function formatNodeFileRef(path: string, line: number): string {
  if (path === '') {
    return '';
  }
  return line > 0 ? `${path}:${line}` : path;
}

/** Selected-node inspector with outgoing and incoming edges — flat block. */
export function NodeInspector(props: {
  readonly node: CompactNode | null;
  readonly outgoing: readonly EdgeTuple[];
  readonly incoming: readonly EdgeTuple[];
  readonly onSelect?: (id: string) => void;
  readonly onOpenFile?: (fileRef: string) => void;
  readonly onRevealInExplorer?: (fileRef: string) => void;
  readonly onOpenInEditor?: (fileRef: string) => void;
}): JSX.Element {
  return (
    <div class={LOOKUP_PANEL_BLOCK}>
      <Show
        when={props.node}
        fallback={
          <EmptyState
            variant="compact"
            class="px-2 py-8 text-center "
            title="Select a symbol node to inspect its context and connections."
          />
        }
      >
        {(node) => {
          const fileRef = (): string => formatNodeFileRef(node().path, node().line);
          return (
            <>
              <div class="space-y-1 px-2">
                <Badge variant="purple">{node().kind}</Badge>
                <h4 class="break-all text-code text-card-fg">{node().id}</h4>
                <div class="flex items-center gap-1">
                  <Show
                    when={fileRef() !== '' && props.onOpenFile !== undefined}
                    fallback={
                      <p class="min-w-0 flex-1 break-all text-code text-muted">
                        {compactSubtitle(node())}
                      </p>
                    }
                  >
                    <FastTip label="Open read-only view" triggerClass="min-w-0 flex-1">
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => props.onOpenFile?.(fileRef())}
                        class="h-auto min-w-0 w-full justify-start whitespace-normal break-all px-0 text-left text-code text-accent-text hover:underline"
                      >
                        {compactSubtitle(node())}
                      </Button>
                    </FastTip>
                  </Show>
                  <Show when={fileRef() !== '' && props.onRevealInExplorer !== undefined}>
                    <IconButton
                      icon="i-mdi-folder-open-outline"
                      label={`Reveal ${node().path} in Explorer`}
                      size="sm"
                      variant="ghost"
                      onClick={() => props.onRevealInExplorer?.(fileRef())}
                    />
                  </Show>
                  <Show when={fileRef() !== '' && props.onOpenInEditor !== undefined}>
                    <IconButton
                      icon="i-mdi-open-in-new"
                      label={`Open ${node().path} in Code Editor`}
                      size="sm"
                      variant="ghost"
                      onClick={() => props.onOpenInEditor?.(fileRef())}
                    />
                  </Show>
                </div>
                <Show when={(node().sig ?? '') !== ''}>
                  <p class="break-all text-code text-muted">{sigPreview(node().sig)}</p>
                </Show>
              </div>

              <div class="space-y-1 pt-1">
                <SectionLabel as="h5" class="px-2 font-medium text-card-fg">
                  Outgoing Edges ({props.outgoing.length})
                </SectionLabel>
                <div class="divide-y divide-line border-t border-line">
                  <For each={props.outgoing}>
                    {(edge) => edgeRow(edge, edgeDst(edge), props.onSelect)}
                  </For>
                  <Show when={props.outgoing.length === 0}>
                    <EmptyState variant="compact" class="px-2 py-1" title="no outgoing edges" />
                  </Show>
                </div>
              </div>

              <div class="space-y-1 pt-1">
                <SectionLabel as="h5" class="px-2 font-medium text-card-fg">
                  Incoming Edges ({props.incoming.length})
                </SectionLabel>
                <div class="divide-y divide-line border-t border-line">
                  <For each={props.incoming}>
                    {(edge) => edgeRow(edge, edgeSrc(edge), props.onSelect)}
                  </For>
                  <Show when={props.incoming.length === 0}>
                    <EmptyState variant="compact" class="px-2 py-1" title="no incoming edges" />
                  </Show>
                </div>
              </div>
            </>
          );
        }}
      </Show>
    </div>
  );
}

/** Smart answer: grouped by process then community — flat divider rows + sticky grid header. */
export function SmartGroupsPanel(props: {
  readonly groups: readonly SmartGroup[];
  readonly staleWarn: boolean | undefined;
  readonly selectedId: string | null;
  readonly onSelect: (id: string) => void;
}): JSX.Element {
  return (
    <Show when={props.groups.length > 0}>
      <div>
        <Show when={props.staleWarn === true}>
          <div class="px-2 py-1">
            <Badge variant="warning">stale index — rebuild for fresh results</Badge>
          </div>
        </Show>
        <div class={headerGrid} aria-hidden="true">
          <span>symbol</span>
          <span>path</span>
          <span>kind</span>
          <span class="text-right tabular-nums">lines</span>
        </div>
        <For each={props.groups}>
          {(group) => (
            <div>
              <div class="flex h-7 items-center gap-1.5 border-b border-line px-2">
                <Show when={group.process} fallback={<Badge variant="neutral">no process</Badge>}>
                  {(process) => (
                    <>
                      <Badge variant="purple">
                        {process().kind !== '' ? process().kind : 'process'}
                      </Badge>
                      <span class="truncate text-body-strong text-card-fg">
                        {process().label !== '' ? process().label : process().id}
                      </span>
                    </>
                  )}
                </Show>
                <Badge variant="info" class="ml-auto shrink-0">
                  {group.community.label} · {group.nodes.length}
                </Badge>
              </div>
              <SmartSymbolTable
                nodes={group.nodes.toSorted((a, b) => b.pr - a.pr)}
                selectedId={props.selectedId}
                onSelect={(id) => props.onSelect(id)}
              />
            </div>
          )}
        </For>
      </div>
    </Show>
  );
}

/** Node cards row used by several panels — flat divider rows. */
export function CompactList(props: {
  readonly nodes: readonly CompactNode[];
  readonly selectedId?: string | null;
  readonly onSelect?: (id: string) => void;
}): JSX.Element {
  return (
    <div class="border-t border-line">
      <Show
        when={props.onSelect !== undefined}
        fallback={
          <>
            <For each={props.nodes}>{(n) => <NodeCard node={n} />}</For>
            <Show when={props.nodes.length === 0}>
              <EmptyState variant="compact" class="px-2 py-1" title="none" />
            </Show>
          </>
        }
      >
        <CompactNodeTable
          nodes={props.nodes}
          selectedId={props.selectedId ?? null}
          onSelect={(id) => props.onSelect?.(id)}
        />
        <Show when={props.nodes.length === 0}>
          <EmptyState variant="compact" class="px-2 py-1" title="none" />
        </Show>
      </Show>
    </div>
  );
}
