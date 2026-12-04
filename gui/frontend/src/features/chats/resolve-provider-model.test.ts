import { describe, expect, it } from 'bun:test';
import { resolveModelForProvider } from './resolve-provider-model';

describe('resolveModelForProvider', () => {
  it('keeps the current model when the provider offers it', () => {
    const models = [{ id: 'model-a' }, { id: 'model-b' }];
    expect(resolveModelForProvider(models, 'model-b', 'model-a')).toBe('model-b');
  });

  it('falls back to the discovery default when the current model is gone', () => {
    const models = [{ id: 'model-a' }, { id: 'model-b' }];
    expect(resolveModelForProvider(models, 'gone', 'model-b')).toBe('model-b');
  });

  it('falls back to the first model when the default is not offered', () => {
    const models = [{ id: 'model-a' }, { id: 'model-b' }];
    expect(resolveModelForProvider(models, 'gone', 'missing')).toBe('model-a');
  });

  it('returns null for an empty list', () => {
    expect(resolveModelForProvider([], 'model-a', 'model-b')).toBeNull();
  });
});
