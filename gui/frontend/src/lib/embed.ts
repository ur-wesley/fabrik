/**
 * Embedded-host contract for running Fabrik's UI inside another app (T3 Code).
 *
 * The Go embed gate injects `/embed/config.js` as the first script in `<head>`:
 *
 *   window.__FABRIK_EMBED__ = { host: "t3", v: 1, parentOrigins: ["t3code://app"] }
 *
 * Embedded mode implies a live backend but no native Wails window (see `runtime.ts`).
 * A missing or malformed config means the UI runs as a normal desktop/browser app.
 *
 * Bridge (postMessage):
 * - parent -> Fabrik: { source: "t3code", v: 1, type: "context", theme, projectPath }
 * - Fabrik -> parent: { source: "fabrik", v: 1, type: "ready" }
 *                     { source: "fabrik", v: 1, type: "open-thread", threadId }
 *
 * Every receiver checks source, origin and shape and ignores anything else. Senders
 * always use an explicit target origin from the config, never "*".
 */

import { isPlainRecord } from './record-utils';
import { repoPathKey } from './repo';
import type { Screen } from '../types/workspace';

export type EmbedTheme = 'dark' | 'light';

export interface EmbedConfig {
  readonly host: 't3';
  readonly v: 1;
  readonly parentOrigins: readonly string[];
}

export interface EmbedContext {
  readonly theme: EmbedTheme;
  readonly projectPath: string | null;
}

export interface EmbedMessageEvent {
  readonly data: unknown;
  readonly origin: string;
  readonly source: unknown;
}

export interface EmbedParent {
  postMessage(message: unknown, targetOrigin: string): void;
}

export interface EmbedBridgeHost {
  addEventListener(type: 'message', listener: (event: EmbedMessageEvent) => void): void;
  removeEventListener(type: 'message', listener: (event: EmbedMessageEvent) => void): void;
  readonly parent: EmbedParent | null;
}

/**
 * Per-field delta of a parent context message. Fields absent from the message
 * were unchanged since the previous accepted message, so a theme-only change
 * never re-delivers (and never re-applies) the project.
 */
export interface EmbedContextUpdate {
  readonly theme?: EmbedTheme;
  /** `null` means the host cleared its project; `undefined` (absent) means unchanged. */
  readonly projectPath?: string | null;
}

export interface EmbedBridgeOptions {
  readonly onContext: (update: EmbedContextUpdate) => void;
  /** Test seam: defaults to the real window. */
  readonly host?: EmbedBridgeHost | null;
  /** Test seam: defaults to `host.parent`. */
  readonly parent?: EmbedParent | null;
}

export const EMBED_CONFIG_KEY = '__FABRIK_EMBED__' as const;
export const EMBED_SOURCE_PARENT = 't3code' as const;
export const EMBED_SOURCE_FABRIK = 'fabrik' as const;
export const EMBED_VERSION = 1 as const;

/** Normalises a parent origin for exact comparison; rejects "*", paths and garbage. */
export function normalizeEmbedOrigin(raw: unknown): string | null {
  if (typeof raw !== 'string') {
    return null;
  }
  const trimmed = raw.trim().replace(/\/+$/u, '');
  if (!/^[a-z][a-z0-9+.-]*:\/\/[^\s/]+$/iu.test(trimmed)) {
    return null;
  }
  return trimmed.toLowerCase();
}

/** Validates the injected embed config object. Anything malformed returns null. */
export function parseEmbedConfig(raw: unknown): EmbedConfig | null {
  if (!isPlainRecord(raw)) {
    return null;
  }
  if (raw['host'] !== 't3' || raw['v'] !== EMBED_VERSION) {
    return null;
  }
  const originsRaw = raw['parentOrigins'];
  if (!Array.isArray(originsRaw) || originsRaw.length === 0) {
    return null;
  }
  const origins: string[] = [];
  for (const entry of originsRaw) {
    const origin = normalizeEmbedOrigin(entry);
    if (origin === null) {
      return null;
    }
    if (!origins.includes(origin)) {
      origins.push(origin);
    }
  }
  return { host: 't3', v: EMBED_VERSION, parentOrigins: origins };
}

function readRawEmbedConfig(): unknown {
  if (typeof window === 'undefined') {
    return undefined;
  }
  try {
    return Reflect.get(window, EMBED_CONFIG_KEY);
  } catch {
    return undefined;
  }
}

/** The validated embed config, or null when this window is not embedded. */
export function getEmbedConfig(): EmbedConfig | null {
  return parseEmbedConfig(readRawEmbedConfig());
}

/** True when the UI runs inside a supported host (T3 Code). */
export function isEmbedded(): boolean {
  return getEmbedConfig() !== null;
}

/** T3 provides chat, so Fabrik hides its own chat surfaces when embedded. */
export function isChatAvailable(): boolean {
  return !isEmbedded();
}

/** Maps a requested screen to one the current host actually offers. */
export function restrictScreenForHost(screen: Screen): Screen {
  return screen === 'chats' && !isChatAvailable() ? 'overview' : screen;
}

