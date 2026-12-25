import { Show, splitProps, type JSX } from 'solid-js';
import { Button } from '../../../components/ui/button';
import {
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuRoot,
  ContextMenuSeparator,
  ContextMenuTrigger,
} from '../../../components/ui/context-menu';
import { cn } from '../../../lib/utils';
import type { IdeaNodeModel } from './scene';

export interface IdeaNodeCallbacks {
  readonly onPointerDown: (id: string, event: PointerEvent) => void;
  readonly onPointerMove: (event: PointerEvent) => void;
  readonly onPointerUp: (event: PointerEvent) => void;
  readonly onPointerCancel: () => void;
  readonly onKeyDown: (id: string, event: KeyboardEvent) => void;
  readonly onFocus: (id: string) => void;
  readonly onBlur: (id: string) => void;
  readonly onHover: (id: string | null) => void;
  readonly onConnectStart: (id: string, event: PointerEvent) => void;
  readonly onConnectMove: (event: PointerEvent) => void;
  readonly onConnectEnd: (event: PointerEvent) => void;
  readonly onConnectCancel: () => void;
  readonly onConnectClick: (id: string) => void;
  readonly onConnectPick: (id: string) => void;
  readonly onOpenSheet: (id: string) => void;
  readonly onTogglePrivate: (id: string) => void;
  readonly onDelete: (id: string) => void;
}

export interface IdeaNodeProps {
  readonly node: IdeaNodeModel;
  readonly selected: boolean;
  readonly dimmed: boolean;
  readonly connectSource: boolean;
  readonly showHandle: boolean;
  readonly callbacks: IdeaNodeCallbacks;
}

function nodeAriaLabel(node: IdeaNodeModel): string {
  const title = node.title === '' ? 'Untitled idea' : node.title;
  if (node.idea.private) {
    return `${title}, private`;
  }
  return title;
}

function privateLabel(isPrivate: boolean): string {
  return isPrivate ? 'Make public' : 'Make private';
}

function privateIcon(isPrivate: boolean): string {
  return isPrivate ? 'i-mdi-lock-open-outline' : 'i-mdi-lock-outline';
}

/** One map node: title, tags, lock, connect handle and context menu. */
export function IdeaNode(props: IdeaNodeProps): JSX.Element {
  const [local] = splitProps(props, [
    'node',
    'selected',
    'dimmed',
    'connectSource',
    'showHandle',
    'callbacks',
  ]);
  const idea = (): IdeaNodeModel['idea'] => local.node.idea;
  const title = (): string => local.node.title || 'Untitled idea';

  return (
    <ContextMenuRoot>
      <ContextMenuTrigger
        as="div"
        data-idea-id={idea().id}
        data-selected={local.selected ? 'true' : 'false'}
        data-dimmed={local.dimmed ? 'true' : 'false'}
        data-dormant={local.node.dormant ? 'true' : 'false'}
        data-private={idea().private ? 'true' : 'false'}
        role="button"
        tabIndex={0}
        aria-label={nodeAriaLabel(local.node)}
        aria-pressed={local.selected}
        class={cn(
          'group absolute left-0 top-0 z-10 flex select-none flex-col gap-1 rounded-card border p-2.5 text-left transition-fast',
          local.dimmed
            ? 'border-line-subtle bg-card hover:border-fg/20'
            : 'border-card-line bg-card hover:border-fg/20',
          local.selected && 'z-20 border-accent ring-1 ring-accent',
          local.connectSource && 'border-dashed border-accent',
        )}
        style={{
          transform: `translate3d(${String(local.node.x)}px, ${String(local.node.y)}px, 0)`,
          width: `${String(local.node.width)}px`,
          height: `${String(local.node.height)}px`,
        }}
        onPointerDown={(event: PointerEvent) => local.callbacks.onPointerDown(idea().id, event)}
        onPointerMove={(event: PointerEvent) => local.callbacks.onPointerMove(event)}
        onPointerUp={(event: PointerEvent) => local.callbacks.onPointerUp(event)}
        onPointerCancel={() => local.callbacks.onPointerCancel()}
        onKeyDown={(event: KeyboardEvent) => local.callbacks.onKeyDown(idea().id, event)}
        onFocus={() => local.callbacks.onFocus(idea().id)}
        onBlur={() => local.callbacks.onBlur(idea().id)}
        onPointerEnter={() => local.callbacks.onHover(idea().id)}
        onPointerLeave={() => local.callbacks.onHover(null)}
      >
        <div class="flex items-start gap-1.5">
          <span
            class={cn(
              'line-clamp-2 min-w-0 flex-1 text-body-strong leading-snug break-words',
              local.dimmed || local.node.dormant ? 'text-muted' : 'text-fg',
            )}
          >
            {title()}
          </span>
          <Show when={idea().private}>
            <span
              class="i-mdi-lock-outline mt-0.5 size-3.5 shrink-0 text-muted"
              role="img"
              aria-label="Private"
            />
          </Show>
        </div>
        <Show when={local.node.tag !== ''}>
          <span class="truncate text-meta text-muted">{local.node.tag}</span>
        </Show>
        <Show when={local.showHandle}>
          <Button
            size="icon"
            variant="secondary"
            data-no-drag="true"
            data-connect-handle={idea().id}
            aria-label="Connect to another idea"
            class="absolute -right-3 top-1/2 -mt-3.5 z-20 size-7 rounded-pill border border-line bg-card p-0 text-muted hover:text-accent-text"
            onPointerDown={(event: PointerEvent) =>
              local.callbacks.onConnectStart(idea().id, event)
            }
            onPointerMove={(event: PointerEvent) => local.callbacks.onConnectMove(event)}
            onPointerUp={(event: PointerEvent) => local.callbacks.onConnectEnd(event)}
            onPointerCancel={() => local.callbacks.onConnectCancel()}
            onClick={(event: MouseEvent) => {
              event.stopPropagation();
              local.callbacks.onConnectClick(idea().id);
            }}
          >
            <span class="i-mdi-link-variant size-3.5" aria-hidden="true" />
          </Button>
        </Show>
      </ContextMenuTrigger>
      <ContextMenuContent class="min-w-44">
        <ContextMenuItem
          iconClass="i-mdi-note-text-outline"
          onSelect={() => local.callbacks.onOpenSheet(idea().id)}
        >
          Open sheet
        </ContextMenuItem>
        <ContextMenuItem
          iconClass="i-mdi-link-variant-plus"
          onSelect={() => local.callbacks.onConnectPick(idea().id)}
        >
          Connect to…
        </ContextMenuItem>
        <ContextMenuItem
          iconClass={privateIcon(idea().private)}
          onSelect={() => local.callbacks.onTogglePrivate(idea().id)}
        >
          {privateLabel(idea().private)}
        </ContextMenuItem>
        <ContextMenuSeparator />
        <ContextMenuItem
          variant="destructive"
          iconClass="i-mdi-delete-outline"
          onSelect={() => local.callbacks.onDelete(idea().id)}
        >
          Delete
        </ContextMenuItem>
      </ContextMenuContent>
    </ContextMenuRoot>
  );
}
