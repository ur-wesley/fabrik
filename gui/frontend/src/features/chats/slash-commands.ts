import type { CanvasChatAgentId } from '../../types/canvas';
import type { BuildFlowActionName } from './build-flow/build-flow-actions';
import { GATE_ORDER, type FlowMode, type GateId } from './build-flow/flow-gates';

export interface SlashCommand {
  readonly id: string;
  readonly hint: string;
  readonly desc: string;
}

/** Ordered like the workflow: idea → discuss/visualize → plan → build → ship, then utilities. */
export const SLASH_COMMANDS: readonly SlashCommand[] = [
  { id: 'general', hint: '/general [question]', desc: 'General partner & auto-routing · General' },
  { id: 'idea', hint: '/idea [text]', desc: 'Capture an idea · Canvas' },
  { id: 'discuss', hint: '/discuss [topic]', desc: 'Explore trade-offs · Discuss' },
  { id: 'visualize', hint: '/visualize [what]', desc: 'Diagram the idea or plan · Canvas' },
  { id: 'plan', hint: '/plan [topic]', desc: 'Draft a buildable plan · Architect' },
  { id: 'accept', hint: '/accept', desc: 'Accept pending plan changes' },
  { id: 'build', hint: '/build', desc: 'Build the plan · Dispatch' },
  { id: 'status', hint: '/status', desc: 'Build status · Dispatch' },
  { id: 'verify', hint: '/verify', desc: 'Queue a verify run · Dispatch' },
  { id: 'ship', hint: '/ship', desc: 'Ship & archive the plan · Dispatch' },
  { id: 'canvas', hint: '/canvas', desc: 'Show plan on Canvas' },
  { id: 'tracker', hint: '/tracker', desc: 'Open Tracker' },
  { id: 'skip', hint: '/skip [stage]', desc: 'Skip the current (or named) stage' },
  { id: 'mode', hint: '/mode manual|guided|autopilot', desc: 'Set this thread’s workflow mode' },
  { id: 'why', hint: '/why', desc: 'Why is the flow waiting?' },
  { id: 'flow', hint: '/flow on|off|auto', desc: 'Show or hide this thread’s build flow bar' },
  { id: 'spec', hint: '/spec [topic]', desc: 'Same as /plan' },
  { id: 'tangent', hint: '/tangent <topic>', desc: 'Spin off a Discuss tangent thread' },
  { id: 'rename', hint: '/rename <title>', desc: 'Rename this thread' },
  { id: 'copy', hint: '/copy', desc: 'Copy transcript' },
  { id: 'clear', hint: '/clear', desc: 'Clear draft' },
];

/** Slash ids that run a build-flow action in the app when typed bare. */
export const SLASH_BUILD_FLOW: Readonly<Record<string, BuildFlowActionName>> = {
  plan: 'draft_plan',
  spec: 'draft_plan',
  accept: 'accept_plan',
  build: 'build_subtree',
  status: 'open_tracker',
  verify: 'verify',
  ship: 'archive_tree',
  canvas: 'open_canvas',
  tracker: 'open_tracker',
};

/** The primary agent each command hands the thread to. */
export const SLASH_AGENT: Readonly<Record<string, CanvasChatAgentId>> = {
  general: 'general',
  idea: 'canvas',
  discuss: 'discuss',
  visualize: 'canvas',
  plan: 'architect',
  spec: 'architect',
  accept: 'architect',
  build: 'dispatch',
  status: 'dispatch',
  verify: 'dispatch',
  ship: 'dispatch',
};

/** Message sent for a bare agent command that needs a turn (others only switch the agent). */
export const BARE_AGENT_MESSAGES: Readonly<Record<string, string>> = {
  visualize: '/visualize the current idea or plan',
};

const LOCAL_SLASH_IDS: ReadonlySet<string> = new Set(['tangent', 'rename', 'copy', 'clear']);

function own<T>(map: Readonly<Record<string, T>>, key: string): T | null {
  return Object.prototype.hasOwnProperty.call(map, key) ? (map[key] ?? null) : null;
}

export function buildFlowForSlashId(id: string): BuildFlowActionName | null {
  return own(SLASH_BUILD_FLOW, id);
}

export function agentForSlashId(id: string): CanvasChatAgentId | null {
  return own(SLASH_AGENT, id);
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
  | { readonly kind: 'send' };

/**
 * What submitting `draft` does:
 * - bare build-flow command (`/build`) → switch agent, run the flow in the app;
 * - agent command with text (`/plan dark mode`, `/discuss caching`) → switch agent, send the text;
 * - bare agent-only command (`/discuss`, `/idea`) → switch agent (`/visualize` also sends a turn);
 * - utility command (`/rename x`, `/copy`) → run locally;
 * - anything else → send as typed.
 */
export function slashSubmitDecision(draft: string): SlashSubmitDecision {
  const trimmed = draft.trim();
  if (!trimmed.startsWith('/')) {
    return { kind: 'send' };
  }
  const id = (trimmed.slice(1).split(/\s/u)[0] ?? '').toLowerCase();
  const bare = slashArgument(trimmed) === '';
  const agent = agentForSlashId(id);
  if (bare && buildFlowForSlashId(id) !== null) {
    return { kind: 'flow', id, agent };
  }
  if (agent !== null) {
    if (bare) {
      return { kind: 'agent', id, agent, message: own(BARE_AGENT_MESSAGES, id) };
    }
    return { kind: 'agent', id, agent, message: trimmed };
  }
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
