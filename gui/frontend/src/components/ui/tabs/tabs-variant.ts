import { type Accessor, createContext, useContext } from 'solid-js';
import { DISABLED_CLASS, FOCUS_RING_CLASS } from '../field-classes';

/**
 * `underline` (default) for content tabs: flat triggers with a 2px accent rule under the
 * selected one. `pill` is the segmented look for mode toggles that switch a view or filter.
 */
export type TabsVariant = 'underline' | 'pill';

export const TABS_VARIANT_DEFAULT: TabsVariant = 'underline';

/** Accessor so triggers keep up with a reactive TabsList variant. */
export const TabsVariantContext = createContext<Accessor<TabsVariant>>(() => TABS_VARIANT_DEFAULT);

export function useTabsVariant(): Accessor<TabsVariant> {
  return useContext(TabsVariantContext);
}

export const TABS_LIST_CLASS: Record<TabsVariant, string> = {
  underline: 'inline-flex items-end gap-1 border-b border-line-subtle',
  pill: 'inline-flex items-center gap-0.5 rounded-control bg-fg/6 p-0.5',
};

export const TABS_TRIGGER_CLASS: Record<TabsVariant, string> = {
  underline:
    '-mb-px h-control-lg border-b-2 border-transparent px-2.5 text-body-strong text-muted hover:text-fg data-[selected]:text-fg',
  pill: 'h-control-md rounded-control px-2.5 text-meta text-muted hover:text-fg data-[selected]:text-fg',
};

/**
 * The selected-tab marker is one sliding `Tabs.Indicator` per list (accent rule or segment
 * pill), positioned by Kobalte from the selected trigger. It is hidden for vertical lists,
 * whose triggers carry their own `data-[selected]` styling.
 */
export const TABS_INDICATOR_BASE_CLASS =
  'pointer-events-none absolute left-0 transition-[transform,width] duration-base ease-standard data-[resizing=true]:transition-none data-[orientation=vertical]:hidden';

export const TABS_INDICATOR_CLASS: Record<TabsVariant, string> = {
  underline: '-bottom-px h-0.5 bg-accent',
  pill: 'inset-y-0.5 rounded-control bg-segment-active shadow-xs ring-1 ring-line',
};

/** `relative` keeps triggers painted above the indicator that precedes them in the list. */
export const TABS_TRIGGER_BASE_CLASS = `relative inline-flex cursor-pointer items-center justify-center gap-1.5 whitespace-nowrap transition-fast ${FOCUS_RING_CLASS} ${DISABLED_CLASS}`;
