import { beforeEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { AppProvider } from '../../context/app-context';
import { ComposerPopupMenus } from './composer-overlays';

describe('ComposerPopupMenus MCP badges', () => {
  let container: HTMLElement;

  beforeEach(() => {
    document.body.innerHTML = '';
    container = document.createElement('div');
    document.body.appendChild(container);
  });

  test('renders off, unavailable, and repo-local badges in ComposerPopupMenus', () => {
    const dispose = render(
      () => (
        <AppProvider>
          <ComposerPopupMenus
            listboxId="test-lb"
            filteredSlash={[]}
            filteredMentions={[
              {
                kind: 'mcp',
                handle: '@mcp:off-srv',
                server: {
                  name: 'off-srv',
                  source: 'cursor',
                  transport: 'stdio',
                  enabled: false,
                  available: true,
                },
              },
              {
                kind: 'mcp',
                handle: '@mcp:down-srv',
                server: {
                  name: 'down-srv',
                  source: 'antigravity',
                  transport: 'http',
                  enabled: true,
                  available: false,
                },
              },
              {
                kind: 'mcp',
                handle: '@mcp:local-srv',
                server: {
                  name: 'local-srv',
                  source: 'repo-local',
                  transport: 'stdio',
                  enabled: false,
                  available: false,
                  repoLocal: true,
                  probeState: 'untrusted',
                },
              },
            ]}
            menuIndex={0}
            onHoverIndex={() => {}}
            onRunSlash={() => {}}
            onInsertMention={() => {}}
          />
        </AppProvider>
      ),
      container,
    );

    expect(container.textContent).toContain('off');
    expect(container.textContent).toContain('unavailable');
    expect(container.textContent).toContain('repo-local');
    dispose();
  });
});
