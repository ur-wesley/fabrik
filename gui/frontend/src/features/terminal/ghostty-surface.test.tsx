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

  test('renders split pane header and invokes onClosePane when close button is clicked', () => {
    let closedCount = 0;
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <GhosttySurface
          sessionId="term-split-close-test"
          repoPath="/repo"
          active
          focused
          isSplit
          onFocusPane={() => {}}
          onRestart={() => {}}
          onClosePane={() => {
            closedCount += 1;
          }}
        />
      ),
      host,
    );

    try {
      const header = host.querySelector<HTMLElement>(
        '[data-testid="terminal-pane-header-term-split-close-test"]',
      );
      expect(header).not.toBeNull();
      const closeBtn = host.querySelector<HTMLButtonElement>(
        '[data-testid="terminal-pane-close-term-split-close-test"]',
      );
      expect(closeBtn).not.toBeNull();
      closeBtn?.click();
      expect(closedCount).toBe(1);
    } finally {
      dispose();
      host.remove();
    }
  });
});
