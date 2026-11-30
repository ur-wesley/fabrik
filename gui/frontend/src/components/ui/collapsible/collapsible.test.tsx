import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { CollapsibleContent, CollapsibleRoot, CollapsibleTrigger, Disclosure } from './index';

describe('themed collapsible primitives', () => {
  test('root, trigger and content render with themed classes', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <CollapsibleRoot defaultOpen>
          <CollapsibleTrigger>Details</CollapsibleTrigger>
          <CollapsibleContent>Hidden body</CollapsibleContent>
        </CollapsibleRoot>
      ),
      host,
    );
    try {
      const trigger = host.querySelector('button');
      expect(trigger).not.toBeNull();
      expect(trigger?.textContent).toBe('Details');
      for (const token of ['focus-visible:ring-2', 'focus-visible:ring-accent']) {
        expect(trigger?.className.split(/\s+/)).toContain(token);
      }
      expect(host.textContent).toContain('Hidden body');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('Disclosure renders summary and chevron with standard focus ring', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <Disclosure summary={<span>Summary text</span>} defaultOpen>
          <p>Disclosure body</p>
        </Disclosure>
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('Summary text');
      expect(host.textContent).toContain('Disclosure body');
      const trigger = host.querySelector('button');
      expect(trigger?.className.split(/\s+/)).toContain('focus-visible:ring-accent');
      expect(host.querySelector('.i-mdi-chevron-up, .i-mdi-chevron-down')).not.toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });
});
