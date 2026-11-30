import { describe, expect, test } from 'bun:test';
import { Command } from 'cmdk-solid';
import { render } from 'solid-js/web';
import { CommandList } from '../ui/command/command-list';
import { PaletteRootGroups } from './palette-groups';

describe('PaletteRootGroups file actions', () => {
  test('selecting a file row opens read-only view while Explorer and Editor buttons act independently', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const selected: string[] = [];
    const revealed: string[] = [];
    const edited: string[] = [];
    const commits: string[] = [];

    const dispose = render(
      () => (
        <Command label="test" shouldFilter={false}>
          <CommandList>
            <PaletteRootGroups
              mode="files"
              search=""
              capture={null}
              contextActions={[]}
              generalActions={[]}
              threads={[]}
              files={[{ path: 'src/app.ts', dir: 'src', name: 'app.ts' }]}
              memory={[]}
              nodes={[]}
              issues={[]}
              screens={[]}
              shells={[]}
              providers={[]}
              hasOpenShell={false}
              onSelectFile={(p) => selected.push(p)}
              onRevealFileInExplorer={(p) => revealed.push(p)}
              onOpenFileInEditor={(p) => edited.push(p)}
              onCommitPick={(k) => commits.push(k)}
            />
          </CommandList>
        </Command>
      ),
      host,
    );

    try {
      const explorerBtn = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Reveal src/app.ts in Explorer"]',
      );
      const editorBtn = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Open src/app.ts in Code Editor"]',
      );
      expect(explorerBtn).not.toBeNull();
      expect(editorBtn).not.toBeNull();

      explorerBtn?.click();
      expect(revealed).toEqual(['src/app.ts']);
      expect(selected).toEqual([]);

      editorBtn?.click();
      expect(edited).toEqual(['src/app.ts']);
      expect(selected).toEqual([]);

      const row = host.querySelector<HTMLElement>('[cmdk-item]');
      expect(row).not.toBeNull();
      row?.click();
      expect(selected).toEqual(['src/app.ts']);
      expect(commits).toEqual(['file:src/app.ts', 'file:src/app.ts', 'file:src/app.ts']);
    } finally {
      dispose();
      host.remove();
    }
  });
});
