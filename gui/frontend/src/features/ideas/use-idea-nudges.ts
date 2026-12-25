import { createSignal, onCleanup } from 'solid-js';
import { api } from '../../lib/api';
import type { IdeaNudges } from '../../types/ideas';

/** Automatic help waits this long, so clicking through the map asks for nothing. */
export const AUTO_NUDGE_DELAY_MS = 800;

export interface IdeaNudgeState {
  readonly ideaId: string;
  readonly nudges: IdeaNudges;
  readonly asking: boolean;
}

const EMPTY_NUDGES: IdeaNudges = {
  questions: [],
  directions: [],
  provider: '',
  model: '',
  problem: '',
};

/** One running call per idea, even when it is selected again while the AI still answers. */
const running = new Map<string, Promise<IdeaNudges>>();

function failure(message: string): IdeaNudges {
  return { ...EMPTY_NUDGES, problem: message };
}

function requestNudges(id: string): Promise<IdeaNudges> {
  const active = running.get(id);
  if (active !== undefined) {
    return active;
  }
  const call = (async () => {
    const result = await api.ideasCreateNudges(id);
    return result.isOk() ? result.value : failure('The AI could not be asked. Try again.');
  })().finally(() => running.delete(id));
  running.set(id, call);
  return call;
}

export function hasNudges(nudges: IdeaNudges): boolean {
  return nudges.questions.length + nudges.directions.length > 0;
}

/** Questions and directions for one idea at a time; late answers for another idea are ignored. */
export function useIdeaNudges(onAnswered?: () => void) {
  const [state, setState] = createSignal<IdeaNudgeState | null>(null);
  let autoTimer: ReturnType<typeof setTimeout> | null = null;
  let turn = 0;

  const stopTimer = (): void => {
    if (autoTimer !== null) {
      clearTimeout(autoTimer);
      autoTimer = null;
    }
  };

  const clear = (): void => {
    stopTimer();
    turn += 1;
    setState(null);
  };

  const ask = async (ideaId: string): Promise<void> => {
    stopTimer();
    turn += 1;
    const mine = turn;
    const before = state();
    const kept = before?.ideaId === ideaId ? before.nudges : EMPTY_NUDGES;
    setState({ ideaId, nudges: { ...kept, problem: '' }, asking: true });
    const nudges = await requestNudges(ideaId);
    if (mine !== turn) {
      return;
    }
    setState({
      ideaId,
      nudges: hasNudges(nudges) ? nudges : { ...kept, problem: nudges.problem },
      asking: false,
    });
    onAnswered?.();
  };

  /** Shows what is stored. Without any, `now` asks right away and `later` after a short dwell. */
  const open = async (ideaId: string, whenEmpty: 'nothing' | 'later' | 'now'): Promise<void> => {
    stopTimer();
    turn += 1;
    const mine = turn;
    setState({ ideaId, nudges: EMPTY_NUDGES, asking: whenEmpty === 'now' });
    const stored = await api.ideasNudges(ideaId);
    if (mine !== turn) {
      return;
    }
    if (stored.isOk() && hasNudges(stored.value)) {
      setState({ ideaId, nudges: stored.value, asking: false });
      return;
    }
    if (whenEmpty === 'now' || running.has(ideaId)) {
      await ask(ideaId);
    } else if (whenEmpty === 'later') {
      autoTimer = setTimeout(() => void ask(ideaId), AUTO_NUDGE_DELAY_MS);
    }
  };

  onCleanup(clear);

  return { state, open, ask, clear };
}
