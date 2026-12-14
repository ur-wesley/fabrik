import {
  SLASH_AGENT,
  SLASH_COMMANDS,
  agentForSlashId,
  type SlashCommand,
} from '../../lib/slash-commands';
import type { CanvasChatAgentId } from '../../types/canvas';
import type { BuildFlowActionName } from './build-flow/build-flow-actions';
import { GATE_ORDER, type FlowMode, type GateId } from './build-flow/flow-gates';

export { SLASH_AGENT, SLASH_COMMANDS, agentForSlashId };
export type { SlashCommand };

/** Slash ids that still run a legacy app flow action when typed bare (only ship keeps the archive flow). */
export const SLASH_BUILD_FLOW: Readonly<Record<string, BuildFlowActionName>> = {
  ship: 'archive_tree',
};

export const VERIFY_INLINE_PROMPT =
  'Run the project test, lint, and build gates, report results and any failures.';

const LOCAL_SLASH_IDS: ReadonlySet<string> = new Set([
  'tangent',
  'accept',
  'canvas',
  'link-files',
  'new-project',
  'rename',
  'copy',
  'clear',
  'rewind',
  'compact',
  // Chat control-plane commands: the composer controller runs them via the
  // typed control-plane APIs (worktree/ship/delegate/scheduler) with toast
  // feedback instead of sending them to the agent.
  'delegate',
  'worktree',
  'ship',
  'pause',
  'resume',
  'retry',
]);

function own<T>(map: Readonly<Record<string, T>>, key: string): T | null {
  return Object.prototype.hasOwnProperty.call(map, key) ? (map[key] ?? null) : null;
}

export function buildFlowForSlashId(id: string): BuildFlowActionName | null {
  return own(SLASH_BUILD_FLOW, id);
}

/** Returns the slash id when the draft is exactly `/<id>` for a build-flow command. */
export function buildFlowSlashIdFromDraft(draft: string): string | null {
  const trimmed = draft.trim();
  if (!trimmed.startsWith('/')) {
    return null;
  }
  const id = trimmed.slice(1);
  return buildFlowForSlashId(id) === null ? null : id;
}

/**
 * Text the user typed after the command token. For a non-slash draft this is the whole
 * trimmed draft, so a plain message is never mistaken for an empty command.
 */
export function slashArgument(draft: string): string {
  const trimmed = draft.trim();
  if (!trimmed.startsWith('/')) {
    return trimmed;
  }
  const space = trimmed.search(/\s/u);
  return space === -1 ? '' : trimmed.slice(space).trim();
}

/**
 * The command token being typed, or null when the slash menu should stay closed.
 * The menu only shows while the token is incomplete: once the draft has whitespace
 * after the command (`/plan `), the command is chosen and the menu closes.
 */
export function slashMenuQuery(draft: string): string | null {
  if (!draft.startsWith('/') || /\s/u.test(draft)) {
    return null;
  }
  return draft.slice(1).toLowerCase();
}

/**
 * Draft after accepting a slash menu item: the command plus a trailing space.
 * Text already typed that is not a slash token is kept after the command.
 */
export function completeSlashDraft(id: string, draft: string): string {
  const rest = draft.startsWith('/') ? '' : draft.trim();
  return rest === '' ? `/${id} ` : `/${id} ${rest}`;
}

/** Slash ids that run as control-plane actions in the composer (never sent as chat). */
export const SLASH_CONTROL_IDS: ReadonlySet<string> = new Set([
  'delegate',
  'worktree',
  'ship',
  'pause',
  'resume',
  'retry',
]);

export type ControlSlashAction = 'delegate' | 'worktree' | 'ship' | 'pause' | 'resume' | 'retry';

/** Control action for a slash id, or null when it is not a control command. */
export function controlSlashForId(id: string): ControlSlashAction | null {
  switch (id.toLowerCase()) {
    case 'delegate':
      return 'delegate';
    case 'worktree':
      return 'worktree';
    case 'ship':
      return 'ship';
    case 'pause':
      return 'pause';
    case 'resume':
      return 'resume';
    case 'retry':
      return 'retry';
    default:
      return null;
  }
}

export type SlashSubmitDecision =
  /** Bare build-flow command: hand the thread to `agent` (if any), then run the flow in the app. */
  | { readonly kind: 'flow'; readonly id: string; readonly agent: CanvasChatAgentId | null }
  /** Hand the thread to `agent`, then send `message` (null = switch only). */
  | {
      readonly kind: 'agent';
      readonly id: string;
      readonly agent: CanvasChatAgentId;
      readonly message: string | null;
    }
  /** App-local utility command (`/rename x`, `/copy`, `/tangent x`). */
  | { readonly kind: 'local'; readonly id: string }
  /** Control-plane command (`/worktree`, `/ship`, `/pause`, â€¦) handled via typed api methods. */
  | {
      readonly kind: 'control';
      readonly id: string;
      readonly action: ControlSlashAction;
      readonly args: string;
    }
  | { readonly kind: 'send' };