/** Narrows a parent -> Fabrik message to a context update; null for anything else. */
export function parseEmbedContextMessage(data: unknown): EmbedContext | null {
  if (!isPlainRecord(data)) {
    return null;
  }
  if (
    data['source'] !== EMBED_SOURCE_PARENT ||
    data['v'] !== EMBED_VERSION ||
    data['type'] !== 'context'
  ) {
    return null;
  }
  const theme = data['theme'];
  if (theme !== 'dark' && theme !== 'light') {
    return null;
  }
  const projectRaw = data['projectPath'];
  if (projectRaw !== null && typeof projectRaw !== 'string') {
    return null;
  }
  const projectPath =
    typeof projectRaw === 'string' && projectRaw.trim() !== '' ? projectRaw.trim() : null;
  return { theme, projectPath };
}

function projectPathKey(projectPath: string | null): string | null {
  return projectPath === null ? null : repoPathKey(projectPath);
}

function defaultBridgeHost(): EmbedBridgeHost | null {
  if (typeof window === 'undefined') {
    return null;
  }
  return window;
}

function postToParent(parent: EmbedParent, config: EmbedConfig, message: unknown): void {
  for (const origin of config.parentOrigins) {
    try {
      parent.postMessage(message, origin);
    } catch {
      // The parent frame may already be gone; there is nothing to recover.
    }
  }
}

/**
 * Starts listening for parent context messages and announces readiness once.
 * Theme and project are deduplicated separately: a message carrying the same
 * theme only updates the theme, the same project only updates the project, and
 * an identical repeat is dropped, so a theme change never re-applies a project
 * the user picked by hand. Returns the cleanup function.
 */
export function startEmbedBridge(options: EmbedBridgeOptions): () => void {
  const config = getEmbedConfig();
  if (config === null) {
    return () => {};
  }
  const host = options.host !== undefined ? options.host : defaultBridgeHost();
  if (host === null) {
    return () => {};
  }
  const parent = options.parent !== undefined ? options.parent : host.parent;
  if (parent === null) {
    return () => {};
  }
  const allowed = new Set(config.parentOrigins);
  let themeSeen = false;
  let lastTheme: EmbedTheme | null = null;
  let projectSeen = false;
  let lastProjectKey: string | null = null;

  const listener = (event: EmbedMessageEvent): void => {
    if (event.source !== parent) {
      return;
    }
    const origin = normalizeEmbedOrigin(event.origin);
    if (origin === null || !allowed.has(origin)) {
      return;
    }
    const context = parseEmbedContextMessage(event.data);
    if (context === null) {
      return;
    }
    const nextProjectKey = projectPathKey(context.projectPath);
    const themeChanged = !themeSeen || lastTheme !== context.theme;
    const projectChanged = !projectSeen || lastProjectKey !== nextProjectKey;
    if (!themeChanged && !projectChanged) {
      return;
    }
    const update: { theme?: EmbedTheme; projectPath?: string | null } = {};
    if (themeChanged) {
      themeSeen = true;
      lastTheme = context.theme;
      update.theme = context.theme;
    }
    if (projectChanged) {
      projectSeen = true;
      lastProjectKey = nextProjectKey;
      update.projectPath = context.projectPath;
    }
    options.onContext(update);
  };

  host.addEventListener('message', listener);
  postToParent(parent, config, {
    source: EMBED_SOURCE_FABRIK,
    v: EMBED_VERSION,
    type: 'ready',
  });
  return () => {
    host.removeEventListener('message', listener);
  };
}

/** Asks the parent host to open a T3 chat thread. Returns false when not embedded. */
export function sendEmbedOpenThread(threadId: string, host?: EmbedBridgeHost | null): boolean {
  const config = getEmbedConfig();
  if (config === null) {
    return false;
  }
  const trimmed = threadId.trim();
  if (trimmed === '') {
    return false;
  }
  const resolvedHost = host !== undefined ? host : defaultBridgeHost();
  const parent = resolvedHost?.parent ?? null;
  if (parent === null) {
    return false;
  }
  postToParent(parent, config, {
    source: EMBED_SOURCE_FABRIK,
    v: EMBED_VERSION,
    type: 'open-thread',
    threadId: trimmed,
  });
  return true;
}

/**
 * Tells an embedded host which project the user picked in Fabrik. Only called on a real
 * user pick, never as an answer to the host's context message.
 */
export function sendEmbedProject(projectPath: string, host?: EmbedBridgeHost | null): boolean {
  const config = getEmbedConfig();
  if (config === null) {
    return false;
  }
  const trimmed = projectPath.trim();
  if (trimmed === '') {
    return false;
  }
  const resolvedHost = host !== undefined ? host : defaultBridgeHost();
  const parent = resolvedHost?.parent ?? null;
  if (parent === null) {
    return false;
  }
  postToParent(parent, config, {
    source: EMBED_SOURCE_FABRIK,
    v: EMBED_VERSION,
    type: 'project',
    projectPath: trimmed,
  });
  return true;
}

/**
 * Finds the Fabrik-known path matching a host-provided project path, or null.
 * Matching normalises Windows drive case and slash direction via `repoPathKey`.
 */
export function matchKnownProject(
  projectPath: string | null | undefined,
  knownPaths: readonly string[],
): string | null {
  if (projectPath === null || projectPath === undefined) {
    return null;
  }
  const key = repoPathKey(projectPath);
  if (key === '') {
    return null;
  }
  for (const candidate of knownPaths) {
    if (repoPathKey(candidate) === key) {
      return candidate;
    }
  }
  return null;
}
