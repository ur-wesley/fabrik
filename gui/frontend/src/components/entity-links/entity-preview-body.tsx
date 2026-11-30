import { For, Show, createEffect, createMemo, createSignal, onCleanup, type JSX } from 'solid-js';
import { FastTip } from '../ui/action-tooltip';
import { Button } from '../ui/button';
import { Badge } from '../ui/badge';
import { cn } from '../../lib/utils';
import type { AppEntityRef } from '../../lib/entity-links';
import { entityKindLabel, fileRefFocusLine } from '../../lib/entity-links';
import type { EntityPreview } from '../../lib/entity-cache';
import type { FilePreview } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { editorDisplayLabel, getEditorPrefsStore } from '../../stores/editor-prefs';
import { highlightCodeLines, type HighlightedToken } from '../markdown/markdown-pipeline';
import { FileHoverBody } from './entity-file-hover-preview';
import {
  clipPreviewText,
  previewFocusIndex,
  previewHeaderLabel,
  previewTruncatedNote,
  resolveFilePreviewLanguage,
  splitPreviewLines,
} from './entity-preview-format';

// Scroll the focused line into the middle of the viewport.
function scrollPreviewFocusIntoView(el: HTMLDivElement, idx: number | null): void {
  if (idx === null) {
    return;
  }
  const target = el.querySelector(`[data-preview-line="${idx}"]`);
  if (!(target instanceof HTMLElement)) {
    return;
  }
  el.scrollTop = target.offsetTop - el.clientHeight / 2 + target.clientHeight / 2;
}

export interface EntityPreviewBodyProps {
  readonly entity: AppEntityRef;
  readonly preview: EntityPreview | null;
  readonly loading?: boolean;
  readonly onOpen?: () => void;
  readonly onRevealInExplorer?: () => void;
  readonly onOpenInEditor?: () => void;
  readonly class?: string;
}

function FileCodePreview(props: {
  readonly detail: FilePreview;
  readonly focusLine: number;
}): JSX.Element {
  const lines = createMemo(() =>
    splitPreviewLines(props.detail.snippet ?? '', props.detail.start_line ?? 1),
  );
  const language = createMemo(() =>
    resolveFilePreviewLanguage(
      props.detail.path,
      props.detail.language ?? '',
      props.detail.binary ?? false,
    ),
  );
  const focusIdx = createMemo(() =>
    previewFocusIndex(props.detail.start_line, props.detail.end_line, props.focusLine),
  );
  const [highlightedLines, setHighlightedLines] = createSignal<
    readonly (readonly HighlightedToken[])[] | null
  >(null);

  createEffect(() => {
    const lang = language();
    setHighlightedLines(null);
    if (lang === null) {
      return;
    }
    const code = lines()
      .map((entry) => entry.code)
      .join('\n');
    let cancelled = false;
    onCleanup(() => {
      cancelled = true;
    });
    void highlightCodeLines(code, lang)
      .then((tokens) => {
        if (!cancelled) {
          setHighlightedLines(tokens);
        }
      })
      .catch(() => {
        if (!cancelled) {
          setHighlightedLines(null);
        }
      });
  });

  let scrollRef: HTMLDivElement | undefined;

  // Focus highlight + scroll into view (plain and highlighted paths).
  createEffect(() => {
    highlightedLines();
    if (language() === null) {
      lines();
    }
    const el = scrollRef;
    if (el === undefined) {
      return;
    }
    scrollPreviewFocusIntoView(el, focusIdx());
  });

  return (
    <div
      ref={(el) => {
        scrollRef = el;
      }}
      class="entity-preview-code relative max-h-[320px] min-w-0 select-text overflow-auto rounded-control border border-line bg-panel py-2 text-code text-fg"
    >
      <Show
        when={highlightedLines()}
        fallback={
          <For each={lines()}>
            {(entry, index) => (
              <div
                class={cn('line', focusIdx() === index() && 'entity-preview-focus')}
                data-preview-line={index()}
              >
                <span class="entity-preview-gutter" aria-hidden="true">
                  {entry.lineNo}
                </span>
                {entry.code}
              </div>
            )}
          </For>
        }
      >
        {(tokenLines) => (
          <pre class="shiki">
            <code>
              <For each={tokenLines()}>
                {(tokenLine, index) => (
                  <div
                    class={cn('line', focusIdx() === index() && 'entity-preview-focus')}
                    data-preview-line={index()}
                  >
                    <span class="entity-preview-gutter" aria-hidden="true">
                      {(props.detail.start_line ?? 1) + index()}
                    </span>
                    <For each={tokenLine}>
                      {(tok) => <span style={tok.htmlStyle}>{tok.content}</span>}
                    </For>
                  </div>
                )}
              </For>
            </code>
          </pre>
        )}
      </Show>
    </div>
  );
}

