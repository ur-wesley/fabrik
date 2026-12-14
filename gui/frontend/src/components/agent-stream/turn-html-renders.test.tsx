import { afterEach, describe, expect, spyOn, test } from 'bun:test';
import { errAsync, ok, okAsync } from '@ur-wesley/ts-prelude/result';
import { render } from 'solid-js/web';
import { canvasChatHTMLRendersApi } from '../../lib/api/canvas-chat-html-renders';
import type { CanvasChatHTMLRender } from '../../types/canvas';
import type { HtmlRenderRef } from './html-render-events';
import { TurnHtmlRenders } from './turn-html-renders';

interface RestorableSpy {
  readonly mockRestore: () => void;
}

const spies: RestorableSpy[] = [];

afterEach(() => {
  for (const spy of spies.splice(0)) {
    spy.mockRestore();
  }
  document.body.innerHTML = '';
});

function fixture(overrides: Partial<CanvasChatHTMLRender> = {}): CanvasChatHTMLRender {
  return {
    id: 'hr_0123456789ab',
    session_id: 'cas-html-1',
    turn_id: '',
    title: 'Issue status mix',
    html: '<p>chart</p>',
    created_at: '2026-12-14T10:00:00Z',
    height: 280,
    ...overrides,
  };
}

function ref(overrides: Partial<HtmlRenderRef> = {}): HtmlRenderRef {
  return { id: 'hr_0123456789ab', title: 'Issue status mix', height: 280, ...overrides };
}

function pageRef(index: number): HtmlRenderRef {
  return {
    id: `hr_${index.toString(16).padStart(12, '0')}`,
    title: `Page ${index}`,
    height: 280,
  };
}

