import { createEffect, createSignal, For, onCleanup, Show, type JSX } from 'solid-js';
import { canvasChatHTMLRendersApi } from '../../lib/api/canvas-chat-html-renders';
import type { CanvasChatHTMLRender } from '../../types/canvas';
import { HtmlFrame, type HtmlFrameProps } from '../markdown/html-frame';
import type { HtmlRenderRef } from './html-render-events';

const MAX_RENDER_CACHE_ENTRIES = 32;

/**
 * One read per page per session, kept in a small LRU: the transcript only carries references,
 * so the same id would otherwise be read again on every scroll, remount and reopened chat.
 * Failures are deliberately not cached here so a transient error can be retried on remount.
 */
const renders = new Map<string, CanvasChatHTMLRender>();
const inFlight = new Map<string, Promise<CanvasChatHTMLRender | null>>();

function cacheKey(sessionId: string, renderId: string): string {
  return `${sessionId}::${renderId}`;
}

function cachedRender(key: string): CanvasChatHTMLRender | undefined {
  const cached = renders.get(key);
  if (cached === undefined) {
    return undefined;
  }
  renders.delete(key);
  renders.set(key, cached);
  return cached;
}

function storeRender(key: string, render: CanvasChatHTMLRender): void {
  if (renders.has(key)) {
    renders.delete(key);
  }
  renders.set(key, render);
  while (renders.size > MAX_RENDER_CACHE_ENTRIES) {
    const oldest = renders.keys().next().value;
    if (oldest === undefined) {
      break;
    }
    renders.delete(oldest);
  }
}

function loadRender(sessionId: string, renderId: string): Promise<CanvasChatHTMLRender | null> {
  const key = cacheKey(sessionId, renderId);
  const cached = cachedRender(key);
  if (cached !== undefined) {
    return Promise.resolve(cached);
  }
  const pending = inFlight.get(key);
  if (pending !== undefined) {
    return pending;
  }
  const promise = (async (): Promise<CanvasChatHTMLRender | null> => {
    try {
      const result = await canvasChatHTMLRendersApi.chatReadHtmlRender(sessionId, renderId);
      if (!result.isOk()) {
        return null;
      }
      storeRender(key, result.value);
      return result.value;
    } catch {
      return null;
    } finally {
      inFlight.delete(key);
    }
  })();
  inFlight.set(key, promise);
  return promise;
}

export type TurnHtmlRendersProps = {
  readonly sessionId: string;
  readonly refs: readonly HtmlRenderRef[];
  readonly streaming: boolean;
  readonly repoPath?: string | null;
} & Pick<
  HtmlFrameProps,
  'actionsDisabled' | 'chatActionsDisabled' | 'disabledMcpServers' | 'onChatAction'
>;

/**
 * The pages a turn published with `chat_render_html`, above its final reply. A reopened chat
 * and a live turn render through the same component, so a page looks the same either way.
 */
export function TurnHtmlRenders(props: TurnHtmlRendersProps): JSX.Element {
  // A completed read and a failed one both need a re-render, and neither is a props change.
  const [readCount, setReadCount] = createSignal(0);
  const [failed, setFailed] = createSignal<ReadonlySet<string>>(new Set());
  const requested = new Set<string>();
  let disposed = false;
  const sessionId = (): string => props.sessionId.trim();

  onCleanup(() => {
    disposed = true;
  });

  createEffect(() => {
    const session = sessionId();
    if (session === '') {
      return;
    }
    const failedKeys = failed();
    for (const ref of props.refs) {
      const key = cacheKey(session, ref.id);
      if (requested.has(key) || failedKeys.has(key) || renders.has(key)) {
        continue;
      }
      requested.add(key);
      void loadRender(session, ref.id).then((entry) => {
        if (disposed) {
          return;
        }
        if (entry === null) {
          setFailed((previous) => new Set([...previous, key]));
        }
        setReadCount((count) => count + 1);
      });
    }
  });

  const entryFor = (ref: HtmlRenderRef): CanvasChatHTMLRender | null => {
    readCount();
    const session = sessionId();
    return session === '' ? null : (cachedRender(cacheKey(session, ref.id)) ?? null);
  };

  const unreadableFor = (ref: HtmlRenderRef): boolean => {
    readCount();
    return failed().has(cacheKey(sessionId(), ref.id));
  };

  return (
    <For each={props.refs}>
      {(ref) => (
        <Show when={!unreadableFor(ref)}>
          <HtmlFrame
            html={entryFor(ref)?.html ?? ''}
            title={(entryFor(ref)?.title ?? ref.title).trim() || 'Rendered page'}
            heightHint={ref.height}
            chrome="bare"
            streaming={entryFor(ref) === null}
            repoPath={props.repoPath}
            actionsDisabled={props.actionsDisabled}
            chatActionsDisabled={props.chatActionsDisabled}
            disabledMcpServers={props.disabledMcpServers}
            onChatAction={props.onChatAction}
          />
        </Show>
      )}
    </For>
  );
}
