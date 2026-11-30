import { createEffect, splitProps, type JSX } from 'solid-js';
import { renderBaseMarkdownHtmlSync } from '../../components/markdown/markdown-pipeline';
import { findHighlightRanges } from '../../lib/search-highlight';

const MARK_CLASS =
  'rounded-control bg-warning-bg px-0.5 font-medium text-fg ring-1 ring-inset ring-warning/45';
const HEADING_TAGS = new Set(['H1', 'H2', 'H3', 'H4', 'H5', 'H6']);
const BLOCK_SELECTOR = 'h1, h2, h3, h4, h5, h6, p, blockquote, pre, ul, ol, li';

function replaceWithInlineSpan(el: Element, className?: string): void {
  const span = el.ownerDocument.createElement('span');
  if (className !== undefined && className !== '') {
    span.className = className;
  }
  while (el.firstChild !== null) {
    span.appendChild(el.firstChild);
  }
  el.replaceWith(span);
}

function normalizeAnchorAndInlineElements(root: HTMLElement): void {
  for (const anchor of root.querySelectorAll('a')) {
    replaceWithInlineSpan(anchor, 'text-accent-text underline decoration-accent/45');
  }
  for (const strong of root.querySelectorAll('strong')) {
    strong.classList.add('font-semibold', 'text-fg');
  }
  for (const em of root.querySelectorAll('em')) {
    em.classList.add('italic');
  }
  for (const code of root.querySelectorAll('code')) {
    if (code.closest('pre') === null) {
      code.classList.add(
        'rounded-control',
        'bg-fg/8',
        'px-1',
        'py-px',
        'font-mono',
        'text-code',
        'text-fg',
      );
    }
  }
}

function flattenBlockElements(root: HTMLElement, inlineOnly: boolean): void {
  // Replace deepest nested blocks first so lists/blockquotes unwrap cleanly before parent blocks.
  const blocks = [...root.querySelectorAll(BLOCK_SELECTOR)].toReversed();
  for (const block of blocks) {
    if (!root.contains(block)) {
      continue;
    }
    if (block.tagName === 'LI' && block.previousElementSibling !== null) {
      block.prepend(block.ownerDocument.createTextNode(' · '));
    } else if (
      (block.tagName === 'P' ||
        block.tagName === 'BLOCKQUOTE' ||
        HEADING_TAGS.has(block.tagName)) &&
      block.previousSibling !== null
    ) {
      block.prepend(block.ownerDocument.createTextNode(' '));
    }
    const cls =
      !inlineOnly && HEADING_TAGS.has(block.tagName) ? 'font-semibold text-fg' : undefined;
    replaceWithInlineSpan(block, cls);
  }
}

function applyQueryHighlights(root: HTMLElement, query: string): void {
  if (query.trim() === '') {
    return;
  }
  const walker = root.ownerDocument.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  const textNodes: Node[] = [];
  let node = walker.nextNode();
  while (node !== null) {
    textNodes.push(node);
    node = walker.nextNode();
  }

  for (const textNode of textNodes) {
    const parent = textNode.parentNode;
    const value = textNode.nodeValue ?? '';
    if (parent === null || value === '') {
      continue;
    }
    const ranges = findHighlightRanges(value, query);
    if (!ranges.some((seg) => seg.match)) {
      continue;
    }
    const frag = root.ownerDocument.createDocumentFragment();
    for (const seg of ranges) {
      const slice = value.slice(seg.start, seg.end);
      if (!seg.match) {
        frag.appendChild(root.ownerDocument.createTextNode(slice));
        continue;
      }
      const mark = root.ownerDocument.createElement('mark');
      mark.className = MARK_CLASS;
      mark.textContent = slice;
      frag.appendChild(mark);
    }
    parent.replaceChild(frag, textNode);
  }
}

export interface WikiHighlightedMarkdownProps {
  readonly source: string;
  readonly query: string;
  readonly inline?: boolean;
  readonly class?: string;
}

export function WikiHighlightedMarkdown(props: WikiHighlightedMarkdownProps): JSX.Element {
  const [local] = splitProps(props, ['source', 'query', 'inline', 'class']);
  let container: HTMLSpanElement | undefined;

  createEffect(() => {
    const el = container;
    if (el === undefined) {
      return;
    }
    const src = local.source;
    const q = local.query;
    const inlineOnly = local.inline === true;
    if (src === '') {
      el.textContent = '';
      return;
    }
    el.innerHTML = renderBaseMarkdownHtmlSync(src, true);
    normalizeAnchorAndInlineElements(el);
    flattenBlockElements(el, inlineOnly);
    applyQueryHighlights(el, q);
  });

  return (
    <span
      ref={(el) => {
        container = el;
      }}
      class={local.class}
    />
  );
}
