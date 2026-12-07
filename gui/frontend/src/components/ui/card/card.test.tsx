import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import * as CardExports from './index';
import { Card } from './card';
import { CardContent } from './card-content';
import { CardDescription } from './card-description';
import { CardFooter } from './card-footer';
import { CardHeader } from './card-header';
import { CardTitle } from './card-title';

function mount(view: () => unknown): { host: HTMLElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(view as () => ReturnType<typeof Card>, host);
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

describe('Card compound primitives', () => {
  test('index re-exports every part of the compound', () => {
    expect(CardExports.Card).toBe(Card);
    expect(CardExports.CardHeader).toBe(CardHeader);
    expect(CardExports.CardTitle).toBe(CardTitle);
    expect(CardExports.CardDescription).toBe(CardDescription);
    expect(CardExports.CardContent).toBe(CardContent);
    expect(CardExports.CardFooter).toBe(CardFooter);
  });

  test('Card renders a surface div with card tokens and merges a caller class', () => {
    const { host, dispose } = mount(() => (
      <Card class="p-4" data-testid="card-root">
        <span>body</span>
      </Card>
    ));
    try {
      const el = host.firstElementChild;
      expect(el?.tagName).toBe('DIV');
      expect(el?.classList.contains('surface-card')).toBe(true);
      expect(el?.classList.contains('rounded-card')).toBe(true);
      expect(el?.classList.contains('text-card-fg')).toBe(true);
      // tailwind-merge: the caller's p-4 overrides the default p-1.5.
      expect(el?.classList.contains('p-4')).toBe(true);
      expect(el?.classList.contains('p-1.5')).toBe(false);
      expect(el?.getAttribute('data-testid')).toBe('card-root');
      expect(el?.textContent).toBe('body');
    } finally {
      dispose();
    }
  });

  test('CardHeader stacks children with bottom padding', () => {
    const { host, dispose } = mount(() => <CardHeader>head</CardHeader>);
    try {
      const el = host.firstElementChild;
      expect(el?.classList.contains('flex')).toBe(true);
      expect(el?.classList.contains('flex-col')).toBe(true);
      expect(el?.classList.contains('pb-2')).toBe(true);
      expect(el?.textContent).toBe('head');
    } finally {
      dispose();
    }
  });

  test('CardTitle renders an h3 with title typography and forwards attributes', () => {
    const { host, dispose } = mount(() => (
      <CardTitle id="card-title" class="truncate">
        Usage
      </CardTitle>
    ));
    try {
      const el = host.querySelector('h3');
      expect(el).not.toBeNull();
      expect(el?.id).toBe('card-title');
      expect(el?.classList.contains('text-title')).toBe(true);
      expect(el?.classList.contains('text-card-fg')).toBe(true);
      expect(el?.classList.contains('truncate')).toBe(true);
      expect(el?.textContent).toBe('Usage');
    } finally {
      dispose();
    }
  });

  test('CardDescription renders a paragraph with meta typography', () => {
    const { host, dispose } = mount(() => <CardDescription>Last 7 days</CardDescription>);
    try {
      const el = host.querySelector('p');
      expect(el).not.toBeNull();
      expect(el?.classList.contains('text-meta')).toBe(true);
      expect(el?.textContent).toBe('Last 7 days');
    } finally {
      dispose();
    }
  });

  test('CardContent drops top padding so it sits under the header', () => {
    const { host, dispose } = mount(() => <CardContent class="gap-2">content</CardContent>);
    try {
      const el = host.firstElementChild;
      expect(el?.classList.contains('pt-0')).toBe(true);
      expect(el?.classList.contains('gap-2')).toBe(true);
      expect(el?.textContent).toBe('content');
    } finally {
      dispose();
    }
  });

  test('CardFooter draws a card-line top border and merges a caller class', () => {
    const { host, dispose } = mount(() => <CardFooter class="justify-end">actions</CardFooter>);
    try {
      const el = host.firstElementChild;
      expect(el?.classList.contains('flex')).toBe(true);
      expect(el?.classList.contains('items-center')).toBe(true);
      expect(el?.classList.contains('border-t')).toBe(true);
      expect(el?.classList.contains('border-card-line')).toBe(true);
      expect(el?.classList.contains('justify-end')).toBe(true);
    } finally {
      dispose();
    }
  });

  test('composed card keeps parts in document order', () => {
    const { host, dispose } = mount(() => (
      <Card>
        <CardHeader>
          <CardTitle>Title</CardTitle>
          <CardDescription>Desc</CardDescription>
        </CardHeader>
        <CardContent>Body</CardContent>
        <CardFooter>Foot</CardFooter>
      </Card>
    ));
    try {
      const text = Array.from(host.querySelectorAll('h3, p, div'))
        .map((el) => el.textContent?.trim())
        .filter((t) => t !== '' && t !== undefined);
      expect(text.indexOf('Title')).toBeLessThan(text.indexOf('Desc'));
      expect(host.textContent).toBe('TitleDescBodyFoot');
    } finally {
      dispose();
    }
  });
});
