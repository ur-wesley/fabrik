import { Show, createEffect, createMemo, createSignal, on, onMount, type JSX } from 'solid-js';
import { Command, CommandInput } from '../../components/ui/command';
import { PopoverContent, PopoverRoot, PopoverTrigger } from '../../components/ui/popover';
import type { SelectFieldOption } from '../../components/ui/select';
import { loadZodPersistedOrLegacy, saveZodPersisted } from '../../lib/decision-machine';
import { matchesHotkeyEvent } from '../../lib/hotkey-format';
import { createAppHotkey } from '../../lib/hotkeys';
import { cn } from '../../lib/utils';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import { FastTip } from '../../components/ui/action-tooltip';
import { useActionBarContext } from '../../components/ui/action-bar';
import {
  MAX_MODEL_RECENTS,
  MODEL_FAVORITES_CONFIG,
  MODEL_RECENTS_CONFIG,
  MODEL_THINKING_MAP_CONFIG,
  buildPickerRows,
  favoriteKey,
  filterFavoriteModels,
  filterParsedModels,
  findRowForModel,
  isDefaultReasoningLevel,
  orderModelsForPicker,
  parseLegacyStringList,
  parseLegacyThinkingMap,
  pickerShortcutBinding,
  providerIconClass,
  providerIconColorClass,
  reasoningLevelLabel,
  resolveRowThinkingLevel,
  stepReasoningLevel,
  variantMemberId,
  writeModelThinkingLevel,
  type ModelPickerOption,
  type ParsedModelEntry,
} from './model-picker-data';
import { ModelPickerList } from './model-picker-list';
import { ModelPickerProviderTabs, type ModelPickerRailTab } from './model-picker-provider-tabs';
import { ModelPickerQuota, QUOTA_DOT_CLASS } from './model-picker-quota';
import { formatModelPickerTitle, modelPickerTriggerClass } from './model-picker-trigger';
import { selectComposerQuota, type ComposerQuotaLevel } from './composer-quota-model';
import { quotaProviderIdsFor } from '../../stores/quota-provider-map';
import { useProviderUsageStore } from '../../stores/provider-usage-store';

export type { ModelPickerOption };

export interface ModelPickerPopoverProps {
  readonly provider: string;
  readonly onProviderChange: (value: string) => void;
  readonly providerOptions: readonly ModelPickerOption[];
  readonly providerLocked: boolean;
  readonly model: string;
  readonly onModelChange: (value: string) => void;
  readonly modelOptions: readonly ModelPickerOption[];
  readonly thinkingLevel?: string;
  readonly onThinkingChange?: (value: string) => void;
  /** Presence turns on the per-row reasoning control (levels come from each row's mode). */
  readonly thinkingOptions?: readonly SelectFieldOption[];
  readonly disabled?: boolean;
  readonly streaming?: boolean;
  readonly loading?: boolean;
  readonly bare?: boolean;
  readonly placement?: 'top' | 'bottom' | 'auto';
  readonly shortcut?: boolean;
  readonly fullWidth?: boolean;
  readonly size?: 'sm' | 'md';
  readonly class?: string;
  readonly onCloseFocusInput?: () => void;
  /** Shows the provider quota panel and the trigger status dot. Defaults to on. */
  readonly showQuota?: boolean;
}

/** True when the event comes from inside an open menu (the reasoning dropdown), not the picker body. */
function isEventInMenu(event: KeyboardEvent): boolean {
  return event.target instanceof Element && event.target.closest('[role="menu"]') !== null;
}

