import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { ChatContextInfo } from './chat-context-info';

function mount(): { host: HTMLElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <ChatContextInfo
        session={null}
        messages={[]}
        scopedThoughts={[]}
        allThoughts={[]}
        constraints={[]}
        filesCount={0}
        toolEventsCount={0}
        activeSkillsCount={0}
        activeMCPCount={0}
        estimatedPromptTokens={0}
        messageCount={0}
        artifacts={[]}
        onOpenArtifact={() => {}}
        sessionId={null}
        repoPath={null}
        toolsConfigJSON="{}"
        canEditScope={false}
        onUpdateScope={() => {}}
        onOpenThought={() => {}}
        seedQuery=""
        buildState={{
          stage: 'shape',
          next: { id: 'none', label: '' },
          rootId: null,
          subtree: [],
          taskCount: 0,
          jobs: [],
          latestRunId: null,
          activeCount: 0,
          failedCount: 0,
        }}
        onOpenGantt={() => {}}
        planArtifacts={[]}
        agentTodos={[]}
        outlineTurns={[]}
      />
    ),
    host,
  );
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

describe('ChatContextInfo', () => {
  test('renders the five-tab Info inspector as one flat section stack', () => {
    const { host, dispose } = mount();
    try {
      const info = host.querySelector('[data-testid="chat-context-info"]');
      expect(info).not.toBeNull();
      for (const label of ['Context', 'Scope', 'Links', 'Plan', 'Outline', 'Artifacts', 'Tools']) {
        expect(host.textContent).toContain(label);
      }
    } finally {
      dispose();
    }
  });
});
