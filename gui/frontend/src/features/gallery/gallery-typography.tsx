import { For, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { GallerySection, GalleryCell, GalleryRow } from './gallery-shared';

const TEXT_SAMPLES: readonly { readonly cls: string; readonly note: string }[] = [
  { cls: 'text-2xs', note: '9px, tiny badges only' }, // guard-allow no-raw-text-size: specimen intentionally contrasts legacy raw sizes with semantic utilities
  { cls: 'text-xs', note: '12px, chrome and meta' }, // guard-allow no-raw-text-size: specimen intentionally contrasts legacy raw sizes with semantic utilities
  { cls: 'text-sm', note: '13px, default content size' }, // guard-allow no-raw-text-size: specimen intentionally contrasts legacy raw sizes with semantic utilities
  { cls: 'text-base', note: '14px' }, // guard-allow no-raw-text-size: specimen intentionally contrasts legacy raw sizes with semantic utilities
  { cls: 'text-body', note: '13px, default body' },
  { cls: 'text-body-strong', note: '13px, weight 500' },
  { cls: 'text-meta', note: '12px, muted secondary' },
  { cls: 'text-label', note: '12px, uppercase section label' },
  { cls: 'text-title', note: '14px, pane and card titles' },
  { cls: 'text-heading', note: '16px, dialog and page headers' },
  { cls: 'text-code', note: 'mono 12px, ids and paths' },
  { cls: 'text-dense', note: 'condensed 12px, tables' },
];

const RADIUS_SAMPLES: readonly { readonly cls: string; readonly note: string }[] = [
  { cls: 'rounded-control', note: '6px, buttons and fields' },
  { cls: 'rounded-card', note: '8px, cards and rows' },
  { cls: 'rounded-floating', note: '12px, popovers and menus' },
  { cls: 'rounded-dialog', note: '16px, dialogs and sheets' },
  { cls: 'rounded-pill', note: 'pill, badges and dots' },
  { cls: 'rounded-none', note: 'square' },
];

function TypeSpecimens(): JSX.Element {
  return (
    <GalleryRow label="Text utilities">
      <div class="flex w-full flex-col gap-2">
        <For each={TEXT_SAMPLES}>
          {(sample) => (
            <div class="flex flex-wrap items-baseline gap-3">
              <span class="w-36 shrink-0 text-code text-muted">{sample.cls}</span>
              <span class={cn(sample.cls, 'text-fg')}>
                The quick brown fox jumps over the lazy dog
              </span>
              <span class="text-meta text-muted">{sample.note}</span>
            </div>
          )}
        </For>
        <div class="flex flex-wrap items-baseline gap-3">
          <span class="w-36 shrink-0 text-code text-muted">font-semibold</span>
          <span class="text-body font-semibold text-fg">Weight 600 for emphasis</span>
        </div>
        <div class="flex flex-wrap items-baseline gap-3">
          <span class="w-36 shrink-0 text-code text-muted">font-mono</span>
          <span class="text-body font-mono text-fg">ISSUE-0001 src/lib/utils.ts</span>
        </div>
      </div>
    </GalleryRow>
  );
}

function RadiusSpecimens(): JSX.Element {
  return (
    <GalleryRow label="Radius tokens">
      <For each={RADIUS_SAMPLES}>
        {(sample) => (
          <GalleryCell caption={`${sample.cls}: ${sample.note}`}>
            <div class={cn('size-16 border border-line bg-fg/6', sample.cls)} />
          </GalleryCell>
        )}
      </For>
    </GalleryRow>
  );
}

export function GalleryTypography(): JSX.Element {
  return (
    <GallerySection id="gallery-typography" title="Typography and radius">
      <TypeSpecimens />
      <RadiusSpecimens />
    </GallerySection>
  );
}
