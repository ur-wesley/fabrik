import type { EnvironmentView } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { EnvironmentService } from '../../lib/api/services.gen';

/**
 * Asking another machine to approve this one. The guest opens a request on the server, shows the code the
 * server's screen must also show, and waits for the user's decision there. Task 14's discovered list calls
 * startApprovalFlow with the discovered base URL.
 */

/** Why an approval did not add an environment. "canceled" is what the user chose; it is not an error. */
export type ApprovalFailure =
  | 'unavailable'
  | 'code_logged'
  | 'denied'
  | 'expired'
  | 'limited'
  | 'canceled'
  | 'error';

export type ApprovalResult =
  | { readonly ok: true; readonly environment: EnvironmentView }
  | { readonly ok: false; readonly reason: ApprovalFailure; readonly message: string };

export interface ApprovalFlow {
  readonly requestId: string;
  /** The six-digit code as the server computes it, without a space. Show it with formatPairCode. */
  readonly code: string;
  readonly fingerprint: string;
  /** Stops waiting and forgets the request. Safe to call more than once; the result settles as "canceled". */
  cancel(): void;
  /** Settles once, with the server's decision, a failure, or the cancel. */
  readonly result: Promise<ApprovalResult>;
}

export type ApprovalStart =
  | { readonly ok: true; readonly flow: ApprovalFlow }
  | { readonly ok: false; readonly reason: ApprovalFailure; readonly message: string };

/** The messages shown for each failure. "unavailable" has its own copy in the code-entry view. */
export const APPROVAL_MESSAGES: Readonly<
  Record<'unavailable' | 'code_logged' | 'denied' | 'expired' | 'limited', string>
> = {
  unavailable: "This machine can't approve requests. Enter a pair code from fabrik-server pair.",
  code_logged: 'A pair code was logged to the server console. Paste it below.',
  denied: 'Request denied',
  expired: 'Request expired — try again',
  limited: 'Too many requests — wait a few minutes',
};

/** Maps a backend error string to its failure. Unknown errors are "error" and keep their text. */
export function classifyApprovalError(error: unknown): {
  reason: ApprovalFailure;
  message: string;
} {
  const message = error instanceof Error ? error.message : String(error);
  if (message.includes('approval_code_logged')) {
    return { reason: 'code_logged', message };
  }
  if (message.includes('approval_unavailable')) {
    return { reason: 'unavailable', message };
  }
  if (message.includes('approval_denied')) {
    return { reason: 'denied', message };
  }
  if (message.includes('approval_expired')) {
    return { reason: 'expired', message };
  }
  if (message.includes('approval_limited')) {
    return { reason: 'limited', message };
  }
  if (message.includes('pair_canceled')) {
    return { reason: 'canceled', message };
  }
  return { reason: 'error', message };
}

/** The user-facing text for a failure, or the raw message for an unexpected error. */
export function approvalFailureText(reason: ApprovalFailure, message: string): string {
  if (reason === 'error') {
    return message;
  }
  if (reason === 'canceled') {
    return '';
  }
  return APPROVAL_MESSAGES[reason];
}

/** "482913" becomes "482 913", the form both screens show. Other lengths are returned unchanged. */
export function formatPairCode(code: string): string {
  return code.length === 6 ? `${code.slice(0, 3)} ${code.slice(3)}` : code;
}

/**
 * Opens an approval request on the server at baseURL and starts waiting for its decision. It never rejects:
 * a start failure comes back as { ok: false }. A headless server that logged a pair code to its console replies
 * with code_logged instead of opening an approval; that is a successful start that leads to code entry, not an
 * error, so it comes back as { ok: false, reason: 'code_logged' } without any rejected promise. Once started,
 * call cancel to stop waiting.
 */
export async function startApprovalFlow(baseURL: string, name: string): Promise<ApprovalStart> {
  let view: { request_id: string; code: string; fingerprint: string; code_logged?: boolean };
  try {
    view = await EnvironmentService.StartPairRequest(baseURL, name);
  } catch (error) {
    return { ok: false, ...classifyApprovalError(error) };
  }

  if (view.code_logged) {
    return { ok: false, reason: 'code_logged', message: APPROVAL_MESSAGES.code_logged };
  }

  const requestId = view.request_id;
  let canceled = false;
  const awaited = EnvironmentService.AwaitPairRequest(requestId).then(
    (environment): ApprovalResult => ({ ok: true, environment }),
    (error: unknown): ApprovalResult => {
      const { reason, message } = classifyApprovalError(error);
      if (canceled) {
        return { ok: false, reason: 'canceled', message };
      }
      return { ok: false, reason, message };
    },
  );

  const flow: ApprovalFlow = {
    requestId,
    code: view.code,
    fingerprint: view.fingerprint,
    cancel(): void {
      if (canceled) {
        return;
      }
      canceled = true;
      EnvironmentService.CancelPairRequest(requestId).catch(() => {
        // The request is forgotten on the Go side after its deadline anyway.
      });
    },
    result: awaited,
  };
  return { ok: true, flow };
}
