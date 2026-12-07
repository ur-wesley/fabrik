import {
  For,
  Show,
  createEffect,
  createMemo,
  createSignal,
  on,
  onCleanup,
  splitProps,
  type JSX,
} from 'solid-js';
import { useKeyDownEvent, useKeyDownList } from '@solid-primitives/keyboard';
import { toast } from 'solid-sonner';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { SectionLabel } from '../../components/ui/section-label';
import {
  HOTKEY_DEFINITIONS,
  HOTKEY_GROUPS,
  captureHotkeyFromEvent,
  formatHeldKeysPreview,
  type BuiltinHotkeyEntry,
  type HotkeyActionId,
  type HotkeyDefinition,
} from '../../lib/hotkey-format';
import { BUILTIN_SHORTCUT_GROUPS } from '../../lib/shortcuts';
import {
  isHotkeyEventConsumed,
  markHotkeyEventConsumed,
  setHotkeyRecording,
} from '../../lib/hotkeys';
import { cn } from '../../lib/utils';
import { useHotkeyPrefs, type HotkeyOverlap } from '../../stores/hotkey-prefs';
import { HighlightText, searchRowClass, useSettingsSearch } from './settings-highlight';
import { matchesSearchQuery } from './settings-search';
import { GroupLabel, PaneTitle, SettingCard, sectionById } from './settings-ui';
import { HotkeyKbd } from '../../components/hotkey-kbd';

const STATIC_CUSTOM_GROUPS = HOTKEY_GROUPS.map((group) => ({
  group,
  items: HOTKEY_DEFINITIONS.filter((def) => def.group === group),
}));

function recordButtonToneClass(recording: boolean, overlap: boolean): string | undefined {
  if (recording) {
    return 'border-accent bg-accent/15 text-accent-fg';
  }
  if (overlap) {
    return 'border-warning bg-warning-bg text-warning';
  }
  return undefined;
}

function notifyIfOverlaps(overlaps: readonly HotkeyOverlap[]): void {
  if (overlaps.length === 0) {
    return;
  }
  const names = overlaps
    .map((o) => (o.kind === 'action' ? o.action.label : `${o.builtin.label} (built-in)`))
    .join(', ');
  toast.warning(`Shortcut overlaps with ${names}`);
}

export interface ShortcutsPaneProps {
  /** False mutes the recording key listeners while another screen or section is shown. */
  readonly active?: boolean;
}

