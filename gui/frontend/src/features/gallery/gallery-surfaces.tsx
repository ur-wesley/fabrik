import { For, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { GallerySection, GalleryCell, GalleryRow } from './gallery-shared';

interface SurfaceSample {
  readonly cls: string;
  readonly note: string;
  readonly radius: string;
}

const SURFACES: readonly SurfaceSample[] = [
  { cls: 'surface-floating', note: 'menus, popovers, tooltips', radius: 'rounded-floating' },
  { cls: 'surface-dialog', note: 'dialogs and sheets', radius: 'rounded-dialog' },
  { cls: 'surface-toolbar', note: 'toolbars and pills', radius: 'rounded-control' },
  { cls: 'surface-banner', note: 'banners only', radius: 'rounded-card' },
  { cls: 'surface-card', note: 'flat cards, no blur', radius: 'rounded-card' },
];

interface SwatchSample {
  readonly name: string;
  readonly bg: string;
}

const SWATCHES: readonly SwatchSample[] = [
  { name: 'base', bg: 'bg-base' },
  { name: 'panel', bg: 'bg-panel' },
  { name: 'raised', bg: 'bg-raised' },
  { name: 'glass', bg: 'bg-glass' },
  { name: 'card', bg: 'bg-card' },
  { name: 'field', bg: 'bg-field' },
  { name: 'pop', bg: 'bg-pop' },
  { name: 'accent', bg: 'bg-accent' },
  { name: 'accent-bg', bg: 'bg-accent-bg' },
  { name: 'btn-primary', bg: 'bg-btn-primary' },
  { name: 'scrim', bg: 'bg-scrim' },
  { name: 'success', bg: 'bg-success' },
  { name: 'success-bg', bg: 'bg-success-bg' },
  { name: 'warning', bg: 'bg-warning' },
  { name: 'warning-bg', bg: 'bg-warning-bg' },
  { name: 'danger', bg: 'bg-danger' },
  { name: 'danger-bg', bg: 'bg-danger-bg' },
  { name: 'purple', bg: 'bg-purple' },
  { name: 'purple-bg', bg: 'bg-purple-bg' },
  { name: 'info', bg: 'bg-info' },
];

const INK_SAMPLES: readonly { readonly name: string; readonly cls: string }[] = [
  { name: 'text-fg', cls: 'text-fg' },
  { name: 'text-muted', cls: 'text-muted' },
  { name: 'text-field-ph', cls: 'text-field-ph' },
  { name: 'text-accent-text', cls: 'text-accent-text' },
  { name: 'text-danger-fg', cls: 'text-danger-fg' },
  { name: 'text-success', cls: 'text-success' },
  { name: 'text-warning', cls: 'text-warning' },
  { name: 'text-purple', cls: 'text-purple' },
  { name: 'text-info', cls: 'text-info' },
];

const LINE_SAMPLES: readonly { readonly name: string; readonly cls: string }[] = [
  { name: 'border-line', cls: 'border-line' },
  { name: 'border-line-subtle', cls: 'border-line-subtle' },
  { name: 'border-accent-border', cls: 'border-accent-border' },
  { name: 'border-card-line', cls: 'border-card-line' },
];

function SurfaceSamples(): JSX.Element {
  return (
    <GalleryRow label="Surface utilities (on an accent wash so the glass reads)">
      <div class="flex w-full flex-wrap gap-4 rounded-card bg-accent/12 p-4">
        <For each={SURFACES}>
          {(surface) => (
            <GalleryCell caption={`${surface.cls}: ${surface.note}`}>
              <div
                class={cn(
                  surface.cls,
                  surface.radius,
                  'flex h-16 w-48 items-center justify-center text-meta text-fg',
                )}
              >
                Sample
              </div>
            </GalleryCell>
          )}
        </For>
      </div>
    </GalleryRow>
  );
}

function Swatch(props: { readonly name: string; readonly bg: string }): JSX.Element {
  return (
    <div class="flex flex-col gap-1">
      <div class={cn('h-10 w-full rounded-control border border-line-subtle', props.bg)} />
      <span class="text-code text-muted">{props.name}</span>
    </div>
  );
}

function ColorSwatches(): JSX.Element {
  return (
    <GalleryRow label="Color tokens (background)">
      <div class="grid w-full grid-cols-2 gap-3 sm:grid-cols-4 md:grid-cols-5">
        <For each={SWATCHES}>{(swatch) => <Swatch name={swatch.name} bg={swatch.bg} />}</For>
      </div>
    </GalleryRow>
  );
}

function InkSwatches(): JSX.Element {
  return (
    <GalleryRow label="Color tokens (text and border)">
      <div class="grid w-full grid-cols-2 gap-3 sm:grid-cols-4 md:grid-cols-5">
        <For each={INK_SAMPLES}>
          {(ink) => (
            <div class="flex flex-col gap-1">
              <span class={cn('text-body-strong', ink.cls)}>Aa Sample</span>
              <span class="text-code text-muted">{ink.name}</span>
            </div>
          )}
        </For>
        <For each={LINE_SAMPLES}>
          {(line) => (
            <div class="flex flex-col gap-1">
              <div class={cn('h-10 w-full rounded-control border-2', line.cls)} />
              <span class="text-code text-muted">{line.name}</span>
            </div>
          )}
        </For>
      </div>
    </GalleryRow>
  );
}

export function GalleryColors(): JSX.Element {
  return (
    <GallerySection id="gallery-colors" title="Surfaces and color tokens">
      <SurfaceSamples />
      <ColorSwatches />
      <InkSwatches />
    </GallerySection>
  );
}
