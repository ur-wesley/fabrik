import { describe, expect, test } from 'bun:test';
import { ErrorBoundary, type JSX } from 'solid-js';
import { render } from 'solid-js/web';
import { AppErrorScreen } from './app-error-screen';

function ThrowOnRender(): JSX.Element {
  throw new Error('render-boom');
}

describe('AppErrorScreen via ErrorBoundary', () => {
  test('child throw shows Fabrik failed to render', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <ErrorBoundary
          fallback={(err: unknown, reset) => <AppErrorScreen err={err} reset={reset} />}
        >
          <ThrowOnRender />
        </ErrorBoundary>
      ),
      host,
    );
    try {
      expect(document.body.textContent).toContain('Fabrik failed to render');
      expect(document.body.textContent).toContain('render-boom');
    } finally {
      dispose();
      host.remove();
    }
  });
});
