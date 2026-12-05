import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { AppProvider } from '../../../context/app-context';
import { ChatContextFiles } from './chat-context-files';

describe('ChatContextFiles', () => {
  test('groups session, read, and referenced files with insert mention actions', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const inserted: string[] = [];
    const dispose = render(
      () => (
        <AppProvider>
          <ChatContextFiles
            boardId="b1"
            repoPath="/repo"
            files={[
              { path: 'src/new.ts', source: 'created', adds: 12 },
              { path: 'src/edited.ts', source: 'edited', adds: 3, dels: 1 },
              { path: 'src/read.ts', source: 'read', lastLine: 9 },
              { path: 'src/ref.ts', source: 'mention' },
            ]}
            onInsertMention={(path) => inserted.push(path)}
          />
        </AppProvider>
      ),
      host,
    );
    try {
      const text = host.textContent ?? '';
      expect(text).toContain('Modified in session · 2');
      expect(text).toContain('Read by agent · 1');
      expect(text).toContain('Referenced & attached · 1');
      expect(text).toContain('+12');
      expect(text).toContain('−1');
      expect(text).toContain(':9');
      const buttons = Array.from(host.querySelectorAll('button[aria-label^="Insert @mention"]'));
      expect(buttons.length).toBe(4);
      (buttons[0] as HTMLButtonElement).click();
      (buttons[2] as HTMLButtonElement).click();
      expect(inserted).toEqual(['src/new.ts', 'src/read.ts']);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('hides empty sections', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <ChatContextFiles
            boardId="b1"
            repoPath="/repo"
            files={[{ path: 'a.ts', source: 'thought' }]}
          />
        </AppProvider>
      ),
      host,
    );
    try {
      const text = host.textContent ?? '';
      expect(text).not.toContain('Modified in session');
      expect(text).not.toContain('Read by agent');
      expect(text).toContain('Referenced & attached · 1');
    } finally {
      dispose();
      host.remove();
    }
  });
});
