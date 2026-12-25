/**
 * Parent side of the frame contract in `bridge-messages.ts`: Fabrik's window is the
 * parent, the T3 fork's web app is the child iframe served by Fabrik's chat gate.
 *
 * Both directions check event.source and exact origin and send with an explicit
 * targetOrigin, never "*". Origin comes from FrameURL(), which carries a one-time
 * login token and is never logged or persisted.
 */

import { normalizeEmbedOrigin } from '../embed';
import { repoPathKey } from '../repo';
import {
  parseT3ChatChildMessage,
  t3ChatContextMessage,
  t3ChatNewThreadMessage,
  t3ChatOpenThreadMessage,
  type T3ChatChildSelection,
  type T3ChatTheme,
} from './bridge-messages';

export interface T3ChatMessageEvent {
  readonly data: unknown;
  readonly origin: string;
  readonly source: unknown;
}

export interface T3ChatFrameTarget {
  postMessage(message: unknown, targetOrigin: string): void;
}

export type T3ChatRequest =
  | { readonly type: 'open-thread'; readonly threadId: string }
  | { readonly type: 'new-thread'; readonly projectPath: string };

export interface T3ChatBridgeOptions {
  /** Called for accepted selections. Cause "host" means: remember the thread only. */
  readonly onSelection?: (selection: T3ChatChildSelection) => void;
  /** Called once each time the child announces it is listening. */
  readonly onReady?: () => void;
}

/** Origin of the chat frame URL; only http(s) origins are accepted (never "*"). */
export function frameOriginFromUrl(raw: string): string | null {
  let parsed: URL;
  try {
    parsed = new URL(raw);
  } catch {
    return null;
  }
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
    return null;
  }
  const origin = normalizeEmbedOrigin(parsed.origin);
  return origin === null || origin === '*' ? null : origin;
}

function projectKey(projectPath: string | null): string {
  return projectPath === null || projectPath.trim() === '' ? '' : repoPathKey(projectPath);
}

function contextKey(theme: T3ChatTheme, projectPath: string | null): string {
  return `${theme}|${projectKey(projectPath)}`;
}

function selectionKey(threadId: string | null, projectPath: string | null): string {
  return `${threadId ?? ''}\u0000${projectKey(projectPath)}`;
}

/**
 * Parent-side state machine. Attach it to the iframe's contentWindow and the
 * origin of FrameURL(); feed it window message events and the current Fabrik
 * theme / project. It never answers a selection (cause user only updates the
 * app; cause host only updates the remembered thread), and it suppresses the
 * project context echo caused by Fabrik following a user selection.
 */
export class T3ChatBridge {
  private target: T3ChatFrameTarget | null = null;
  private frameOrigin: string | null = null;
  private ready = false;
  private theme: T3ChatTheme = 'dark';
  private projectPath: string | null = null;
  private lastContextKey: string | null = null;
  private lastSelectionKey: string | null = null;
  private pending: T3ChatRequest | null = null;
  private suppressProjectKey: string | null = null;
  private readonly options: T3ChatBridgeOptions;

  constructor(options: T3ChatBridgeOptions = {}) {
    this.options = options;
  }

  /** Binds a freshly mounted/reloaded iframe. Returns false for an invalid URL. */
  attach(target: T3ChatFrameTarget | null, frameUrl: string): boolean {
    const origin = frameOriginFromUrl(frameUrl);
    if (target === null || origin === null) {
      this.detach();
      return false;
    }
    this.target = target;
    this.frameOrigin = origin;
    this.ready = false;
    this.lastContextKey = null;
    this.lastSelectionKey = null;
    this.suppressProjectKey = null;
    return true;
  }

  detach(): void {
    this.target = null;
    this.frameOrigin = null;
    this.ready = false;
    this.lastContextKey = null;
    this.lastSelectionKey = null;
  }

  isAttached(): boolean {
    return this.target !== null && this.frameOrigin !== null;
  }

  isReady(): boolean {
    return this.ready;
  }

  origin(): string | null {
    return this.frameOrigin;
  }

