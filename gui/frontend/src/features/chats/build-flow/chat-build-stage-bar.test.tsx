import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { ChatBuildStageBar } from './chat-build-stage-bar';
import { deriveThreadBuildState, type ThreadBuildState } from './build-flow-model';

function shapeState(): ThreadBuildState {
  return deriveThreadBuildState({
    rootId: null,
    thoughts: [],
    edges: [],
    jobs: [],
    pendingPatchCount: 0,
  });
}

describe('ChatBuildStageBar component', () => {
  test('marks the current stage and fires onNext with the next action id', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const nexts: string[] = [];
    const dispose = render(
      () => (
        <ChatBuildStageBar
          state={shapeState()}
          onNext={(id) => nexts.push(id)}
          onOpenCanvas={() => {}}
          onOpenTracker={() => {}}
        />
      ),
      host,
    );
    try {
      const current = host.querySelector('[aria-current="step"]');
      expect(current?.textContent).toBe('Shape');

      const buttons = Array.from(host.querySelectorAll('button'));
      const nextBtn = buttons.find((b) => b.textContent?.includes('Draft plan'));
      expect(nextBtn).toBeDefined();
      expect(nextBtn?.disabled).toBe(false);
      nextBtn?.click();
      expect(nexts).toEqual(['draft_plan']);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('disables the next action while busy and hides it when there is none', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const nexts: string[] = [];
    const dispose = render(
      () => (
        <ChatBuildStageBar
          state={shapeState()}
          busy={true}
          onNext={(id) => nexts.push(id)}
          onOpenCanvas={() => {}}
          onOpenTracker={() => {}}
        />
      ),
      host,
    );
    try {
      const nextBtn = Array.from(host.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('Draft plan'),
      );
      expect(nextBtn?.disabled).toBe(true);
    } finally {
      dispose();
      host.remove();
    }

    const doneHost = document.createElement('div');
    document.body.appendChild(doneHost);
    const doneState = deriveThreadBuildState({
      rootId: 'root',
      thoughts: [
        {
          id: 'root',
          board_id: 'b1',
          kind: 'spec',
          title: 'Plan',
          body: '',
          meta_json: '',
          archived_at: '2026-01-01T00:00:00Z',
          created_at: '',
          updated_at: '',
        } as never,
      ],
      edges: [],
      jobs: [],
      pendingPatchCount: 0,
    });
    const disposeDone = render(
      () => (
        <ChatBuildStageBar
          state={doneState}
          onNext={() => {}}
          onOpenCanvas={() => {}}
          onOpenTracker={() => {}}
        />
      ),
      doneHost,
    );
    try {
      expect(doneHost.querySelector('[aria-current="step"]')).toBeNull();
      expect(
        Array.from(doneHost.querySelectorAll('button')).some((b) =>
          b.textContent?.includes('Draft plan'),
        ),
      ).toBe(false);
      expect(nexts).toEqual([]);
    } finally {
      disposeDone();
      doneHost.remove();
    }
  });
});
