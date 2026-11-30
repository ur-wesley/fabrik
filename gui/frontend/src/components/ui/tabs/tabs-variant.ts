import { type Accessor, createContext, useContext } from 'solid-js';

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
    '-mb-px h-control-lg border-b-2 border-transparent px-2.5 text-body-strong text-muted hover:text-fg data-[selected]:border-accent data-[selected]:text-fg',
  pill: 'h-control-md rounded-control px-2.5 text-meta text-muted hover:text-fg data-[selected]:bg-segment-active data-[selected]:text-fg data-[selected]:shadow-xs data-[selected]:ring-1 data-[selected]:ring-line',
};

export const TABS_TRIGGER_BASE_CLASS =
  'inline-flex cursor-pointer items-center justify-center gap-1.5 whitespace-nowrap transition-fast focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-accent disabled:cursor-not-allowed disabled:opacity-50';
