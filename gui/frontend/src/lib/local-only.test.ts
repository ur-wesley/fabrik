import { afterEach, describe, expect, it } from 'bun:test';
import { setActiveEnvForTest } from './api/env-runtime';
import { localOnly } from './local-only';

afterEach(() => {
  setActiveEnvForTest('local');
});

const handler = (): void => undefined;

describe('localOnly', () => {
  it('returns the handler on the local environment', () => {
    setActiveEnvForTest('local');
    expect(localOnly(handler)).toBe(handler);
  });

  it('returns undefined on a remote environment so the control is hidden', () => {
    setActiveEnvForTest('remote-1');
    expect(localOnly((ref: string) => ref)).toBeUndefined();
  });
});
