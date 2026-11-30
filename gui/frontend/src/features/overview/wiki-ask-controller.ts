import { createSignal, type Accessor } from 'solid-js';
import { api } from '../../lib/api';
import type { WikiAskResult } from '../../lib/api/workspace';

export interface WikiAskTurn {
  readonly id: number;
  readonly question: string;
  readonly status: 'loading' | 'done' | 'error';
  readonly result?: WikiAskResult;
  readonly error?: string;
}

export function createWikiAskController(repo: Accessor<string>) {
  const [question, setQuestion] = createSignal('');
  const [turns, setTurns] = createSignal<readonly WikiAskTurn[]>([]);
  const loading = (): boolean => turns().some((turn) => turn.status === 'loading');

  let askSeq = 0;
  let nextTurnId = 0;

  const runAsk = async (turnId: number, prompt: string): Promise<void> => {
    const targetRepo = repo();
    askSeq += 1;
    const seq = askSeq;
    const res = await api.wikiAsk(targetRepo, prompt);
    if (repo() !== targetRepo || seq !== askSeq) {
      return;
    }
    setTurns((prev) =>
      prev.map((turn) => {
        if (turn.id !== turnId) {
          return turn;
        }
        if (res.isOk()) {
          return { ...turn, status: 'done', result: res.value, error: undefined };
        }
        return { ...turn, status: 'error', error: res.error.message };
      }),
    );
  };

  const submit = async (overrideQuestion?: string): Promise<void> => {
    const q = (overrideQuestion ?? question()).trim();
    if (q === '' || loading()) {
      return;
    }
    if (overrideQuestion === undefined) {
      setQuestion('');
    }
    nextTurnId += 1;
    const turnId = nextTurnId;
    setTurns((prev) => [...prev, { id: turnId, question: q, status: 'loading' }]);
    await runAsk(turnId, q);
  };

  const retryTurn = async (turnId: number): Promise<void> => {
    if (loading()) {
      return;
    }
    const target = turns().find((turn) => turn.id === turnId);
    if (target === undefined) {
      return;
    }
    setTurns((prev) =>
      prev.map((turn) =>
        turn.id === turnId ? { ...turn, status: 'loading', error: undefined } : turn,
      ),
    );
    await runAsk(turnId, target.question);
  };

  const reset = (): void => {
    askSeq += 1;
    setTurns([]);
    setQuestion('');
  };

  return { question, setQuestion, turns, loading, submit, retryTurn, reset };
}
