import { For, type JSX } from 'solid-js';
import { PaneHeader } from '../../components/ui/pane-header';
import { SegmentedControl } from '../../components/ui/segmented-control';
import { isThemePref, resolvedTheme, setThemePref, themePref } from '../../lib/theme';
import { GalleryButtons } from './gallery-buttons';
import { GalleryColors } from './gallery-surfaces';
import { GalleryData } from './gallery-data';
import { GalleryFeedback } from './gallery-feedback';
import { GalleryFields } from './gallery-fields';
import { GalleryHints } from './gallery-hints';
import { GalleryMenus } from './gallery-menus';
import { GalleryNavigation } from './gallery-navigation';
import { GalleryOverlays } from './gallery-overlays';
import { GalleryTypography } from './gallery-typography';

/**
 * Dev-only UI gallery: every ui/ primitive, variant and state on one page.
 * Mounted at `#/gallery` only when `import.meta.env.DEV` (see `router.tsx`).
 */

const THEME_OPTIONS = [
  { value: 'system', label: 'System' },
  { value: 'light', label: 'Light' },
  { value: 'dark', label: 'Dark' },
];

const SECTION_LINKS: readonly { readonly id: string; readonly label: string }[] = [
  { id: 'gallery-buttons', label: 'Buttons' },
  { id: 'gallery-fields', label: 'Fields' },
  { id: 'gallery-feedback', label: 'Feedback' },
  { id: 'gallery-hints', label: 'Hints' },
  { id: 'gallery-navigation', label: 'Navigation' },
  { id: 'gallery-overlays', label: 'Overlays' },
  { id: 'gallery-menus', label: 'Menus' },
  { id: 'gallery-data', label: 'Data' },
  { id: 'gallery-typography', label: 'Type' },
  { id: 'gallery-colors', label: 'Colors' },
];

/** Scrolls inside the gallery's own scroll container; `href="#…"` would collide with the hash router. */
function scrollToSection(id: string): void {
  document.getElementById(id)?.scrollIntoView({ block: 'start' });
}

function ThemeToggle(): JSX.Element {
  return (
    <div class="flex items-center gap-2">
      <span class="text-meta text-muted">Showing {resolvedTheme()}</span>
      <SegmentedControl
        size="sm"
        aria-label="Gallery theme"
        options={THEME_OPTIONS}
        value={themePref()}
        onChange={(value) => {
          if (isThemePref(value)) {
            setThemePref(value);
          }
        }}
      />
    </div>
  );
}

export function GalleryView(): JSX.Element {
  return (
    <div
      data-testid="ui-gallery"
      class="flex h-full min-h-0 w-full min-w-0 flex-1 flex-col overflow-hidden bg-base text-fg"
    >
      <PaneHeader
        variant="toolbar"
        title="UI gallery"
        subtitle="Dev and mock only"
        actions={<ThemeToggle />}
      />
      <nav
        aria-label="Gallery sections"
        class="flex flex-wrap gap-1 border-b border-line-subtle px-3 py-1.5"
      >
        <For each={SECTION_LINKS}>
          {(link) => (
            // guard-allow raw-button: in-page section jump link, styled as inline text
            <button
              type="button"
              class="rounded-control px-2 text-meta text-muted hover:bg-fg/6 hover:text-fg"
              onClick={() => scrollToSection(link.id)}
            >
              {link.label}
            </button>
          )}
        </For>
      </nav>
      <div class="flex min-h-0 flex-1 flex-col gap-6 overflow-y-auto p-4">
        <GalleryButtons />
        <GalleryFields />
        <GalleryFeedback />
        <GalleryHints />
        <GalleryNavigation />
        <GalleryOverlays />
        <GalleryMenus />
        <GalleryData />
        <GalleryTypography />
        <GalleryColors />
      </div>
    </div>
  );
}
