import { For, Show, splitProps, type JSX } from 'solid-js';
import { useAppContext } from '../../context/app-context';
import { cn } from '../../lib/utils';
import { IconButton } from '../ui/icon-button';
import { FastTip, TruncateTip } from '../ui/action-tooltip';
import { CollapsibleContent, CollapsibleRoot, CollapsibleTrigger } from '../ui/collapsible';
import { RowButton } from '../ui/row-button';
import type { StreamWorkStep } from './stream-coalescer';
import { isRunningStatus } from './stream-coalescer';

export interface InlineReadSearchProps {
  readonly step: StreamWorkStep;
  readonly streaming?: boolean;
  readonly containInParentScroll?: boolean;
}

function locationLabel(path: string, start?: number, end?: number): string {
  if (start !== undefined && start > 0) {
    if (end !== undefined && end > start) {
      return `${path}:${start}-${end}`;
    }
    return `${path}:${start}`;
  }
  return path;
}

export function InlineReadSearchStepView(props: InlineReadSearchProps): JSX.Element {
  const [local] = splitProps(props, ['step', 'streaming', 'containInParentScroll']);
  const [, actions] = useAppContext();
  const locations = (): readonly NonNullable<StreamWorkStep['locations']>[number][] =>
    local.step.locations ?? [];
  const isRunning = (): boolean => isRunningStatus(local.step.status);
  const output = (): string => local.step.outputBody.trim() || local.step.body.trim();
  const openLocation = (path: string): void => {
    if (path.trim() !== '') {
      void actions.openEntity({ kind: 'file', id: path.trim() });
    }
  };
  return (
    <div class={cn('min-w-0 py-0.5')}>
      <CollapsibleRoot defaultOpen={isRunning()}>
        <div
          class={cn(
            'flex w-full min-w-0 items-center gap-1.5 rounded-control px-1 py-0.5 text-left text-meta',
          )}
        >
          <FastTip label="Expand preview" triggerClass="block min-w-0 flex-1">
            <CollapsibleTrigger
              class={cn(
                'group flex w-full min-w-0 flex-1 items-center gap-1.5 rounded-control text-left outline-none transition-colors hover:bg-panel/60 focus-visible:ring-2 focus-visible:ring-accent',
              )}
            >
              <Show
                when={!isRunning()}
                fallback={
                  <span
                    class={cn('size-3.5 shrink-0 i-mdi-dots-horizontal text-accent')}
                    aria-hidden="true"
                  />
                }
              >
                <span
                  class={cn('i-mdi-file-eye-outline size-3.5 shrink-0 text-muted')}
                  aria-hidden="true"
                />
              </Show>
              <span class={cn('min-w-0 flex-1 truncate text-body text-fg')}>
                <TruncateTip title={local.step.label} triggerClass="block truncate">
                  <span class={cn('block truncate')}>{local.step.label}</span>
                </TruncateTip>
              </span>
              <span
                class={cn(
                  'i-mdi-chevron-down size-3.5 shrink-0 text-muted/60 transition-transform group-data-[expanded]:rotate-180',
                )}
                aria-hidden="true"
              />
            </CollapsibleTrigger>
          </FastTip>
          <Show when={locations().length > 0}>
            <div class={cn('flex min-w-0 flex-1 items-center gap-1 overflow-hidden')}>
              <For each={locations().slice(0, 3)}>
                {(loc) => (
                  <RowButton
                    onClick={() => openLocation(loc.path)}
                    class={cn(
                      'w-auto min-w-0 max-w-40 shrink cursor-pointer rounded-control border border-line bg-panel px-1.5 py-0.5 font-mono text-code text-accent-text transition-colors hover:bg-panel/70',
                    )}
                  >
                    <TruncateTip
                      title={locationLabel(loc.path, loc.start_line, loc.end_line)}
                      triggerClass="block max-w-40 truncate"
                    >
                      <span class={cn('block max-w-40 truncate')}>
                        {locationLabel(loc.path, loc.start_line, loc.end_line)}
                      </span>
                    </TruncateTip>
                  </RowButton>
                )}
              </For>
            </div>
          </Show>
          <Show when={locations().length > 3}>
            <span class={cn('shrink-0 text-code text-muted')}>+{locations().length - 3}</span>
          </Show>
          <Show when={local.step.duration !== undefined}>
            <span class={cn('shrink-0 tabular-nums text-code text-muted/80')}>
              {local.step.duration}
            </span>
          </Show>
          <Show when={locations().length > 0}>
            <IconButton
              label="Open first result"
              icon="i-mdi-open-in-new"
              size="sm"
              class="shrink-0"
              onClick={() => openLocation(locations()[0]?.path ?? '')}
            />
          </Show>
        </div>
        <Show when={output() !== ''}>
          <CollapsibleContent class={cn('stream-collapsible-content pl-5 pt-1')}>
            <pre
              class={cn(
                'min-w-0 max-w-full whitespace-pre-wrap break-words rounded-control border border-line bg-panel p-2 font-mono text-code leading-relaxed text-fg',
                local.containInParentScroll !== true && 'max-h-60 overflow-auto',
              )}
            >
              {output()}
            </pre>
          </CollapsibleContent>
        </Show>
      </CollapsibleRoot>
    </div>
  );
}
