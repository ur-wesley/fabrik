import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { PaneHeader } from './pane-header';

let dispose: (() => void) | undefined;
let host: HTMLElement | undefined;

function mount(view: () => unknown): HTMLElement {
  host = document.createElement('div');
  document.body.appendChild(host);
  dispose = render(view as () => ReturnType<typeof PaneHeader>, host);
  return host;
}

afterEach(() => {
  dispose?.();
  host?.remove();
  dispose = undefined;
  host = undefined;
});

describe('PaneHeader', () => {
  test('default variant uses the fixed pane-header height and hairline border', () => {
    const root = mount(() => <PaneHeader title="Issues" data-testid="hdr" />);
    const el = root.querySelector<HTMLElement>('[data-testid="hdr"]');
    expect(el).not.toBeNull();
    expect(el?.classList.contains('h-pane-header')).toBe(true);
    expect(el?.classList.contains('border-b')).toBe(true);
    expect(el?.classList.contains('border-line')).toBe(true);
    expect(el?.classList.contains('bg-transparent')).toBe(false);
  });

  test('toolbar variant uses min height and wraps instead of a fixed height', () => {
    const root = mount(() => <PaneHeader variant="toolbar" data-testid="hdr" />);
    const el = root.querySelector<HTMLElement>('[data-testid="hdr"]');
    expect(el?.classList.contains('min-h-pane-header')).toBe(true);
    expect(el?.classList.contains('flex-wrap')).toBe(true);
    expect(el?.classList.contains('h-pane-header')).toBe(false);
  });

  test('renders title, subtitle, children and actions in order', () => {
    const root = mount(() => (
      <PaneHeader
        leading={<span data-testid="lead">L</span>}
        title="Title"
        subtitle="Sub"
        actions={<button type="button">Act</button>}
      >
        <span data-testid="mid">Mid</span>
      </PaneHeader>
    ));
    expect(root.textContent).toBe('LTitleSubMidAct');
    const title = root.querySelector('span.text-title');
    expect(title?.classList.contains('truncate')).toBe(true);
    expect(root.querySelector('span.text-meta')?.textContent).toBe('Sub');
    const actions = root.querySelector('div.ml-auto');
    expect(actions?.querySelector('button')?.textContent).toBe('Act');
  });

  test('supports subtle and none dividers', () => {
    const root = mount(() => (
      <>
        <PaneHeader title="Subtle" divider="subtle" data-testid="subtle" />
        <PaneHeader title="None" divider="none" data-testid="none" />
      </>
    ));
    const subtle = root.querySelector<HTMLElement>('[data-testid="subtle"]');
    const none = root.querySelector<HTMLElement>('[data-testid="none"]');
    expect(subtle?.classList.contains('border-line-subtle')).toBe(true);
    expect(none?.classList.contains('border-b')).toBe(false);
  });

  test('omits empty slots', () => {
    const root = mount(() => <PaneHeader />);
    expect(root.querySelector('.ml-auto')).toBeNull();
    expect(root.querySelector('.text-title')).toBeNull();
  });
});
