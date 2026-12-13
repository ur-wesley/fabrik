import type { CanvasChatAgentId } from '../../types/canvas';

export type BuildHereOutcome = 'sent' | 'busy' | 'stale';

export interface BuildHereHandoffDeps {
  readonly getSessionId: () => string | null;
  readonly getBoardId: () => string | null;
  readonly getAgent: () => CanvasChatAgentId;
  readonly getScope?: (() => string) | undefined;
  readonly switchAgent: (next: CanvasChatAgentId) => Promise<void>;
  /** Sends the build prompt; `fromComposer` keeps composer attachments on the turn. */
  readonly send: (text: string, fromComposer: boolean) => Promise<void>;
  readonly prompt: string;
}

/**
 * Explicit Build handoff from a reply action or the composer. It switches to Build and
 * sends the build prompt only while the originating thread, board and agent are still on
 * screen, so a redirect, a superseding switch or a stale reply cannot run a build in the
 * wrong place. One run at a time, so a duplicate click cannot send the prompt twice.
 */
export function createBuildHereHandoff(
  deps: BuildHereHandoffDeps,
): (fromComposer: boolean, signal?: AbortSignal) => Promise<BuildHereOutcome> {
  let inFlight = false;
  return async (fromComposer, signal) => {
    if (inFlight) {
      return 'busy';
    }
    inFlight = true;
    const sessionId = deps.getSessionId();
    const boardId = deps.getBoardId();
    const scope = deps.getScope?.();
    try {
      await deps.switchAgent('build');
      if (
        signal?.aborted === true ||
        deps.getSessionId() !== sessionId ||
        deps.getBoardId() !== boardId ||
        deps.getScope?.() !== scope ||
        deps.getAgent() !== 'build'
      ) {
        return 'stale';
      }
      await deps.send(deps.prompt, fromComposer);
      return 'sent';
    } finally {
      inFlight = false;
    }
  };
}
