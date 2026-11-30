import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { Skeleton, SkeletonList } from './skeleton';

let dispose: (() => void) | undefined;
let host: HTMLElement | undefined;

function mount(view: () => unknown): HTMLElement {
  host = document.createElement('div');
  document.body.appendChild(host);
  dispose = render(view as () => ReturnType<typeof Skeleton>, host);
  return host;
}

afterEach(() => {
  dispose?.();
  host?.remove();
  dispose = undefined;
  host = undefined;
});

describe('Skeleton', () => {
  test('line variant is a full-width rounded bar that pulses with reduced-motion guard', () => {
    const root = mount(() => <Skeleton variant="line" data-testid="sk" />);
    const el = root.querySelector<HTMLElement>('span');
    expect(el?.getAttribute('aria-hidden')).toBe('true');
    expect(el?.classList.contains('bg-fg/8')).toBe(true);
    expect(el?.classList.contains('animate-pulse')).toBe(true);
    expect(el?.classList.contains('motion-reduce:animate-none')).toBe(true);
    expect(el?.classList.contains('h-3')).toBe(true);
    expect(el?.classList.contains('w-full')).toBe(true);
    expect(el?.classList.contains('rounded-control')).toBe(true);
  });

  test('block variant uses card radius and accepts a class override', () => {
    const root = mount(() => <Skeleton variant="block" class="h-20" />);
    const el = root.querySelector<HTMLElement>('span');
    expect(el?.classList.contains('rounded-card')).toBe(true);
    expect(el?.classList.contains('h-20')).toBe(true);
    expect(el?.classList.contains('h-3')).toBe(false);
  });

  test('row variant is a row-height flex container with a dot and a line', () => {
    const root = mount(() => <Skeleton variant="row" />);
    const row = root.firstElementChild as HTMLElement;
    expect(row.classList.contains('h-row')).toBe(true);
    expect(row.classList.contains('flex')).toBe(true);
    expect(row.classList.contains('items-center')).toBe(true);
    expect(row.classList.contains('px-2.5')).toBe(true);
    const parts = row.querySelectorAll('span');
    expect(parts.length).toBe(2);
    expect(parts[0]?.classList.contains('size-4')).toBe(true);
    expect(parts[0]?.classList.contains('rounded-pill')).toBe(true);
    expect(parts[1]?.classList.contains('h-3')).toBe(true);
  });
});

describe('SkeletonList', () => {
  test('renders count rows in a busy status region', () => {
    const root = mount(() => <SkeletonList count={4} />);
    const region = root.querySelector<HTMLElement>('[role="status"]');
    expect(region?.getAttribute('aria-label')).toBe('Loading');
    expect(region?.children.length).toBe(4);
    expect(region?.firstElementChild?.classList.contains('h-row')).toBe(true);
  });

  test('accepts a custom accessible label', () => {
    const root = mount(() => <SkeletonList count={1} label="Loading threads" />);
    expect(root.querySelector('[role="status"]')?.getAttribute('aria-label')).toBe(
      'Loading threads',
    );
  });

  test('defaults to three rows', () => {
    const root = mount(() => <SkeletonList />);
    expect(root.querySelector('[role="status"]')?.children.length).toBe(3);
  });

  test('passes variant through to each item', () => {
    const root = mount(() => <SkeletonList count={2} variant="block" />);
    const region = root.querySelector<HTMLElement>('[role="status"]');
    expect(region?.children.length).toBe(2);
    expect(region?.firstElementChild?.classList.contains('rounded-card')).toBe(true);
  });
});
