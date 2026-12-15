import { toast } from 'solid-sonner';
import { invalidateTurnChanges } from '../../components/agent-stream/turn-changes-cache';
import { api } from '../../lib/api';
import { fetchCanvasModels, invalidateChatHistoryQueries } from '../../lib/queries';
import {
  isCanvasACPProvider,
  type CanvasACPDiscovery,
  type CanvasACPSession,
} from '../../types/canvas';
import { resolveModelForProvider } from './resolve-provider-model';
import { mapCanvasModelsToChatModels } from './use-chat-acp-catalog';
import type { ChatCenterStateStore } from './use-chat-center-state';

export interface ProviderSwitchOptions {
  readonly state: ChatCenterStateStore;
  readonly sessionId: () => string | null;
  readonly reloadHistory?: (sessionId: string) => Promise<void> | void;
  readonly onSessionUpdated?: (session: CanvasACPSession) => void;
}

export interface ProviderSwitchActions {
  /** Picking a provider in the composer: a draft only changes, an idle thread is switched. */
  readonly handleProviderChange: (value: string) => Promise<CanvasACPSession | null>;
}

type ProviderSwitchProvider = ReturnType<ChatCenterStateStore['provider']>;

interface ProviderSwitchTracker {
  readonly seq: number;
  readonly baseProvider: ProviderSwitchProvider;
  readonly baseModel: string;
}

// Per-chat-pane monotonic switch sequence plus the provider/model pair to restore
// if the latest switch fails. Kept per state so panes never invalidate each other.
const switchTrackers = new WeakMap<object, ProviderSwitchTracker>();

/**
 * Point an existing idle thread at another ACP provider. The backend replays the transcript
 * into the new provider, so the history is reloaded right after and every turn's changes memo
 * is dropped. While a turn runs the picker is locked and this is a no-op.
 *
 * The picker already shows the new provider optimistically; every failure path puts the previous
 * provider and model back, so the picker never claims a switch the session did not take.
 */
export async function switchChatProvider(
  opts: ProviderSwitchOptions,
  value: string,
): Promise<CanvasACPSession | null> {
  if (!isCanvasACPProvider(value)) {
    return null;
  }
  const { state } = opts;
  if (state.sending()) {
    return null;
  }
  const existing = switchTrackers.get(state);
  const seq = (existing?.seq ?? 0) + 1;
  const baseProvider = existing?.baseProvider ?? state.provider();
  const baseModel = existing?.baseModel ?? state.model();
  switchTrackers.set(state, { seq, baseProvider, baseModel });
  const isCurrent = (): boolean => switchTrackers.get(state)?.seq === seq;
  const clearIfCurrent = (): void => {
    if (isCurrent()) {
      switchTrackers.delete(state);
    }
  };
  state.setProvider(value);
  const sessionId = opts.sessionId();
  if (sessionId === null) {
    clearIfCurrent();
    return null;
  }
  const restore = (): void => {
    if (!isCurrent()) {
      return;
    }
    state.setProvider(baseProvider);
    state.setModel(baseModel);
  };
  const card = state.discovery().find((entry: CanvasACPDiscovery) => entry.provider === value);
  // A provider that was never loaded, or whose cache came back empty, is fetched fresh so newly
  // enabled models appear immediately instead of behind a stale 30 s cache entry.
  const cachedForProvider = state.modelsByProvider()[value] ?? [];
  const needsFresh = !state.loadedProviders().has(value) || cachedForProvider.length === 0;
  const listed = await fetchCanvasModels(value, needsFresh ? { fresh: true } : undefined).catch(
    () => null,
  );
  if (!isCurrent()) {
    return null;
  }
  if (listed !== null) {
    state.setModelsForProvider(value, mapCanvasModelsToChatModels(listed));
  }
  const model =
    listed === null ? null : resolveModelForProvider(listed, baseModel, card?.default_model ?? '');
  if (model === null) {
    restore();
    clearIfCurrent();
    toast.error(`No enabled models for ${value} — enable one in Settings`);
    return null;
  }
  const res = await api.canvasChatSetProvider(sessionId, value, model);
  if (!isCurrent()) {
    return null;
  }
  if (!res.isOk()) {
    restore();
    clearIfCurrent();
    toast.error(`Provider switch failed: ${res.error.message}`);
    return null;
  }
  // Keep provider and model in one update path so a late completion can never pair
  // provider B with model A.
  state.setProvider(value);
  state.setModel(model);
  clearIfCurrent();
  invalidateTurnChanges(sessionId);
  invalidateChatHistoryQueries(sessionId);
  opts.onSessionUpdated?.(res.value);
  void opts.reloadHistory?.(sessionId);
  toast.success(`Switched this thread to ${value}`);
  return res.value;
}

/** Wire the provider picker of one chat pane to the session switch. */
export function createProviderSwitchActions(opts: ProviderSwitchOptions): ProviderSwitchActions {
  return {
    handleProviderChange: (value: string): Promise<CanvasACPSession | null> =>
      switchChatProvider(opts, value),
  };
}
