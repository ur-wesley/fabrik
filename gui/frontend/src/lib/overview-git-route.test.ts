import { describe, expect, it } from 'bun:test';
import { overviewSubrouteFromPath } from './canvas-route-search';

describe('overview git route mapping', () => {
  it('maps /overview/git to the git subroute', () => {
    expect(overviewSubrouteFromPath('/overview/git')).toBe('git');
  });

  it('maps /overview/wiki and /overview to their subroutes', () => {
    expect(overviewSubrouteFromPath('/overview/wiki')).toBe('wiki');
    expect(overviewSubrouteFromPath('/overview')).toBe('code');
  });
});

describe('overviewPath', () => {
  it('maps subroutes to router paths', async () => {
    const { overviewPath } = await import('../context/app-context/use-app-route-nav');
    expect(overviewPath('git')).toBe('/overview/git');
    expect(overviewPath('wiki')).toBe('/overview/wiki');
    expect(overviewPath('code')).toBe('/overview');
  });
});
