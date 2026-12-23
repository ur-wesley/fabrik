/* oxlint-disable eslint/max-lines -- Canvas chat API owns ACP discovery, versions, auth sessions, turns and artifacts in one cohesive module. */
import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import { ChatService } from './services.gen';
import type {
  CanvasACPDiscovery,
  CanvasACPSession,
  CanvasActiveChatSession,
  CanvasActiveChatTurn,
  CanvasChatMessage,
  CanvasChatSend,
  CanvasChatSessionToolsState,
  CanvasModel,
  CanvasProviderActionResult,
  CanvasProviderAuthActionResult,
  CanvasProviderAuthStatus,
  CanvasProviderUsageReport,
  CanvasProviderVersion,
  CanvasQuestionRecommendation,
  CanvasQuotaSnapshot,
  CanvasT3InstallResult,
  CanvasT3MCPWiringStatus,
  CanvasUsageInsights,
  ProviderAuthSessionInfo,
  T3EngineStatusInfo,
  T3MCPReport,
  T3ServerSettings,
  T3ServerSettingsPatch,
} from '../../types/canvas';
import type { FlowVerdict } from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models.js';
import { GATE_ORDER, type GateVerdict } from '../../features/chats/build-flow/flow-gates';
import { canvasChatQueueApi } from './canvas-chat-queue';
import { canvasChatTurnsApi } from './canvas-chat-turns';
import { canvasChatArtifactsApi } from './canvas-chat-artifacts';
import { canvasChatHTMLRendersApi } from './canvas-chat-html-renders';
import { CANVAS_CHAT_MOCK_HANDLERS } from './mock/mock-canvas-chat';
import { callResult, requireNonNull, voidMock } from './runtime';

export type { CanvasChatQueueState } from './canvas-chat-queue';

export interface StartChatWithOptionsInput {
  readonly boardID: string;
  readonly provider: string;
  readonly model: string;
  readonly scopeJSON: string;
  readonly agent: string;
  readonly thinkingLevel: string;
  readonly accessMode: string;
  readonly toolsConfigJSON?: string;
}

/** Snake_case input for the build-flow gate evaluator (mirrors Go canvasapi.FlowGateInput). */
export interface FlowGateInputTS {
  readonly board_id: string;
  readonly root_id: string;
  readonly gate: string;
  readonly pending_patches: number;
  readonly verify_skipped: boolean;
  readonly type2_threshold: number;
  readonly auto_build_max_tasks: number;
}

/**
 * The generated binding types verdict/reversibility/severity as plain strings and
 * allows null arrays; narrow them to the GateVerdict contract here.
 */
function toGateVerdict(raw: FlowVerdict): GateVerdict {
  const gate = GATE_ORDER.find((g) => g === raw.gate);
  if (gate === undefined) {
    throw new Error(`CanvasFlowEvaluateGate: unknown gate "${raw.gate}"`);
  }
  return {
    gate,
    checks: (raw.checks ?? []).map((c) => ({
      id: c.id,
      ok: c.ok,
      severity: c.severity === 'warn' ? 'warn' : 'block',
      message: c.message,
      fix_action: c.fix_action,
    })),
    verdict: raw.verdict === 'auto' || raw.verdict === 'ask' ? raw.verdict : 'block',
    reversibility:
      raw.reversibility === 'type1' || raw.reversibility === 'type2' ? raw.reversibility : '',
    confidence: raw.confidence,
    reasons: raw.reasons ?? [],
    model: raw.model,
  };
}

function emptyUsageInsights(): CanvasUsageInsights {
  return {
    daily: [],
    models: [],
    sources: [],
    totals: {
      tokens_in: 0,
      tokens_out: 0,
      cache_read: 0,
      cache_write: 0,
      cost_usd: 0,
      cache_hit_rate: 0,
    },
  };
}