async function waitFor<T>(find: () => T | null, timeoutMs = 3000): Promise<T> {
  const started = Date.now();
  for (;;) {
    const found = find();
    if (found !== null) {
      return found;
    }
    if (Date.now() - started > timeoutMs) {
      throw new Error('Timed out waiting for the rendered frame');
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
}

async function flush(): Promise<void> {
  await new Promise((resolve) => setTimeout(resolve, 0));
  await new Promise((resolve) => setTimeout(resolve, 0));
}

function iframes(host: HTMLElement): HTMLIFrameElement[] {
  return [...host.querySelectorAll<HTMLIFrameElement>('iframe')];
}

function spyOnRead(
  read: (
    sessionId: string,
    renderId: string,
  ) => ReturnType<typeof canvasChatHTMLRendersApi.chatReadHtmlRender>,
): { readonly calls: string[] } {
  const calls: string[] = [];
  const spy = spyOn(canvasChatHTMLRendersApi, 'chatReadHtmlRender').mockImplementation(
    (sessionId, renderId) => {
      calls.push(`${sessionId}:${renderId}`);
      return read(sessionId, renderId);
    },
  );
  spies.push(spy);
  return { calls };
}

interface MountedRenders {
  readonly host: HTMLElement;
  readonly dispose: () => void;
}

function mount(
  sessionId: string,
  refs: readonly HtmlRenderRef[],
  streaming = false,
): MountedRenders {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => <TurnHtmlRenders sessionId={sessionId} refs={refs} streaming={streaming} />,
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

describe('TurnHtmlRenders', () => {
  test('fetches html by id on mount and renders it in the frame', async () => {
    const read = spyOnRead((sessionId, renderId) =>
      okAsync(fixture({ session_id: sessionId, id: renderId })),
    );
    const mounted = mount('cas-html-fetch', [ref()]);
    try {
      const frame = await waitFor(() => iframes(mounted.host)[0] ?? null);
      const srcdoc = frame.getAttribute('srcdoc') ?? '';
      expect(srcdoc).toContain('<p>chart</p>');
      expect(srcdoc).toContain('id="fabrik-theme"');
      expect(frame.getAttribute('title')).toBe('Issue status mix');
      expect(read.calls).toEqual(['cas-html-fetch:hr_0123456789ab']);
    } finally {
      mounted.dispose();
    }
  });

  test('fetches each page once across mounts', async () => {
    const read = spyOnRead((sessionId, renderId) =>
      okAsync(fixture({ session_id: sessionId, id: renderId })),
    );
    const first = mount('cas-html-once', [ref()]);
    try {
      await waitFor(() => iframes(first.host)[0] ?? null);
    } finally {
      first.dispose();
    }

    const second = mount('cas-html-once', [ref()]);
    try {
      const frame = await waitFor(() => iframes(second.host)[0] ?? null);
      expect(frame.getAttribute('srcdoc')).toContain('<p>chart</p>');
      expect(read.calls).toEqual(['cas-html-once:hr_0123456789ab']);
    } finally {
      second.dispose();
    }
  });

  test('renders every reference in order', async () => {
    const pageTitles: Readonly<Record<string, string>> = {
      hr_aaaaaaaaaaaa: 'First',
      hr_bbbbbbbbbbbb: 'Second',
    };
    spyOnRead((sessionId, renderId) =>
      okAsync(
        fixture({
          session_id: sessionId,
          id: renderId,
          html: `<p>${renderId}</p>`,
          title: pageTitles[renderId] ?? renderId,
        }),
      ),
    );
    const mounted = mount('cas-html-many', [
      ref({ id: 'hr_aaaaaaaaaaaa', title: 'First' }),
      ref({ id: 'hr_bbbbbbbbbbbb', title: 'Second' }),
    ]);
    try {
      await waitFor(() => (iframes(mounted.host).length === 2 ? true : null));
      const titles = iframes(mounted.host).map((frame) => frame.getAttribute('title'));
      expect(titles).toEqual(['First', 'Second']);
      expect(iframes(mounted.host)[1]?.getAttribute('srcdoc')).toContain('<p>hr_bbbbbbbbbbbb</p>');
    } finally {
      mounted.dispose();
    }
  });

  test('shows the page mid-turn as soon as it is read', async () => {
    spyOnRead((sessionId, renderId) => okAsync(fixture({ session_id: sessionId, id: renderId })));
    const mounted = mount('cas-html-live', [ref()], true);
    try {
      const frame = await waitFor(() => iframes(mounted.host)[0] ?? null);
      expect(frame.getAttribute('srcdoc')).toContain('<p>chart</p>');
    } finally {
      mounted.dispose();
    }
  });

  test('shows a skeleton until the page is read', async () => {
    spyOnRead(() => new Promise(() => {}) as never);
    const mounted = mount('cas-html-pending', [ref()], true);
    try {
      await flush();
      expect(mounted.host.textContent).toContain('Rendering visual');
      expect(iframes(mounted.host)).toHaveLength(0);
    } finally {
      mounted.dispose();
    }
  });

  test('renders nothing when the read fails', async () => {
    const read = spyOnRead(() => errAsync(new Error('missing')));
    const mounted = mount('cas-html-fail', [ref()]);
    try {
      await flush();
      await flush();
      expect(read.calls).toHaveLength(1);
      expect(iframes(mounted.host)).toHaveLength(0);
      expect(mounted.host.textContent).not.toContain('Rendering visual');
    } finally {
      mounted.dispose();
    }
  });

  test('concurrent mounts share one in-flight read and both render', async () => {
    let resolveRead: (() => void) | undefined;
    const read = spyOnRead(
      (sessionId, renderId) =>
        new Promise((resolve) => {
          resolveRead = () => {
            resolve(ok(fixture({ session_id: sessionId, id: renderId })));
          };
        }) as never,
    );
    const first = mount('cas-html-concurrent', [ref()], true);
    const second = mount('cas-html-concurrent', [ref()], true);
    try {
      await flush();
      expect(read.calls).toEqual(['cas-html-concurrent:hr_0123456789ab']);
      expect(first.host.textContent).toContain('Rendering visual');
      expect(second.host.textContent).toContain('Rendering visual');

      resolveRead?.();
      const firstFrame = await waitFor(() => iframes(first.host)[0] ?? null);
      const secondFrame = await waitFor(() => iframes(second.host)[0] ?? null);
      expect(firstFrame.getAttribute('srcdoc')).toContain('<p>chart</p>');
      expect(secondFrame.getAttribute('srcdoc')).toContain('<p>chart</p>');
    } finally {
      first.dispose();
      second.dispose();
    }
  });

  test('retries a failed read after remount instead of caching the failure', async () => {
    let attempts = 0;
    const read = spyOnRead((sessionId, renderId) => {
      attempts += 1;
      return attempts === 1
        ? errAsync(new Error('temporary'))
        : okAsync(fixture({ session_id: sessionId, id: renderId }));
    });
    const first = mount('cas-html-retry', [ref()]);
    try {
      await flush();
      await flush();
      expect(read.calls).toHaveLength(1);
      expect(iframes(first.host)).toHaveLength(0);
    } finally {
      first.dispose();
    }

    const second = mount('cas-html-retry', [ref()]);
    try {
      const frame = await waitFor(() => iframes(second.host)[0] ?? null);
      expect(frame.getAttribute('srcdoc')).toContain('<p>chart</p>');
      expect(read.calls).toHaveLength(2);
    } finally {
      second.dispose();
    }
  });

  test('bounds the render cache and refetches an evicted page', async () => {
    const read = spyOnRead((sessionId, renderId) =>
      okAsync(fixture({ session_id: sessionId, id: renderId })),
    );
    const session = 'cas-html-lru';
    const firstRef = pageRef(0);
    for (let index = 0; index <= 32; index += 1) {
      const mounted = mount(session, [pageRef(index)]);
      try {
        await waitFor(() => iframes(mounted.host)[0] ?? null);
      } finally {
        mounted.dispose();
      }
    }
    expect(read.calls.filter((call) => call.endsWith(`:${firstRef.id}`))).toHaveLength(1);

    const remounted = mount(session, [firstRef]);
    try {
      const frame = await waitFor(() => iframes(remounted.host)[0] ?? null);
      expect(frame.getAttribute('srcdoc')).toContain('<p>chart</p>');
      expect(read.calls.filter((call) => call.endsWith(`:${firstRef.id}`))).toHaveLength(2);
    } finally {
      remounted.dispose();
    }
  });
});
