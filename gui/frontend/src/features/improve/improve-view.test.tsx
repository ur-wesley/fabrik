import { QueryClientProvider } from '@tanstack/solid-query';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { describe, expect, spyOn, test } from 'bun:test';
import { onMount, type JSX, type ParentProps } from 'solid-js';
import { render } from 'solid-js/web';
import type { CanvasImproveItem } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { AppProvider, useAppContext } from '../../context/app-context';
import { api } from '../../lib/api';
import { fabrikKeys } from '../../lib/queries';
import { queryClient } from '../../lib/query-client';
import { ImproveDetailPane } from './improve-detail-pane';
import { ImproveList } from './improve-list';
import { ImproveView } from './improve-view';

/** The controller only loads suggestions while the Improve screen is focused. */
function FocusedOnImprove(props: ParentProps): JSX.Element {
  const [, actions] = useAppContext();
  onMount(() => actions.setScreenState('improve'));
  return <>{props.children}</>;
}

function sampleItem(overrides: Partial<CanvasImproveItem> = {}): CanvasImproveItem {
  return {
    id: 'ci-1',
    board_id: 'cb-1',
    repo_path: '/repo',
    category: 'security',
    title: 'Review credential literal in config.go',
    rationale: 'Move secret into env var.',
    file_path: 'config.go',
    line_start: 10,
    line_end: 12,
    code_snippet: 'package main\nvar secret = "abc"\nfunc ok() {}',
    status: 'open',
    root_thought_id: null,
    issue_id: null,
    created_at: '2026-11-30T10:00:00Z',
    updated_at: '2026-11-30T10:00:00Z',
    ...overrides,
  };
}

