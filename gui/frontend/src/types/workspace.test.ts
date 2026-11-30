import { describe, expect, it } from 'bun:test';
import { isScreen, normalizeOverviewSubroute } from './workspace';

describe('normalizeOverviewSubroute', () => {
  it('parses the git subroute', () => {
    expect(normalizeOverviewSubroute('git')).toBe('git');
  });

  it('keeps code and wiki and falls back for unknown values', () => {
    expect(normalizeOverviewSubroute('code')).toBe('code');
    expect(normalizeOverviewSubroute('wiki')).toBe('wiki');
    expect(normalizeOverviewSubroute('bogus')).toBe('code');
    expect(normalizeOverviewSubroute(undefined, 'git')).toBe('git');
  });
});

describe('isScreen', () => {
  it('no longer accepts the removed home screen', () => {
    expect(isScreen('home')).toBe(false);
    expect(isScreen('chats')).toBe(true);
  });
});
