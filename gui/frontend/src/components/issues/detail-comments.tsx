import { createMemo, createSignal, For, Show, type JSX } from 'solid-js';
import type { QuickAction } from '../../lib/api';
import type { TeamSquadActivity } from '../../lib/api/team-api';
import type { Comment } from '../../types/issue';
import { canPostComment, formatDateTime } from './detail-helpers';
import { MarkdownText } from './detail-markdown';
import { SectionTitle } from './detail-sections';
import { Badge } from '../ui/badge';
import { Button } from '../ui/button';
import { Checkbox } from '../ui/checkbox';
import { EmptyState } from '../ui/empty-state';
import { FastTip } from '../ui/action-tooltip';
import { Kbd } from '../ui/kbd';
import { displayHotkey } from '../../lib/hotkey-display';
import { RowButton } from '../ui/row-button';
import { AgentGlyph, agentGlyphForHandle } from '../ui/agent-glyph';
import { GlassSurface } from '../ui/glass-surface';
import { Spinner } from '../ui/spinner';
import { Textarea } from '../ui/textarea';
import { mentionMarkdown } from '../../lib/api';
import { IssueTriggerPreview, type TriggerDeliveryState } from './issue-trigger-preview';
import type { DeliveryMode, IssueTriggerPreview as TriggerPreview } from '../../lib/api';

export interface CommentAssignee {
  readonly slug: string;
  readonly name: string;
}

export interface DetailCommentsProps {
  readonly comments: readonly Comment[];
  readonly commentCount: number;
  readonly draft: string;
  readonly posting: boolean;
  readonly error: string | null;
  readonly onDraftChange: (value: string) => void;
  readonly onPost: () => void;
  readonly repo?: string;
  readonly issueId?: string;
  readonly agents?: readonly CommentAssignee[];
  readonly squads?: readonly CommentAssignee[];
  readonly quickActions?: readonly QuickAction[];
  readonly skills?: readonly CommentAssignee[];
  readonly preview?: TriggerPreview | null;
  readonly previewLoading?: boolean;
  readonly triggerStates?: ReadonlyMap<string, TriggerDeliveryState>;
  readonly onToggleSkip?: (targetId: string, skipped: boolean) => void;
  readonly onDeliveryChange?: (targetId: string, mode: DeliveryMode) => void;
  readonly squadActivity?: readonly TeamSquadActivity[];
}

function steerTone(status: string): 'warning' | 'success' | 'info' | 'neutral' {
  const s = status.toLowerCase();
  if (s.includes('read')) return 'success';
  if (s.includes('deliver')) return 'info';
  if (s.includes('wait') || s.includes('pend')) return 'warning';
  return 'neutral';
}

function steerLabel(status: string): string {
  const s = status.toLowerCase();
  if (s.includes('read')) return `Read · ${status}`;
  if (s.includes('wait') || s.includes('pend')) return `Waiting · ${status}`;
  return status;
}

function CommentCard(props: { readonly comment: Comment }): JSX.Element {
  const mentions = (): readonly string[] => props.comment.mentions ?? [];
  return (
    <div class="rounded-card surface-card px-2 py-1.5 text-body">
      <div class="flex items-center justify-between gap-1.5 text-meta text-muted">
        <span class="min-w-0 flex-1 truncate font-medium text-accent-text">
          {props.comment.author ?? 'unknown'}
          <Show when={(props.comment.author_type ?? '') !== ''}>
            <span class="text-muted"> · {props.comment.author_type}</span>
          </Show>
        </span>
        <Show when={props.comment.is_note === true}>
          <Badge variant="neutral">note</Badge>
        </Show>
        <Show when={(props.comment.steer_status ?? '') !== ''}>
          <Badge variant={steerTone(props.comment.steer_status ?? '')} dot>
            {steerLabel(props.comment.steer_status ?? '')}
          </Badge>
        </Show>
        <Show when={formatDateTime(props.comment.created_at) !== null}>
          <span class="shrink-0">{formatDateTime(props.comment.created_at) ?? ''}</span>
        </Show>
      </div>
      <Show
        when={props.comment.body.trim() !== ''}
        fallback={<p class="italic text-muted">(empty comment)</p>}
      >
        <MarkdownText text={props.comment.body} />
      </Show>
      <Show when={mentions().length > 0}>
        <div class="mt-1 flex flex-wrap gap-1">
          <For each={mentions()}>
            {(m) => (
              <Badge variant="purple" class="text-code">
                {m}
              </Badge>
            )}
          </For>
        </div>
      </Show>
    </div>
  );
}

