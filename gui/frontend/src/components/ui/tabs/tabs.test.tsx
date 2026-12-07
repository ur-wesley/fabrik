import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { Tabs, TabsContent, TabsList, TabsTrigger, type TabsVariant } from './index';

function mount(variant: TabsVariant): { host: HTMLElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <Tabs defaultValue="one">
        <TabsList variant={variant}>
          <TabsTrigger value="one">One</TabsTrigger>
          <TabsTrigger value="two">Two</TabsTrigger>
        </TabsList>
        <TabsContent value="one">First panel</TabsContent>
        <TabsContent value="two">Second panel</TabsContent>
      </Tabs>
    ),
    host,
  );
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

describe('Tabs', () => {
  test('underline list renders one sliding accent indicator ahead of the triggers', () => {
    const { host, dispose } = mount('underline');
    try {
      const list = host.querySelector<HTMLElement>('[role="tablist"]');
      expect(list?.classList.contains('relative')).toBe(true);
      const indicator = list?.firstElementChild;
      expect(indicator?.getAttribute('role')).toBe('presentation');
      expect(indicator?.className.split(/\s+/)).toContain('bg-accent');
      expect(list?.querySelectorAll('[role="presentation"]').length).toBe(1);
      const selected = host.querySelector<HTMLElement>('[role="tab"][data-selected]');
      expect(selected?.textContent).toBe('One');
      expect(selected?.className).not.toContain('data-[selected]:border-accent');
    } finally {
      dispose();
    }
  });

  test('pill list moves the segment surface onto the indicator', () => {
    const { host, dispose } = mount('pill');
    try {
      const indicator = host.querySelector<HTMLElement>('[role="tablist"] > [role="presentation"]');
      expect(indicator?.className.split(/\s+/)).toContain('bg-segment-active');
      for (const tab of Array.from(host.querySelectorAll<HTMLElement>('[role="tab"]'))) {
        expect(tab.className).not.toContain('bg-segment-active');
      }
    } finally {
      dispose();
    }
  });

  test('the selected panel carries the fade-in recipe', () => {
    const { host, dispose } = mount('underline');
    try {
      const panel = host.querySelector<HTMLElement>('[role="tabpanel"]');
      expect(panel?.textContent).toBe('First panel');
      expect(panel?.className.split(/\s+/)).toContain('motion-panel');
    } finally {
      dispose();
    }
  });
});

describe('Tabs prop forwarding', () => {
  test('TabsList, TabsTrigger and TabsContent forward aria and testid attributes', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <Tabs defaultValue="one">
          <TabsList aria-label="Sections" data-testid="tabs-list">
            <TabsTrigger value="one" data-testid="tab-one">
              One
            </TabsTrigger>
          </TabsList>
          <TabsContent value="one" aria-labelledby="tab-one" data-testid="panel-one">
            First panel
          </TabsContent>
        </Tabs>
      ),
      host,
    );
    try {
      expect(host.querySelector('[data-testid="tabs-list"]')?.getAttribute('aria-label')).toBe(
        'Sections',
      );
      expect(host.querySelector('[data-testid="tab-one"]')?.getAttribute('role')).toBe('tab');
      expect(host.querySelector('[data-testid="panel-one"]')?.getAttribute('aria-labelledby')).toBe(
        'tab-one',
      );
    } finally {
      dispose();
      host.remove();
    }
  });

  test('TabsTrigger accepts a title and kbd hint without leaking them onto the button', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <Tabs defaultValue="one">
          <TabsList>
            <TabsTrigger value="one" title="Files" kbd="Mod+4" data-testid="tab-one">
              One
            </TabsTrigger>
          </TabsList>
          <TabsContent value="one">First panel</TabsContent>
        </Tabs>
      ),
      host,
    );
    try {
      const tab = host.querySelector<HTMLElement>('[data-testid="tab-one"]');
      expect(tab?.getAttribute('role')).toBe('tab');
      expect(tab?.textContent).toBe('One');
      expect(tab?.hasAttribute('kbd')).toBe(false);
      expect(tab?.hasAttribute('title')).toBe(false);
    } finally {
      dispose();
      host.remove();
    }
  });
});
