import { describe, expect, test } from 'bun:test';
import { STORAGE_TERMINAL_TABS_KEY } from '../core/constants';
import { setActiveEnvForTest } from '../lib/api/env-runtime';
import { loadTerminalTabsState, saveTerminalTabsState } from './terminal-prefs';

describe('terminal tabs per environment', () => {
  test('a remote environment stores terminal tabs under its own key, apart from this machine', () => {
    const remoteKey = `${STORAGE_TERMINAL_TABS_KEY}@env:remote-1`;
    try {
      setActiveEnvForTest('remote-1');
      saveTerminalTabsState(
        {
          '/srv/projects/app': [
            {
              id: 'ttab-r1',
              repoPath: '/srv/projects/app',
              title: 'Remote shell',
              customTitle: false,
              shellId: 'bash',
              panes: ['term-r1'],
              splitDirection: 'horizontal',
              focusedSessionId: 'term-r1',
              unread: false,
            },
          ],
        },
        { '/srv/projects/app': 'ttab-r1' },
      );
      expect(localStorage.getItem(STORAGE_TERMINAL_TABS_KEY)).toBeNull();
      expect(localStorage.getItem(remoteKey)).not.toBeNull();
      expect(Object.keys(loadTerminalTabsState().tabsByRepo).length).toBe(1);

      setActiveEnvForTest('local');
      expect(Object.keys(loadTerminalTabsState().tabsByRepo)).toEqual([]);
    } finally {
      setActiveEnvForTest('local');
      localStorage.removeItem(remoteKey);
    }
  });
});
