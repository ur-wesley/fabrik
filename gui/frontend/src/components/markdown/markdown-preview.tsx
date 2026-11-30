import { createEffect, splitProps, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';
import { renderBaseMarkdownSegmentsSync } from './markdown-pipeline';

export interface MarkdownPreviewProps {
  readonly source: string;
  readonly class?: string;
}

/**
 * Compact markdown preview for cards and lists — renders only the sanitized
 * HTML segments (no mermaid diagrams, widgets, or async Shiki highlighting),
 * so it stays cheap enough to mount per node on the canvas.
 */
export function MarkdownPreview(props: MarkdownPreviewProps): JSX.Element {
  const [local, others] = splitProps(props, ['source', 'class']);
  let ref: HTMLDivElement | undefined;
  // html comes from the sanitized pipeline (rehypeSanitize), same as RichMarkdown.
  createEffect(() => {
    const source = local.source;
    const el = ref;
    if (el === undefined) {
      return;
    }
    if (source.trim() === '') {
      el.innerHTML = '';
      return;
    }
    el.innerHTML = renderBaseMarkdownSegmentsSync(source)
      .filter((segment) => segment.kind === 'html')
      .map((segment) => (segment.kind === 'html' ? segment.html : ''))
      .join('');
  });
  return (
    <div
      ref={(el) => {
        ref = el;
      }}
      class={cn('canvas-chat-prose min-w-0', local.class)}
      {...others}
    />
  );
}
