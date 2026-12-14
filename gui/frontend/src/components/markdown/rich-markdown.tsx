import {
  createEffect,
  createMemo,
  createSignal,
  Index,
  on,
  onCleanup,
  Show,
  splitProps,
  useContext,
} from 'solid-js';
import type { JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { useAppContext } from '../../context/app-context';
import { filterExistingFileRefs } from '../../lib/entity-cache';
import { cn } from '../../lib/utils';
import {
  renderBaseMarkdownSegmentsSync,
  renderMarkdownSegments,
  renderStreamingMarkdownSegments,
} from './markdown-pipeline';
import type { RenderedSegment } from './markdown-pipeline';
import { ScopedErrorBoundary } from '../scoped-error-boundary';
import { MermaidBlock } from './mermaid-block';
import { WidgetBlock } from './widget-block';
import { EntityHoverPortal } from '../entity-links';
import { EntityPortalProvidedContext } from '../entity-links/entity-hover-portal';

export interface RichMarkdownProps {
  readonly source: string;
  readonly streaming?: boolean;
  readonly slashCommands?: boolean;
  readonly class?: string;
  readonly outlineScopeId?: string;
  readonly repoPath?: string | null;
  readonly actionsDisabled?: boolean;
  readonly chatActionsDisabled?: boolean;
  readonly disabledMcpServers?: ReadonlySet<string>;
  readonly allowWidgetActions?: boolean;
  readonly onWidgetChatAction?: (prompt: string, mode: 'send' | 'draft') => void;
}

function enhanceTables(root: HTMLElement): void {
  for (const table of root.querySelectorAll('table')) {
    if (table.parentElement?.classList.contains('md-table-wrap') === true) {
      continue;
    }
    const wrap = document.createElement('div');
    wrap.className = 'md-table-wrap';
    table.parentNode?.insertBefore(wrap, table);
    wrap.appendChild(table);
  }
}

function enhanceCodeBlocks(root: HTMLElement): void {
  const blocks = root.querySelectorAll('pre');
  blocks.forEach((pre) => {
    if (pre.dataset.mdEnhanced === 'true') {
      return;
    }
    pre.dataset.mdEnhanced = 'true';
    const code = pre.querySelector('code');
    const classes = code?.className ?? '';
    const match = classes.match(/language-([\w+-]+)/u);
    const language = match?.[1] ?? 'text';
    const toolbar = document.createElement('div');
    toolbar.className = 'md-code-toolbar';
    const badge = document.createElement('span');
    badge.className = 'md-code-lang';
    badge.textContent = language;
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'md-code-copy';
    button.setAttribute('aria-label', 'Copy code');
    button.setAttribute('title', 'Copy code');
    const icon = document.createElement('span');
    icon.className = 'i-mdi-content-copy';
    icon.setAttribute('aria-hidden', 'true');
    button.appendChild(icon);
    button.addEventListener('click', () => {
      const text = code?.textContent ?? pre.textContent ?? '';
      void navigator.clipboard
        .writeText(text)
        .then(() => {
          icon.className = 'i-mdi-check';
          toast('Code copied');
          window.setTimeout(() => {
            icon.className = 'i-mdi-content-copy';
          }, 1500);
        })
        .catch(() => {
          toast('Copy failed');
        });
    });
    toolbar.appendChild(badge);
    toolbar.appendChild(button);
    pre.prepend(toolbar);
  });
}

function unwrapMissingFileLink(link: HTMLAnchorElement): void {
  const parent = link.parentElement;
  if (parent === null) {
    return;
  }
  const text = link.textContent ?? '';
  if (link.getAttribute('data-origin-code') === 'true') {
    const code = document.createElement('code');
    code.textContent = text;
    parent.replaceChild(code, link);
    return;
  }
  parent.replaceChild(document.createTextNode(text), link);
}

async function verifyFileEntityLinks(root: HTMLElement, repoPath: string | null): Promise<void> {
  const repo = (repoPath ?? '').trim();
  if (repo === '') {
    return;
  }
  const links = [...root.querySelectorAll<HTMLAnchorElement>("a[data-entity-kind='file']")];
  if (links.length === 0) {
    return;
  }
  const ids = links
    .map((link) => link.getAttribute('data-entity-id') ?? '')
    .filter((id) => id !== '');
  const result = await filterExistingFileRefs(repo, ids);
  if (!result.verified) {
    return;
  }
  for (const link of links) {
    const id = link.getAttribute('data-entity-id') ?? '';
    if (result.existing.has(id)) {
      continue;
    }
    const pathOnly = id.replace(/:(\d+)(?::\d+)?$/u, '');
    if (!pathOnly.includes('/')) {
      continue;
    }
    unwrapMissingFileLink(link);
  }
}

function MarkdownHtmlBlock(props: {
  readonly html: string;
  readonly streaming?: boolean;
  readonly onHtmlApplied?: () => void;
}): JSX.Element {
  const [state] = useAppContext();
  const hasParentPortal = useContext(EntityPortalProvidedContext);
  let ref: HTMLDivElement | undefined;
  let mountedHtml = '';
  createEffect(() => {
    const html = props.html;
    const repo = state.currentRepo;
    const isStreaming = props.streaming === true;
    const el = ref;
    if (el === undefined) {
      return;
    }
    if (mountedHtml !== html) {
      mountedHtml = html;
      el.innerHTML = html;
      enhanceTables(el);
      enhanceCodeBlocks(el);
    }
    props.onHtmlApplied?.();
    if (!isStreaming) {
      void verifyFileEntityLinks(el, repo);
    }
  });
  return (
    <Show
      when={!hasParentPortal}
      fallback={
        <div
          class={cn('canvas-chat-prose select-text')}
          ref={(el) => {
            ref = el;
          }}
        />
      }
    >
      <EntityHoverPortal getContainer={() => ref}>
        <div
          class={cn('canvas-chat-prose select-text')}
          ref={(el) => {
            ref = el;
          }}
        />
      </EntityHoverPortal>
    </Show>
  );
}

const OUTLINE_HEADING_SELECTOR =
  '.canvas-chat-prose > h1, .canvas-chat-prose > h2, .canvas-chat-prose > h3, .canvas-chat-prose > h4';

export function toHeadingSlug(text: string): string {
  const clean = text
    .toLowerCase()
    .replaceAll(/[^a-z0-9\- ]+/gu, '')
    .trim()
    .replaceAll(' ', '-');
  return clean === '' ? 'section' : clean;
}

function stampOutlineHeadings(root: HTMLElement | undefined, scopeId: string | undefined): void {
  if (root === undefined) {
    return;
  }
  const cleanScope = (scopeId ?? '').trim();
  const seenAnchors = new Map<string, number>();
  const headings = root.querySelectorAll<HTMLElement>(OUTLINE_HEADING_SELECTOR);
  headings.forEach((heading, index) => {
    const base = toHeadingSlug(heading.textContent ?? '');
    const nextCount = (seenAnchors.get(base) ?? 0) + 1;
    seenAnchors.set(base, nextCount);
    const slug = nextCount > 1 ? `${base}-${nextCount}` : base;
    if (heading.id !== slug) {
      heading.id = slug;
    }
    if (cleanScope === '') {
      heading.removeAttribute('data-outline-anchor');
    } else {
      heading.setAttribute('data-outline-anchor', `${cleanScope}:h:${index}`);
    }
  });
}

export function RichMarkdown(props: RichMarkdownProps): JSX.Element {
  const [state] = useAppContext();
  const [local, others] = splitProps(props, [
    'source',
    'streaming',
    'slashCommands',
    'class',
    'outlineScopeId',
    'repoPath',
    'actionsDisabled',
    'chatActionsDisabled',
    'disabledMcpServers',
    'allowWidgetActions',
    'onWidgetChatAction',
  ]);
  const [highlighted, setHighlighted] = createSignal<readonly RenderedSegment[] | null>(null);
  let rootRef: HTMLDivElement | undefined;

  const stampHeadings = (): void => {
    stampOutlineHeadings(rootRef, local.outlineScopeId);
  };

  const displaySegments = createMemo((): readonly RenderedSegment[] => {
    const upgraded = highlighted();
    if (upgraded !== null && upgraded.length > 0) {
      return upgraded;
    }
    // Sync fallback only until the async (Shiki) render lands: never run a
    // full-document unified parse on every RAF/stream frame once highlighted.
    const source = local.source;
    if (source.trim() === '') {
      return [];
    }
    return renderBaseMarkdownSegmentsSync(source, local.streaming === true, {
      slashCommands: local.slashCommands === true,
    });
  });

  let clearVersion = 0;
  let draining = false;
  let streamDelayTimer = 0;
  let queued: {
    readonly source: string;
    readonly streaming: boolean;
    readonly slashCommands: boolean;
  } | null = null;

  const drainQueue = async (): Promise<void> => {
    if (draining) {
      return;
    }
    draining = true;
    try {
      while (queued !== null) {
        const next = queued;
        queued = null;
        const version = clearVersion;
        const list = next.streaming
          ? await renderStreamingMarkdownSegments(next.source, {
              slashCommands: next.slashCommands,
            })
          : await renderMarkdownSegments(next.source, false, {
              slashCommands: next.slashCommands,
            });
        if (version === clearVersion) {
          setHighlighted(list);
        }
        // Coalesce high-frequency streaming re-highlights (~13fps) while keeping
        // the previous highlighted segments mounted (no unhighlighted flicker).
        if (next.streaming && queued !== null) {
          await new Promise<void>((resolve) => {
            streamDelayTimer = window.setTimeout(() => {
              streamDelayTimer = 0;
              resolve();
            }, 75);
          });
        }
      }
    } finally {
      draining = false;
    }
  };

  onCleanup(() => {
    clearVersion += 1;
    queued = null;
    if (streamDelayTimer !== 0) {
      window.clearTimeout(streamDelayTimer);
      streamDelayTimer = 0;
    }
  });

  createEffect(() => {
    const source = local.source;
    const streaming = local.streaming === true;
    const slashCommands = local.slashCommands === true;
    if (source.trim() === '') {
      clearVersion += 1;
      queued = null;
      if (streamDelayTimer !== 0) {
        window.clearTimeout(streamDelayTimer);
        streamDelayTimer = 0;
      }
      setHighlighted(null);
      return;
    }
    queued = { source, streaming, slashCommands };
    void drainQueue();
  });

  createEffect(
    on([() => local.outlineScopeId, displaySegments], () => {
      stampHeadings();
    }),
  );

  return (
    <div
      ref={(el) => {
        rootRef = el;
      }}
      class={cn('min-w-0', local.class)}
      {...others}
    >
      <Show when={displaySegments().length > 0}>
        <Index each={displaySegments()}>
          {(segment) => (
            <Show
              when={segment().kind === 'mermaid'}
              fallback={
                <Show
                  when={segment().kind === 'widget'}
                  fallback={
                    <MarkdownHtmlBlock
                      onHtmlApplied={stampHeadings}
                      streaming={local.streaming === true}
                      html={(() => {
                        const item = segment();
                        return item.kind === 'html' ? item.html : '';
                      })()}
                    />
                  }
                >
                  <ScopedErrorBoundary
                    scope="markdown:widget"
                    title="Widget failed to render"
                    variant="compact"
                  >
                    <WidgetBlock
                      html={(() => {
                        const item = segment();
                        return item.kind === 'widget' ? item.html : '';
                      })()}
                      streaming={local.streaming}
                      repoPath={local.repoPath ?? state.currentRepo}
                      actionsDisabled={
                        local.actionsDisabled === true ||
                        (local.allowWidgetActions !== true &&
                          local.onWidgetChatAction === undefined)
                      }
                      chatActionsDisabled={local.chatActionsDisabled}
                      disabledMcpServers={local.disabledMcpServers}
                      onChatAction={local.onWidgetChatAction}
                    />
                  </ScopedErrorBoundary>
                </Show>
              }
            >
              <ScopedErrorBoundary
                scope="markdown:mermaid"
                title="Diagram failed to render"
                variant="compact"
              >
                <MermaidBlock
                  code={(() => {
                    const item = segment();
                    return item.kind === 'mermaid' ? item.code : '';
                  })()}
                />
              </ScopedErrorBoundary>
            </Show>
          )}
        </Index>
      </Show>
    </div>
  );
}