/** Comments thread + @/mention + /quick-action composer with trigger preview. */
export function DetailComments(props: DetailCommentsProps): JSX.Element {
  const [noteMode, setNoteMode] = createSignal(false);
  const [menuOpen, setMenuOpen] = createSignal(false);

  const trigger = createMemo((): string | null => {
    const text = props.draft;
    const at = text.lastIndexOf('@');
    const slash = text.lastIndexOf('/');
    if (at > slash && (at === 0 || /\s/.test(text[at - 1] ?? ''))) return '@';
    if (
      slash >= 0 &&
      (slash === 0 || text[slash - 1] === '\n' || /\s/.test(text[slash - 1] ?? ''))
    ) {
      const after = text.slice(slash + 1).split(/\s/)[0] ?? '';
      if (!after.includes('\n')) return '/';
    }
    return null;
  });

  const query = createMemo((): string => {
    const text = props.draft;
    const symbol = trigger();
    if (symbol === null) return '';
    const idx = symbol === '@' ? text.lastIndexOf('@') : text.lastIndexOf('/');
    return (
      text
        .slice(idx + 1)
        .split(/\s/)[0]
        ?.toLowerCase() ?? ''
    );
  });

  const agentOptions = createMemo(() =>
    (props.agents ?? []).filter(
      (a) => a.slug.toLowerCase().includes(query()) || a.name.toLowerCase().includes(query()),
    ),
  );
  const squadOptions = createMemo(() =>
    (props.squads ?? []).filter(
      (s) => s.slug.toLowerCase().includes(query()) || s.name.toLowerCase().includes(query()),
    ),
  );
  const actionOptions = createMemo(() =>
    (props.quickActions ?? []).filter((a) => a.name.toLowerCase().includes(query())),
  );
  const skillOptions = createMemo(() =>
    (props.skills ?? []).filter((s) => s.slug.toLowerCase().includes(query())),
  );

  const rich = (): boolean => props.issueId !== undefined && props.issueId !== '';

  const insertAtCursor = (insert: string): void => {
    const symbol = trigger();
    const text = props.draft;
    if (symbol === null) {
      props.onDraftChange(`${text}${insert}`);
      return;
    }
    const idx = symbol === '@' ? text.lastIndexOf('@') : text.lastIndexOf('/');
    props.onDraftChange(`${text.slice(0, idx)}${insert} `);
    setMenuOpen(false);
  };

  const toggleNote = (checked: boolean): void => {
    setNoteMode(checked);
    if (checked) props.onDraftChange(`/note ${props.draft.replace(/^\/note\s+/, '')}`);
    else props.onDraftChange(props.draft.replace(/^\/note\s+/, ''));
  };

  return (
    <div>
      <SectionTitle
        quiet
        icon="i-mdi-chat-outline"
        label="Comments"
        count={Math.max(props.comments.length, props.commentCount)}
      />
      <Show
        when={props.comments.length > 0 || (props.squadActivity ?? []).length > 0}
        fallback={<EmptyState variant="compact" class="mb-2" title="No comments yet" />}
      >
        <div class="mb-2 max-h-64 space-y-1.5 overflow-y-auto pr-1">
          <For each={props.squadActivity ?? []}>
            {(entry) => (
              <div class="flex items-center gap-1.5 px-2 py-1 text-meta text-muted">
                <span class="i-mdi-account-tie size-3.5 shrink-0 text-purple" aria-hidden="true" />
                <span class="min-w-0 flex-1 truncate">
                  Lead evaluated: {entry.verdict} — {entry.reason}
                </span>
              </div>
            )}
          </For>
          <For each={props.comments}>{(comment) => <CommentCard comment={comment} />}</For>
        </div>
      </Show>
      <Show when={props.error !== null}>
        <p role="alert" class="mb-1 text-meta text-danger">
          {props.error ?? ''}
        </p>
      </Show>
      <Show when={rich() && props.preview !== undefined}>
        <div class="mb-1.5">
          <IssueTriggerPreview
            preview={props.preview ?? null}
            loading={props.previewLoading}
            states={props.triggerStates ?? new Map()}
            onToggleSkip={(id, skipped) => props.onToggleSkip?.(id, skipped)}
            onDeliveryChange={(id, mode) => props.onDeliveryChange?.(id, mode)}
          />
        </div>
      </Show>
      <div class="flex flex-col gap-2">
        <div class="relative">
          <Textarea
            placeholder={`Write a comment… (@ agents/squads, / actions) (${displayHotkey('Mod+Enter')} to post)`}
            aria-label="Write a comment"
            value={props.draft}
            onInput={(e) => {
              props.onDraftChange(e.currentTarget.value);
              setMenuOpen(true);
            }}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
                e.preventDefault();
                setMenuOpen(false);
                props.onPost();
              }
              if (e.key === 'Escape') setMenuOpen(false);
            }}
            class="min-h-[60px] text-body"
            disabled={props.posting}
          />
          <Show when={menuOpen() && trigger() !== null && rich()}>
            <GlassSurface
              role="menu"
              aria-label={trigger() === '@' ? 'Mention someone' : 'Quick actions'}
              class="absolute bottom-full left-0 z-10 mb-1 max-h-48 w-64 overflow-y-auto p-1.5"
            >
              <Show when={trigger() === '@'}>
                <Show when={agentOptions().length + squadOptions().length === 0}>
                  <p class="px-1.5 py-1 text-meta text-muted">No matches</p>
                </Show>
                <For each={agentOptions()}>
                  {(a) => (
                    <RowButton
                      type="button"
                      role="menuitem"
                      onClick={() => insertAtCursor(mentionMarkdown('agent', a.slug, a.name))}
                      class="gap-1.5 px-1.5 py-1 text-body"
                    >
                      <Show
                        when={agentGlyphForHandle(a.slug) ?? agentGlyphForHandle(a.name)}
                        fallback={
                          <span
                            class="i-mdi-robot-outline size-3.5 text-purple"
                            aria-hidden="true"
                          />
                        }
                      >
                        {(name) => <AgentGlyph name={name()} class="size-3.5 shrink-0" />}
                      </Show>
                      <span class="min-w-0 flex-1 truncate font-medium text-fg">{a.name}</span>
                      <span class="text-code text-muted">@{a.slug}</span>
                    </RowButton>
                  )}
                </For>
                <For each={squadOptions()}>
                  {(s) => (
                    <RowButton
                      type="button"
                      role="menuitem"
                      onClick={() => insertAtCursor(mentionMarkdown('squad', s.slug, s.name))}
                      class="gap-1.5 px-1.5 py-1 text-body"
                    >
                      <span class="i-mdi-account-group size-3.5 text-purple" aria-hidden="true" />
                      <span class="min-w-0 flex-1 truncate font-medium text-fg">{s.name}</span>
                      <span class="text-code text-muted">@{s.slug}</span>
                    </RowButton>
                  )}
                </For>
              </Show>
              <Show when={trigger() === '/'}>
                <Show when={actionOptions().length + skillOptions().length === 0}>
                  <p class="px-1.5 py-1 text-meta text-muted">
                    No matches — type /note to stay silent
                  </p>
                </Show>
                <For each={actionOptions()}>
                  {(action) => (
                    <RowButton
                      type="button"
                      role="menuitem"
                      onClick={() => insertAtCursor(action.prompt)}
                      class="gap-1.5 px-1.5 py-1 text-body"
                      title="Insert as editable draft — does not send"
                    >
                      <span
                        class="i-mdi-lightning-bolt size-3.5 text-accent-text"
                        aria-hidden="true"
                      />
                      <span class="min-w-0 flex-1 truncate font-medium text-fg">{action.name}</span>
                    </RowButton>
                  )}
                </For>
                <For each={skillOptions()}>
                  {(skill) => (
                    <RowButton
                      type="button"
                      role="menuitem"
                      onClick={() => insertAtCursor(`/${skill.slug} `)}
                      class="gap-1.5 px-1.5 py-1 text-body"
                    >
                      <span class="i-mdi-puzzle-outline size-3.5 text-muted" aria-hidden="true" />
                      <span class="min-w-0 flex-1 truncate font-medium text-fg">/{skill.slug}</span>
                    </RowButton>
                  )}
                </For>
              </Show>
            </GlassSurface>
          </Show>
        </div>
        <div class="flex items-center justify-between gap-2">
          <span class="flex items-center gap-1.5 text-meta text-muted">
            <Show when={rich()}>
              <FastTip label="/note posts without waking agents" triggerClass="inline-flex">
                <span class="inline-flex items-center gap-1">
                  <Checkbox
                    aria-label="Post as note"
                    checked={noteMode() || props.draft.startsWith('/note')}
                    onChange={toggleNote}
                  />
                  <span>/note</span>
                </span>
              </FastTip>
              <span aria-hidden="true">·</span>
            </Show>
            <Kbd combo="Mod+Enter" variant="inline" /> to post
          </span>
          <FastTip label="Post comment" disabled={!canPostComment(props.draft, props.posting)}>
            <Button
              size="sm"
              variant="primary"
              onClick={() => {
                setMenuOpen(false);
                props.onPost();
              }}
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
