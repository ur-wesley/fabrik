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
  const previousProvider = state.provider();
  const previousModel = state.model();
  state.setProvider(value);
  const sessionId = opts.sessionId();
  if (sessionId === null) {
    return null;
  }
  const restore = (): void => {
    state.setProvider(previousProvider);
    state.setModel(previousModel);
  };
  const card = state.discovery().find((entry: CanvasACPDiscovery) => entry.provider === value);
  // A provider that was never loaded, or whose cache came back empty, is fetched fresh so newly
  // enabled models appear immediately instead of behind a stale 30 s cache entry.
  const cachedForProvider = state.modelsByProvider()[value] ?? [];
  const needsFresh = !state.loadedProviders().has(value) || cachedForProvider.length === 0;
  const listed = await fetchCanvasModels(value, needsFresh ? { fresh: true } : undefined).catch(
    () => null,
  );
  if (listed !== null) {
    state.setModelsForProvider(value, mapCanvasModelsToChatModels(listed));
  }
  const model =
    listed === null
      ? null
      : resolveModelForProvider(listed, previousModel, card?.default_model ?? '');
  if (model === null) {
    restore();
    toast.error(`No enabled models for ${value} — enable one in Settings`);
    return null;
  }
  const res = await api.canvasChatSetProvider(sessionId, value, model);
  if (!res.isOk()) {
    restore();
    toast.error(`Provider switch failed: ${res.error.message}`);
    return null;
  }
  state.setModel(model);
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
