import { For, Show, splitProps, type JSX } from 'solid-js';
import { Tabs, TabsList, TabsTrigger } from '../../../components/ui/tabs';
import { cn } from '../../../lib/utils';
import { CONTEXT_TABS, formatContextBadgeCount, type ContextTab } from './chat-context-tabs';

const RAIL_LIST_CLASS =
  'flex w-9 shrink-0 flex-col items-stretch gap-0.5 overflow-y-auto border-b-0 border-l border-line-subtle bg-panel/40 py-1 no-scrollbar';

/** The tooltip wrapper is the flex item, so every trigger fills the rail width. */
const RAIL_TIP_CLASS = 'flex w-full';

const RAIL_TRIGGER_BASE_CLASS =
  'relative mb-0 h-9 w-full rounded-none border-b-0 border-l-2 border-transparent px-0 text-muted hover:bg-panel hover:text-fg';

/** Split out so an active delegate peer can suppress the highlight while keeping the tab selected. */
const RAIL_TRIGGER_SELECTED_CLASS =
  'data-[selected]:border-accent data-[selected]:bg-field data-[selected]:text-fg';

/** Divider between the workbench group and the thread group. */
const RAIL_SEPARATOR_CLASS = 'mx-auto my-1 h-px w-5 shrink-0 bg-line';

const BADGE_CLASS =
  'pointer-events-none absolute top-1 right-0.5 rounded-pill border px-1 text-2xs leading-tight tabular-nums';

/** Builds and terminal count live work, so they carry the success palette instead of neutral. */
function isLiveBadge(tab: ContextTab): boolean {
  return tab === 'builds' || tab === 'terminal';
}

export interface ChatContextTabRailProps {
  /** Currently selected fixed section (kept valid so Kobalte never fires a fallback selection). */
  readonly selectedTab: ContextTab;
  /** True while a delegate peer tab is active: suppresses the active rail highlight and lets clicking `selectedTab` exit the peer view. */
  readonly peerActive?: boolean;
  readonly badges: Readonly<Partial<Record<ContextTab, number>>>;
  readonly onSelectTab: (tab: ContextTab) => void;
}

/**
 * Icon-only vertical rail for the chat context sidebar, built on the shared Tabs primitive so
 * roving focus and arrow-key navigation keep coming from Kobalte.
 */
export function ChatContextTabRail(props: ChatContextTabRailProps): JSX.Element {
  const [local] = splitProps(props, ['selectedTab', 'peerActive', 'badges', 'onSelectTab']);

  const badgeCount = (tab: ContextTab): number => local.badges[tab] ?? 0;

  const handleChange = (value: string): void => {
    const entry = CONTEXT_TABS.find((candidate) => candidate.id === value);
    if (entry !== undefined && entry.id !== local.selectedTab) {
      local.onSelectTab(entry.id);
    }
  };

  return (
    <Tabs
      orientation="vertical"
      value={local.selectedTab}
      onChange={handleChange}
      class="flex min-h-0 shrink-0"
    >
      <TabsList
        aria-label="Chat context sections"
        data-testid="chat-context-tab-rail"
        class={RAIL_LIST_CLASS}
      >
        <For each={CONTEXT_TABS}>
          {(entry, index) => (
            <>
              <Show when={index() > 0 && CONTEXT_TABS[index() - 1]?.group !== entry.group}>
                <div role="separator" aria-orientation="horizontal" class={RAIL_SEPARATOR_CLASS} />
              </Show>
              <TabsTrigger
                value={entry.id}
                data-testid={`chat-context-tab-${entry.id}`}
                title={
                  badgeCount(entry.id) > 0
                    ? `${entry.label} (${badgeCount(entry.id)})`
                    : entry.label
                }
                kbd={`Mod+${index() + 1}`}
                tipPlacement="left"
                tipTriggerClass={RAIL_TIP_CLASS}
                class={cn(
                  RAIL_TRIGGER_BASE_CLASS,
                  local.peerActive !== true && RAIL_TRIGGER_SELECTED_CLASS,
                )}
                onClick={() => {
                  if (local.peerActive === true && entry.id === local.selectedTab) {
                    local.onSelectTab(entry.id);
                  }
                }}
              >
                <span class={cn(entry.icon, 'size-4 shrink-0')} aria-hidden="true" />
                <span class="sr-only">{entry.label}</span>
                <Show when={badgeCount(entry.id) > 0}>
                  <span
                    data-testid={`chat-context-badge-${entry.id}`}
                    class={cn(
                      BADGE_CLASS,
                      isLiveBadge(entry.id)
                        ? 'border-success/30 bg-success-bg text-success'
                        : 'border-line bg-surface text-muted',
                    )}
                  >
                    {formatContextBadgeCount(badgeCount(entry.id))}
                  </span>
                </Show>
              </TabsTrigger>
            </>
          )}
        </For>
      </TabsList>
    </Tabs>
  );
}
