import { Show, createSignal, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { FastTip } from '../../components/ui/action-tooltip';
import {
  CANVAS_ACCESS_MODES,
  acpProviderLabel,
  type CanvasAccessMode,
  type CanvasAccessModeOption,
  type ProviderCapabilities,
  normalizeCanvasAccessMode,
} from '../../types/canvas';
import { PopoverContent, PopoverRoot, PopoverTrigger } from '../../components/ui/popover';
import {
  SegmentedControl,
  type SegmentedControlOption,
} from '../../components/ui/segmented-control';

export interface AccessModePopoverProps {
  readonly accessMode: CanvasAccessMode;
  readonly onAccessModeChange: (value: CanvasAccessMode) => void;
  readonly disabled?: boolean;
  readonly onCloseFocusInput?: () => void;
  /**
   * Native capability matrix for the active provider. When provided, Ask mode
   * is gated strictly on `capabilities.interactive_ask`. When omitted, every
   * mode stays selectable (backwards compatible).
   */
  readonly capabilities?: ProviderCapabilities | null;
  /** Human provider name used in the Ask-unavailable explanation. */
  readonly provider?: string;
}

/**
 * Whether Ask mode is natively supported: `true`/`false` when capabilities
 * were provided, `null` when unknown (backwards compatible: enabled).
 */
export function askModeSupport(
  capabilities: ProviderCapabilities | null | undefined,
): boolean | null {
  if (capabilities === undefined || capabilities === null) {
    return null;
  }
  return capabilities.interactive_ask;
}

/** Explanation shown when Ask mode is unavailable for the active provider. */
export function askUnavailableReason(
  capabilities: ProviderCapabilities | null | undefined,
  provider?: string,
): string | null {
  if (askModeSupport(capabilities) !== false) {
    return null;
  }
  const name = (provider ?? '').trim() !== '' ? acpProviderLabel(provider ?? '') : 'This provider';
  return `${name} does not support interactive Ask mode. Use Auto or Full access instead.`;
}

function toneIconClass(tone: CanvasAccessModeOption['tone']): string {
  if (tone === 'success') return 'text-success';
  if (tone === 'accent') return 'text-accent';
  if (tone === 'warning') return 'text-warning';
  return 'text-muted';
}

function currentOptionOf(mode: CanvasAccessMode): CanvasAccessModeOption {
  const matched = CANVAS_ACCESS_MODES.find((entry) => entry.id === mode);
  if (matched !== undefined) return matched;
  const first = CANVAS_ACCESS_MODES[0];
  if (first !== undefined) return first;
  return {
    id: 'read-only',
    label: 'Read-only',
    desc: '',
    icon: 'i-mdi-lock-outline',
    tone: 'neutral',
  };
}

export function AccessModePopover(props: AccessModePopoverProps): JSX.Element {
  let contentRef: HTMLDivElement | undefined;
  const [open, setOpen] = createSignal(false);
  // Mode previewed while hovering a segment; null shows the selected mode again.
  const [preview, setPreview] = createSignal<CanvasAccessMode | null>(null);
  // Set on select/Escape so focus returns to the composer input instead of the trigger.
  let restoreInputFocus = false;

  const currentOption = (): CanvasAccessModeOption => currentOptionOf(props.accessMode);
  const shownOption = (): CanvasAccessModeOption => currentOptionOf(preview() ?? props.accessMode);
  const askDisabled = (): boolean => askModeSupport(props.capabilities) === false;
  const askReason = (): string | null => askUnavailableReason(props.capabilities, props.provider);
  const shownAskReason = (): string | null => (shownOption().id === 'ask' ? askReason() : null);
  const triggerLabel = (): string => {
    const reason = currentOption().id === 'ask' ? askReason() : null;
    const base = `${currentOption().label}: ${currentOption().desc}`;
    return reason === null ? base : `${base} ${reason}`;
  };

  const handleOpenChange = (next: boolean): void => {
    if (next) {
      restoreInputFocus = false;
      setPreview(null);
    }
    setOpen(next);
  };

  const options = (): SegmentedControlOption[] =>
    CANVAS_ACCESS_MODES.map((entry) => ({
      value: entry.id,
      disabled: entry.id === 'ask' && askDisabled(),
      label: (
        <span
          class="flex size-full items-center justify-center"
          onMouseEnter={() => {
            setPreview(entry.id);
          }}
          onMouseLeave={() => {
            setPreview(null);
          }}
        >
          <span class={cn(entry.icon, 'size-4', toneIconClass(entry.tone))} aria-hidden="true" />
          <span class="sr-only">{entry.label}</span>
        </span>
      ),
    }));

  // Applies immediately but keeps the panel open, so arrow keys can step through the
  // modes; Enter, Escape or an outside click closes it.
  const select = (id: CanvasAccessMode): void => {
    if (id !== props.accessMode) {
      props.onAccessModeChange(id);
    }
  };

  const closeToInput = (): void => {
    restoreInputFocus = true;
    setOpen(false);
  };

  // Move focus onto the checked segment so the arrow keys work as soon as the popover opens.
  const focusCheckedSegment = (): void => {
    const target =
      contentRef?.querySelector<HTMLInputElement>('input[type="radio"]:checked') ??
      contentRef?.querySelector<HTMLInputElement>('input[type="radio"]');
    target?.focus();
  };

  return (
    <div class="relative shrink-0">
      <PopoverRoot open={open()} onOpenChange={handleOpenChange} placement="top-start" gutter={8}>
        <FastTip
          label={triggerLabel()}
          disabled={props.disabled === true}
          triggerClass="inline-flex shrink-0"
        >
          <PopoverTrigger
            aria-label="Directory access mode"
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
                toneIconClass(currentOption().tone),
              )}
              aria-hidden="true"
            />
            <span class="hidden @lg/composer:inline">{currentOption().label}</span>
            <span class="i-mdi-chevron-down size-3 shrink-0 opacity-60" aria-hidden="true" />
          </PopoverTrigger>
        </FastTip>

        <PopoverContent
          ref={(el: HTMLDivElement) => {
            contentRef = el;
          }}
          size="sm"
          class="gap-2 p-2.5"
          onOpenAutoFocus={(event: Event) => {
            event.preventDefault();
            focusCheckedSegment();
          }}
          onEscapeKeyDown={() => {
            restoreInputFocus = true;
          }}
          onKeyDown={(event: KeyboardEvent) => {
            if (event.key === 'Enter') {
              event.preventDefault();
              closeToInput();
            }
          }}
          onCloseAutoFocus={(event: Event) => {
            if (!restoreInputFocus) return;
            event.preventDefault();
            props.onCloseFocusInput?.();
          }}
        >
          <span class="font-mono text-label">Permissions</span>
          <SegmentedControl
            fullWidth
            size="md"
            aria-label="Directory access mode"
            value={props.accessMode}
            onChange={(value) => {
              select(normalizeCanvasAccessMode(value));
            }}
            options={options()}
          />
          <div class="flex min-w-0 flex-col gap-0.5 px-0.5">
            <div class="text-body-strong text-fg">{shownOption().label}</div>
            <p class="text-meta text-muted">{shownOption().desc}</p>
            <Show when={shownAskReason() !== null}>
              <p class="text-meta font-medium text-warning">{shownAskReason() ?? ''}</p>
            </Show>
          </div>
        </PopoverContent>
      </PopoverRoot>
    </div>
  );
}
