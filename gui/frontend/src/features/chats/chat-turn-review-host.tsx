import { createEffect, createSignal, lazy, on, Show, Suspense, type JSX } from 'solid-js';

// `@pierre/diffs` is heavy and only needed once a turn review opens, so the
// dialog is fetched on the first open instead of with the chat pane.
const LazyTurnReviewDialog = lazy(() =>
  import('./turn-review-dialog').then((m) => ({ default: m.TurnReviewDialog })),
);

export interface ChatTurnReviewHostProps {
  /** The focused chat session, or undefined while no thread is open. */
  readonly sessionId: () => string | null | undefined;
  /** The repo the chat stream runs in, as the pane already supplies it. */
  readonly repoPath: () => string | null | undefined;
}

export interface ChatTurnReviewHost {
  /** Open the review for one finished turn. No-op while no thread is open. */
  readonly openReview: (userMessageId: string) => void;
  /** Mount once; renders the review dialog for the turn `openReview` picked. */
  readonly Host: () => JSX.Element;
}

/**
 * Owns which turn's review is open, so the changes card only has to say which turn was
 * clicked and the pane stays free of dialog state.
 */
export function createChatTurnReviewHost(props: ChatTurnReviewHostProps): ChatTurnReviewHost {
  const [openId, setOpenId] = createSignal<string | null>(null);
  const sessionId = (): string => props.sessionId() ?? '';

  // Switching the focused thread closes the review: its turn belongs to the old thread.
  createEffect(on(sessionId, () => setOpenId(null), { defer: true }));

  const openReview = (userMessageId: string): void => {
    if (sessionId() === '' || userMessageId === '') {
      return;
    }
    setOpenId(userMessageId);
  };

  const Host = (): JSX.Element => (
    <Show when={openId()}>
      {(reviewedId) => (
        <Suspense>
          <LazyTurnReviewDialog
            open={true}
            sessionId={sessionId()}
            userMessageId={reviewedId()}
            repoPath={props.repoPath() ?? ''}
            onClose={() => setOpenId(null)}
          />
        </Suspense>
      )}
    </Show>
  );

  return { openReview, Host };
}
