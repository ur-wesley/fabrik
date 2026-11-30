import { describe, expect, it, spyOn } from 'bun:test';
import { render } from 'solid-js/web';
import { fromPromise } from '@ur-wesley/ts-prelude/result';
import { AppProvider } from '../../context/app-context';
import { MainLayoutPropsProvider } from '../../context/main-layout-props';
import { api } from '../../lib/api';
import {
  emptyCanvasLink,
  type CanvasACPSession,
  type CanvasBoard,
  type CanvasChatMessage,
  type CanvasProject,
} from '../../types/canvas';
import { ChatsView } from './chats-view';

describe('ChatsView route load regression', () => {
  it('loads threads and active session history once without re-triggering fetchThreads in a loop', async () => {
    const calls: Record<string, number> = {};
    const bump = (name: string): void => {
      calls[name] = (calls[name] ?? 0) + 1;
    };

    const project: CanvasProject = {
      id: 'cp-1',
      title: 'Fabrik',
      repo_path: 'C:\\Arbeit\\fabrik',
      last_opened_at: '2026-11-24T19:00:00Z',
      created_at: '2026-11-24T18:00:00Z',
    };
    const board: CanvasBoard = {
      id: 'cb-1',
      project_id: 'cp-1',
      title: 'Main',
      created_at: '2026-11-24T18:00:00Z',
      updated_at: '2026-11-24T19:00:00Z',
    };
    const session: CanvasACPSession = {
      id: 'cas-1',
      board_id: 'cb-1',
      provider: 'opencode',
      model: 'mock-default',
      provider_session_id: '',
      scope_json: '[]',
      agent: 'canvas',
      access_mode: 'full',
      title: 'Architecture Review',
      message_count: 2,
      tokens_in: 0,
      tokens_out: 0,
      reasoning_tokens: 0,
      cache_read_tokens: 0,
      cache_write_tokens: 0,
      cost_usd: 0,
      last_context_tokens: 0,
      last_input_tokens: 0,
      last_output_tokens: 0,
      last_reasoning_tokens: 0,
      last_cache_read_tokens: 0,
      last_cache_write_tokens: 0,
      tools_config_json: '{}',
      archived_at: '',
      created_at: '2026-11-24T18:30:00Z',
      last_message_at: '2026-11-24T19:00:00Z',
    };
    const messages: CanvasChatMessage[] = [
      {
        id: 'm1',
        session_id: 'cas-1',
        role: 'user',
        body: 'Review the routing behavior',
        activity_json: '[]',
        patch_json: '',
        attachments_json: '[]',
        created_at: '2026-11-24T18:30:00Z',
      },
      {
        id: 'm2',
        session_id: 'cas-1',
        role: 'assistant',
        body: '# Summary\n\nEverything loaded cleanly.',
        activity_json: '[]',
        patch_json: '',
        attachments_json: '[]',
        created_at: '2026-11-24T19:00:00Z',
      },
    ];

    const s1 = spyOn(api, 'canvasListProjects').mockImplementation(() => {
      bump('canvasListProjects');
      return fromPromise(Promise.resolve([project]), (e) => e as Error);
    });
    const s2 = spyOn(api, 'canvasListBoards').mockImplementation(() => {
      bump('canvasListBoards');
      return fromPromise(Promise.resolve([board]), (e) => e as Error);
    });
    const s3 = spyOn(api, 'canvasListACPSessions').mockImplementation(() => {
      bump('canvasListACPSessions');
      return fromPromise(Promise.resolve([session]), (e) => e as Error);
    });
    const s4 = spyOn(api, 'canvasListThoughts').mockImplementation(() => {
      bump('canvasListThoughts');
      return fromPromise(Promise.resolve([]), (e) => e as Error);
    });
    const s5 = spyOn(api, 'canvasChatHistory').mockImplementation(() => {
      bump('canvasChatHistory');
      return fromPromise(Promise.resolve(messages), (e) => e as Error);
    });
    const s6 = spyOn(api, 'canvasGetACPSession').mockImplementation(() => {
      bump('canvasGetACPSession');
      return fromPromise(Promise.resolve(session), (e) => e as Error);
    });
    const s7 = spyOn(api, 'homeListChangeSets').mockImplementation(() => {
      bump('homeListChangeSets');
      return fromPromise(
        Promise.resolve([
          {
            id: 'cs_home_only',
            created_at: new Date().toISOString(),
            status: 'applied',
            changes: [
              {
                op: 'quickreach.add',
                summary: 'Quick Reach › add "Cursor"',
                risk: 'additive',
                status: 'applied',
                undo: { op: 'quickreach.remove' },
              },
            ],
          },
        ]),
        (e) => e as Error,
      );
    });

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <MainLayoutPropsProvider
            activeBoardId={() => 'cb-1'}
            activeProjectId={() => 'cp-1'}
            createMemoryOpen={() => false}
            setCreateMemoryOpen={() => false}
            currentRepo={() => 'C:\\Arbeit\\fabrik'}
            canvas={() => emptyCanvasLink()}
            fallbackScreen={() => 'chats'}
          >
            <ChatsView projectId="cp-1" boardId="cb-1" repoPath="C:\\Arbeit\\fabrik" />
          </MainLayoutPropsProvider>
        </AppProvider>
      ),
      host,
    );
    try {
      await new Promise((resolve) => setTimeout(resolve, 200));
      expect(calls['canvasListProjects']).toBe(1);
      expect(calls['canvasListBoards']).toBe(1);
      expect(calls['canvasListACPSessions']).toBe(1);
      expect(calls['homeListChangeSets']).toBeUndefined();
      expect(host.querySelector('[data-testid="change-set-card"]')).toBeNull();
      expect(host.textContent).toContain('Architecture Review');
      expect(host.textContent).toContain('Everything loaded cleanly.');
    } finally {
      dispose();
      host.remove();
      s1.mockRestore();
      s2.mockRestore();
      s3.mockRestore();
      s4.mockRestore();
      s5.mockRestore();
      s6.mockRestore();
      s7.mockRestore();
    }
  });
});
