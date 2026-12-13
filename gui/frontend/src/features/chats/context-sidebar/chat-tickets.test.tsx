import { afterEach, describe, expect, it, spyOn } from 'bun:test';
import { render } from 'solid-js/web';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { AppProvider } from '../../../context/app-context';
import { api } from '../../../lib/api';
import type { CanvasACPSession, CanvasChatMessage } from '../../../types/canvas';
import type { IssueDetail } from '../../../types/issue';
import { ChatTickets } from './chat-tickets';

const activeSpies: { mockRestore: () => void }[] = [];
const activeDisposers: (() => void)[] = [];

afterEach(() => {
  for (const dispose of activeDisposers.splice(0)) {
    dispose();
  }
  for (const spy of activeSpies.splice(0)) {
    spy.mockRestore();
  }
});

function detail(id: string, overrides: Partial<IssueDetail> = {}): IssueDetail {
  return {
    id,
    title: `Fix login ${id}`,
    body: '',
    acceptance: 'Refresh keeps the session',
    status: 'active',
    priority: 1,
    kind: 'task',
    blocking: [],
    dependencies: [],
    dependents: [],
    dependency_count: 0,
    dependent_count: 0,
    comment_count: 0,
    comments: [],
    ...overrides,
  };
}

function session(toolsConfigJSON = '{}'): CanvasACPSession {
  return {
    id: 'cas-1',
    board_id: 'cb-1',
    provider: 'opencode',
    model: 'mock-default',
    provider_session_id: '',
    scope_json: '[]',
    agent: 'general',
    access_mode: 'full',
    title: 'Test Chat',
    message_count: 0,
    queue_paused: false,
    replay_pending: false,
    auto_continue: true,
    auto_continue_count: 0,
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
    tools_config_json: toolsConfigJSON,
    archived_at: '',
    created_at: '2026-12-12T10:00:00Z',
    last_message_at: '2026-12-12T10:00:00Z',
  };
}

function reply(body: string): CanvasChatMessage {
  return {
    id: 'm-reply',
    session_id: 'cas-1',
    role: 'assistant',
    body,
    patch_json: null,
    activity_json: null,
    attachments_json: '[]',
    created_at: '2026-12-12T10:00:00Z',
  } as unknown as CanvasChatMessage;
}

function mount(toolsConfigJSON: string, options: { readOnly?: boolean } = {}) {
  const updates: CanvasACPSession[] = [];
  let dispose!: () => void;
  const host = document.createElement('div');
  document.body.appendChild(host);
  dispose = render(
    () => (
      <AppProvider>
        <ChatTickets
          sessionId="cas-1"
          repo="/repo"
          config={toolsConfigJSON}
          messages={[reply('## Plan\n1. Add a cache hook\n2. Invalidate it')]}
          readOnly={options.readOnly ?? false}
          onUpdated={(next) => updates.push(next)}
        />
      </AppProvider>
    ),
    host,
  );
  activeDisposers.push(() => {
    dispose();
    host.remove();
  });
  return { host, updates };
}

async function flush(): Promise<void> {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 15));
}

function input(host: HTMLElement, label: string): HTMLInputElement {
  const node = host.querySelector<HTMLInputElement>(`input[aria-label="${label}"]`);
  if (node === null) throw new Error(`missing input ${label}`);
  return node;
}

function button(host: HTMLElement, text: string): HTMLButtonElement {
  const node = [...host.querySelectorAll('button')].find(
    (item) => (item.textContent ?? '').trim() === text,
  );
  if (node === undefined) throw new Error(`missing button ${text}`);
  return node;
}

function type(node: HTMLInputElement, value: string): void {
  node.value = value;
  node.dispatchEvent(new Event('input', { bubbles: true }));
}