export function EntityPreviewBody(props: EntityPreviewBodyProps): JSX.Element {
  const [copied, setCopied] = createSignal(false);

  const mentionedPath = (): string =>
    props.entity.kind === 'file'
      ? (props.entity.id.split(':')[0] ?? props.entity.id)
      : props.entity.id;

  const fileDetail = (): FilePreview | null => {
    const p = props.preview;
    if (p === null || p.kind !== 'file') {
      return null;
    }
    return p.detail ?? null;
  };

  const resolvedFilePath = (): string | null => {
    const detail = fileDetail();
    if (detail === null || !detail.exists) {
      return null;
    }
    const path = typeof detail.path === 'string' ? detail.path.trim() : '';
    return path !== '' ? path : null;
  };

  const title = (): string => {
    const resolved = resolvedFilePath();
    if (resolved !== null) {
      return resolved;
    }
    return props.preview?.title ?? props.entity.id;
  };

  const showMentionedRef = (): boolean => {
    if (props.entity.kind !== 'file') {
      return true;
    }
    const resolved = resolvedFilePath();
    if (resolved === null) {
      return true;
    }
    return resolved !== mentionedPath();
  };

  const openLabel = (): string => (props.entity.kind === 'file' ? 'Read-only view' : 'Open');

  const snippet = (): string => {
    const p = props.preview;
    if (p === null) {
      return '';
    }
    if (p.kind === 'generic') {
      return clipPreviewText(p.snippet ?? '', 220);
    }
    if (p.kind === 'file') {
      const detail = p.detail ?? null;
      if (detail === null) {
        return '';
      }
      if (!detail.exists) {
        return 'File not found';
      }
      if (detail.binary) {
        return detail.snippet || 'Binary file';
      }
      return detail.snippet ?? '';
    }
    if (p.kind === 'issue') {
      const body = p.detail.body ?? p.detail.description ?? '';
      return clipPreviewText(body, 220);
    }
    if (p.kind === 'observation' || p.kind === 'thought') {
      return clipPreviewText(p.detail.body ?? '', 220);
    }
    return '';
  };

  const focusLine = (): number =>
    props.entity.kind === 'file' ? fileRefFocusLine(props.entity) : 0;

  const copyPathOrId = (): void => {
    const text =
      props.entity.kind === 'file' ? (resolvedFilePath() ?? mentionedPath()) : props.entity.id;
    void navigator.clipboard.writeText(text).then(() => {
      setCopied(true);
      globalThis.setTimeout(() => setCopied(false), 1200);
    });
  };

  const meta = (): string => {
    const p = props.preview;
    if (p === null || p.kind !== 'file') {
      return '';
    }
    const detail = p.detail ?? null;
    if (detail === null) {
      return '';
    }
    const parts: string[] = [];
    const languageValue: unknown = detail.language;
    const languageLabel = typeof languageValue === 'string' ? languageValue.trim() : '';
    if (languageLabel !== '') {
      parts.push(languageLabel);
    }
    if (!detail.binary) {
      parts.push(
        previewHeaderLabel(detail.start_line ?? 0, detail.end_line ?? 0, detail.total_lines ?? 0),
      );
      const truncatedNote = previewTruncatedNote(detail.truncated ?? false);
      if (truncatedNote !== null) {
        parts.push(truncatedNote);
      }
    } else if (typeof detail.mime_type === 'string' && detail.mime_type !== '') {
      parts.push(detail.mime_type);
    }
    if ((detail.size_bytes ?? 0) > 0) {
      parts.push(`${detail.size_bytes} B`);
    }
    return parts.join(' · ');
  };

  return (
    <div
      data-testid="entity-preview-body"
      class={cn(
        'flex w-max min-w-[min(260px,92vw)] max-w-[min(600px,92vw)] select-text flex-col gap-2 p-2.5',
        props.class,
      )}
    >
      <div class="flex items-start gap-2">
        <Badge variant="neutral" class="shrink-0 capitalize">
          {entityKindLabel(props.entity.kind)}
        </Badge>
        <p class="min-w-0 flex-1 font-medium text-body text-fg break-all">{title()}</p>
      </div>
      <Show when={showMentionedRef()}>
        <p class="text-code text-muted break-all">{props.entity.id}</p>
      </Show>
      <Show when={meta() !== ''}>
        <p class="text-meta">{meta()}</p>
      </Show>
      <Show when={props.loading}>
        <p class="text-meta">Loading…</p>
      </Show>
      <Show when={!props.loading && snippet() !== ''}>
        <Show
          when={fileDetail()}
          keyed
          fallback={<p class="text-meta leading-relaxed break-words text-muted">{snippet()}</p>}
        >
          {(detail) => (
            <FileHoverBody
              detail={detail}
              codeFallback={<FileCodePreview detail={detail} focusLine={focusLine()} />}
            />
          )}
        </Show>
      </Show>
      <Show
        when={
          !props.loading &&
          snippet() === '' &&
          fileDetail()?.exists === true &&
          !fileDetail()?.is_dir &&
          !fileDetail()?.binary
        }
      >
        <p class="text-meta">Empty file</p>
      </Show>
      <div class="flex flex-wrap items-center gap-1.5 pt-0.5">
        <Show
          when={
            props.entity.kind === 'file' &&
            (props.onRevealInExplorer !== undefined || props.onOpenInEditor !== undefined)
          }
          fallback={
            <FastTip label={copied() ? 'Copied' : 'Copy'}>
              <Button
                variant="secondary"
                size="sm"
                onClick={copyPathOrId}
                class="h-7 px-2 text-body"
              >
                {(() => {
                  if (copied()) return 'Copied';
                  return props.entity.kind === 'file' ? 'Copy path' : 'Copy ID';
                })()}
              </Button>
            </FastTip>
          }
        >
          <div
            role="group"
            aria-label="File actions"
            class="surface-toolbar inline-flex shrink-0 items-center divide-x divide-line overflow-hidden rounded-control border border-line"
          >
            <FastTip label={copied() ? 'Copied' : 'Copy path'} triggerClass="inline-flex shrink-0">
              <Button
                variant="ghost"
                size="sm"
                onClick={copyPathOrId}
                class="h-7 gap-1 px-2 text-body font-medium text-fg"
              >
                <span
                  class={cn(
                    'size-3.5',
                    copied() ? 'i-mdi-check text-success' : 'i-mdi-content-copy',
                  )}
                  aria-hidden="true"
                />
                <span>{copied() ? 'Copied' : 'Copy'}</span>
              </Button>
            </FastTip>
            <Show when={props.onRevealInExplorer !== undefined}>
              <FastTip label="Reveal in Explorer" triggerClass="inline-flex shrink-0">
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => props.onRevealInExplorer?.()}
                  class="h-7 gap-1 px-2 text-body font-medium text-fg"
                >
                  <span class="i-mdi-folder-open-outline size-3.5" aria-hidden="true" />
                  <span>Explorer</span>
                </Button>
              </FastTip>
            </Show>
            <Show when={props.onOpenInEditor !== undefined}>
              <FastTip
                label={`Open in ${editorDisplayLabel(getEditorPrefsStore().prefs().preset)}`}
                triggerClass="inline-flex shrink-0"
              >
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => props.onOpenInEditor?.()}
                  class="h-7 gap-1 px-2 text-body font-medium text-fg"
                >
                  <span class="i-mdi-open-in-new size-3.5" aria-hidden="true" />
                  <span>Code Editor</span>
                </Button>
              </FastTip>
            </Show>
          </div>
        </Show>
        <Show when={props.onOpen !== undefined}>
          <FastTip label={openLabel()}>
            <Button
              variant="primary"
              size="sm"
              onClick={() => props.onOpen?.()}
              class="h-7 gap-1 px-2 text-body"
            >
              <Show when={props.entity.kind === 'file'}>
                <span class="i-mdi-file-eye-outline size-3.5" aria-hidden="true" />
              </Show>
              <span>{props.entity.kind === 'file' ? 'Open' : openLabel()}</span>
            </Button>
          </FastTip>
        </Show>
      </div>
    </div>
  );
}
