import { PopoverContent, PopoverRoot, PopoverTrigger } from '../ui/popover';
import { localOnly } from '../../lib/local-only';
import { Button } from '../ui/button';
import { createEffect, createSignal, onCleanup, Show, type JSX } from 'solid-js';
import { TruncateTooltip } from '../ui/action-tooltip';
import { useAppContext } from '../../context/app-context';
import { loadEntityPreview } from '../../lib/entity-cache';
import type { EntityPreview } from '../../lib/entity-cache';
import type { AppEntityRef } from '../../lib/entity-links';
import { entityKindLabel } from '../../lib/entity-links';
import { repoFileDragAttrs } from '../../lib/launcher';
import { cn } from '../../lib/utils';
import { EntityPreviewBody } from './entity-preview-body';

export interface EntityChipProps {
  readonly entity: AppEntityRef;
  readonly label?: string;
  readonly class?: string;
}

export function EntityChip(props: EntityChipProps): JSX.Element {
  const [state, actions] = useAppContext();
  const [open, setOpen] = createSignal(false);
  const [preview, setPreview] = createSignal<EntityPreview | null>(null);
  const [loading, setLoading] = createSignal(false);
  let hoverTimer: number | undefined;
  let loadedKey = '';

  const currentKey = (): string =>
    `${state.currentRepo ?? ''}\0${props.entity.kind}\0${props.entity.id}`;

  const clearTimer = (): void => {
    if (hoverTimer !== undefined) {
      window.clearTimeout(hoverTimer);
      hoverTimer = undefined;
    }
  };

  onCleanup(clearTimer);

  createEffect(() => {
    const key = currentKey();
    if (key !== loadedKey) {
      loadedKey = '';
      setPreview(null);
      setLoading(false);
    }
  });

  const ensurePreview = (): void => {
    const key = currentKey();
    if ((preview() !== null && loadedKey === key) || loading()) {
      return;
    }
    setLoading(true);
    void loadEntityPreview(props.entity, state.currentRepo)
      .then((next) => {
        if (currentKey() === key) {
          loadedKey = key;
          setPreview(next);
          setLoading(false);
        }
      })
      .catch(() => {
        if (currentKey() === key) {
          setPreview(null);
          setLoading(false);
        }
      });
  };

  const displayLabel = (): string => {
    const lbl = props.label;
    if (typeof lbl === 'string' && lbl.trim() !== '') {
      return lbl;
    }
    return props.entity.id;
  };

  return (
    <PopoverRoot open={open()} onOpenChange={setOpen} gutter={6} placement="top">
      <PopoverTrigger
        as={Button}
        variant="ghost"
        size="sm"
        aria-label={displayLabel()}
        {...(props.entity.kind === 'file'
          ? repoFileDragAttrs(
              state.currentRepo,
              props.entity.id,
              props.entity.id.trim().endsWith('/'),
            )
          : {})}
        class={cn(
          'inline-flex max-w-56 cursor-pointer select-none items-center gap-1 rounded-pill border border-card-line bg-card px-2 py-0.5 text-left text-body text-fg transition-colors hover:border-accent/50 hover:bg-accent/5 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent',
          props.class,
        )}
        onMouseEnter={() => {
          clearTimer();
          hoverTimer = window.setTimeout(() => {
            setOpen(true);
            ensurePreview();
          }, 280);
        }}
        onMouseLeave={() => {
          clearTimer();
          hoverTimer = window.setTimeout(() => setOpen(false), 180);
        }}
        onClick={(event) => {
          event.preventDefault();
          void actions.openEntity(props.entity);
        }}
        onKeyDown={(event: KeyboardEvent) => {
          if (event.key === 'Enter' || event.key === ' ') {
            event.preventDefault();
            void actions.openEntity(props.entity);
          }
        }}
      >
        <span class="shrink-0 text-muted capitalize">{entityKindLabel(props.entity.kind)}</span>
        <TruncateTooltip
          title={displayLabel()}
          triggerClass="min-w-0 truncate font-mono font-medium"
        >
          {displayLabel()}
        </TruncateTooltip>
      </PopoverTrigger>
      <PopoverContent
        class="w-auto max-w-[min(20rem,92vw)] p-2"
        onMouseEnter={() => {
          clearTimer();
          setOpen(true);
        }}
        onMouseLeave={() => {
          clearTimer();
          hoverTimer = window.setTimeout(() => setOpen(false), 120);
        }}
      >
        <Show when={open()}>
          <EntityPreviewBody
            entity={props.entity}
            preview={preview()}
            loading={loading()}
            onOpen={() => {
              void actions.openEntity(props.entity);
              setOpen(false);
            }}
            onRevealInExplorer={localOnly(() => {
              if (props.entity.kind === 'file') {
                void actions.revealFileInExplorer(props.entity.id);
              }
              setOpen(false);
            })}
            onOpenInEditor={localOnly(() => {
              if (props.entity.kind === 'file') {
                void actions.openFileInExternalEditor(props.entity.id);
              }
              setOpen(false);
            })}
          />
        </Show>
      </PopoverContent>
    </PopoverRoot>
  );
}
