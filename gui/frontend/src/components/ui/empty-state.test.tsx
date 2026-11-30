import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { EmptyState } from './empty-state';

let dispose: (() => void) | undefined;
let host: HTMLElement | undefined;

function mount(view: () => unknown): HTMLElement {
  host = document.createElement('div');
  document.body.appendChild(host);
  dispose = render(view as () => ReturnType<typeof EmptyState>, host);
  return host;
}

afterEach(() => {
  dispose?.();
  host?.remove();
  dispose = undefined;
  host = undefined;
});

describe('EmptyState', () => {
  test('default variant renders a centered column with icon tile, title and hint', () => {
    const root = mount(() => (
      <EmptyState
        icon="i-mdi-inbox-outline"
        title="No issues yet"
        hint="Create one to get started."
        data-testid="es"
      />
    ));
    const el = root.querySelector<HTMLElement>('[data-testid="es"]');
    expect(el?.classList.contains('flex-col')).toBe(true);
    expect(el?.classList.contains('text-center')).toBe(true);
    expect(el?.classList.contains('py-10')).toBe(true);
    const tile = el?.querySelector<HTMLElement>('.rounded-pill');
    expect(tile?.classList.contains('size-10')).toBe(true);
    const icon = tile?.querySelector<HTMLElement>('span');
    expect(icon?.classList.contains('i-mdi-inbox-outline')).toBe(true);
    expect(icon?.getAttribute('aria-hidden')).toBe('true');
    const title = el?.querySelector<HTMLElement>('p.text-title');
    expect(title?.textContent).toBe('No issues yet');
    expect(el?.querySelector('p.text-meta')?.textContent).toBe('Create one to get started.');
  });

  test('renders the action slot below the text', () => {
    const root = mount(() => (
      <EmptyState title="Nothing here" action={<button type="button">Add</button>} />
    ));
    expect(root.querySelector('button')?.textContent).toBe('Add');
  });

  test('omits icon, hint and action when not provided', () => {
    const root = mount(() => <EmptyState title="Empty" />);
    expect(root.querySelector('[aria-hidden="true"]')).toBeNull();
    expect(root.querySelector('.text-meta')).toBeNull();
    expect(root.querySelector('button')).toBeNull();
    expect(root.textContent).toBe('Empty');
  });

  test('compact variant is a single left-aligned row with a small icon', () => {
    const root = mount(() => (
      <EmptyState variant="compact" icon="i-mdi-comment-outline" title="No comments yet." />
    ));
    const el = root.querySelector<HTMLElement>('div');
    expect(el?.classList.contains('flex')).toBe(true);
    expect(el?.classList.contains('items-center')).toBe(true);
    expect(el?.classList.contains('flex-col')).toBe(false);
    expect(el?.classList.contains('text-meta')).toBe(true);
    expect(el?.classList.contains('py-2')).toBe(true);
    expect(root.querySelector('.rounded-pill')).toBeNull();
    const icon = root.querySelector<HTMLElement>('[aria-hidden="true"]');
    expect(icon?.classList.contains('size-4')).toBe(true);
    expect(el?.textContent).toBe('No comments yet.');
  });

  test('custom class is merged onto the root', () => {
    const root = mount(() => <EmptyState title="x" class="bg-red-500" />);
    expect(root.querySelector('div')?.classList.contains('bg-red-500')).toBe(true);
  });
});
