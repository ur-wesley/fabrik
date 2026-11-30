import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { setThemePref } from '../../lib/theme';
import { resolveGhosttyTheme } from './ghostty-loader';
import { GhosttySurface } from './ghostty-surface';

describe('GhosttySurface', () => {
  test('matches container background to Ghostty theme in light and dark modes instead of bg-field', () => {
    setThemePref('dark');

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <GhosttySurface
          sessionId="term-bg-test"
          repoPath="/repo"
          active
          focused
          onFocusPane={() => {}}
          onRestart={() => {}}
        />
      ),
      host,
    );

    try {
      const pane = host.querySelector<HTMLElement>('[data-testid="ghostty-pane-term-bg-test"]');
      expect(pane).not.toBeNull();
      expect(pane?.classList.contains('bg-field')).toBe(false);
      expect(pane?.style.backgroundColor).toBe(resolveGhosttyTheme(true).background ?? '');

      setThemePref('light');
      expect(pane?.style.backgroundColor).toBe(resolveGhosttyTheme(false).background ?? '');
    } finally {
      dispose();
      host.remove();
      setThemePref('system');
    }
  });
});
