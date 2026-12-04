import { createSignal } from 'solid-js';
import { api } from '../lib/api';
import { buildIconLookupKey, extractActionTarget } from '../lib/launcher';
import type {
  QuickReachIconLookup,
  QuickReachItem,
  QuickReachStackAction,
} from '../types/quick-reach';

const SKIP_KINDS = new Set(['url', 'stack', 'delay']);
const MAX_ICON_CACHE_ENTRIES = 100;

export function shouldLookupNativeIcon(kind: string, target: string): boolean {
  const cleanTarget = target.trim();
  if (cleanTarget === '') {
    return false;
  }
  const normKind = kind.trim().toLowerCase();
  if (SKIP_KINDS.has(normKind)) {
    return false;
  }
  if (/^https?:\/\//iu.test(cleanTarget) || /^mailto:/iu.test(cleanTarget)) {
    return false;
  }
  return true;
}

export function createQuickReachIconCache() {
  const [iconDataUrls, setIconDataUrls] = createSignal<Readonly<Record<string, string>>>({});
  const attempted = new Set<string>();
  const pending = new Map<string, QuickReachIconLookup>();
  let flushScheduled = false;
  let queuedRepoPath = '';

  const flush = async (): Promise<void> => {
    flushScheduled = false;
    if (pending.size === 0) {
      return;
    }
    const batch = Array.from(pending.values());
    const repoPath = queuedRepoPath;
    pending.clear();

    const res = await api.qrResolveIcons(repoPath, batch);
    if (res.isErr()) {
      return;
    }
    const resolved = res.value;
    const entries = Object.entries(resolved).filter(([, v]) => v !== '');
    if (entries.length === 0) {
      return;
    }
    setIconDataUrls((prev) => {
      const next: Record<string, string> = { ...prev };
      for (const [k, v] of entries) {
        next[k] = v;
      }
      const keys = Object.keys(next);
      if (keys.length > MAX_ICON_CACHE_ENTRIES) {
        const dropCount = keys.length - MAX_ICON_CACHE_ENTRIES;
        for (let i = 0; i < dropCount; i += 1) {
          const dropKey = keys[i];
          if (dropKey !== undefined) {
            delete next[dropKey];
            attempted.delete(dropKey);
          }
        }
      }
      return next;
    });
  };

  const requestIconResolution = (
    req: Omit<QuickReachIconLookup, 'key'>,
    repoPath?: string | null,
    force = false,
  ): void => {
    if (!shouldLookupNativeIcon(req.kind, req.target)) {
      return;
    }
    const wd = req.working_dir ?? '';
    const key = buildIconLookupKey(req.kind, req.target, wd);
    if (!force && (attempted.has(key) || iconDataUrls()[key] !== undefined)) {
      return;
    }
    attempted.add(key);
    if (repoPath !== undefined && repoPath !== null && repoPath.trim() !== '') {
      queuedRepoPath = repoPath;
    }
    pending.set(key, {
      key,
      kind: req.kind,
      target: req.target,
      working_dir: wd,
    });
    if (!flushScheduled) {
      flushScheduled = true;
      queueMicrotask(() => {
        void flush();
      });
    }
  };

  const resolveBatchForState = (
    items: readonly QuickReachItem[],
    actions: readonly QuickReachStackAction[],
    repoPath?: string | null,
  ): void => {
    for (const item of items) {
      requestIconResolution(
        { kind: item.kind, target: item.target, working_dir: item.working_dir },
        repoPath,
      );
    }
    for (const action of actions) {
      const { target, workingDir } = extractActionTarget(action);
      if (target !== '') {
        requestIconResolution(
          { kind: action.action_type, target, working_dir: workingDir },
          repoPath,
        );
      }
    }
  };

  return {
    iconDataUrls,
    requestIconResolution,
    resolveBatchForState,
  };
}
