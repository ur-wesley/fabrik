import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { createRuntimeErrorStore } from '../stores/runtime-error-store';
import { handleGuiUnhandledRejection, handleGuiWindowError } from './gui-global-error';

describe('gui-global-error', () => {
  test('handleGuiWindowError forwards non-benign errors', () => {
    let seen: unknown;
    handleGuiWindowError(
      (e) => {
        seen = e;
      },
      new ErrorEvent('error', { error: new Error('window-boom'), message: 'window-boom' }),
    );
    expect(seen).toBeInstanceOf(Error);
    expect((seen as Error).message).toBe('window-boom');
  });

  test('handleGuiWindowError ignores ResizeObserver loop', () => {
    let seen: unknown = 'unset';
    handleGuiWindowError(
      (e) => {
        seen = e;
      },
      new ErrorEvent('error', { message: 'ResizeObserver loop limit exceeded' }),
    );
    expect(seen).toBe('unset');
  });

  test('handleGuiUnhandledRejection forwards reason', () => {
    let seen: unknown;
    handleGuiUnhandledRejection(
      (e) => {
        seen = e;
      },
      { reason: new Error('promise-boom') },
    );
    expect((seen as Error).message).toBe('promise-boom');
  });

  test('non-blocking runtime error recording keeps app shell interactive', () => {
    const store = createRuntimeErrorStore();
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <div data-testid="app-shell">App usable</div>, host);

    try {
      handleGuiWindowError(
        (err) => {
          store.recordError({ source: 'window', scope: 'runtime', err });
        },
        new ErrorEvent('error', {
          error: new Error('window-boom'),
          message: 'window-boom',
        }),
      );
      handleGuiUnhandledRejection(
        (err) => {
          store.recordError({ source: 'promise', scope: 'async', err });
        },
        { reason: new Error('promise-boom') },
      );

      expect(store.errors()).toHaveLength(2);
      expect(store.errors().map((item) => item.message)).toEqual(['promise-boom', 'window-boom']);
      expect(host.querySelector('[data-testid="app-shell"]')?.textContent).toBe('App usable');
      expect(document.body.textContent).not.toContain('Fabrik failed to render');
    } finally {
      dispose();
      host.remove();
    }
  });
});
