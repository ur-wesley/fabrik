import {
  fetchCanvasACPConfig,
  fetchCanvasACPDiscovery,
  fetchCanvasModels,
} from '../../lib/queries';
import {
  normalizeCanvasAccessMode,
  normalizeCanvasChatAgent,
  type CanvasACPDiscovery,
  type CanvasACPProvider,
  type CanvasChatAgentId,
  type CanvasModel,
} from '../../types/canvas';
import {
  discoveryCardForProvider,
  discoveryProviderId,
  thinkingForCard,
} from './chat-center-helpers';
import { resolveModelForProvider } from './resolve-provider-model';
import type { ChatCenterModel, ChatCenterStateStore } from './use-chat-center-state';

export interface FetchCatalogOptions {
  readonly fresh?: boolean;
}

/** Maps backend model rows to the chat center's camelCase model shape. */
export function mapCanvasModelsToChatModels(
  list: readonly CanvasModel[],
): readonly ChatCenterModel[] {
  return list.map((entry) => ({
    id: entry.id,
    label: entry.label,
    reasoningMode: entry.reasoning_mode,
    reasoningLevels: entry.reasoning_levels ?? undefined,
    family: entry.family,
    familyLabel: entry.family_label,
    reasoning: entry.reasoning,
    contextWindow: entry.context_window,
    maxOutput: entry.max_output,
  }));
}

/**
 * ACP provider discovery, model list fetching, and default agent/access sync for ChatCenterPane.
 *
 * The three reads go through the query cache (30 s stale), so the pane's mount path and its
 * provider effect share one in-flight call instead of firing the same request twice. Model reads
 * carry a per-provider monotonic sequence: rapid provider switches (`opencode -> claude -> cursor`)
 * commit only the newest answer for each provider, never a slower earlier one, and a late answer
 * for a provider the user already left never touches the active model.
 */
export function createChatAcpCatalog(
  state: ChatCenterStateStore,
  sessionId: () => string | null,
  initialAgent: () => CanvasChatAgentId | undefined,
) {
  let configSeq = 0;
  let discoverySeq = 0;
  const modelsSeq = new Map<CanvasACPProvider, number>();

  const syncThinkingFromCard = (
    list: readonly CanvasACPDiscovery[],
    active: CanvasACPProvider,
  ): void => {
    if (sessionId() !== null) {
      return;
    }
    state.setThinkingLevel(thinkingForCard(discoveryCardForProvider(list, active)));
  };

  const applyDiscovery = (list: readonly CanvasACPDiscovery[]): void => {
    state.setDiscovery(list);
    const enabled = list.filter((entry) => entry.enabled);
    const current = state.provider();
    const currentEnabled = enabled.some((entry) => discoveryProviderId(entry.provider) === current);
    if (enabled.length > 0 && !currentEnabled) {
      const pick = enabled.find((entry) => entry.is_default) ?? enabled[0];
      const next = pick === undefined ? null : discoveryProviderId(pick.provider);
      if (next !== null) {
        state.setProvider(next);
        syncThinkingFromCard(list, next);
        return;
      }
    }
    syncThinkingFromCard(list, current);
  };

  const fetchDefaultsConfig = async (options?: FetchCatalogOptions): Promise<void> => {
    const seq = (configSeq += 1);
    const config = await fetchCanvasACPConfig(options).catch(() => null);
    if (config === null || seq !== configSeq) {
      return;
    }
    const cfgAgent = normalizeCanvasChatAgent(config.acp?.default_agent);
    const cfgAccess = normalizeCanvasAccessMode(config.acp?.default_access_mode);
    state.setDefaultAgent(cfgAgent);
    state.setDefaultAccessMode(cfgAccess);
    if (sessionId() === null) {
      if (!state.flags.userTouchedAgent) {
        state.setAgent(initialAgent() ?? cfgAgent);
      }
      if (!state.flags.userTouchedAccess) {
        state.setAccessMode(cfgAccess);
      }
    }
  };

  const fetchDiscovery = async (options?: FetchCatalogOptions): Promise<void> => {
    const seq = (discoverySeq += 1);
    const list = await fetchCanvasACPDiscovery(options).catch(() => null);
    if (list === null || seq !== discoverySeq) {
      return;
    }
    applyDiscovery(list);
  };

  const fetchModels = async (
    next: CanvasACPProvider,
    options?: FetchCatalogOptions,
  ): Promise<void> => {
    const seq = (modelsSeq.get(next) ?? 0) + 1;
    modelsSeq.set(next, seq);
    const card = discoveryCardForProvider(state.discovery(), next);
    if (card !== undefined && !card.enabled) {
      state.setProviderModelsLoading(next, false);
      state.setModelsForProvider(next, []);
      if (state.provider() === next) {
        state.setModel('');
      }
      return;
    }
    state.setProviderModelsLoading(next, true);
    let list: readonly CanvasModel[] | null;
    try {
      list = await fetchCanvasModels(next, options).catch(() => null);
    } finally {
      if (modelsSeq.get(next) === seq) {
        state.setProviderModelsLoading(next, false);
      }
    }
    if (modelsSeq.get(next) !== seq) {
      return;
    }
    if (list === null) {
      // A failed read must never blank a provider or mark it as "loaded with zero models":
      // keep what it showed before, leave loadedProviders untouched, and let the next provider
      // switch or config change retry.
      return;
    }
    state.setModelsForProvider(next, mapCanvasModelsToChatModels(list));
    if (state.provider() !== next) {
      return;
    }
    const current = state.model();
    const resolved = resolveModelForProvider(list, current, card?.default_model ?? '');
    if (resolved !== current) {
      state.setModel(resolved ?? '');
    }
  };

  return {
    applyDiscovery,
    fetchDefaultsConfig,
    fetchDiscovery,
    fetchModels,
  };
}
