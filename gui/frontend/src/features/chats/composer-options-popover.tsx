import { Show, createSignal, onMount, splitProps, type JSX } from 'solid-js';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { FastTip } from '../../components/ui/action-tooltip';
import { PopoverContent, PopoverRoot, PopoverTrigger } from '../../components/ui/popover';
import { SectionLabel } from '../../components/ui/section-label';
import {
  SegmentedControl,
  type SegmentedControlOption,
} from '../../components/ui/segmented-control';
import { SelectField } from '../../components/ui/select';
import { Switch } from '../../components/ui/switch';
import { Tooltip } from '../../components/ui/tooltip';
import { cn } from '../../lib/utils';
import {
  CANVAS_ACCESS_MODES,
  normalizeCanvasAccessMode,
  type CanvasAccessMode,
  type CanvasAccessModeOption,
  type ProviderCapabilities,
} from '../../types/canvas';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { useSettingsConfigStore } from '../settings/settings-config-store';
import { isAskDraft, toggleAskDraft } from './chat-ask-mode';
import {
  DEFAULT_COMPRESSION_SETTINGS,
  IN_MODE_OPTIONS,
  OUT_MODE_OPTIONS,
  accessModeOptionOf,
  accessModeToneIconClass,
  askModeSupport,
  askUnavailableReason,
  buildActiveComposerOptions,
  formatComposerOptionsTooltip,
  type CompressionSettings,
} from './composer-options-model';

export interface ComposerOptionsPopoverProps {
  /** Controlled open state; omit to let the popover own it. */
  readonly open?: boolean;
  readonly onOpenChange?: (open: boolean) => void;
  readonly accessMode: CanvasAccessMode;
  readonly defaultAccessMode: CanvasAccessMode;
  readonly onAccessModeChange: (value: CanvasAccessMode) => void;
  /** Native capability matrix for the active provider; gates the Ask segment. */
  readonly capabilities?: ProviderCapabilities | null;
  /** Human provider name used in the Ask-unavailable explanation. */
  readonly provider?: string;
  readonly draft: string;
  readonly onDraftChange: (value: string) => void;
  readonly showWorktreeToggle?: boolean;
  readonly worktreeNewThread?: boolean;
  readonly onWorktreeNewThreadChange?: (value: boolean) => void;
  readonly disabled?: boolean;
  readonly onCloseFocusInput?: () => void;
}

/**
 * One flat panel for every composer setting: directory permissions, the one-turn
 * Answer-only switch, the worktree switch and token compression. It replaces the
 * separate access-mode, ask and compression triggers with a single Options button;
 * the active chips strip recomposes the same state next to the composer.
 */
