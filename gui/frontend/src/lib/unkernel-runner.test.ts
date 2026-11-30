import { describe, expect, it } from 'bun:test';
import { checkJspiSupport } from './unkernel-runner';

describe('unkernel-runner', () => {
  it('reports JSPI support status', async () => {
    const r = await checkJspiSupport();
    expect(typeof r.ok).toBe('boolean');
    expect(typeof r.detail).toBe('string');
  });
});