/**
 * What submitting `draft` does:
 * - bare build-flow command (`/build`) â†’ switch agent, run the flow in the app;
 * - agent command with text (`/plan dark mode`, `/discuss caching`) â†’ switch agent, send the text;
 * - bare agent-only command (`/discuss`, `/idea`) â†’ switch agent;
 * - utility command (`/rename x`, `/copy`) â†’ run locally;
 * - anything else â†’ send as typed.
 */
export const BUILD_INLINE_PROMPT =
  'Implement the approved plan above step by step with tests and verify all quality gates.';

export function slashSubmitDecision(draft: string): SlashSubmitDecision {
  const trimmed = draft.trim();
  if (!trimmed.startsWith('/')) {
    return { kind: 'send' };
  }
  const id = (trimmed.slice(1).split(/\s/u)[0] ?? '').toLowerCase();
  const bare = slashArgument(trimmed) === '';
  const control = controlSlashForId(id);
  if (control !== null) {
    // A bare `/ship` keeps the legacy archive flow; only `/ship <commit|push|pr|merge>`
    // is a control-plane action.
    if (id !== 'ship' || !bare) {
      return { kind: 'control', id, action: control, args: slashArgument(trimmed) };
    }
  }
  const agent = agentForSlashId(id);
  if (bare && buildFlowForSlashId(id) !== null) {
    return { kind: 'flow', id, agent };
  }
  if (id === 'verify') {
    const message = bare ? VERIFY_INLINE_PROMPT : trimmed;
    return { kind: 'agent', id, agent: 'build', message };
  }
  if (id === 'discuss' || id === 'plan' || id === 'spec' || id === 'build' || id === 'do') {
    let routeAgent: CanvasChatAgentId = 'architect';
    if (id === 'discuss') {
      routeAgent = 'discuss';
    } else if (id === 'build' || id === 'do') {
      routeAgent = 'build';
    }
    if (bare) {
      return { kind: 'agent', id, agent: routeAgent, message: null };
    }
    return { kind: 'agent', id, agent: routeAgent, message: trimmed };
  }
  if (agent !== null) {
    if (bare) {
      return { kind: 'agent', id, agent, message: null };
    }
    return { kind: 'agent', id, agent, message: trimmed };
  }
  // Answer-only is a one-turn prefix, not an agent switch: the literal `/ask …` text is
  // sent unchanged so the backend can keep the turn read-only.
  if (id === 'ask') return { kind: 'send' };
  if (id === 'canvas' && !bare && slashArgument(trimmed) !== 'publish') return { kind: 'send' };
  if (LOCAL_SLASH_IDS.has(id)) {
    return { kind: 'local', id };
  }
  return { kind: 'send' };
}

/** A flow command typed in the composer. These run in the app and never reach the agent. */
export type FlowSlashCommand =
  | { readonly kind: 'skip'; readonly gate: GateId | null; readonly invalid: string | null }
  | { readonly kind: 'mode'; readonly mode: FlowMode | null; readonly invalid: string | null }
  | { readonly kind: 'why' }
  | {
      readonly kind: 'flow';
      readonly bar: 'auto' | 'shown' | 'hidden' | null;
      readonly invalid: string | null;
    };

const FLOW_MODES: readonly FlowMode[] = ['manual', 'guided', 'autopilot'];

/**
 * Parses `/skip [stage]`, `/mode <name>`, `/why` and `/flow [on|off|auto]`. Returns null for any
 * other draft. An unknown stage or mode name yields `gate: null` / `mode: null` with the name in
 * `invalid`; a bare `/skip` or `/mode` yields `invalid: null`. A bare `/flow` yields `bar: null`
 * (toggle the thread's bar); an unknown `/flow` argument yields `bar: null` with it in `invalid`.
 */
export function flowSlashCommand(draft: string): FlowSlashCommand | null {
  const trimmed = draft.trim();
  if (!trimmed.startsWith('/')) {
    return null;
  }
  const id = (trimmed.slice(1).split(/\s/u)[0] ?? '').toLowerCase();
  const arg = (slashArgument(trimmed).split(/\s/u)[0] ?? '').toLowerCase();
  if (id === 'skip') {
    const gate = GATE_ORDER.find((g) => g === arg) ?? null;
    return { kind: 'skip', gate, invalid: gate === null && arg !== '' ? arg : null };
  }
  if (id === 'mode') {
    const mode = FLOW_MODES.find((m) => m === arg) ?? null;
    return { kind: 'mode', mode, invalid: mode === null && arg !== '' ? arg : null };
  }
  if (id === 'why') {
    return { kind: 'why' };
  }
  if (id === 'flow') {
    if (arg === '') {
      return { kind: 'flow', bar: null, invalid: null };
    }
    if (arg === 'on' || arg === 'show') {
      return { kind: 'flow', bar: 'shown', invalid: null };
    }
    if (arg === 'off' || arg === 'hide') {
      return { kind: 'flow', bar: 'hidden', invalid: null };
    }
    if (arg === 'auto') {
      return { kind: 'flow', bar: 'auto', invalid: null };
    }
    return { kind: 'flow', bar: null, invalid: arg };
  }
  return null;
}
