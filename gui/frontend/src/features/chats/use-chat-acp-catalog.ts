import { api } from '../../lib/api';
import { cachedFetchQuery, fabrikKeys } from '../../lib/queries';
import {
  isCanvasACPProvider,
  normalizeCanvasACPProvider,
  normalizeCanvasAccessMode,
  normalizeCanvasChatAgent,
  type CanvasACPDiscovery,
  type CanvasACPProvider,
  type CanvasChatAgentId,
} from '../../types/canvas';
import { thinkingForCard } from './chat-center-helpers';
import { resolveModelForProvider } from './resolve-provider-model';
import type { ChatCenterStateStore } from './use-chat-center-state';

/**
 * ACP provider discovery, model list fetching, and default agent/access sync for ChatCenterPane.
 *
 * The three reads go through the query cache (30 s stale), so the pane's mount path and its
 * provider effect share one in-flight call instead of firing the same request twice. Each read
 * also carries a monotonic sequence: rapid provider switches (`opencode -> claude -> cursor`)
 * commit only the newest answer, never a slower earlier one.
 */
export function createChatAcpCatalog(
  state: ChatCenterStateStore,
  sessionId: () => string | null,
  initialAgent: () => CanvasChatAgentId | undefined,
) {
  let configSeq = 0;
  let discoverySeq = 0;
  let modelsSeq = 0;

  const syncThinkingFromCard = (
    list: readonly CanvasACPDiscovery[],
    active: CanvasACPProvider,
  ): void => {
    if (sessionId() !== null) {
      return;
    }
    state.setThinkingLevel(thinkingForCard(list.find((entry) => entry.provider === active)));
  };

  const applyDiscovery = (list: readonly CanvasACPDiscovery[]): void => {
    state.setDiscovery(list);
    const enabled = list.filter((entry) => entry.enabled);
    const current = state.provider();
    if (enabled.length > 0 && !enabled.some((entry) => entry.provider === current)) {
      const pick = enabled.find((entry) => entry.is_default) ?? enabled[0];
      if (pick !== undefined && isCanvasACPProvider(pick.provider)) {
        const next = normalizeCanvasACPProvider(pick.provider);
        state.setProvider(next);
        syncThinkingFromCard(list, next);
        return;
      }
    }
    syncThinkingFromCard(list, current);
  };

  const fetchDefaultsConfig = async (): Promise<void> => {
    const seq = (configSeq += 1);
    const config = await cachedFetchQuery(['canvas', 'config'], async () => {
      const res = await api.canvasGetConfig();
      if (!res.isOk()) {
        throw new Error(res.error.message);
      }
      return res.value;
    }).catch(() => null);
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

  const fetchDiscovery = async (): Promise<void> => {
    const seq = (discoverySeq += 1);
    const list = await cachedFetchQuery(fabrikKeys.canvas.acpDiscovery(), async () => {
      const res = await api.canvasACPDiscovery();
      if (!res.isOk()) {
        throw new Error(res.error.message);
      }
      return res.value;
    }).catch(() => null);
    if (list === null || seq !== discoverySeq) {
      return;
    }
    applyDiscovery(list);
  };

  const fetchModels = async (next: CanvasACPProvider): Promise<void> => {
    const seq = (modelsSeq += 1);
    const card = state.discovery().find((entry) => entry.provider === next);
    if (card !== undefined && !card.enabled) {
      if (seq === modelsSeq) {
        state.setModels([]);
        state.setModel('');
      }
      return;
    }
    const list = await cachedFetchQuery(['canvas', 'models', next], async () => {
      const res = await api.canvasListModels(next);
      if (!res.isOk()) {
        throw new Error(res.error.message);
      }
      return res.value;
    }).catch(() => null);
    if (seq !== modelsSeq) {
      return;
    }
    if (list === null) {
      state.setModels([]);
      return;
    }
    state.setModels(
      list.map((entry) => ({
        id: entry.id,
        label: entry.label,
        reasoningMode: entry.reasoning_mode,
        reasoningLevels: entry.reasoning_levels ?? undefined,
        family: entry.family,
        familyLabel: entry.family_label,
        reasoning: entry.reasoning,
        contextWindow: entry.context_window,
        maxOutput: entry.max_output,
      })),
    );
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