describe('ImproveList', () => {
  test('renders left-aligned rows with items-stretch (never centered) and distinct category tones', () => {
    const host = document.createElement('div');
    const dispose = render(
      () => (
        <ImproveList
          items={[
            sampleItem({ id: 'ci-sec', category: 'security' }),
            sampleItem({ id: 'ci-perf', category: 'performance', title: 'Avoid sleep' }),
          ]}
          totalCount={2}
          selectedId="ci-sec"
          statusFilter="open"
          loading={false}
          hasActiveFilters={false}
          onSelect={() => undefined}
          onMoveSelection={() => undefined}
          onResetFilters={() => undefined}
        />
      ),
      host,
    );
    try {
      const secRow = host.querySelector('#improve-row-ci-sec');
      expect(secRow).not.toBeNull();
      const cls = secRow?.getAttribute('class') ?? '';
      expect(cls).toContain('items-stretch');
      expect(cls).toContain('text-left');
      expect(cls).not.toContain('items-center');
      expect(cls).toContain('border-l-accent');

      expect(host.innerHTML).toContain('text-danger');
      expect(host.innerHTML).toContain('text-warning');
    } finally {
      dispose();
    }
  });

  test('renders filter mismatch empty state with Reset filters action', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    let resetCalled = false;
    const dispose = render(
      () => (
        <ImproveList
          items={[]}
          totalCount={4}
          selectedId={null}
          statusFilter="open"
          loading={false}
          hasActiveFilters={true}
          onSelect={() => undefined}
          onMoveSelection={() => undefined}
          onResetFilters={() => {
            resetCalled = true;
          }}
        />
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('No matching suggestions');
      const resetBtn = Array.from(host.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('Reset filters'),
      );
      expect(resetBtn).toBeDefined();
      resetBtn?.click();
      expect(resetCalled).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });
});

describe('ImproveDetailPane', () => {
  test('renders numbered code snippet lines and open footer actions', () => {
    const host = document.createElement('div');
    const dispose = render(
      () => (
        <ImproveDetailPane
          selected={sampleItem()}
          actingId={null}
          onImport={() => undefined}
          onDismiss={() => undefined}
          onDelete={() => undefined}
          onUndoDismiss={() => undefined}
          onOpenInGraph={() => undefined}
          onOpenWorkbenchFiles={() => undefined}
        />
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('10');
      expect(host.textContent).toContain('11');
      expect(host.textContent).toContain('12');
      expect(host.textContent).toContain('Adopt as root node');
      expect(host.textContent).toContain('Dismiss');
      expect(host.textContent).not.toContain('Restore to Open');
    } finally {
      dispose();
    }
  });

  test('renders Open in Graph and hides Dismiss for imported items', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    let openedThought = '';
    const dispose = render(
      () => (
        <ImproveDetailPane
          selected={sampleItem({ status: 'imported', root_thought_id: 'ct-99' })}
          actingId={null}
          onImport={() => undefined}
          onDismiss={() => undefined}
          onDelete={() => undefined}
          onUndoDismiss={() => undefined}
          onOpenInGraph={(tid) => {
            openedThought = tid;
          }}
          onOpenWorkbenchFiles={() => undefined}
        />
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('Adopted in Graph');
      expect(host.textContent).toContain('Open in Graph');
      expect(host.textContent).toContain('Create Fabrik issue');
      expect(host.textContent).not.toContain('Adopt as root node');
      expect(host.textContent).not.toContain('Dismiss');

      const graphBtn = Array.from(host.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('Open in Graph'),
      );
      graphBtn?.click();
      expect(openedThought).toBe('ct-99');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders Restore to Open for dismissed items', () => {
    const host = document.createElement('div');
    const dispose = render(
      () => (
        <ImproveDetailPane
          selected={sampleItem({ status: 'dismissed' })}
          actingId={null}
          onImport={() => undefined}
          onDismiss={() => undefined}
          onDelete={() => undefined}
          onUndoDismiss={() => undefined}
          onOpenInGraph={() => undefined}
          onOpenWorkbenchFiles={() => undefined}
        />
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('Restore to Open');
      expect(host.textContent).not.toContain('Adopt as root node');
    } finally {
      dispose();
    }
  });

  test('clicking file:line opens target file location via onOpenFile', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    let openedFile = '';
    const dispose = render(
      () => (
        <ImproveDetailPane
          selected={sampleItem({ file_path: 'src/a.ts', line_start: 10, line_end: 12 })}
          actingId={null}
          onImport={() => undefined}
          onDismiss={() => undefined}
          onDelete={() => undefined}
          onUndoDismiss={() => undefined}
          onOpenInGraph={() => undefined}
          onOpenWorkbenchFiles={() => undefined}
          onOpenFile={(fileRef) => {
            openedFile = fileRef;
          }}
        />
      ),
      host,
    );
    try {
      const linkBtn = Array.from(host.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('src/a.ts:10-12'),
      );
      expect(linkBtn).toBeDefined();
      linkBtn?.click();
      expect(openedFile).toBe('src/a.ts:10');
    } finally {
      dispose();
      host.remove();
    }
  });
});

describe('ImproveView', () => {
  test('maintains an unbroken flex min-h-0 overflow chain from root to scrollable list', async () => {
    const spy = spyOn(api, 'canvasListImproveItems').mockImplementation(() =>
      okAsync([sampleItem()]),
    );
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <QueryClientProvider client={queryClient}>
          <AppProvider>
            <FocusedOnImprove>
              <ImproveView boardId="cb-1" repoPath="/repo" />
            </FocusedOnImprove>
          </AppProvider>
        </QueryClientProvider>
      ),
      host,
    );
    try {
      await new Promise((resolve) => setTimeout(resolve, 30));

      const splitPane = host.querySelector('[data-testid="resizable-split-pane"]');
      expect(splitPane).not.toBeNull();

      const splitWrapper = splitPane?.parentElement ?? null;
      expect(splitWrapper).not.toBeNull();
      const splitWrapperClasses = splitWrapper?.className.split(/\s+/) ?? [];
      expect(splitWrapperClasses).toContain('flex');
      expect(splitWrapperClasses).toContain('flex-col');
      expect(splitWrapperClasses).toContain('min-h-0');
      expect(splitWrapperClasses).toContain('flex-1');
      expect(splitWrapperClasses).toContain('overflow-hidden');

      const listEl = host.querySelector('ul[aria-label="Improve suggestions"]');
      expect(listEl).not.toBeNull();
      const scrollBox = listEl?.parentElement ?? null;
      expect(scrollBox).not.toBeNull();
      const scrollBoxClasses = scrollBox?.className.split(/\s+/) ?? [];
      expect(scrollBoxClasses).toContain('overflow-y-auto');
      expect(scrollBoxClasses).toContain('min-h-0');
      expect(scrollBoxClasses).toContain('flex-1');

      const rootEl = host.firstElementChild;
      expect(rootEl).not.toBeNull();

      let cursor: Element | null = scrollBox;
      while (cursor !== null) {
        const classes = cursor.className.split(/\s+/);
        if (cursor !== scrollBox) {
          expect(classes).toContain('flex');
          expect(classes).toContain('min-h-0');
        }
        if (cursor === rootEl) break;
        cursor = cursor.parentElement;
      }
      expect(cursor).toBe(rootEl);

      const detailPane = host.querySelector('section[aria-label="Improve detail"]');
      expect(detailPane).not.toBeNull();
      const detailClasses = detailPane?.className.split(/\s+/) ?? [];
      expect(detailClasses).toContain('flex');
      expect(detailClasses).toContain('flex-col');
      expect(detailClasses).toContain('min-h-0');
      expect(detailClasses).toContain('flex-1');
      expect(detailClasses).toContain('overflow-hidden');
    } finally {
      dispose();
      host.remove();
      spy.mockRestore();
      queryClient.removeQueries({ queryKey: fabrikKeys.canvas.improve('cb-1') });
    }
  });
});
