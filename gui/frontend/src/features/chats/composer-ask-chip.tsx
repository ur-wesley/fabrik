import { createMemo, type JSX } from 'solid-js';
import { FastTip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import { cn } from '../../lib/utils';
import { isAskDraft, toggleAskDraft } from './chat-ask-mode';

export interface ComposerAskChipProps {
  readonly draft: string;
  readonly onDraftChange: (value: string) => void;
  readonly onFocusInput?: () => void;
}

/**
 * One-turn **Answer only** toggle. It only edits the draft: adding `/ask` makes the
 * next send a literal answer-only turn on the normal path (attachments and queue
 * included), and toggling it off restores the question as typed.
 */
export function ComposerAskChip(props: ComposerAskChipProps): JSX.Element {
  const active = createMemo(() => isAskDraft(props.draft));

  const toggle = (): void => {
    props.onDraftChange(toggleAskDraft(props.draft));
    props.onFocusInput?.();
  };

  return (
    <FastTip
      label={
        active()
          ? 'Answer only is on for this message. Read-only inspection is allowed.'
          : 'Answer this message without running commands or making changes'
      }
      flip
    >
      <Button
        type="button"
        variant="ghost"
        size="sm"
        aria-pressed={active()}
        aria-label="Answer only this turn"
        data-testid="composer-ask-chip"
        onClick={toggle}
        class={cn(
          'rounded-pill border',
          active()
            ? 'border-accent/40 bg-accent/12 text-accent-text'
            : 'border-line bg-panel text-muted hover:text-fg',
        )}
      >
        <span
          class={cn(
            'size-3.5 shrink-0',
            active() ? 'i-mdi-message-text' : 'i-mdi-message-text-outline',
          )}
          aria-hidden="true"
        />
        <span class="hidden @md/composer:inline">Answer only</span>
      </Button>
    </FastTip>
  );
}
