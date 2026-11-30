import { For, type JSX } from 'solid-js';
import { Tabs, TabsList, TabsTrigger } from '../../components/ui/tabs';
import { cn } from '../../lib/utils';
import { providerIconClass, providerShortLabel, type ModelPickerOption } from './model-picker-data';

export type ModelPickerRailTab = 'favorites' | 'provider';

/** Tab value for the favorites rail item; cannot collide with a provider value. */
const FAVORITES_TAB_VALUE = '__model-picker-favorites__';

const RAIL_LIST_CLASS =
  'flex w-10 shrink-0 flex-col items-stretch gap-1 border-b-0 border-r border-line bg-panel/40 p-1';

const RAIL_TRIGGER_CLASS =
  'mb-0 h-8 w-full rounded-control border-b-0 border-l-2 border-transparent px-0 text-muted hover:bg-panel hover:text-fg data-[selected]:border-accent data-[selected]:bg-field data-[selected]:text-fg disabled:opacity-40';

export interface ModelPickerProviderTabsProps {
  readonly railTab: ModelPickerRailTab;
  readonly onRailTabChange: (tab: ModelPickerRailTab) => void;
  readonly provider: string;
  readonly providerLocked: boolean;
  readonly providerOptions: readonly ModelPickerOption[];
  readonly onProviderChange: (value: string) => void;
  readonly onResetQuery: () => void;
}

/**
 * Vertical category rail (favorites + one tab per ACP provider) built on the shared
 * Tabs primitive. Arrow-key navigation comes from Kobalte.
 */
export function ModelPickerProviderTabs(props: ModelPickerProviderTabsProps): JSX.Element {
  const selectedValue = (): string =>
    props.railTab === 'favorites' ? FAVORITES_TAB_VALUE : props.provider;

  const isLockedOut = (value: string): boolean => props.providerLocked && value !== props.provider;

  const handleChange = (value: string): void => {
    if (value === FAVORITES_TAB_VALUE) {
      props.onRailTabChange('favorites');
      props.onResetQuery();
      return;
    }
    if (isLockedOut(value)) {
      return;
    }
    props.onRailTabChange('provider');
    if (value !== props.provider) {
      props.onProviderChange(value);
    }
    props.onResetQuery();
  };

  return (
    <Tabs
      value={selectedValue()}
      onChange={handleChange}
      orientation="vertical"
      class="flex min-h-0 shrink-0"
    >
      <TabsList class={RAIL_LIST_CLASS}>
        <TabsTrigger
          value={FAVORITES_TAB_VALUE}
          title="Favorites"
          tipPlacement="right"
          class={RAIL_TRIGGER_CLASS}
        >
          <span class="i-mdi-star size-4" aria-hidden="true" />
          <span class="sr-only">Favorites</span>
        </TabsTrigger>
        <For each={props.providerOptions}>
          {(opt) => (
            <TabsTrigger
              value={opt.value}
              disabled={isLockedOut(opt.value)}
              title={
                isLockedOut(opt.value)
                  ? `Provider locked to ${providerShortLabel(props.provider)}`
                  : opt.label
              }
              tipPlacement="right"
              class={RAIL_TRIGGER_CLASS}
            >
              <span class={cn(providerIconClass(opt.value), 'size-4')} aria-hidden="true" />
              <span class="sr-only">{opt.label}</span>
            </TabsTrigger>
          )}
        </For>
      </TabsList>
    </Tabs>
  );
}
