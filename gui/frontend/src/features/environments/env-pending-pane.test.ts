import { afterEach, describe, expect, it } from 'bun:test';
import {
  consumeEnvironmentsPaneRequest,
  ENVIRONMENTS_PANE_FLAG_KEY,
  requestEnvironmentsPaneOnStart,
} from './env-pending-pane';

afterEach(() => {
  sessionStorage.clear();
});

describe('one-shot environments pane request', () => {
  it('is consumed exactly once after a reload', () => {
    requestEnvironmentsPaneOnStart();
    expect(sessionStorage.getItem(ENVIRONMENTS_PANE_FLAG_KEY)).toBe('environments');

    expect(consumeEnvironmentsPaneRequest()).toBe(true);
    expect(sessionStorage.getItem(ENVIRONMENTS_PANE_FLAG_KEY)).toBeNull();
    expect(consumeEnvironmentsPaneRequest()).toBe(false);
  });

  it('is absent on a normal start', () => {
    expect(consumeEnvironmentsPaneRequest()).toBe(false);
  });
});