export function ModelPickerPopover(props: ModelPickerPopoverProps): JSX.Element {
  let searchRef: HTMLInputElement | undefined;
  /** Set by a successful pick so the composer regains focus instead of the trigger. */
  let restoreInputFocus = false;

  const [open, setOpen] = createSignal(false);
  const [query, setQuery] = createSignal('');
  const [railTab, setRailTab] = createSignal<ModelPickerRailTab>('provider');
  const [highlightedKey, setHighlightedKey] = createSignal('');

  const [favorites, setFavorites] = createSignal<readonly string[]>(
    loadZodPersistedOrLegacy({
      config: MODEL_FAVORITES_CONFIG,
      fallback: () => [],
      parseLegacy: parseLegacyStringList,
    }),
  );
  const [recents, setRecents] = createSignal<readonly string[]>(
    loadZodPersistedOrLegacy({
      config: MODEL_RECENTS_CONFIG,
      fallback: () => [],
      parseLegacy: parseLegacyStringList,
    }),
  );
  const [thinkingMap, setThinkingMap] = createSignal<Readonly<Record<string, string>>>(
    loadZodPersistedOrLegacy({
      config: MODEL_THINKING_MAP_CONFIG,
      fallback: () => ({}),
      parseLegacy: parseLegacyThinkingMap,
    }),
  );

  const showReasoning = (): boolean =>
    props.thinkingOptions !== undefined &&
    props.thinkingLevel !== undefined &&
    props.onThinkingChange !== undefined;

  // Variant families collapse into one row only when the row has a level control to hold them.
  const rows = createMemo<readonly ParsedModelEntry[]>(() =>
    buildPickerRows(props.modelOptions, { collapseFamilies: showReasoning() }),
  );

  const currentRow = createMemo<ParsedModelEntry | undefined>(() =>
    findRowForModel(rows(), props.model),
  );

  const baseList = createMemo<readonly ParsedModelEntry[]>(() => {
    const parsed = rows();
    if (railTab() === 'favorites') {
      return filterFavoriteModels(parsed, props.provider, favorites());
    }
    return parsed;
  });

  const orderedList = createMemo<readonly ParsedModelEntry[]>(() =>
    orderModelsForPicker({
      items: filterParsedModels(baseList(), query()),
      provider: props.provider,
      recents: recents(),
    }),
  );

  const visibleItems = orderedList;

  /** Totals shown in the search bar so the user can verify every enabled model is listed. */
  const totalCount = createMemo(() => baseList().length);

  const countLabel = createMemo(() => {
    const shown = orderedList().length;
    const total = totalCount();
    if (shown === total) {
      return `${total} ${total === 1 ? 'model' : 'models'}`;
    }
    return `${shown} / ${total}`;
  });

  const isFavorite = (rowKey: string): boolean =>
    favorites().includes(favoriteKey(props.provider, rowKey));

  const toggleFavorite = (rowKey: string, event: MouseEvent): void => {
    event.stopPropagation();
    const key = favoriteKey(props.provider, rowKey);
    const current = favorites();
    const next = current.includes(key) ? current.filter((k) => k !== key) : [key, ...current];
    setFavorites(next);
    saveZodPersisted(MODEL_FAVORITES_CONFIG, next);
  };

  const recordRecent = (rowKey: string): void => {
    const key = favoriteKey(props.provider, rowKey);
    const next = [key, ...recents().filter((k) => k !== key)].slice(0, MAX_MODEL_RECENTS);
    setRecents(next);
    saveZodPersisted(MODEL_RECENTS_CONFIG, next);
  };

  const handleOpenChange = (next: boolean): void => {
    setOpen(next);
    if (!next) {
      setQuery('');
      setRailTab('provider');
    }
  };

  // Each open starts with the highlight on the current model's row.
  createEffect(
    on(
      open,
      (isOpen) => {
        if (isOpen) {
          setHighlightedKey(currentRow()?.value ?? '');
        }
      },
      { defer: true },
    ),
  );

  // A provider switch must not leak the previous provider's highlight into cmdk.
  createEffect(
    on(
      () => props.provider,
      () => {
        setHighlightedKey(currentRow()?.value ?? '');
      },
      { defer: true },
    ),
  );

  /**
   * Keeps the cmdk highlight on a row that actually exists. Models arrive asynchronously and
   * change with the provider, the favorites rail and the query: without this the keyboard would
   * stay on a stale key (or none), so ArrowUp/ArrowDown/Enter/ArrowLeft/ArrowRight would do nothing.
   */
  createEffect(
    on(visibleItems, (list) => {
      const highlighted = highlightedKey();
      if (list.some((item) => item.value === highlighted)) {
        return;
      }
      const current = currentRow()?.value ?? '';
      const target = list.some((item) => item.value === current) ? current : (list[0]?.value ?? '');
      setHighlightedKey(target);
    }),
  );

  /** The level a row currently shows; read before any model change so it reflects the old model. */
  const rowLevel = (row: ParsedModelEntry): string =>
    resolveRowThinkingLevel({
      row,
      map: thinkingMap(),
      provider: props.provider,
      currentModelId: props.model,
      threadThinkingLevel: props.thinkingLevel ?? 'auto',
    });

  const persistThinking = (key: string, level: string): void => {
    const next = writeModelThinkingLevel(thinkingMap(), props.provider, key, level);
    setThinkingMap(next);
    saveZodPersisted(MODEL_THINKING_MAP_CONFIG, next);
  };

  const selectRow = (row: ParsedModelEntry): void => {
    recordRecent(row.value);
    // Compute the level and member before onModelChange: props.model updates synchronously.
    if (row.mode === 'variant') {
      const memberId = variantMemberId(row, rowLevel(row)) ?? row.modelId;
      props.onModelChange(memberId);
      props.onThinkingChange?.('auto');
    } else {
      const level = row.mode === 'none' ? 'auto' : rowLevel(row);
      props.onModelChange(row.modelId);
      props.onThinkingChange?.(level);
    }
    restoreInputFocus = true;
    handleOpenChange(false);
  };

  /** Sets a row's reasoning level: persists it, and applies it to the current model when it applies. */
  const setRowLevel = (row: ParsedModelEntry, level: string): void => {
    if (row.mode === 'none') {
      return;
    }
    if (row.mode === 'variant') {
      persistThinking(row.value, level);
      if (row.members.some((member) => member.id === props.model)) {
        const memberId = variantMemberId(row, level);
        if (memberId !== undefined) {
          props.onModelChange(memberId);
        }
      }
      return;
    }
    persistThinking(row.value, level);
    if (row.value === props.model) {
      props.onThinkingChange?.(level);
    }
  };

  const stepRowLevel = (row: ParsedModelEntry, delta: number): void => {
    const current = rowLevel(row);
    const next = stepReasoningLevel(row.levels, current, delta);
    if (next !== current) {
      setRowLevel(row, next);
    }
  };

  /** Mod+1..9 picks the matching row; handled on the picker body, not the window. */
  const handlePickerKeyDown = (event: KeyboardEvent): void => {
    if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') {
      if (!showReasoning() || isEventInMenu(event)) {
        return;
      }
      const row = visibleItems().find((item) => item.value === highlightedKey());
      if (row === undefined || row.levels.length === 0) {
        return;
      }
      event.preventDefault();
      event.stopPropagation();
      stepRowLevel(row, event.key === 'ArrowLeft' ? -1 : 1);
      return;
    }
    const list = visibleItems();
    for (let i = 0; i < list.length; i += 1) {
      const binding = pickerShortcutBinding(i);
      if (binding !== null && matchesHotkeyEvent(event, binding)) {
        event.preventDefault();
        event.stopPropagation();
        const picked = list[i];
        if (picked !== undefined) {
          selectRow(picked);
        }
        return;
      }
    }
  };

  const popoverPlacement = (): 'top-start' | 'top-end' | 'bottom-start' => {
    if ((props.placement ?? 'top') === 'bottom') return 'bottom-start';
    // The bare trigger sits at the right edge of the composer, next to Send.
    return props.bare === true ? 'top-end' : 'top-start';
  };

  const hotkeyStore = useHotkeyPrefs();

  const usage = useProviderUsageStore();

  /**
   * Quota state for the current provider and model, read from the cached usage report:
   * drives the trigger dot and the panel at the bottom of the picker.
   */
  const quotaModel = createMemo(() =>
    props.showQuota === false
      ? null
      : selectComposerQuota(
          usage.report()?.quota_providers ?? [],
          quotaProviderIdsFor(props.provider, props.model),
        ),
  );

  /** Levels worth a dot on the trigger; `ok` and unknown quota stay quiet. */
  const quotaAlertLevel = createMemo<ComposerQuotaLevel | null>(() => {
    const current = quotaModel();
    if (current === null || current.level === 'ok') {
      return null;
    }
    return current.level;
  });

  // One quota fetch per app session, never on keystrokes or on every open.
  onMount(() => {
    if (props.showQuota !== false && !usage.quotaLoaded() && !usage.loading()) {
      void usage.refresh(false, true);
    }
  });

  createAppHotkey(
    'workspace.switchModel',
    () => {
      setOpen((prev) => !prev);
    },
    {
      isEnabled: () =>
        props.shortcut !== false && props.disabled !== true && props.streaming !== true,
    },
  );

  const triggerDisabled = (): boolean => props.disabled === true || props.streaming === true;

  const triggerLabel = (): string =>
    currentRow()?.shortName ?? (props.model !== '' ? props.model : 'Pick model');

  /** Trigger suffix: the effective level, unless it is the default (auto/default) or the row has no control. */
  const triggerLevel = (): string => {
    const row = currentRow();
    if (!showReasoning() || row === undefined || row.levels.length === 0) {
      return '';
    }
    const level = rowLevel(row);
    return isDefaultReasoningLevel(level) ? '' : reasoningLevelLabel(level);
  };

  const triggerTitle = (): string =>
    formatModelPickerTitle({
      provider: props.provider,
      model: props.model,
      streaming: props.streaming === true,
      providerLocked: props.providerLocked,
      hotkeyLabel: hotkeyStore.format('workspace.switchModel', { emptyAsBlank: true }),
      quota: quotaModel(),
    });

  const actionBarCtx = useActionBarContext();
  const resolvedSize = (): 'sm' | 'md' => props.size ?? actionBarCtx.density();
  const densityHeightClass = (): string =>
    resolvedSize() === 'sm' ? 'h-control-sm' : 'h-control-md';
  const attached = (): boolean => actionBarCtx.inAttachedGroup() && props.bare !== true;

  const triggerClass = (): string =>
    modelPickerTriggerClass({
      bare: props.bare === true,
      attached: attached(),
      fullWidth: props.fullWidth === true,
      hasCustomClass: props.class !== undefined,
      densityHeightClass: densityHeightClass(),
    });

  const bareWidthCap = (): string | false =>
    props.bare === true &&
    props.fullWidth !== true &&
    props.class === undefined &&
    'max-w-40 @lg/composer:max-w-56';

  return (
    <div
      class={cn(
        'relative min-w-0',
        bareWidthCap(),
        props.fullWidth === true && 'w-full',
        props.class,
      )}
    >
      <PopoverRoot
        open={open()}
        onOpenChange={handleOpenChange}
        placement={popoverPlacement()}
        gutter={8}
      >
        <FastTip
          label={triggerTitle()}
          disabled={triggerDisabled()}
          suppress={open()}
          placement="left"
          triggerClass={
            props.fullWidth === true || attached()
              ? 'flex w-full min-w-0'
              : 'inline-flex min-w-0 max-w-full shrink'
          }
        >
          <PopoverTrigger
            aria-label="Select model"
            disabled={triggerDisabled()}
            class={cn(
              triggerClass(),
              open() && (props.bare === true ? 'bg-panel text-fg' : 'border-accent/50 bg-panel'),
            )}
          >
            <span class="flex min-w-0 flex-1 items-center gap-1.5">
              <span
                class={cn(
                  providerIconClass(props.provider),
                  providerIconColorClass(props.provider),
                  'size-3.5 shrink-0',
                )}
                aria-hidden="true"
              />
              <span class="min-w-0 truncate text-left font-mono font-medium">{triggerLabel()}</span>
              <Show when={triggerLevel() !== ''}>
                <span class="shrink-0 text-left font-mono text-muted">· {triggerLevel()}</span>
              </Show>
            </span>
            <span class="flex shrink-0 items-center gap-1">
              <Show when={props.providerLocked}>
                <span
                  class="i-mdi-lock-outline size-3 shrink-0 text-muted"
                  aria-label="Provider locked"
                />
              </Show>
              <Show when={quotaAlertLevel()}>
                {(level) => (
                  <span
                    data-testid="model-picker-quota-dot"
                    data-level={level()}
                    class={cn('size-1.5 shrink-0 rounded-pill', QUOTA_DOT_CLASS[level()])}
                    aria-hidden="true"
                  />
                )}
              </Show>
              <span class="i-mdi-chevron-down size-3.5 shrink-0 text-muted" aria-hidden="true" />
            </span>
          </PopoverTrigger>
        </FastTip>

        <PopoverContent
          aria-label="Model picker"
          class="h-96 w-[28rem] max-w-[92vw] flex-row overflow-hidden p-0 text-pop-fg"
          onOpenAutoFocus={(event) => {
            event.preventDefault();
            searchRef?.focus();
          }}
          onCloseAutoFocus={(event) => {
            if (restoreInputFocus && props.onCloseFocusInput !== undefined) {
              event.preventDefault();
              props.onCloseFocusInput();
            }
            restoreInputFocus = false;
          }}
        >
          <ModelPickerProviderTabs
            railTab={railTab()}
            onRailTabChange={setRailTab}
            provider={props.provider}
            providerLocked={props.providerLocked}
            providerOptions={props.providerOptions}
            onProviderChange={props.onProviderChange}
            onResetQuery={() => setQuery('')}
          />

          <div class="flex min-h-0 min-w-0 flex-1 flex-col" onKeyDown={handlePickerKeyDown}>
            <Command
              label="Models"
              class="min-h-0 flex-1"
              shouldFilter={false}
              value={highlightedKey()}
              onValueChange={setHighlightedKey}
            >
              <CommandInput
                ref={(el) => {
                  searchRef = el;
                }}
                value={query()}
                onValueChange={setQuery}
                placeholder="Search models…"
                aria-label="Search models"
                rightSlot={
                  <div
                    data-testid="model-picker-count"
                    class="flex items-center gap-2 whitespace-nowrap text-code text-muted"
                  >
                    <span class="tabular-nums">{countLabel()}</span>
                    <Show when={showReasoning()}>
                      <span class="text-muted/70">Reasoning</span>
                    </Show>
                  </div>
                }
              />
              <Show when={props.providerLocked && railTab() === 'provider'}>
                <p class="border-b border-line px-3 py-1.5 text-code text-muted">
                  Provider locked — start a new thread to switch harness.
                </p>
              </Show>
              <ModelPickerList
                query={query()}
                loading={props.loading === true}
                railTab={railTab()}
                provider={props.provider}
                currentKey={currentRow()?.value ?? ''}
                highlightedKey={highlightedKey()}
                visibleItems={visibleItems()}
                isFavorite={isFavorite}
                onSelectRow={selectRow}
                onToggleFavorite={toggleFavorite}
                showReasoning={showReasoning()}
                levelFor={rowLevel}
                onLevelChange={setRowLevel}
                onStepLevel={stepRowLevel}
              />
            </Command>
            <Show when={props.showQuota !== false}>
              <ModelPickerQuota
                provider={props.provider}
                model={props.model}
                onClosePopover={() => handleOpenChange(false)}
              />
            </Show>
          </div>
        </PopoverContent>
      </PopoverRoot>
    </div>
  );
}