export function ShortcutsPane(props: ShortcutsPaneProps): JSX.Element {
  const [local] = splitProps(props, ['active']);
  const hotkeyStore = useHotkeyPrefs();
  const search = useSettingsSearch();
  const keyDownEvent = useKeyDownEvent();
  const heldKeys = useKeyDownList();
  const [filterText, setFilterText] = createSignal('');
  const [onlyOverlaps, setOnlyOverlaps] = createSignal(false);
  const [recordingId, setRecordingId] = createSignal<HotkeyActionId | null>(null);
  const [pendingFirstKey, setPendingFirstKey] = createSignal<string | null>(null);

  const active = (): boolean => local.active !== false;

  const recordingPreview = createMemo((): string => {
    if (recordingId() === null) return '';
    const held = formatHeldKeysPreview(heldKeys());
    if (held !== '') return held;
    const first = pendingFirstKey();
    return first !== null ? `${first} then …` : 'Press keys…';
  });

  createEffect(() => {
    setHotkeyRecording(active() && recordingId() !== null);
  });

  createEffect(() => {
    if (hotkeyStore.overlapCount() === 0) {
      setOnlyOverlaps(false);
    }
  });

  onCleanup(() => {
    setHotkeyRecording(false);
  });

  // A hidden pane must never capture keys: stop recording as soon as it goes inactive.
  createEffect(
    on(active, (isActive) => {
      if (!isActive) {
        setPendingFirstKey(null);
        setRecordingId(null);
      }
    }),
  );

  const stopRecording = (): void => {
    setPendingFirstKey(null);
    setRecordingId(null);
  };

  const startRecording = (id: HotkeyActionId): void => {
    if (recordingId() === id) {
      stopRecording();
      return;
    }
    setPendingFirstKey(null);
    setRecordingId(id);
  };

  const commitCapturedBinding = (id: HotkeyActionId, binding: string): void => {
    const res = hotkeyStore.setBinding(id, binding);
    if (!res.ok && res.error !== undefined) {
      toast.error(res.error);
    } else if (res.ok) {
      notifyIfOverlaps(res.overlaps);
    }
    stopRecording();
  };

  createEffect(
    on(keyDownEvent, (event) => {
      const activeId = recordingId();
      if (
        !active() ||
        activeId === null ||
        event === null ||
        event.repeat ||
        isHotkeyEventConsumed(event)
      ) {
        return;
      }

      event.preventDefault();
      event.stopPropagation();
      markHotkeyEventConsumed(event);

      const first = pendingFirstKey();
      if (first !== null) {
        if (event.key === 'Escape') {
          stopRecording();
          return;
        }
        if (
          event.key === 'Control' ||
          event.key === 'Shift' ||
          event.key === 'Alt' ||
          event.key === 'Meta'
        ) {
          return;
        }
        if (
          !event.ctrlKey &&
          !event.metaKey &&
          !event.altKey &&
          !event.shiftKey &&
          /^[a-z0-9]$/iu.test(event.key)
        ) {
          commitCapturedBinding(activeId, `${first} ${event.key.toLowerCase()}`);
          return;
        }
        setPendingFirstKey(null);
      }

      const captured = captureHotkeyFromEvent(event);
      if (captured.kind === 'ignore') {
        return;
      }
      if (captured.kind === 'cancel') {
        stopRecording();
        return;
      }
      if (captured.kind === 'clear') {
        hotkeyStore.unbind(activeId);
        stopRecording();
        return;
      }
      if (captured.kind === 'sequence-start') {
        setPendingFirstKey(captured.key);
        return;
      }
      commitCapturedBinding(activeId, captured.binding);
    }),
  );

  const normalizedFilter = createMemo(() => {
    const localFilter = filterText().trim().toLowerCase();
    const global = search.query().trim().toLowerCase();
    if (localFilter !== '' && global !== '') {
      return `${localFilter} ${global}`;
    }
    return localFilter !== '' ? localFilter : global;
  });

  const matchesCustom = (def: HotkeyDefinition): boolean => {
    const current = hotkeyStore.bindingFor(def.id);
    if (onlyOverlaps()) {
      if (current === '' || hotkeyStore.findOverlaps(current, def.id).length === 0) {
        return false;
      }
    }
    const q = normalizedFilter();
    if (q === '') {
      return true;
    }
    return matchesSearchQuery(q, def.label, def.id, def.group, hotkeyStore.format(def.id), current);
  };

  const hasAnyCustomMatch = createMemo(() => HOTKEY_DEFINITIONS.some((def) => matchesCustom(def)));

  const visibleBuiltinGroups = createMemo(() => {
    const q = normalizedFilter();
    if (q === '') {
      return BUILTIN_SHORTCUT_GROUPS;
    }
    return BUILTIN_SHORTCUT_GROUPS.map((group) => ({
      title: group.title,
      entries: group.entries.filter((entry) =>
        matchesSearchQuery(q, entry.action, entry.keys, group.title),
      ),
    })).filter((group) => group.entries.length > 0);
  });

  const handleResetAll = (): void => {
    stopRecording();
    hotkeyStore.resetAll();
    toast.success('Shortcuts reset to defaults');
  };

  return (
    <section data-testid="settings-shortcuts">
      <PaneTitle
        section={sectionById('shortcuts')}
        actions={
          <div class="flex items-center gap-2">
            <Show when={hotkeyStore.overlapCount() > 0}>
              <Button
                variant="outline"
                size="sm"
                data-testid="hotkey-filter-overlaps"
                aria-pressed={onlyOverlaps()}
                onClick={() => setOnlyOverlaps((prev) => !prev)}
                class={cn(
                  'h-7 gap-1.5 border-warning/50 text-meta text-warning',
                  onlyOverlaps() ? 'bg-warning-bg' : 'bg-warning-bg/50 hover:bg-warning-bg',
                )}
              >
                <span class="i-mdi-alert-outline size-3.5" aria-hidden="true" />
                <span>
                  {hotkeyStore.overlapCount()}{' '}
                  {hotkeyStore.overlapCount() === 1 ? 'overlap' : 'overlaps'}
                </span>
              </Button>
            </Show>
            <Show when={hotkeyStore.customizedCount() > 0}>
              <Badge variant="info">{hotkeyStore.customizedCount()} custom</Badge>
            </Show>
            <Button
              variant="outline"
              size="sm"
              disabled={hotkeyStore.customizedCount() === 0}
              onClick={handleResetAll}
            >
              Reset all
            </Button>
          </div>
        }
      />

      <div class="mb-6 flex flex-wrap items-center justify-between gap-3">
        <div class="relative min-w-56 flex-1">
          <span
            class="i-mdi-magnify pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted"
            aria-hidden="true"
          />
          <Input
            value={filterText()}
            onInput={(event) => setFilterText(event.currentTarget.value)}
            placeholder="Filter shortcuts by action or key…"
            aria-label="Filter shortcuts"
            class="h-8 w-full pl-8 text-body"
          />
        </div>
        <p class="text-meta text-muted">
          Click any shortcut to rebind · Esc cancels · Backspace clears
        </p>
      </div>

      <div class="flex flex-col gap-6">
        <For each={STATIC_CUSTOM_GROUPS}>
          {(section) => (
            <Show when={section.items.some((def) => matchesCustom(def))}>
              <div>
                <GroupLabel>{section.group}</GroupLabel>
                <SettingCard>
                  <div class="divide-y divide-line">
                    <For each={section.items}>
                      {(def) => {
                        const binding = (): string => hotkeyStore.bindingFor(def.id);
                        const isRecording = (): boolean => recordingId() === def.id;
                        const customized = (): boolean => hotkeyStore.isCustomized(def.id);
                        const overlaps = createMemo(() => {
                          const current = binding();
                          return current === '' ? [] : hotkeyStore.findOverlaps(current, def.id);
                        });
                        const actionConflicts = createMemo((): readonly HotkeyDefinition[] =>
                          overlaps().flatMap((o) => (o.kind === 'action' ? [o.action] : [])),
                        );
                        const builtinConflicts = createMemo((): readonly BuiltinHotkeyEntry[] =>
                          overlaps().flatMap((o) => (o.kind === 'builtin' ? [o.builtin] : [])),
                        );
                        const hasOverlap = (): boolean => overlaps().length > 0;

                        return (
                          <Show when={matchesCustom(def)}>
                            <div
                              data-search-match={normalizedFilter() !== '' ? 'true' : undefined}
                              class={cn(
                                'flex items-center justify-between gap-4 px-4 py-3',
                                searchRowClass(normalizedFilter(), normalizedFilter() !== ''),
                              )}
                            >
                              <div class="min-w-0 flex-1">
                                <div class="flex flex-wrap items-center gap-2">
                                  <span class="text-body text-fg">
                                    <HighlightText text={def.label} query={normalizedFilter()} />
                                  </span>
                                  <Show when={def.scope === 'chats'}>
                                    <Badge variant="neutral">Chats</Badge>
                                  </Show>
                                  <Show when={customized()}>
                                    <Badge variant="info">Custom</Badge>
                                  </Show>
                                  <Show when={hasOverlap()}>
                                    <Badge variant="warning">Overlap</Badge>
                                  </Show>
                                </div>
                                <Show when={actionConflicts().length > 0}>
                                  <div class="mt-1 flex flex-wrap items-center gap-2 text-meta text-warning">
                                    <span>
                                      Overlaps with{' '}
                                      {actionConflicts()
                                        .map((c) => c.label)
                                        .join(', ')}
                                    </span>
                                    <Button
                                      variant="ghost"
                                      size="sm"
                                      data-testid={`hotkey-resolve-${def.id}`}
                                      onClick={() => {
                                        for (const other of actionConflicts()) {
                                          hotkeyStore.unbind(other.id);
                                        }
                                      }}
                                      class="h-5 px-1.5 text-meta text-warning hover:text-fg"
                                    >
                                      Unbind other
                                    </Button>
                                  </div>
                                </Show>
                                <Show when={builtinConflicts().length > 0}>
                                  <p class="mt-1 text-meta text-warning">
                                    Overlaps built-in:{' '}
                                    {builtinConflicts()
                                      .map((b) => b.label)
                                      .join(', ')}
                                  </p>
                                </Show>
                              </div>

                              <div
                                data-testid={`hotkey-controls-${def.id}`}
                                class="grid shrink-0 grid-cols-[9.5rem_1.75rem_1.75rem] items-center gap-1.5"
                              >
                                <Button
                                  variant="outline"
                                  size="sm"
                                  data-testid={`hotkey-record-${def.id}`}
                                  aria-pressed={isRecording()}
                                  aria-label={`Change shortcut for ${def.label}`}
                                  onClick={() => startRecording(def.id)}
                                  class={cn(
                                    'h-7 w-full justify-center gap-1.5 px-2.5 text-code',
                                    recordButtonToneClass(isRecording(), hasOverlap()),
                                  )}
                                >
                                  <Show
                                    when={isRecording()}
                                    fallback={
                                      <Show
                                        when={binding() !== ''}
                                        fallback={<span class="font-sans text-muted">Unbound</span>}
                                      >
                                        <Show when={hasOverlap()}>
                                          <span
                                            class="i-mdi-alert-outline size-3.5 shrink-0"
                                            aria-hidden="true"
                                          />
                                        </Show>
                                        <HotkeyKbd
                                          variant="inline"
                                          hotkey={def.id}
                                          class="truncate"
                                        >
                                          <HighlightText
                                            text={hotkeyStore.format(def.id)}
                                            query={normalizedFilter()}
                                          />
                                        </HotkeyKbd>
                                      </Show>
                                    }
                                  >
                                    <span class="truncate">{recordingPreview()}</span>
                                  </Show>
                                </Button>

                                <div class="flex size-7 items-center justify-center">
                                  <Show when={!isRecording() && binding() !== ''}>
                                    <IconButton
                                      icon="i-mdi-close"
                                      label={`Clear ${def.label}`}
                                      onClick={() => hotkeyStore.unbind(def.id)}
                                    />
                                  </Show>
                                </div>

                                <div class="flex size-7 items-center justify-center">
                                  <Show when={!isRecording() && customized()}>
                                    <IconButton
                                      icon="i-mdi-restore"
                                      label={`Reset ${def.label}`}
                                      onClick={() => hotkeyStore.resetAction(def.id)}
                                    />
                                  </Show>
                                </div>
                              </div>
                            </div>
                          </Show>
                        );
                      }}
                    </For>
                  </div>
                </SettingCard>
              </div>
            </Show>
          )}
        </For>

        <Show when={!onlyOverlaps() && visibleBuiltinGroups().length > 0}>
          <div class="border-t border-line pt-4">
            <div class="mb-3 flex items-center justify-between px-1">
              <SectionLabel as="p">Built-in Reference</SectionLabel>
              <span class="text-meta text-muted">Read-only</span>
            </div>
            <div class="flex flex-col gap-6">
              <For each={visibleBuiltinGroups()}>
                {(group) => (
                  <div>
                    <GroupLabel>{group.title}</GroupLabel>
                    <SettingCard>
                      <dl class="divide-y divide-line">
                        <For each={group.entries}>
                          {(entry) => (
                            <div
                              data-search-match={normalizedFilter() !== '' ? 'true' : undefined}
                              class={cn(
                                'flex items-center justify-between gap-4 px-4 py-3',
                                searchRowClass(normalizedFilter(), normalizedFilter() !== ''),
                              )}
                            >
                              <dt class="text-body text-fg">
                                <HighlightText text={entry.action} query={normalizedFilter()} />
                              </dt>
                              <dd class="rounded-control bg-raised px-2 py-1 text-code text-fg">
                                <HighlightText text={entry.keys} query={normalizedFilter()} />
                              </dd>
                            </div>
                          )}
                        </For>
                      </dl>
                    </SettingCard>
                  </div>
                )}
              </For>
            </div>
          </div>
        </Show>

        <Show
          when={!hasAnyCustomMatch() && (onlyOverlaps() || visibleBuiltinGroups().length === 0)}
        >
          <p class="px-1 py-6 text-center text-body text-muted">
            {onlyOverlaps() && normalizedFilter() === ''
              ? 'No overlapping shortcuts.'
              : `No shortcuts match “${filterText()}”.`}
          </p>
        </Show>
      </div>
    </section>
  );
}
