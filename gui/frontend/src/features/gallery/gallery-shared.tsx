import type { JSX } from 'solid-js';
import { SectionLabel } from '../../components/ui/section-label';

export interface GallerySectionProps {
  readonly id: string;
  readonly title: string;
  readonly children: JSX.Element;
}

/** One gallery section: an h2 heading over a stack of sample rows. */
export function GallerySection(props: GallerySectionProps): JSX.Element {
  return (
    <section
      id={props.id}
      aria-labelledby={`${props.id}-heading`}
      data-gallery-section={props.id}
      class="flex flex-col gap-4 border-t border-line-subtle pt-5"
    >
      <SectionLabel as="h2" id={`${props.id}-heading`} class="text-fg">
        {props.title}
      </SectionLabel>
      {props.children}
    </section>
  );
}

export interface GalleryRowProps {
  readonly label: string;
  readonly children: JSX.Element;
}

/** A captioned block of samples that wraps on narrow widths. */
export function GalleryRow(props: GalleryRowProps): JSX.Element {
  return (
    <div class="flex flex-col gap-1.5">
      <p class="text-label">{props.label}</p>
      <div class="flex flex-wrap items-center gap-2">{props.children}</div>
    </div>
  );
}

export interface GalleryLineProps {
  readonly label: string;
  readonly children: JSX.Element;
}

/** A row with a fixed-width caption column, used for variant x size matrices. */
export function GalleryLine(props: GalleryLineProps): JSX.Element {
  return (
    <div class="flex flex-wrap items-center gap-2">
      <span class="w-24 shrink-0 text-code text-muted">{props.label}</span>
      {props.children}
    </div>
  );
}

export interface GalleryCellProps {
  readonly caption: string;
  readonly children: JSX.Element;
}

/** A sample with a small caption above it. */
export function GalleryCell(props: GalleryCellProps): JSX.Element {
  return (
    <div class="flex min-w-0 flex-col items-start gap-1">
      <span class="text-meta">{props.caption}</span>
      {props.children}
    </div>
  );
}
