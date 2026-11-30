import { Popover } from '@kobalte/core/popover';
import { createSignal, For, Show, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { Checkbox } from '../../components/ui/checkbox';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import {
  PopoverContent,
  PopoverFooter,
  PopoverHeader,
  PopoverBody,
} from '../../components/ui/popover';
import { cn } from '../../lib/utils';
import type { DoneCandidate } from './done-candidates';

export interface DoneCleanupPopoverProps {
  readonly candidates: readonly DoneCandidate[];
  readonly triggerClass: string;
  readonly popoverClass: string;
  readonly onArchiveBatch: (ids: readonly string[]) => void;
  readonly onDismiss: (ids: readonly string[]) => void;
  readonly onFocusThought?: (id: string) => void;
}

export function DoneCleanupPopover(props: DoneCleanupPopoverProps): JSX.Element {
  const [open, setOpen] = createSignal(false);
  const [excludedIds, setExcludedIds] = createSignal<ReadonlySet<string>>(new Set<string>());

  const selectedIds = (): readonly string[] => {
    const excluded = excludedIds();
    return props.candidates.filter((c) => !excluded.has(c.thoughtId)).map((c) => c.thoughtId);
  };

  const toggleCandidate = (id: string): void => {
    setExcludedIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) {
        next.delete(id);
      } else {
        next.add(id);
      }
      return next;
    });
  };

  const handleArchiveSelected = (): void => {
    const ids = selectedIds();
    if (ids.length === 0) return;
    props.onArchiveBatch(ids);
    setOpen(false);
  };

  const handleDismissAll = (): void => {
    const ids = props.candidates.map((c) => c.thoughtId);
    if (ids.length === 0) return;
    props.onDismiss(ids);
    setOpen(false);
  };

  return (
    <Show when={props.candidates.length > 0}>
      <FastTip label="Completed nodes ready to close & archive">
        <Popover open={open()} onOpenChange={setOpen}>
          <Popover.Trigger class={props.triggerClass} aria-label="Completed nodes cleanup">
            <span class="i-mdi-check-decagram-outline size-4 text-success" aria-hidden="true" />
            <span class="text-fg">{props.candidates.length} look done</span>
          </Popover.Trigger>
          <PopoverContent class={cn(props.popoverClass, 'w-96 max-w-[min(25rem,92vw)]')}>
            <PopoverHeader
              title={`Ready to Close & Archive (${props.candidates.length})`}
              description="Closes open linked issues and moves finished trees to the Archived drawer (Undo available)."
            />
            <PopoverBody class="max-h-72 pr-0.5">
              <For each={props.candidates}>
                {(cand) => {
                  const checked = () => !excludedIds().has(cand.thoughtId);
                  return (
                    <div class="flex items-center gap-1.5 rounded-control border border-card-line bg-card px-2 py-1.5">
                      <Checkbox
                        size="sm"
                        checked={checked()}
                        onChange={() => toggleCandidate(cand.thoughtId)}
                        aria-label={`Select ${cand.title}`}
                      />
                      <div class="min-w-0 flex-1">
                        <TruncateTooltip title={cand.title} triggerClass="block truncate">
                          <span class="block truncate text-body-strong text-fg">{cand.title}</span>
                        </TruncateTooltip>
                        <div class="flex items-center gap-1.5 text-meta">
                          <span class="text-success">{cand.label}</span>
                          <Show when={cand.subtreeCount > 0}>
                            <span class="font-mono">+{cand.subtreeCount} child</span>
                          </Show>
                          <Show when={cand.openIssueCount > 0}>
                            <span class="font-mono">· closes {cand.openIssueCount} issue</span>
                          </Show>
                        </div>
                      </div>
                      <Show when={props.onFocusThought !== undefined}>
                        <FastTip label="Focus on canvas">
                          <Button
                            variant="ghost"
                            size="icon"
                            onClick={() => {
                              props.onFocusThought?.(cand.thoughtId);
                              setOpen(false);
                            }}
                            aria-label={`Focus ${cand.title}`}
                            class="size-7 shrink-0"
                          >
                            <span class="i-mdi-crosshairs-gps size-3.5" aria-hidden="true" />
                          </Button>
                        </FastTip>
                      </Show>
                      <FastTip label="Not yet (snooze)">
                        <Button
                          variant="ghost"
                          size="icon"
                          onClick={() => props.onDismiss([cand.thoughtId])}
                          aria-label={`Dismiss ${cand.title}`}
                          class="size-7 shrink-0"
                        >
                          <span class="i-mdi-close size-3.5" aria-hidden="true" />
                        </Button>
                      </FastTip>
                    </div>
                  );
                }}
              </For>
            </PopoverBody>
            <PopoverFooter class="justify-between">
              <Button
                variant="ghost"
                size="sm"
                onClick={handleDismissAll}
                class="h-7 px-2 text-meta"
              >
                Dismiss all
              </Button>
              <Button
                variant="primary"
                size="sm"
                disabled={selectedIds().length === 0}
                onClick={handleArchiveSelected}
                class="h-7 px-2.5 text-body"
              >
                Close &amp; Archive ({selectedIds().length})
              </Button>
            </PopoverFooter>
          </PopoverContent>
        </Popover>
      </FastTip>
    </Show>
  );
}
