import { afterEach, describe, expect, it, mock, spyOn } from 'bun:test';
import { Window } from '@wailsio/runtime';
import { closeWindowSafely } from './environment-overlays';

describe('closeWindowSafely', () => {
  afterEach(() => {
    mock.restore();
  });

  it('does not throw when Window.Close throws synchronously', () => {
    spyOn(Window, 'Close').mockImplementation(() => {
      throw new Error('no window');
    });
    expect(() => closeWindowSafely()).not.toThrow();
  });

  it('does not leak a rejection when Window.Close rejects', async () => {
    spyOn(Window, 'Close').mockImplementation(
      () => Promise.reject(new Error('not under Wails')) as never,
    );
    expect(() => closeWindowSafely()).not.toThrow();
    await Promise.resolve();
  });
});