export function ComposerOptionsPopover(props: ComposerOptionsPopoverProps): JSX.Element {
  const [local] = splitProps(props, [
    'open',
    'onOpenChange',
    'accessMode',
    'defaultAccessMode',
    'onAccessModeChange',
    'capabilities',
    'provider',
    'draft',
    'onDraftChange',
    'showWorktreeToggle',
    'worktreeNewThread',
    'onWorktreeNewThreadChange',
    'disabled',
    'onCloseFocusInput',
  ]);
  const store = useSettingsConfigStore();
  const perms = useRemotePermissions();
  const [uncontrolledOpen, setUncontrolledOpen] = createSignal(false);
  // Mode previewed while hovering a segment; null shows the selected mode again.
  const [preview, setPreview] = createSignal<CanvasAccessMode | null>(null);
  // Set on select/Escape so focus returns to the composer input instead of the trigger.
  let restoreInputFocus = false;

  onMount(() => {
    store.ensureLoaded();
  });

  const open = (): boolean => local.open ?? uncontrolledOpen();

  const handleOpenChange = (next: boolean): void => {
    if (next) {
      restoreInputFocus = false;
      setPreview(null);
    }
    if (local.open === undefined) {
      setUncontrolledOpen(next);
    }
    local.onOpenChange?.(next);
  };

  const closeToInput = (): void => {
    restoreInputFocus = true;
    handleOpenChange(false);
  };

  const cfg = (): CompressionSettings => store.config().compression ?? DEFAULT_COMPRESSION_SETTINGS;

  const canEdit = (): boolean => perms.can(Capability.CapEdit);

  const editDeniedTitle = (): string | undefined => perms.deniedTitle(Capability.CapEdit);

  const worktreeDescription = (): string =>
    canEdit() ? 'Start this thread in an isolated worktree' : 'Requires edit permission';

  const askActive = (): boolean => isAskDraft(local.draft);

  const toggleAsk = (): void => {
    local.onDraftChange(toggleAskDraft(local.draft));
  };

  const updateCompression = (patch: Partial<CompressionSettings>): void => {
    const cur = cfg();
    void store.persistCompression({
      in_enabled: patch.in_enabled ?? cur.in_enabled,
      in_mode: patch.in_mode ?? cur.in_mode,
      out_enabled: patch.out_enabled ?? cur.out_enabled,
      out_mode: patch.out_mode ?? cur.out_mode,
    });
  };

  const optionInput = () => ({
    accessMode: local.accessMode,
    defaultAccessMode: local.defaultAccessMode,
    draft: local.draft,
    showWorktreeToggle: local.showWorktreeToggle,
    worktreeNewThread: local.worktreeNewThread,
    compression: cfg(),
  });

  const activeCount = (): number => buildActiveComposerOptions(optionInput()).length;

  const tooltipLabel = (): string => formatComposerOptionsTooltip(optionInput());

  const shownOption = (): CanvasAccessModeOption =>
    accessModeOptionOf(preview() ?? local.accessMode);

  const askDisabled = (): boolean => askModeSupport(local.capabilities) === false;

  const shownAskReason = (): string | null => {
    if (shownOption().id !== 'ask') return null;
    return askUnavailableReason(local.capabilities, local.provider);
  };

  // Applies immediately but keeps the panel open, so the mode is visible next to the
  // Answer-only switch; Escape or an outside click closes it.
  const select = (id: CanvasAccessMode): void => {
    if (id !== local.accessMode) {
      local.onAccessModeChange(id);
    }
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
          <span
            class={cn(entry.icon, 'size-4', accessModeToneIconClass(entry.tone))}
            aria-hidden="true"
          />
          <span class="sr-only">{entry.label}</span>
        </span>
      ),
    }));

  const worktreeSwitch = (): JSX.Element => (
    <Switch
      size="sm"
      data-testid="composer-option-worktree"
      checked={local.worktreeNewThread === true}
      disabled={!canEdit()}
      onChange={(checked) => local.onWorktreeNewThreadChange?.(checked)}
      label="New worktree"
      description={worktreeDescription()}
    />
  );

  return (
    <div class="relative shrink-0">
      <PopoverRoot open={open()} onOpenChange={handleOpenChange} placement="top-start" gutter={8}>
        <FastTip
          label={tooltipLabel()}
          disabled={local.disabled === true}
          suppress={open()}
          triggerClass="inline-flex shrink-0"
        >
          <PopoverTrigger
            aria-label="Composer options"
            data-testid="composer-options-trigger"
            disabled={local.disabled === true}
            class={cn(
              'flex h-control-md cursor-pointer items-center gap-1 rounded-control border border-transparent px-2 text-meta font-medium text-muted transition-fast hover:bg-panel hover:text-fg disabled:cursor-not-allowed disabled:opacity-50',
              open() && 'bg-panel text-fg',
            )}
          >
            <span class="i-mdi-tune-variant size-3.5 shrink-0" aria-hidden="true" />
            <span class="hidden @md/composer:inline">Options</span>
            <Show when={activeCount() > 0}>
              <span
                data-testid="composer-options-dot"
                class="size-1.5 shrink-0 rounded-pill bg-accent"
                aria-hidden="true"
              />
            </Show>
            <span class="i-mdi-chevron-down size-3 shrink-0 opacity-60" aria-hidden="true" />
          </PopoverTrigger>
        </FastTip>

        <PopoverContent
          size="md"
          class="gap-3 p-3"
          data-testid="composer-options-content"
          onEscapeKeyDown={() => {
            restoreInputFocus = true;
          }}
          onCloseAutoFocus={(event: Event) => {
            if (!restoreInputFocus) return;
            event.preventDefault();
            local.onCloseFocusInput?.();
          }}
          onKeyDown={(event: KeyboardEvent) => {
            // Enter inside a segment picks it and returns to the composer; the
            // SelectField and the switches keep their own Enter behaviour.
            if (event.key !== 'Enter') return;
            if (event.target instanceof HTMLInputElement && event.target.type === 'radio') {
              event.preventDefault();
              closeToInput();
            }
          }}
        >
          <div class="flex min-w-0 flex-col gap-2">
            <SectionLabel as="p">Permissions</SectionLabel>
            <SegmentedControl
              fullWidth
              size="md"
              aria-label="Directory access mode"
              value={local.accessMode}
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
          </div>

          <div class="flex flex-col gap-2 border-t border-line-subtle pt-2.5">
            <SectionLabel as="p">This turn</SectionLabel>
            <Switch
              size="sm"
              data-testid="composer-option-ask"
              checked={askActive()}
              onChange={() => {
                toggleAsk();
              }}
              label="Answer only"
              description="Read-only answer without edits or commands (/ask)"
            />
            <Show when={local.showWorktreeToggle === true}>
              <Show
                when={canEdit()}
                fallback={
                  <span class="inline-flex" title={editDeniedTitle()}>
                    {worktreeSwitch()}
                  </span>
                }
              >
                {worktreeSwitch()}
              </Show>
            </Show>
          </div>

          <div class="flex flex-col gap-2 border-t border-line-subtle pt-2.5">
            <div class="flex items-center justify-between gap-2">
              <SectionLabel as="p">Token compression</SectionLabel>
              <Tooltip
                placement="right-start"
                delay={150}
                triggerAs="button"
                triggerClass="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted transition-fast hover:bg-panel hover:text-fg"
                triggerProps={{
                  'aria-label': 'Compression help',
                  'data-testid': 'compression-help-trigger',
                }}
                content={
                  <div
                    class="flex max-w-64 flex-col gap-2 p-1 text-meta text-muted"
                    data-testid="compression-help-content"
                  >
                    <p class="font-medium text-fg">How Compression Works</p>
                    <div>
                      <p class="font-medium text-fg">In — Trim-2 (Input)</p>
                      <p>
                        Runs Caveman&apos;s pure-Go ML line selector on bulky tool outputs and board
                        context. Drops noise verbatim while keeping code, paths, and errors
                        byte-for-byte exact.
                      </p>
                      <p class="mt-1 text-caption">
                        <strong class="text-fg">Smart Max</strong> keeps code/diffs safe and prunes
                        logs aggressively.
                      </p>
                    </div>
                    <div class="border-t border-line pt-2">
                      <p class="font-medium text-fg">Out — Caveman (Output)</p>
                      <p>
                        Instructs the agent to drop filler words and pleasantries while preserving
                        exact code blocks, commands, and errors.
                      </p>
                    </div>
                  </div>
                }
              >
                <span class="i-mdi-help-circle-outline size-4" aria-hidden="true" />
              </Tooltip>
            </div>

            <Switch
              size="sm"
              data-testid="composer-option-trim-in"
              checked={cfg().in_enabled}
              disabled={store.saving()}
              onChange={(checked) => {
                updateCompression({ in_enabled: checked });
              }}
              label="In: Trim-2 inputs"
              description="Compress tool results & context"
            />
            <Show when={cfg().in_enabled}>
              <div class="flex items-center justify-between gap-2">
                <span class="text-meta text-muted">Preset</span>
                <SelectField
                  value={cfg().in_mode}
                  options={IN_MODE_OPTIONS}
                  disabled={store.saving()}
                  onChange={(value) => {
                    updateCompression({ in_mode: value });
                  }}
                  aria-label="Input compression mode"
                  data-testid="compression-in-mode"
                  class="w-48"
                />
              </div>
            </Show>

            <Switch
              size="sm"
              data-testid="composer-option-trim-out"
              checked={cfg().out_enabled}
              disabled={store.saving()}
              onChange={(checked) => {
                updateCompression({ out_enabled: checked });
              }}
              label="Out: Caveman replies"
              description="Terse responses, exact code"
            />
            <Show when={cfg().out_enabled}>
              <div class="flex items-center justify-between gap-2">
                <span class="text-meta text-muted">Style</span>
                <SelectField
                  value={cfg().out_mode}
                  options={OUT_MODE_OPTIONS}
                  disabled={store.saving()}
                  onChange={(value) => {
                    updateCompression({ out_mode: value });
                  }}
                  aria-label="Output compression mode"
                  data-testid="compression-out-mode"
                  class="w-48"
                />
              </div>
            </Show>
          </div>
        </PopoverContent>
      </PopoverRoot>
    </div>
  );
}