  pendingRequest(): T3ChatRequest | null {
    return this.pending;
  }

  /**
   * Updates Fabrik's theme and current project. Sends context when ready and when
   * either value actually changed; identical context is dropped.
   */
  setContext(theme: T3ChatTheme, projectPath: string | null): boolean {
    const cleanProject =
      projectPath !== null && projectPath.trim() !== '' ? projectPath.trim() : null;
    const previousTheme = this.theme;
    this.theme = theme;
    this.projectPath = cleanProject;
    const key = contextKey(theme, cleanProject);
    if (
      this.suppressProjectKey !== null &&
      this.suppressProjectKey === projectKey(cleanProject) &&
      previousTheme === theme
    ) {
      // Fabrik followed the child's user selection; never answer it with context.
      this.suppressProjectKey = null;
      this.lastContextKey = key;
      return false;
    }
    this.suppressProjectKey = null;
    return this.sendContext(key, false);
  }

  /** Handles one window message; anything off-contract is ignored. */
  handleMessage(event: T3ChatMessageEvent): 'ready' | 'selection' | 'ignored' {
    if (this.target === null || event.source !== this.target) {
      return 'ignored';
    }
    const origin = normalizeEmbedOrigin(event.origin);
    if (origin === null || origin !== this.frameOrigin) {
      return 'ignored';
    }
    const message = parseT3ChatChildMessage(event.data);
    if (message === null) {
      return 'ignored';
    }
    if (message.type === 'ready') {
      this.ready = true;
      this.sendContext(contextKey(this.theme, this.projectPath), true);
      this.flushPending();
      this.options.onReady?.();
      return 'ready';
    }
    const key = selectionKey(message.threadId, message.projectPath);
    if (key === this.lastSelectionKey) {
      return 'ignored';
    }
    this.lastSelectionKey = key;
    if (message.cause === 'user' && message.projectPath !== null) {
      // The app will switch Fabrik's project to this path; do not echo it back.
      this.suppressProjectKey = projectKey(message.projectPath);
    }
    this.options.onSelection?.(message);
    return 'selection';
  }

  requestOpenThread(threadId: string): boolean {
    const clean = threadId.trim();
    if (clean === '') {
      return false;
    }
    return this.request({ type: 'open-thread', threadId: clean });
  }

  requestNewThread(projectPath: string): boolean {
    return this.request({ type: 'new-thread', projectPath: projectPath.trim() });
  }

  /** For a deliberate iframe reload (Retry); the next ready re-sends context. */
  resetForReload(): void {
    this.ready = false;
    this.lastContextKey = null;
    this.lastSelectionKey = null;
    this.suppressProjectKey = null;
  }

  private request(request: T3ChatRequest): boolean {
    if (this.ready) {
      this.sendRequest(request);
      return true;
    }
    // Only the latest pending request is kept; it is sent on the next ready.
    this.pending = request;
    return true;
  }

  private sendRequest(request: T3ChatRequest): void {
    if (this.target === null || this.frameOrigin === null) {
      return;
    }
    this.post(
      request.type === 'open-thread'
        ? t3ChatOpenThreadMessage(request.threadId)
        : t3ChatNewThreadMessage(request.projectPath),
      this.frameOrigin,
    );
  }

  private flushPending(): void {
    const request = this.pending;
    this.pending = null;
    if (request !== null) {
      this.sendRequest(request);
    }
  }

  private sendContext(key: string, force: boolean): boolean {
    if (!this.ready || this.target === null || this.frameOrigin === null) {
      return false;
    }
    if (!force && key === this.lastContextKey) {
      return false;
    }
    this.lastContextKey = key;
    this.post(t3ChatContextMessage(this.theme, this.projectPath), this.frameOrigin);
    return true;
  }

  private post(message: unknown, origin: string): void {
    const target = this.target;
    if (target === null) {
      return;
    }
    try {
      target.postMessage(message, origin);
    } catch {
      // The iframe may already be gone; there is nothing to recover.
    }
  }
}
