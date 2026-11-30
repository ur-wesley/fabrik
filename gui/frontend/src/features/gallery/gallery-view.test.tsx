import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { GalleryView } from './gallery-view';

const EXPECTED_HEADINGS: readonly string[] = [
  'Buttons',
  'Fields and form controls',
  'Badges, status and feedback',
  'Tooltips and keyboard hints',
  'Tabs, segmented controls and pane headers',
  'Popovers, dialogs and command',
  'Dropdown and context menus',
  'Cards and listboxes',
  'Typography and radius',
  'Surfaces and color tokens',
];

let disposeView: (() => void) | undefined;
let host: HTMLElement | undefined;

function mountGallery(): HTMLElement {
  const container = document.createElement('div');
  document.body.appendChild(container);
  host = container;
  disposeView = render(() => <GalleryView />, container);
  return container;
}

afterEach(() => {
  disposeView?.();
  host?.remove();
  disposeView = undefined;
  host = undefined;
});

describe('GalleryView', () => {
  test('renders a heading for every gallery section', () => {
    const root = mountGallery();
    const headings = Array.from(root.querySelectorAll('section[data-gallery-section] > h2')).map(
      (heading) => heading.textContent.trim(),
    );

    for (const expected of EXPECTED_HEADINGS) {
      expect(headings).toContain(expected);
    }
    expect(headings).toHaveLength(EXPECTED_HEADINGS.length);
  });

  test('exposes the theme toggle with System, Light and Dark', () => {
    const root = mountGallery();
    const toggle = root.querySelector('[aria-label="Gallery theme"]');
    expect(toggle).not.toBeNull();
    const text = toggle?.textContent ?? '';
    expect(text).toContain('System');
    expect(text).toContain('Light');
    expect(text).toContain('Dark');
  });
});
