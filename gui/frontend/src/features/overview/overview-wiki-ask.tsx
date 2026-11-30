import { createEffect, createMemo, For, onMount, Show, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import type {
  PageRecord,
  SearchHit,
} from '../../../bindings/github.com/ur-wesley/fabrik/cli/internal/wiki/models';
import { RichMarkdown } from '../../components/markdown/rich-markdown';
import { trackSignals } from '../../lib/utils';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { RowButton } from '../../components/ui/row-button';
import { SectionLabel } from '../../components/ui/section-label';
import { Skeleton } from '../../components/ui/skeleton';
import { Spinner } from '../../components/ui/spinner';
import { Textarea } from '../../components/ui/textarea';
import { cn } from '../../lib/utils';
import type { WikiAskTurn } from './wiki-ask-controller';

export type { WikiAskTurn };

export interface WikiAskPanelProps {
  readonly repo: string;
  readonly question: string;
  readonly loading: boolean;
  readonly turns: readonly WikiAskTurn[];
  readonly pages: readonly PageRecord[];
  readonly fullHeight?: boolean;
  readonly embedded?: boolean;
  readonly onQuestionChange: (value: string) => void;
  readonly onSubmit: (overrideQuestion?: string) => void;
  readonly onRetryTurn: (turnId: number) => void;
  readonly onClear: () => void;
  readonly onClose: () => void;
  readonly onNavigateCitation: (slug: string, anchor?: string) => void;
  readonly onArticleClick: (event: MouseEvent) => void;
}

const DEFAULT_PROMPTS: readonly string[] = [
  'How is this repository structured?',
  'Explain the main architecture and modules',
  'How do tests, linting, and builds work?',
];

function buildSuggestedPrompts(pages: readonly PageRecord[]): readonly string[] {
  const prompts = [...DEFAULT_PROMPTS];
  const interesting = pages.find(
    (p) =>
      p.slug !== 'index' &&
      p.slug !== 'architecture' &&
      p.slug !== 'getting-started' &&
      p.title.trim() !== '',
  );
  if (interesting !== undefined) {
    prompts.push(`How does ${interesting.title} work?`);
  }
  return prompts;
}

function deduplicateCitations(hits: readonly SearchHit[] | null | undefined): readonly SearchHit[] {
  if (hits === null || hits === undefined || hits.length === 0) {
    return [];
  }
  const seen = new Set<string>();
  const out: SearchHit[] = [];
  for (const hit of hits) {
    const key = `${hit.slug}#${hit.anchor}`;
    if (seen.has(key)) {
      continue;
    }
    seen.add(key);
    out.push(hit);
    if (out.length >= 6) {
      break;
    }
  }
  return out;
}

function copyAnswerMarkdown(markdown: string): void {
  void navigator.clipboard
    .writeText(markdown)
    .then(() => toast.success('Answer copied'))
    .catch(() => toast.error('Copy failed'));
}

export function WikiAskPanel(props: WikiAskPanelProps): JSX.Element {
  const [local] = splitProps(props, [
    'repo',
    'question',
    'loading',
    'turns',
    'pages',
    'fullHeight',
    'embedded',
    'onQuestionChange',
    'onSubmit',
    'onRetryTurn',
    'onClear',
    'onClose',
    'onNavigateCitation',
    'onArticleClick',
  ]);
  let scrollEl: HTMLDivElement | undefined;
  let inputEl: HTMLTextAreaElement | undefined;

  const suggestions = createMemo(() => buildSuggestedPrompts(local.pages));

  onMount(() => {
    inputEl?.focus();
  });

  createEffect(() => {
    const count = local.turns.length;
    const lastStatus = local.turns.at(-1)?.status;
    trackSignals(count, lastStatus);
    if (scrollEl !== undefined) {
      scrollEl.scrollTop = scrollEl.scrollHeight;
    }
  });

  return (
    <aside
      aria-label="Ask Wiki"
      class={cn(
        'flex flex-col',
        local.embedded
          ? 'min-h-0 flex-1 overflow-hidden'
          : cn(
              'border-b border-line bg-panel/20 lg:border-b-0 lg:border-l',
              local.fullHeight ? 'max-h-[45vh] min-h-0 lg:h-full lg:max-h-none' : 'max-h-[34rem]',
            ),
      )}
    >
      <Show
        when={!local.embedded}
        fallback={
          <Show when={local.turns.length > 0}>
            <div class="flex h-8 shrink-0 items-center justify-between gap-2 border-b border-line/60 bg-panel/20 px-3.5">
              <div class="flex items-center gap-1.5 text-meta text-muted">
                <span>Conversation</span>
                <Badge variant="neutral" class="tnum px-1.5 py-0">
                  {local.turns.length}
                </Badge>
              </div>
              <Button
                variant="ghost"
                size="sm"
                onClick={() => local.onClear()}
                class="h-6 px-2 text-meta text-muted hover:text-fg"
              >
                Clear
              </Button>
            </div>
          </Show>
        }
      >
        <div class="flex h-10 shrink-0 items-center justify-between gap-2 border-b border-line bg-panel/30 px-3.5">
          <div class="flex min-w-0 items-center gap-2">
            <span
              class="i-mdi-creation-outline size-4 shrink-0 text-accent-text"
              aria-hidden="true"
            />
            <span class="truncate text-body-strong text-fg">Ask Wiki</span>
            <Show when={local.turns.length > 0}>
              <Badge variant="neutral" class="tnum px-1.5 py-0">
                {local.turns.length}
              </Badge>
            </Show>
          </div>

          <div class="flex shrink-0 items-center gap-1">
            <Show when={local.turns.length > 0}>
              <FastTip label="Clear conversation">
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => local.onClear()}
                  class="h-6 px-2 text-meta text-muted hover:text-fg"
                >
                  Clear
                </Button>
              </FastTip>
            </Show>
            <IconButton
              size="sm"
              icon="i-mdi-close"
              label="Close Ask panel"
              onClick={() => local.onClose()}
            />
          </div>
        </div>
      </Show>

      <div
        ref={(el) => {
          scrollEl = el;
        }}
        class="min-h-0 flex-1 space-y-4 overflow-y-auto px-3.5 py-3.5"
      >
        <Show
          when={local.turns.length > 0}
          fallback={
            <div class="flex flex-col gap-3 py-2">
              <div class="flex items-start gap-2.5 rounded-card border border-line bg-card/60 p-3">
                <span
                  class="flex size-7 shrink-0 items-center justify-center rounded-control bg-accent/12 text-accent-text"
                  aria-hidden="true"
                >
                  <span class="i-mdi-chat-question-outline size-4" />
                </span>
                <div class="min-w-0">
                  <p class="m-0 text-body-strong text-fg">Ask about this codebase</p>
                  <p class="mt-0.5 m-0 text-meta text-muted">
                    Answers synthesize relevant wiki pages and code graph symbols with clickable
                    citations.
                  </p>
                </div>
              </div>

              <div class="flex flex-col gap-1.5">
                <SectionLabel>Try asking</SectionLabel>
                <For each={suggestions()}>
                  {(prompt) => (
                    <RowButton
                      onClick={() => local.onSubmit(prompt)}
                      class="cursor-pointer justify-between gap-2 border border-line bg-card/50 px-3 py-2 text-body text-fg transition-colors hover:border-accent/50 hover:bg-panel/60"
                    >
                      <span class="min-w-0 flex-1 truncate">{prompt}</span>
                      <span
                        class="i-mdi-arrow-top-right size-3.5 shrink-0 text-muted"
                        aria-hidden="true"
                      />
                    </RowButton>
                  )}
                </For>
              </div>
            </div>
          }
        >
          <For each={local.turns}>
            {(turn) => {
              const citations = createMemo(() => deduplicateCitations(turn.result?.citations));
              return (
                <div class="flex flex-col gap-2">
                  <div class="rounded-card border border-accent/25 bg-accent/10 px-3 py-2 text-body-strong text-fg">
                    {turn.question}
                  </div>

                  <Show when={turn.status === 'loading'}>
                    <div
                      role="status"
                      aria-label="Searching wiki and code graph"
                      class="space-y-2.5 rounded-card border border-line bg-card/70 p-3"
                    >
                      <div class="flex items-center gap-2 text-meta text-muted">
                        <Spinner size="sm" />
                        <span>Searching wiki &amp; code graph…</span>
                      </div>
                      <div class="space-y-1.5">
                        <Skeleton variant="line" class="h-3 w-11/12" />
                        <Skeleton variant="line" class="h-3 w-4/5" />
                        <Skeleton variant="line" class="h-3 w-2/3" />
                      </div>
                    </div>
                  </Show>

                  <Show when={turn.status === 'error'}>
                    <div class="flex items-start justify-between gap-2 rounded-card border border-danger/30 bg-danger-bg/40 p-3 text-body">
                      <div class="min-w-0 flex-1">
                        <p class="m-0 text-body-strong text-danger-fg">Failed to answer</p>
                        <p class="mt-0.5 m-0 text-meta text-muted">
                          {turn.error ?? 'Unknown error'}
                        </p>
                      </div>
                      <Button
                        variant="secondary"
                        size="sm"
                        disabled={local.loading}
                        onClick={() => local.onRetryTurn(turn.id)}
                      >
                        Retry
                      </Button>
                    </div>
                  </Show>

                  <Show when={turn.status === 'done' ? turn.result : undefined}>
                    {(res) => (
                      <div class="space-y-2.5 rounded-card border border-line bg-card/70 p-3">
                        <div class="flex items-center justify-between gap-2 border-b border-line/60 pb-2">
                          <Badge variant={res().mode_used === 'ai' ? 'info' : 'neutral'}>
                            {res().mode_used === 'ai' ? 'AI synthesis' : 'Indexed match'}
                          </Badge>
                          <IconButton
                            size="sm"
                            icon="i-mdi-content-copy"
                            label="Copy answer"
                            onClick={() => copyAnswerMarkdown(res().answer)}
                          />
                        </div>

                        <div onClick={local.onArticleClick} class="min-w-0">
                          <RichMarkdown source={res().answer} repoPath={local.repo} />
                        </div>

                        <Show when={citations().length > 0}>
                          <div class="space-y-1.5 border-t border-line/60 pt-2">
                            <SectionLabel>Sources ({citations().length})</SectionLabel>
                            <ul class="flex flex-col gap-1">
                              <For each={citations()}>
                                {(hit) => (
                                  <li>
                                    <RowButton
                                      onClick={() => local.onNavigateCitation(hit.slug, hit.anchor)}
                                      class="cursor-pointer justify-between gap-2 border border-line bg-base/50 px-2.5 py-1.5 text-meta transition-colors hover:border-accent hover:bg-panel/60"
                                    >
                                      <TruncateTooltip
                                        title={`${hit.title}${hit.heading !== '' ? ` › ${hit.heading}` : ''}`}
                                        triggerClass="min-w-0 flex-1 truncate font-medium text-fg"
                                      >
                                        {hit.title}
                                        <Show when={hit.heading !== ''}>
                                          <span class="text-muted"> › {hit.heading}</span>
                                        </Show>
                                      </TruncateTooltip>
                                      <Badge
                                        variant="neutral"
                                        class="h-4 shrink-0 px-1.5 font-mono text-2xs"
                                      >
                                        {hit.match_kind}
                                      </Badge>
                                    </RowButton>
                                  </li>
                                )}
                              </For>
                            </ul>
                          </div>
                        </Show>
                      </div>
                    )}
                  </Show>
                </div>
              );
            }}
          </For>
        </Show>
      </div>

      <div class="shrink-0 border-t border-line bg-panel/30 p-3">
        <div class="rounded-card border border-field-line bg-field p-2 transition-fast focus-within:border-accent-border">
          <Textarea
            ref={(el) => {
              inputEl = el;
            }}
            rows={2}
            value={local.question}
            onInput={(e) => local.onQuestionChange(e.currentTarget.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !e.shiftKey) {
                e.preventDefault();
                local.onSubmit();
              } else if (e.key === 'Escape' && local.question.trim() === '') {
                e.preventDefault();
                local.onClose();
              }
            }}
            placeholder="Ask how anything in this codebase works…"
            aria-label="Ask Wiki question"
            class="min-h-11 resize-none border-0 bg-transparent p-0 text-body focus-visible:ring-0"
          />
          <div class="mt-2 flex items-center justify-between gap-2">
            <span class="text-meta text-muted">Enter to ask · Shift+Enter for newline</span>
            <Button
              variant="primary"
              size="sm"
              disabled={local.loading || local.question.trim() === ''}
              onClick={() => local.onSubmit()}
            >
              <Show
                when={local.loading}
                fallback={<span class="i-mdi-send size-3.5" aria-hidden="true" />}
              >
                <Spinner size="sm" />
              </Show>
              <span>{local.loading ? 'Thinking…' : 'Ask'}</span>
            </Button>
          </div>
        </div>
      </div>
    </aside>
  );
}
