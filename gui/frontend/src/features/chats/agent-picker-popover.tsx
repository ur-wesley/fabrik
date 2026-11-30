import { For, Show, createSignal, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import {
  CANVAS_CHAT_AGENTS,
  type CanvasChatAgentId,
  type CanvasChatAgentOption,
} from '../../types/canvas';
import { Kbd } from '../../components/ui/kbd';
import { Command, CommandItem, CommandList } from '../../components/ui/command';
import { PopoverContent, PopoverRoot, PopoverTrigger } from '../../components/ui/popover';

export interface AgentPickerPopoverProps {
  readonly agent: CanvasChatAgentId;
  readonly onAgentChange: (value: CanvasChatAgentId) => void;
  readonly disabled?: boolean;
  readonly onCloseFocusInput?: () => void;
}

function agentIconToneClass(tone: CanvasChatAgentOption['tone']): string {
  if (tone === 'purple') return 'text-purple';
  if (tone === 'success') return 'text-success';
  if (tone === 'accent') return 'text-accent-text';
  return 'text-fg';
}

function scopeBadgeClass(tone: CanvasChatAgentOption['tone']): string {
  if (tone === 'purple') {
    return 'border-purple/30 bg-purple-bg text-purple';
  }
  if (tone === 'success') {
    return 'border-success/30 bg-success-bg text-success';
  }
  if (tone === 'accent') {
    return 'border-accent/30 bg-accent-bg text-accent-text';
  }
  return 'border-line bg-panel text-muted';
}

export function cycleCanvasAgent(current: CanvasChatAgentId): CanvasChatAgentId {
  const idx = CANVAS_CHAT_AGENTS.findIndex((entry) => entry.id === current);
  const next = CANVAS_CHAT_AGENTS[(idx + 1) % CANVAS_CHAT_AGENTS.length];
  return next !== undefined ? next.id : 'canvas';
}

export function AgentPickerPopover(props: AgentPickerPopoverProps): JSX.Element {
  let contentRef: HTMLDivElement | undefined;
  const [open, setOpen] = createSignal(false);
  // cmdk highlight; reset to the current agent each time the picker opens.
  const [highlighted, setHighlighted] = createSignal<string>('');
  // Set on select/Escape so focus returns to the composer input instead of the trigger.
  let restoreInputFocus = false;

  const currentOption = (): CanvasChatAgentOption => {
    const matched = CANVAS_CHAT_AGENTS.find((entry) => entry.id === props.agent);
    if (matched !== undefined) return matched;
    const first = CANVAS_CHAT_AGENTS[0];
    if (first !== undefined) return first;
    return {
      id: 'canvas',
      label: 'Canvas',
      scope: 'workspace',
      tone: 'accent',
      icon: 'i-mdi-vector-polyline',
      desc: '',
    };
  };

  const handleOpenChange = (next: boolean): void => {
    if (next) {
      restoreInputFocus = false;
      setHighlighted(props.agent);
    }
    setOpen(next);
  };

  const selectAgent = (id: CanvasChatAgentId): void => {
    restoreInputFocus = true;
    props.onAgentChange(id);
    setOpen(false);
  };

  // cmdk only reacts to keys while focus is inside its root; with no search input
  // there is nothing else to focus, so move focus onto the root when opening.
  const focusCommandRoot = (): void => {
    const root = contentRef?.querySelector<HTMLElement>('[cmdk-root]');
    if (root === null || root === undefined) return;
    root.tabIndex = -1;
    root.focus();
  };

  return (
    <div class="relative shrink-0">
      <PopoverRoot open={open()} onOpenChange={handleOpenChange} placement="top-start" gutter={8}>
        <FastTip
          label={`${currentOption().label} (${currentOption().scope}) · Shift+Tab to cycle`}
          disabled={props.disabled === true}
          triggerClass="inline-flex shrink-0"
        >
          <PopoverTrigger
            aria-label="Select primary agent"
            disabled={props.disabled === true}
            class={cn(
              'flex h-7 cursor-pointer items-center gap-1 rounded-control border border-transparent px-2 text-meta font-medium text-muted transition-colors hover:bg-panel hover:text-fg disabled:cursor-not-allowed disabled:opacity-50',
              open() && 'bg-panel text-fg',
            )}
          >
            <span
              class={cn(
                currentOption().icon,
                'size-3.5 shrink-0',
                agentIconToneClass(currentOption().tone),
              )}
              aria-hidden="true"
            />
            <span class="hidden @md/composer:inline">{currentOption().label}</span>
            <span class="i-mdi-chevron-down size-3 shrink-0 opacity-60" aria-hidden="true" />
          </PopoverTrigger>
        </FastTip>

        <PopoverContent
          size="sm"
          class="gap-1 overflow-hidden p-1"
          onOpenAutoFocus={(event: Event) => {
            event.preventDefault();
            focusCommandRoot();
          }}
          onEscapeKeyDown={() => {
            restoreInputFocus = true;
          }}
          onCloseAutoFocus={(event: Event) => {
            if (!restoreInputFocus) return;
            event.preventDefault();
            props.onCloseFocusInput?.();
          }}
        >
          <div
            ref={(el) => {
              contentRef = el;
            }}
            class="flex min-h-0 flex-col"
          >
            <div class="flex items-center justify-between px-2 py-1">
              <span class="font-mono text-label">Primary Agent</span>
              <Kbd combo="Shift+Tab" />
            </div>
            <Command
              label="Primary agents"
              shouldFilter={false}
              value={highlighted()}
              onValueChange={(value) => {
                setHighlighted(value);
              }}
            >
              <CommandList class="max-h-none p-0">
                <For each={CANVAS_CHAT_AGENTS}>
                  {(entry) => (
                    <CommandItem
                      value={entry.id}
                      keywords={[entry.label, entry.scope]}
                      onSelect={() => {
                        selectAgent(entry.id);
                      }}
                      class={cn(
                        'items-start rounded-card py-1.5',
                        entry.id === props.agent && 'bg-panel/80',
                      )}
                    >
                      <span
                        class={cn(entry.icon, 'mt-0.5 size-4 shrink-0 text-fg')}
                        aria-hidden="true"
                      />
                      <span class="min-w-0 flex-1">
                        <span class="flex items-center gap-1.5">
                          <span class="text-meta font-semibold text-fg">{entry.label}</span>
                          <span
                            class={cn(
                              'rounded-pill border px-1.5 py-px text-code',
                              scopeBadgeClass(entry.tone),
                            )}
                          >
                            {entry.scope}
                          </span>
                        </span>
                        <TruncateTooltip
                          title={`${entry.label} — ${entry.desc}`}
                          triggerClass="mt-0.5 block truncate text-meta"
                        >
                          {entry.desc}
                        </TruncateTooltip>
                      </span>
                      <Show when={entry.id === props.agent}>
                        <span
                          class="i-mdi-check mt-0.5 size-3.5 shrink-0 text-accent"
                          aria-hidden="true"
                        />
                      </Show>
                    </CommandItem>
                  )}
                </For>
              </CommandList>
            </Command>
          </div>
        </PopoverContent>
      </PopoverRoot>
    </div>
  );
}
