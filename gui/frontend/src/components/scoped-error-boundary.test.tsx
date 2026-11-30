import { beforeEach, describe, expect, test } from 'bun:test';
import { Show, Suspense, createSignal, lazy, type JSX } from 'solid-js';
import { render } from 'solid-js/web';
import { useRuntimeErrorStore } from '../stores/runtime-error-store';
import { ScopedErrorBoundary } from './scoped-error-boundary';

function ThrowCompact(): JSX.Element {
  throw new Error('compact-boom');
}

describe('ScopedErrorBoundary', () => {
  beforeEach(() => {
    useRuntimeErrorStore().clearErrors();
  });

  test('isolates failing subtree while siblings remain interactive and supports Retry', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [shouldThrow, setShouldThrow] = createSignal(true);
    const [siblingClicks, setSiblingClicks] = createSignal(0);

    function MaybeThrow(): JSX.Element {
      if (shouldThrow()) {
        throw new Error('panel-boom');
      }
      return <div data-testid="recovered">Recovered panel</div>;
    }

    const dispose = render(
      () => (
        <div>
          <button
            type="button"
            data-testid="sibling-btn"
            onClick={() => setSiblingClicks((n) => n + 1)}
          >
            Sibling {siblingClicks()}
          </button>
          <ScopedErrorBoundary scope="screen:graph" title="Graph view failed to render">
            <MaybeThrow />
          </ScopedErrorBoundary>
        </div>
      ),
      host,
    );

    try {
      expect(host.textContent).toContain('Graph view failed to render');
      expect(host.textContent).toContain('panel-boom');
      expect(useRuntimeErrorStore().errors()).toHaveLength(1);
      expect(useRuntimeErrorStore().errors()[0]?.scope).toBe('screen:graph');

      const siblingBtn = host.querySelector<HTMLButtonElement>('[data-testid="sibling-btn"]');
      expect(siblingBtn).not.toBeNull();
      siblingBtn?.click();
      expect(siblingBtn?.textContent).toContain('Sibling 1');

      setShouldThrow(false);
      const retryBtn = Array.from(host.querySelectorAll('button')).find(
        (btn) => btn.textContent?.trim() === 'Retry',
      );
      expect(retryBtn).toBeDefined();
      retryBtn?.click();

      expect(host.querySelector('[data-testid="recovered"]')?.textContent).toBe('Recovered panel');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('supports compact variant and dismiss callback', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    let dismissed = false;

    const dispose = render(
      () => (
        <ScopedErrorBoundary
          scope="panel:terminal-dock"
          title="Terminal dock failed"
          variant="compact"
          onDismiss={() => {
            dismissed = true;
          }}
        >
          <ThrowCompact />
        </ScopedErrorBoundary>
      ),
      host,
    );

    try {
      expect(host.textContent).toContain('Terminal dock failed:');
      expect(host.textContent).toContain('compact-boom');
      const dismissBtn = host.querySelector<HTMLButtonElement>('button[aria-label="Dismiss"]');
      expect(dismissBtn).not.toBeNull();
      dismissBtn?.click();
      expect(dismissed).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('catches rejected lazy component inside Suspense without crashing sibling pane', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const BrokenLazy = lazy(() => Promise.reject(new Error('chunk-load-failed')));

    const dispose = render(
      () => (
        <div>
          <div data-testid="pane-a">
            <ScopedErrorBoundary scope="screen:overview" title="Overview failed">
              <Suspense fallback={<div>Loading…</div>}>
                <BrokenLazy />
              </Suspense>
            </ScopedErrorBoundary>
          </div>
          <div data-testid="pane-b">
            <ScopedErrorBoundary scope="screen:settings" title="Settings failed">
              <Show when>
                <div>Settings healthy</div>
              </Show>
            </ScopedErrorBoundary>
          </div>
        </div>
      ),
      host,
    );

    try {
      await Promise.resolve();
      await new Promise((resolve) => setTimeout(resolve, 10));
      expect(host.querySelector('[data-testid="pane-a"]')?.textContent).toContain(
        'Overview failed',
      );
      expect(host.querySelector('[data-testid="pane-a"]')?.textContent).toContain(
        'chunk-load-failed',
      );
      expect(host.querySelector('[data-testid="pane-b"]')?.textContent).toContain(
        'Settings healthy',
      );
    } finally {
      dispose();
      host.remove();
    }
  });
});
