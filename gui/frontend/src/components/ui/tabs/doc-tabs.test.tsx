import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { DocTab, DocTabList, DocTabTrigger } from './doc-tabs';
import { docTabClass } from './doc-tab-classes';

describe('document tab strip primitives', () => {
  test('DocTabList renders a tablist strip and DocTab carries tab semantics', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <DocTabList>
          <DocTab active>Board</DocTab>
          <DocTab>Archive</DocTab>
        </DocTabList>
      ),
      host,
    );
    try {
      expect(host.querySelector('[role="tablist"]')).not.toBeNull();
      const tabs = host.querySelectorAll('[role="tab"]');
      expect(tabs.length).toBe(2);
      expect(tabs[0]?.getAttribute('aria-selected')).toBe('true');
      expect(tabs[1]?.getAttribute('aria-selected')).toBe('false');
      expect(tabs[0]?.className).toBe(docTabClass(true));
    } finally {
      dispose();
      host.remove();
    }
  });

  test('DocTabTrigger renders the compound inner label button', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <DocTabTrigger>Chat title</DocTabTrigger>, host);
    try {
      const button = host.querySelector('button');
      expect(button).not.toBeNull();
      for (const token of ['min-w-0', 'flex-1', 'text-left']) {
        expect(button?.className.split(/\s+/)).toContain(token);
      }
      expect(button?.className.split(/\s+/)).toContain('focus-visible:ring-accent');
    } finally {
      dispose();
      host.remove();
    }
  });
});
