import { api } from '../../lib/api';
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
import type { ChatCenterStateStore } from './use-chat-center-state';

/**
 * ACP provider discovery, model list fetching, and default agent/access sync for ChatCenterPane.
 */
export function createChatAcpCatalog(
  state: ChatCenterStateStore,
  sessionId: () => string | null,
  initialAgent: () => CanvasChatAgentId | undefined,
) {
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
    const res = await api.canvasGetConfig();
    if (!res.isOk()) {
      return;
    }
    const cfgAgent = normalizeCanvasChatAgent(res.value.acp?.default_agent);
    const cfgAccess = normalizeCanvasAccessMode(res.value.acp?.default_access_mode);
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
    const res = await api.canvasACPDiscovery();
    if (res.isOk()) {
      applyDiscovery(res.value);
    }
  };

  const fetchModels = async (next: CanvasACPProvider): Promise<void> => {
    const card = state.discovery().find((entry) => entry.provider === next);
    if (card !== undefined && !card.enabled) {
      state.setModels([]);
      state.setModel('');
      return;
    }
    const res = await api.canvasListModels(next);
    if (!res.isOk()) {
      state.setModels([]);
      return;
    }
    state.setModels(
      res.value.map((entry) => ({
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
    if (!res.value.some((entry) => entry.id === current)) {
      const def = card?.default_model ?? '';
      const hasDefault = def !== '' && res.value.some((entry) => entry.id === def);
      state.setModel(hasDefault ? def : (res.value[0]?.id ?? ''));
    }
  };

  return {
    applyDiscovery,
    fetchDefaultsConfig,
    fetchDiscovery,
    fetchModels,
  };
}