export const canvasChatApi = {
  ...canvasChatQueueApi,
  ...canvasChatTurnsApi,
  ...canvasChatArtifactsApi,
  ...canvasChatHTMLRendersApi,
  canvasACPDiscovery(): ResultAsync<readonly CanvasACPDiscovery[], Error> {
    return callResult<readonly CanvasACPDiscovery[]>(
      async () => (await ChatService.ACPDiscovery()) ?? [],
      'CanvasACPDiscovery',
      CANVAS_CHAT_MOCK_HANDLERS.CanvasACPDiscovery,
    );
  },

  canvasACPUsage(
    force = false,
    includeQuota = false,
  ): ResultAsync<CanvasProviderUsageReport, Error> {
    return callResult<CanvasProviderUsageReport>(
      async () =>
        (await ChatService.ACPUsage(force, includeQuota)) ?? {
          providers: [],
          checked_at: new Date().toISOString(),
        },
      'CanvasACPUsage',
      CANVAS_CHAT_MOCK_HANDLERS.CanvasACPUsage,
    );
  },

  canvasQuotaHistory(providerId = '', sinceHours = 168): ResultAsync<CanvasQuotaSnapshot[], Error> {
    return callResult<CanvasQuotaSnapshot[]>(
      async () => (await ChatService.QuotaHistory(providerId, sinceHours)) ?? [],
      'CanvasQuotaHistory',
      CANVAS_CHAT_MOCK_HANDLERS.CanvasQuotaHistory,
    );
  },

  canvasUsageInsights(rangeHours = 168): ResultAsync<CanvasUsageInsights, Error> {
    return callResult<CanvasUsageInsights>(
      async () => (await ChatService.UsageInsights(rangeHours)) ?? emptyUsageInsights(),
      'CanvasUsageInsights',
      CANVAS_CHAT_MOCK_HANDLERS.CanvasUsageInsights,
    );
  },

  canvasCheckProviderVersions(force = false): ResultAsync<readonly CanvasProviderVersion[], Error> {
    return callResult<readonly CanvasProviderVersion[]>(
      async () => (await ChatService.CheckProviderVersions(force)) ?? [],
      'CanvasCheckProviderVersions',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasCheckProviderVersions([force]),
    );
  },

  canvasInstallOrUpdateProvider(provider: string): ResultAsync<CanvasProviderActionResult, Error> {
    return callResult<CanvasProviderActionResult>(
      async () =>
        requireNonNull(
          await ChatService.InstallOrUpdateProvider(provider),
          'CanvasInstallOrUpdateProvider',
        ),
      'CanvasInstallOrUpdateProvider',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasInstallOrUpdateProvider([provider]),
    );
  },

  canvasUpdateAllProviders(): ResultAsync<readonly CanvasProviderActionResult[], Error> {
    return callResult<readonly CanvasProviderActionResult[]>(
      async () => (await ChatService.UpdateAllProviders()) ?? [],
      'CanvasUpdateAllProviders',
      CANVAS_CHAT_MOCK_HANDLERS.CanvasUpdateAllProviders,
    );
  },

  canvasCheckProviderAuth(force = false): ResultAsync<readonly CanvasProviderAuthStatus[], Error> {
    return callResult<readonly CanvasProviderAuthStatus[]>(
      async () => (await ChatService.CheckProviderAuth(force)) ?? [],
      'CanvasCheckProviderAuth',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasCheckProviderAuth([force]),
    );
  },

  canvasLogoutProvider(
    provider: string,
    target = '',
  ): ResultAsync<CanvasProviderAuthActionResult, Error> {
    return callResult<CanvasProviderAuthActionResult>(
      async () =>
        requireNonNull(await ChatService.LogoutProvider(provider, target), 'CanvasLogoutProvider'),
      'CanvasLogoutProvider',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasLogoutProvider([provider, target]),
    );
  },

  canvasStartProviderAuthSession(
    provider: string,
    mode: 'login' | 'logout',
    cols = 80,
    rows = 24,
  ): ResultAsync<ProviderAuthSessionInfo, Error> {
    return callResult<ProviderAuthSessionInfo>(
      async () =>
        requireNonNull(
          await ChatService.StartProviderAuthSession(provider, mode, cols, rows),
          'CanvasStartProviderAuthSession',
        ),
      'CanvasStartProviderAuthSession',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasStartProviderAuthSession([provider, mode, cols, rows]),
    );
  },

  canvasWriteProviderAuthSession(sessionID: string, data: string): ResultAsync<boolean, Error> {
    return callResult<boolean>(
      async () => {
        await ChatService.WriteProviderAuthSession(sessionID, data);
        return true;
      },
      'CanvasWriteProviderAuthSession',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasWriteProviderAuthSession([sessionID, data]),
    );
  },

  canvasResizeProviderAuthSession(
    sessionID: string,
    cols: number,
    rows: number,
  ): ResultAsync<boolean, Error> {
    return callResult<boolean>(
      async () => {
        await ChatService.ResizeProviderAuthSession(sessionID, cols, rows);
        return true;
      },
      'CanvasResizeProviderAuthSession',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasResizeProviderAuthSession([sessionID, cols, rows]),
    );
  },

  canvasCloseProviderAuthSession(sessionID: string): ResultAsync<boolean, Error> {
    return callResult<boolean>(
      async () => {
        await ChatService.CloseProviderAuthSession(sessionID);
        return true;
      },
      'CanvasCloseProviderAuthSession',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasCloseProviderAuthSession([sessionID]),
    );
  },

  canvasListModels(provider: string): ResultAsync<readonly CanvasModel[], Error> {
    return callResult<readonly CanvasModel[]>(
      async () => (await ChatService.ListModels(provider)) ?? [],
      'CanvasListModels',
      CANVAS_CHAT_MOCK_HANDLERS.CanvasListModels,
    );
  },

  canvasChatSetThinking(
    sessionID: string,
    thinkingLevel: string,
  ): ResultAsync<CanvasACPSession, Error> {
    return callResult<CanvasACPSession>(
      async () =>
        requireNonNull(
          await ChatService.SetThinking(sessionID, thinkingLevel),
          'CanvasChatSetThinking',
        ),
      'CanvasChatSetThinking',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatSetThinking([sessionID, thinkingLevel]),
    );
  },

  canvasChatSetAgent(sessionID: string, agent: string): ResultAsync<CanvasACPSession, Error> {
    return callResult<CanvasACPSession>(
      async () =>
        requireNonNull(await ChatService.SetAgent(sessionID, agent), 'CanvasChatSetAgent'),
      'CanvasChatSetAgent',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatSetAgent([sessionID, agent]),
    );
  },

  canvasChatSetAccessMode(
    sessionID: string,
    accessMode: string,
  ): ResultAsync<CanvasACPSession, Error> {
    return callResult<CanvasACPSession>(
      async () =>
        requireNonNull(
          await ChatService.SetAccessMode(sessionID, accessMode),
          'CanvasChatSetAccessMode',
        ),
      'CanvasChatSetAccessMode',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatSetAccessMode([sessionID, accessMode]),
    );
  },

  canvasChatStart(
    boardID: string,
    provider: string,
    model: string,
    scopeJSON: string,
  ): ResultAsync<CanvasACPSession, Error> {
    return callResult<CanvasACPSession>(
      async () =>
        requireNonNull(
          await ChatService.Start(boardID, provider, model, scopeJSON),
          'CanvasChatStart',
        ),
      'CanvasChatStart',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatStart([boardID, provider, model, scopeJSON]),
    );
  },

  canvasChatStartWithOptions(
    input: StartChatWithOptionsInput,
  ): ResultAsync<CanvasACPSession, Error> {
    const toolsConfigJSON = input.toolsConfigJSON ?? '{}';
    return callResult<CanvasACPSession>(
      async () =>
        requireNonNull(
          await (toolsConfigJSON !== '{}'
            ? ChatService.StartWithToolsOptions(
                input.boardID,
                input.provider,
                input.model,
                input.scopeJSON,
                input.agent,
                input.thinkingLevel,
                input.accessMode,
                toolsConfigJSON,
              )
            : ChatService.StartWithOptions(
                input.boardID,
                input.provider,
                input.model,
                input.scopeJSON,
                input.agent,
                input.thinkingLevel,
                input.accessMode,
              )),
          'CanvasChatStartWithOptions',
        ),
      'CanvasChatStartWithOptions',
      () =>
        CANVAS_CHAT_MOCK_HANDLERS.CanvasChatStartWithOptions([
          input.boardID,
          input.provider,
          input.model,
          input.scopeJSON,
          input.agent,
          input.thinkingLevel,
          input.accessMode,
          toolsConfigJSON,
        ]),
    );
  },

  canvasChatWarmup(boardID: string, provider: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => ChatService.Warmup(boardID, provider),
      'CanvasChatWarmup',
      voidMock,
    );
  },

  canvasChatSend(sessionID: string, message: string): ResultAsync<CanvasChatSend, Error> {
    return callResult<CanvasChatSend>(
      async () => requireNonNull(await ChatService.Send(sessionID, message), 'CanvasChatSend'),
      'CanvasChatSend',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatSend([sessionID, message]),
    );
  },

  canvasChatSendStream(sessionID: string, message: string): ResultAsync<CanvasChatSend, Error> {
    return callResult<CanvasChatSend>(
      async () =>
        requireNonNull(await ChatService.SendStream(sessionID, message), 'CanvasChatSendStream'),
      'CanvasChatSendStream',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatSendStream([sessionID, message]),
    );
  },

  canvasChatInterrupt(sessionID: string): ResultAsync<void, Error> {
    return callResult<void>(() => ChatService.Interrupt(sessionID), 'CanvasChatInterrupt');
  },

  // Chats with an in-flight turn, wherever they were started. Windows adopt these to show live activity.
  canvasChatListActiveSessions(): ResultAsync<CanvasActiveChatSession[], Error> {
    return callResult<CanvasActiveChatSession[]>(
      async () => (await ChatService.ListActiveSessions()) ?? [],
      'CanvasChatListActiveSessions',
    );
  },

  canvasChatActiveTurn(sessionID: string): ResultAsync<CanvasActiveChatTurn, Error> {
    return callResult<CanvasActiveChatTurn>(
      async () => {
        const res = await ChatService.ActiveTurn(sessionID);
        return {
          active: res?.active ?? false,
          last_index: res?.last_index ?? -1,
          turn_id: res?.turn_id ?? '',
          started_at: res?.started_at ?? '',
          events: res?.events ?? [],
        };
      },
      'CanvasChatActiveTurn',
      CANVAS_CHAT_MOCK_HANDLERS.CanvasChatActiveTurn,
    );
  },

  canvasChatSendStreamWithAttachments(
    sessionID: string,
    message: string,
    attachmentsJSON: string,
  ): ResultAsync<CanvasChatSend, Error> {
    return callResult<CanvasChatSend>(
      async () =>
        requireNonNull(
          await ChatService.SendStreamWithAttachments(sessionID, message, attachmentsJSON),
          'CanvasChatSendStreamWithAttachments',
        ),
      'CanvasChatSendStreamWithAttachments',
    );
  },

  canvasChatCancel(sessionID: string): ResultAsync<void, Error> {
    return callResult<void>(() => ChatService.Cancel(sessionID), 'CanvasChatCancel');
  },

  canvasChatReplyQuestion(
    sessionID: string,
    formID: string,
    answerJSON: string,
  ): ResultAsync<void, Error> {
    return callResult<void>(
      () => ChatService.ReplyQuestion(sessionID, formID, answerJSON),
      'CanvasChatReplyQuestion',
    );
  },

  canvasChatRejectQuestion(sessionID: string, formID: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => ChatService.RejectQuestion(sessionID, formID),
      'CanvasChatRejectQuestion',
    );
  },

  canvasChatReplyPermission(
    sessionID: string,
    requestID: string,
    decision: 'once' | 'always' | 'reject',
    message = '',
  ): ResultAsync<void, Error> {
    return callResult<void>(
      () => ChatService.ReplyPermission(sessionID, requestID, decision, message),
      'CanvasChatReplyPermission',
    );
  },

  canvasChatRecommendQuestion(
    sessionID: string,
    questionJSON: string,
  ): ResultAsync<CanvasQuestionRecommendation | null, Error> {
    return callResult<CanvasQuestionRecommendation | null>(
      () => ChatService.RecommendQuestion(sessionID, questionJSON),
      'CanvasChatRecommendQuestion',
    );
  },

  canvasChatHistory(
    sessionID: string,
    limit = -1,
  ): ResultAsync<readonly CanvasChatMessage[], Error> {
    return callResult<readonly CanvasChatMessage[]>(
      async () => (await ChatService.History(sessionID, limit)) ?? [],
      'CanvasChatHistory',
      CANVAS_CHAT_MOCK_HANDLERS.CanvasChatHistory,
    );
  },

  canvasChatClose(sessionID: string): ResultAsync<CanvasACPSession, Error> {
    return callResult<CanvasACPSession>(
      async () => requireNonNull(await ChatService.Close(sessionID), 'CanvasChatClose'),
      'CanvasChatClose',
    );
  },

  canvasChatCompact(sessionID: string): ResultAsync<CanvasACPSession, Error> {
    return callResult<CanvasACPSession>(
      async () => requireNonNull(await ChatService.Compact(sessionID), 'CanvasChatCompact'),
      'CanvasChatCompact',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatCompact([sessionID]),
    );
  },

  canvasChatCompactWithInstructions(
    sessionID: string,
    instructions: string,
  ): ResultAsync<CanvasACPSession, Error> {
    return callResult<CanvasACPSession>(
      async () =>
        requireNonNull(
          await ChatService.CompactWithInstructions(sessionID, instructions),
          'CanvasChatCompactWithInstructions',
        ),
      'CanvasChatCompactWithInstructions',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatCompactWithInstructions([sessionID, instructions]),
    );
  },

  canvasChatDismissCompactionPrompt(
    sessionID: string,
    dismissed: boolean,
  ): ResultAsync<CanvasACPSession, Error> {
    return callResult<CanvasACPSession>(
      async () =>
        requireNonNull(
          await ChatService.DismissCompactionPrompt(sessionID, dismissed),
          'CanvasChatDismissCompactionPrompt',
        ),
      'CanvasChatDismissCompactionPrompt',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatDismissCompactionPrompt([sessionID, dismissed]),
    );
  },

  canvasChatArchive(sessionID: string, archived: boolean): ResultAsync<CanvasACPSession, Error> {
    return callResult<CanvasACPSession>(
      async () =>
        requireNonNull(await ChatService.Archive(sessionID, archived), 'CanvasChatArchive'),
      'CanvasChatArchive',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatArchive([sessionID, archived]),
    );
  },

  canvasChatGenerateTitle(
    sessionID: string,
    userMessage = '',
    heuristicTitle = '',
  ): ResultAsync<string, Error> {
    return callResult<string>(
      () => ChatService.GenerateTitle(sessionID, userMessage, heuristicTitle),
      'CanvasChatGenerateTitle',
      CANVAS_CHAT_MOCK_HANDLERS.CanvasChatGenerateTitle,
    );
  },

  canvasChatRename(sessionID: string, title: string): ResultAsync<CanvasACPSession, Error> {
    return callResult<CanvasACPSession>(
      async () => requireNonNull(await ChatService.Rename(sessionID, title), 'CanvasChatRename'),
      'CanvasChatRename',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatRename([sessionID, title]),
    );
  },

  canvasChatSetScope(sessionID: string, scopeJSON: string): ResultAsync<CanvasACPSession, Error> {
    return callResult<CanvasACPSession>(
      async () =>
        requireNonNull(await ChatService.SetScope(sessionID, scopeJSON), 'CanvasChatSetScope'),
      'CanvasChatSetScope',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatSetScope([sessionID, scopeJSON]),
    );
  },

  canvasChatGetFlow(sessionID: string): ResultAsync<string, Error> {
    return callResult<string>(
      async () => requireNonNull(await ChatService.GetFlow(sessionID), 'CanvasChatGetFlow'),
      'CanvasChatGetFlow',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatGetFlow(),
    );
  },

  canvasChatSetFlow(sessionID: string, flowJSON: string): ResultAsync<string, Error> {
    return callResult<string>(
      async () =>
        requireNonNull(await ChatService.SetFlow(sessionID, flowJSON), 'CanvasChatSetFlow'),
      'CanvasChatSetFlow',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatSetFlow([sessionID, flowJSON]),
    );
  },

  canvasFlowEvaluateGate(input: FlowGateInputTS): ResultAsync<GateVerdict, Error> {
    return callResult<GateVerdict>(
      async () =>
        toGateVerdict(
          requireNonNull(await ChatService.FlowEvaluateGate(input), 'CanvasFlowEvaluateGate'),
        ),
      'CanvasFlowEvaluateGate',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasFlowEvaluateGate([input.gate]),
    );
  },

  canvasListACPSessions(boardID: string): ResultAsync<readonly CanvasACPSession[], Error> {
    return callResult<readonly CanvasACPSession[]>(
      async () => (await ChatService.ListSessions(boardID)) ?? [],
      'CanvasListACPSessions',
      CANVAS_CHAT_MOCK_HANDLERS.CanvasListACPSessions,
    );
  },

  canvasGetACPSession(id: string): ResultAsync<CanvasACPSession, Error> {
    return callResult<CanvasACPSession>(
      async () => requireNonNull(await ChatService.GetSession(id), 'CanvasGetACPSession'),
      'CanvasGetACPSession',
    );
  },

  canvasChatGetSessionTools(
    sessionID: string,
    repoPath: string,
  ): ResultAsync<CanvasChatSessionToolsState, Error> {
    return callResult<CanvasChatSessionToolsState>(
      async () =>
        requireNonNull(
          await ChatService.GetSessionTools(sessionID, repoPath),
          'CanvasChatGetSessionTools',
        ),
      'CanvasChatGetSessionTools',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatGetSessionTools([sessionID, repoPath]),
    );
  },

  canvasChatRecheckSessionMCP(
    sessionID: string,
    repoPath: string,
    serverName: string,
  ): ResultAsync<CanvasChatSessionToolsState, Error> {
    return callResult<CanvasChatSessionToolsState>(
      async () =>
        requireNonNull(
          await ChatService.RecheckSessionMCP(sessionID, repoPath, serverName),
          'CanvasChatRecheckSessionMCP',
        ),
      'CanvasChatRecheckSessionMCP',
      () =>
        CANVAS_CHAT_MOCK_HANDLERS.CanvasChatRecheckSessionMCP([sessionID, repoPath, serverName]),
    );
  },

  canvasChatSetSessionTools(
    sessionID: string,
    repoPath: string,
    toolsConfigJSON: string,
  ): ResultAsync<CanvasACPSession, Error> {
    return callResult<CanvasACPSession>(
      async () =>
        requireNonNull(
          await ChatService.SetSessionTools(sessionID, repoPath, toolsConfigJSON),
          'CanvasChatSetSessionTools',
        ),
      'CanvasChatSetSessionTools',
      () =>
        CANVAS_CHAT_MOCK_HANDLERS.CanvasChatSetSessionTools([sessionID, repoPath, toolsConfigJSON]),
    );
  },

  canvasT3EngineStatus(repoPath = ''): ResultAsync<T3EngineStatusInfo, Error> {
    return callResult<T3EngineStatusInfo>(
      async () =>
        requireNonNull(await ChatService.T3EngineStatus(repoPath), 'CanvasT3EngineStatus'),
      'CanvasT3EngineStatus',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasT3EngineStatus([repoPath]),
    );
  },

  canvasUpdateT3EngineConfig(
    baseDir: string,
    binaryPath: string,
  ): ResultAsync<T3EngineStatusInfo, Error> {
    return callResult<T3EngineStatusInfo>(
      async () =>
        requireNonNull(
          await ChatService.UpdateT3EngineConfig(baseDir, binaryPath),
          'CanvasUpdateT3EngineConfig',
        ),
      'CanvasUpdateT3EngineConfig',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasUpdateT3EngineConfig([baseDir, binaryPath]),
    );
  },

  canvasRestartT3Engine(): ResultAsync<T3EngineStatusInfo, Error> {
    return callResult<T3EngineStatusInfo>(
      async () => requireNonNull(await ChatService.RestartT3Engine(), 'CanvasRestartT3Engine'),
      'CanvasRestartT3Engine',
      CANVAS_CHAT_MOCK_HANDLERS.CanvasRestartT3Engine,
    );
  },

  canvasInstallOrUpdateT3Engine(): ResultAsync<CanvasT3InstallResult, Error> {
    return callResult<CanvasT3InstallResult>(
      async () =>
        requireNonNull(
          await ChatService.InstallOrUpdateT3Engine(),
          'CanvasInstallOrUpdateT3Engine',
        ),
      'CanvasInstallOrUpdateT3Engine',
      CANVAS_CHAT_MOCK_HANDLERS.CanvasInstallOrUpdateT3Engine,
    );
  },

  canvasEnsureT3MCPWiring(repoPath: string): ResultAsync<CanvasT3MCPWiringStatus, Error> {
    return callResult<CanvasT3MCPWiringStatus>(
      async () =>
        requireNonNull(await ChatService.EnsureT3MCPWiring(repoPath), 'CanvasEnsureT3MCPWiring'),
      'CanvasEnsureT3MCPWiring',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasEnsureT3MCPWiring([repoPath]),
    );
  },

  canvasInspectT3MCPWiring(repoPath: string): ResultAsync<T3MCPReport, Error> {
    return callResult<T3MCPReport>(
      async () =>
        requireNonNull(await ChatService.InspectT3MCPWiring(repoPath), 'CanvasInspectT3MCPWiring'),
      'CanvasInspectT3MCPWiring',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasInspectT3MCPWiring([repoPath]),
    );
  },

  canvasEnsureT3MCPWiringTargets(
    repoPath: string,
    targetKinds: readonly string[],
  ): ResultAsync<T3MCPReport, Error> {
    return callResult<T3MCPReport>(
      async () =>
        requireNonNull(
          await ChatService.EnsureT3MCPWiringTargets(repoPath, [...targetKinds]),
          'CanvasEnsureT3MCPWiringTargets',
        ),
      'CanvasEnsureT3MCPWiringTargets',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasEnsureT3MCPWiringTargets([repoPath, targetKinds]),
    );
  },

  canvasRefreshT3Providers(): ResultAsync<readonly CanvasACPDiscovery[], Error> {
    return callResult<readonly CanvasACPDiscovery[]>(
      async () => (await ChatService.RefreshT3Providers()) ?? [],
      'CanvasRefreshT3Providers',
      CANVAS_CHAT_MOCK_HANDLERS.CanvasRefreshT3Providers,
    );
  },

  canvasGetT3ServerSettings(): ResultAsync<T3ServerSettings, Error> {
    return callResult<T3ServerSettings>(
      async () =>
        requireNonNull(await ChatService.GetT3ServerSettings(), 'CanvasGetT3ServerSettings'),
      'CanvasGetT3ServerSettings',
      CANVAS_CHAT_MOCK_HANDLERS.CanvasGetT3ServerSettings,
    );
  },

  canvasUpdateT3ServerSettings(patch: T3ServerSettingsPatch): ResultAsync<T3ServerSettings, Error> {
    return callResult<T3ServerSettings>(
      async () =>
        requireNonNull(
          await ChatService.UpdateT3ServerSettings(patch),
          'CanvasUpdateT3ServerSettings',
        ),
      'CanvasUpdateT3ServerSettings',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasUpdateT3ServerSettings([patch]),
    );
  },

  canvasSetPinned(sessionID: string, pinned: boolean): ResultAsync<CanvasACPSession, Error> {
    return callResult<CanvasACPSession>(
      async () => requireNonNull(await ChatService.SetPinned(sessionID, pinned), 'CanvasSetPinned'),
      'CanvasSetPinned',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasSetPinned([sessionID, pinned]),
    );
  },

  canvasMarkVisited(sessionID: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => ChatService.MarkVisited(sessionID),
      'CanvasMarkVisited',
      voidMock,
    );
  },
};
