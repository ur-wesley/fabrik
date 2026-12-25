import { Show, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { acpProviderLabel } from '../../types/canvas';
import type { IdeasNotice, IdeasNoticeAction } from './use-ideas-controller';

export interface IdeaAINoticeProps {
  readonly notice: IdeasNotice;
  readonly onAction: (action: IdeasNoticeAction) => void;
}

/**
 * First-open notice before any background AI sees idea text. A quiet line, not a dialog:
 * writing works without answering it, and nothing is sent until it is answered.
 */
export function IdeaAINotice(props: IdeaAINoticeProps): JSX.Element {
  const available = (): boolean => props.notice.provider !== '';
  const text = (): string =>
    available()
      ? `Fabrik can tag and connect your ideas in the background. Text goes to ${acpProviderLabel(props.notice.provider)}. Nothing is sent until you press OK.`
      : `Background AI is not available right now. ${props.notice.unavailable}`.trim();

  return (
    <section
      aria-label="Background AI for ideas"
      class="flex shrink-0 flex-wrap items-center gap-2 border-b border-line bg-surface px-4 py-2"
    >
      <p class="min-w-0 flex-1 text-body text-muted">{text()}</p>
      <Show when={available()}>
        <Button size="sm" variant="ghost" onClick={() => props.onAction('off')}>
          Turn off
        </Button>
      </Show>
      <Button size="sm" variant="secondary" onClick={() => props.onAction('ok')}>
        OK
      </Button>
    </section>
  );
}
