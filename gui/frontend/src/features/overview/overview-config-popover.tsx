import { Popover } from '@kobalte/core/popover';
import { For, Index, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { PopoverBody, PopoverContent, PopoverHeader } from '../../components/ui/popover';
import { RowButton } from '../../components/ui/row-button';
import { cn } from '../../lib/utils';
import {
  useOverviewLayoutStore,
  type OverviewClassicSectionEntry,
  type OverviewPresetId,
  type OverviewSectionId,
} from './overview-layout-store';
import { OVERVIEW_SECTION_META } from './overview-sections';

const FALLBACK_META: (typeof OVERVIEW_SECTION_META)[number] = {
  id: 'files',
  title: 'Files',
  icon: 'i-mdi-folder-outline',
  defaultColumn: 'main',
};
const SECTION_META_BY_ID = new Map<OverviewSectionId, (typeof OVERVIEW_SECTION_META)[number]>(
  OVERVIEW_SECTION_META.map((item) => [item.id, item]),
);

function getSectionMeta(id: OverviewSectionId): (typeof OVERVIEW_SECTION_META)[number] {
  return SECTION_META_BY_ID.get(id) ?? FALLBACK_META;
}

interface PresetOption {
  readonly id: OverviewPresetId;
  readonly label: string;
}

const PRESET_OPTIONS: readonly PresetOption[] = [
  { id: 'default', label: 'Default' },
  { id: 'focus-code', label: 'Focus Code' },
  { id: 'focus-ops', label: 'Focus Ops' },
];

export function OverviewConfigPopover(): JSX.Element {
  const layout = useOverviewLayoutStore();

  const toggleColumn = (entry: OverviewClassicSectionEntry): void => {
    layout.setSectionColumn(entry.id, entry.column === 'main' ? 'side' : 'main');
  };

  return (
    <Popover placement="bottom-end" gutter={6} flip fitViewport overflowPadding={8}>
      <Popover.Trigger
        as={IconButton}
        icon="i-mdi-view-dashboard-edit-outline"
        label="Customize overview layout"
        data-testid="overview-customize-trigger"
        class="size-7 shrink-0"
      />

      <PopoverContent>
        <PopoverHeader
          title="Overview layout"
          actions={
            <Button
              type="button"
              variant="ghost"
              size="sm"
              data-testid="overview-layout-reset"
              onClick={() => layout.resetConfig()}
              class="h-6 px-1.5 text-meta text-muted hover:text-fg"
            >
              Reset
            </Button>
          }
        />
        <PopoverBody>
          <div class="flex shrink-0 flex-col gap-2 pb-2.5">
            <div class="grid grid-cols-2 gap-1 rounded-card bg-panel p-0.5">
              <RowButton
                data-testid="overview-mode-classic"
                aria-pressed={layout.mode() === 'classic'}
                onClick={() => layout.setMode('classic')}
                class={cn(
                  'justify-center cursor-pointer px-2 py-1 text-body-strong transition-colors',
                  layout.mode() === 'classic'
                    ? 'bg-base text-fg shadow-xs'
                    : 'text-muted hover:text-fg',
                )}
              >
                Classic Grid
              </RowButton>
              <RowButton
                data-testid="overview-mode-lattice"
                aria-pressed={layout.mode() === 'lattice'}
                onClick={() => layout.setMode('lattice')}
                class={cn(
                  'justify-center cursor-pointer px-2 py-1 text-body-strong transition-colors',
                  layout.mode() === 'lattice'
                    ? 'bg-base text-fg shadow-xs'
                    : 'text-muted hover:text-fg',
                )}
              >
                Interactive Splits
              </RowButton>
            </div>

            <div class="flex flex-wrap items-center gap-1">
              <span class="mr-1 text-meta text-muted">Presets:</span>
              <For each={PRESET_OPTIONS}>
                {(preset) => (
                  <Button
                    type="button"
                    variant="secondary"
                    size="sm"
                    data-testid={`overview-preset-${preset.id}`}
                    onClick={() => layout.applyPreset(preset.id)}
                    class="h-6 px-2 text-meta"
                  >
                    {preset.label}
                  </Button>
                )}
              </For>
            </div>
          </div>

          <div class="border-t border-line pt-2">
            <div class="mb-1.5 flex items-center justify-between text-meta text-muted">
              <span class="text-body-strong text-fg">Sections</span>
              <span>
                {layout.mode() === 'classic' ? 'Show · Order · Column' : 'Classic grid config'}
              </span>
            </div>
            <ul class="flex max-h-64 flex-col gap-1 overflow-y-auto pr-0.5">
              <Index each={layout.classicSections()}>
                {(entry, index) => {
                  const meta = () => getSectionMeta(entry().id);
                  const isFirst = () => index === 0;
                  const isLast = () => index === layout.classicSections().length - 1;

                  return (
                    <li class="flex items-center justify-between gap-1.5 rounded-control px-1.5 py-1 hover:bg-panel/60">
                      <RowButton
                        data-testid={`overview-section-toggle-${entry().id}`}
                        aria-pressed={entry().visible}
                        onClick={() => layout.toggleSectionVisibility(entry().id)}
                        class="min-w-0 flex-1 cursor-pointer gap-1.5 text-body"
                      >
                        <span
                          class={cn(
                            'size-3.5 shrink-0',
                            entry().visible
                              ? 'i-mdi-checkbox-marked text-accent-text'
                              : 'i-mdi-checkbox-blank-outline text-muted',
                          )}
                          aria-hidden="true"
                        />
                        <span
                          class={cn(meta().icon, 'size-3.5 shrink-0 text-muted')}
                          aria-hidden="true"
                        />
                        <span
                          class={cn(
                            'truncate',
                            entry().visible ? 'font-medium text-fg' : 'text-muted line-through',
                          )}
                        >
                          {meta().title}
                        </span>
                      </RowButton>

                      <div class="flex shrink-0 items-center gap-0.5">
                        <Button
                          variant={entry().column === 'main' ? 'default' : 'ghost'}
                          size="sm"
                          data-testid={`overview-section-col-${entry().id}`}
                          aria-label={`Move ${meta().title} column`}
                          onClick={() => toggleColumn(entry())}
                          class="h-6 px-1.5 text-code"
                        >
                          {entry().column === 'main' ? 'Main' : 'Side'}
                        </Button>
                        <IconButton
                          size="sm"
                          data-testid={`overview-section-up-${entry().id}`}
                          icon="i-mdi-chevron-up"
                          label={`Move ${meta().title} up`}
                          disabled={isFirst()}
                          onClick={() => layout.moveSectionOrder(entry().id, -1)}
                        />
                        <IconButton
                          size="sm"
                          data-testid={`overview-section-down-${entry().id}`}
                          icon="i-mdi-chevron-down"
                          label={`Move ${meta().title} down`}
                          disabled={isLast()}
                          onClick={() => layout.moveSectionOrder(entry().id, 1)}
                        />
                      </div>
                    </li>
                  );
                }}
              </Index>
            </ul>
          </div>
        </PopoverBody>
      </PopoverContent>
    </Popover>
  );
}
