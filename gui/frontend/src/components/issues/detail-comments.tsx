import { type JSX, For, Show } from 'solid-js';
import { Button } from '../../components/ui/button';
import { FastTip } from '../../components/ui/action-tooltip';
import { Textarea } from '../../components/ui/textarea';
import { MarkdownText } from './detail-markdown';
import { SectionTitle } from './detail-sections';
import { canPostComment, formatDateTime } from './detail-helpers';
import type { Comment } from '../../types/issue';
import { Kbd } from '../../components/ui/kbd';
import { displayHotkey } from '../../lib/hotkey-display';
import { Spinner } from '../../components/ui/spinner';
import { EmptyState } from '../../components/ui/empty-state';

export interface DetailCommentsProps {
  readonly comments: readonly Comment[];
  readonly commentCount: number;
  readonly draft: string;
  readonly posting: boolean;
  readonly error: string | null;
  readonly onDraftChange: (value: string) => void;
  readonly onPost: () => void;
}

/** egui comments_section parity: markdown thread + composer with Ctrl+Enter. */
export function DetailComments(props: DetailCommentsProps): JSX.Element {
  return (
    <div>
      <SectionTitle
        quiet
        icon="i-mdi-chat-outline"
        label="Comments"
        count={Math.max(props.comments.length, props.commentCount)}
      />
      <Show
        when={props.comments.length > 0}
        fallback={<EmptyState variant="compact" class="mb-2" title="No comments yet" />}
      >
        <div class="mb-2 max-h-64 space-y-1.5 overflow-y-auto pr-1">
          <For each={props.comments}>
            {(comment) => (
              <div class="rounded-card surface-card px-2 py-1.5 text-body">
                <div class="flex items-center justify-between text-meta text-muted">
                  <span class="font-medium text-accent-text">{comment.author ?? 'unknown'}</span>
                  <Show when={formatDateTime(comment.created_at) !== null}>
                    <span>{formatDateTime(comment.created_at) ?? ''}</span>
                  </Show>
                </div>
                <Show
                  when={comment.body.trim() !== ''}
                  fallback={<p class="italic text-muted">(empty comment)</p>}
                >
                  <MarkdownText text={comment.body} />
                </Show>
              </div>
            )}
          </For>
        </div>
      </Show>
      <Show when={props.error !== null}>
        <p role="alert" class="mb-1 text-meta text-danger">
          {props.error ?? ''}
        </p>
      </Show>
      <div class="flex flex-col gap-2">
        <Textarea
          placeholder={`Write a comment… (${displayHotkey('Mod+Enter')} to post)`}
          aria-label="Write a comment"
          value={props.draft}
          onInput={(e) => props.onDraftChange(e.currentTarget.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
              e.preventDefault();
              props.onPost();
            }
          }}
          class="min-h-[60px] text-body"
          disabled={props.posting}
        />
        <div class="flex items-center justify-between">
          <span class="text-meta text-muted">
            <Kbd combo="Mod+Enter" variant="inline" /> to post
          </span>
          <FastTip label="Post comment" disabled={!canPostComment(props.draft, props.posting)}>
            <Button
              size="sm"
              variant="primary"
              onClick={() => props.onPost()}
              disabled={!canPostComment(props.draft, props.posting)}
            >
              <Show when={props.posting} fallback={<span>Post comment</span>}>
                <Spinner size="sm" />
                <span>Posting…</span>
              </Show>
            </Button>
          </FastTip>
        </div>
      </div>
    </div>
  );
}
