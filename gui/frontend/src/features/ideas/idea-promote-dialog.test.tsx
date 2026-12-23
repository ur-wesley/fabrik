import { afterEach, describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type { CanvasProject } from '../../types/canvas';
import { IdeaPromoteDialog } from './idea-promote-dialog';

const projects: readonly CanvasProject[] = [
  {
    id: 'p-1',
    title: 'Fabrik',
    repo_path: 'C:/arbeit/fabrik',
    last_opened_at: '',
    created_at: '',
  },
  {
    id: 'p-2',
    title: 'Scratch',
    repo_path: '',
    last_opened_at: '',
    created_at: '',
  },
];

describe('IdeaPromoteDialog', () => {
  let host: HTMLDivElement;
  let dispose: (() => void) | undefined;

  afterEach(() => {
    dispose?.();
    dispose = undefined;
    host.remove();
  });

  test('lists projects and forwards the picked one', () => {
    host = document.createElement('div');
    document.body.appendChild(host);
    const picked: string[] = [];
    dispose = render(
      () => (
        <IdeaPromoteDialog
          request={{ ideaId: 'a', kind: 'task' }}
          projects={projects}
          onPick={(project) => picked.push(project.id)}
          onCancel={() => {}}
        />
      ),
      host,
    );
    expect(document.body.textContent).toContain('Turn into task');
    expect(document.body.textContent).toContain('Fabrik');
    expect(document.body.textContent).toContain('No repository');
    document.body
      .querySelector<HTMLButtonElement>('[data-testid="idea-promote-project-p-1"]')
      ?.click();
    expect(picked).toEqual(['p-1']);
  });

  test('switches the title for Add to canvas', () => {
    host = document.createElement('div');
    document.body.appendChild(host);
    dispose = render(
      () => (
        <IdeaPromoteDialog
          request={{ ideaId: 'a', kind: 'thought' }}
          projects={projects}
          onPick={() => {}}
          onCancel={() => {}}
        />
      ),
      host,
    );
    expect(document.body.textContent).toContain('Add to canvas');
  });
});
