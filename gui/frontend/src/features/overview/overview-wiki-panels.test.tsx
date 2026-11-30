import { describe, expect, it } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import type { PageRecord } from '../../../bindings/github.com/ur-wesley/fabrik/cli/internal/wiki/models';
import { AppProvider } from '../../context/app-context';
import { WikiNavSidebar } from './overview-wiki-panels';
import { buildWikiTree } from './wiki-tree';

function record(slug: string, title: string, order: number, parentSlug?: string): PageRecord {
  return {
    slug,
    title,
    kind: 'section',
    path: `${slug === 'index' ? 'index' : slug}.md`,
    summary: '',
    order,
    tokens_est: 0,
    ...(parentSlug !== undefined ? { parent_slug: parentSlug } : {}),
  };
}

const PAGES = [
  record('index', 'Overview', 0),
  record('cli', 'CLI', 1),
  record('cli/wiki', 'Wiki Engine', 2, 'cli'),
  record('gui', 'GUI', 3),
];

async function flushUi(): Promise<void> {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 20));
}

// Renders the nav with a reactive active page, so a test can navigate like the reader does.
function renderNav(initialSlug: string) {
  const [activeSlug, setActiveSlug] = createSignal(initialSlug);
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <AppProvider>
        <WikiNavSidebar
          nodes={buildWikiTree(PAGES)}
          activeSlug={activeSlug()}
          onSelect={() => undefined}
        />
      </AppProvider>
    ),
    host,
  );
  return { host, setActiveSlug, dispose };
}

function chevron(host: HTMLElement, title: string): HTMLButtonElement | null {
  return host.querySelector<HTMLButtonElement>(
    `button[aria-label="Collapse ${title}"], button[aria-label="Expand ${title}"]`,
  );
}

describe('WikiNavSidebar tree', () => {
  it('a parent chevron collapses and expands its children', async () => {
    const { host, dispose } = renderNav('index');
    try {
      await flushUi();
      const toggle = chevron(host, 'CLI');
      expect(toggle?.getAttribute('aria-expanded')).toBe('true');
      expect(host.textContent).toContain('Wiki Engine');

      toggle?.click();
      await flushUi();
      expect(chevron(host, 'CLI')?.getAttribute('aria-expanded')).toBe('false');
      expect(host.textContent).not.toContain('Wiki Engine');

      chevron(host, 'CLI')?.click();
      await flushUi();
      expect(chevron(host, 'CLI')?.getAttribute('aria-expanded')).toBe('true');
      expect(host.textContent).toContain('Wiki Engine');
    } finally {
      dispose();
      host.remove();
    }
  });

  it('selecting a deep page expands its collapsed ancestors', async () => {
    const { host, setActiveSlug, dispose } = renderNav('index');
    try {
      await flushUi();
      chevron(host, 'CLI')?.click();
      await flushUi();
      expect(host.textContent).not.toContain('Wiki Engine');

      setActiveSlug('cli/wiki');
      await flushUi();
      expect(chevron(host, 'CLI')?.getAttribute('aria-expanded')).toBe('true');
      expect(host.textContent).toContain('Wiki Engine');
    } finally {
      dispose();
      host.remove();
    }
  });

  it('marks only the active page with aria-current="page"', async () => {
    const { host, dispose } = renderNav('cli');
    try {
      await flushUi();
      const current = host.querySelectorAll('[aria-current="page"]');
      expect(current.length).toBe(1);
      expect(current[0]?.textContent).toContain('CLI');
    } finally {
      dispose();
      host.remove();
    }
  });
});