describe('ChatTickets ticket actions', () => {
  it('loads the linked issue and shows its status and acceptance criteria', async () => {
    const show = spyOn(api, 'showIssue').mockImplementation(() => okAsync(detail('f-1')));
    activeSpies.push(show);
    const { host } = mount(JSON.stringify({ linked_issues: ['f-1'] }));
    await flush();

    expect(show.mock.calls).toEqual([['/repo', 'f-1']]);
    expect(host.textContent).toContain('Fix login f-1');
    expect(host.textContent).toContain('active');
    expect(host.textContent).toContain('Refresh keeps the session');
  });

  it('links an existing issue to the session without creating a card', async () => {
    const setTools = spyOn(api, 'canvasChatSetSessionTools').mockImplementation(
      (_sid, _repo, json) => okAsync(session(json)),
    );
    activeSpies.push(
      spyOn(api, 'showIssue').mockImplementation((_repo, id) => okAsync(detail(id))),
      spyOn(api, 'canvasGetACPSession').mockImplementation(() =>
        okAsync(session('{"linked_issues":["f-1"]}')),
      ),
      setTools,
      spyOn(api, 'createIssue').mockImplementation(() => {
        throw new Error('must not create an issue when linking');
      }),
      spyOn(api, 'canvasCreateThought').mockImplementation(() => {
        throw new Error('must not create a card when linking');
      }),
    );
    const { host, updates } = mount(JSON.stringify({ linked_issues: ['f-1'] }));
    await flush();

    type(input(host, 'Issue ID'), 'f-2');
    button(host, 'Link existing issue').click();
    await flush();

    expect(setTools.mock.calls.length).toBe(1);
    const call = setTools.mock.calls[0] ?? [];
    expect(call[0]).toBe('cas-1');
    expect(call[1]).toBe('/repo');
    expect(JSON.parse(String(call[2]))).toEqual({ linked_issues: ['f-1', 'f-2'] });
    expect(updates.map((entry) => entry.tools_config_json)).toEqual([
      JSON.stringify({ linked_issues: ['f-1', 'f-2'] }),
    ]);
  });

  it('hides note and create controls in read-only access', async () => {
    activeSpies.push(spyOn(api, 'showIssue').mockImplementation(() => okAsync(detail('f-1'))));
    const { host } = mount(JSON.stringify({ linked_issues: ['f-1'] }), { readOnly: true });
    await flush();

    expect(host.textContent).not.toContain('Add progress note to f-1');
    expect(host.textContent).not.toContain('Create issue from reply');
    expect(host.querySelector('input[aria-label="Progress note"]')).toBeNull();
  });

  it('adds a progress note through the issue comment API', async () => {
    const post = spyOn(api, 'postIssueComment').mockImplementation(() =>
      okAsync({ id: 'c-1', body: 'shipped' }),
    );
    activeSpies.push(
      spyOn(api, 'showIssue').mockImplementation(() => okAsync(detail('f-1'))),
      post,
      spyOn(api, 'canvasGetACPSession').mockImplementation(() =>
        okAsync(session('{"linked_issues":["f-1"]}')),
      ),
      spyOn(api, 'canvasChatSetSessionTools').mockImplementation((_sid, _repo, json) =>
        okAsync(session(json)),
      ),
    );
    const { host } = mount(JSON.stringify({ linked_issues: ['f-1'] }));
    await flush();

    type(input(host, 'Progress note'), 'shipped');
    button(host, 'Add progress note to f-1').click();
    await flush();

    expect(post.mock.calls).toEqual([['/repo', 'f-1', 'shipped', { isNote: true }]]);
    expect(input(host, 'Progress note').value).toBe('');
  });

  it('creates an issue from the latest reply with a stable request key, then links it', async () => {
    const create = spyOn(api, 'createIssue').mockImplementation(() => okAsync(detail('f-9')));
    activeSpies.push(
      spyOn(api, 'showIssue').mockImplementation((_repo, id) => okAsync(detail(id))),
      create,
      spyOn(api, 'canvasGetACPSession').mockImplementation(() => okAsync(session('{}'))),
      spyOn(api, 'canvasChatSetSessionTools').mockImplementation((_sid, _repo, json) =>
        okAsync(session(json)),
      ),
    );
    const { host, updates } = mount(JSON.stringify({ linked_issues: ['f-1'] }));
    await flush();

    type(input(host, 'New issue title'), 'Track cache invalidation');
    button(host, 'Create issue from reply').click();
    await flush();

    expect(create.mock.calls.length).toBe(1);
    const inputArg = create.mock.calls[0]?.[1] as {
      readonly title: string;
      readonly body: string;
      readonly request_key: string;
    };
    expect(create.mock.calls[0]?.[0]).toBe('/repo');
    expect(inputArg.title).toBe('Track cache invalidation');
    expect(inputArg.body).toContain('Add a cache hook');
    expect(inputArg.request_key).toContain('reply/cas-1/m-reply/Track cache invalidation');
    expect(updates.length).toBe(1);
  });
});
