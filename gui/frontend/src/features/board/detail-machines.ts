import { api } from '../../lib/api';
import {
  createAsyncDecisionPreset,
  createDecisionMachine,
  errorMessageOf,
  invokeTask,
} from '../../lib/decision-machine';
import type { IssueDetail } from '../../types/issue';

export type IssueOpKind = 'write' | 'comment' | 'dep';
export type IssueOpState = 'idle' | IssueOpKind;

export interface IssueOpCtx {
  readonly writeError: string | null;
  readonly commentError: string | null;
  readonly depError: string | null;
}

export type IssueOpEvent =
  | { readonly type: 'RUN'; readonly kind: IssueOpKind; readonly task: () => Promise<void> }
  | { readonly type: 'SET_WRITE_ERROR'; readonly error: string }
  | { readonly type: 'RESET_ERRORS' }
  | { readonly type: '$OK' }
  | { readonly type: '$ERR'; readonly kind: IssueOpKind; readonly error: string };

function clearOpError(ctx: IssueOpCtx, kind: IssueOpKind): IssueOpCtx {
  if (kind === 'write') {
    return { ...ctx, writeError: null };
  }
  if (kind === 'comment') {
    return { ...ctx, commentError: null };
  }
  return { ...ctx, depError: null };
}

export function createIssueDetailMachines() {
  const navMachine = createAsyncDecisionPreset<
    { readonly repo: string; readonly id: string },
    IssueDetail
  >({
    id: 'issue-detail:nav',
    run: async ({ repo, id }) => {
      const res = await api.showIssue(repo, id);
      if (res.isErr()) {
        throw new Error(res.error.message);
      }
      return res.value;
    },
  });

  const opMachine = createDecisionMachine<IssueOpState, IssueOpCtx, IssueOpEvent>({
    id: 'issue-detail:ops',
    initial: 'idle',
    initialContext: () => ({ writeError: null, commentError: null, depError: null }),
    states: {
      idle: {
        on: {
          RUN: {
            reduce: (snap, ev) => ({
              target: ev.kind,
              context: clearOpError(snap.context, ev.kind),
              effects: [
                invokeTask<IssueOpCtx, IssueOpEvent, void>({
                  id: 'issue-detail:op-run',
                  run: () => ev.task(),
                  onOk: () => ({ type: '$OK' }),
                  onErr: (err) => ({ type: '$ERR', kind: ev.kind, error: errorMessageOf(err) }),
                }),
              ],
            }),
          },
        },
      },
      write: {
        on: {
          $OK: { target: 'idle' },
          $ERR: {
            target: 'idle',
            reduce: (snap, ev) => ({ context: { ...snap.context, writeError: ev.error } }),
          },
        },
      },
      comment: {
        on: {
          $OK: { target: 'idle' },
          $ERR: {
            target: 'idle',
            reduce: (snap, ev) => ({ context: { ...snap.context, commentError: ev.error } }),
          },
        },
      },
      dep: {
        on: {
          $OK: { target: 'idle' },
          $ERR: {
            target: 'idle',
            reduce: (snap, ev) => ({ context: { ...snap.context, depError: ev.error } }),
          },
        },
      },
    },
    onAny: {
      SET_WRITE_ERROR: {
        reduce: (snap, ev) => ({ context: { ...snap.context, writeError: ev.error } }),
      },
      RESET_ERRORS: {
        reduce: () => ({ context: { writeError: null, commentError: null, depError: null } }),
      },
    },
  });

  return { navMachine, opMachine };
}
