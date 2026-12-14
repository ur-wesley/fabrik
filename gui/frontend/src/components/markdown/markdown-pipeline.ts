import type RehypeKatexPlugin from 'rehype-katex';
import rehypeSanitize from 'rehype-sanitize';
import rehypeStringify from 'rehype-stringify';
import remarkGemoji from 'remark-gemoji';
import remarkGfm from 'remark-gfm';
import { remarkAlert } from 'remark-github-blockquote-alert';
import type RemarkMathPlugin from 'remark-math';
import remarkParse from 'remark-parse';
import remarkRehype from 'remark-rehype';
import { unified } from 'unified';
import { default as remend } from 'remend';
import { rehypeFabrikEntityLinks } from './markdown-entity-links';
import { rehypeSlashCommandBadges } from './markdown-slash-commands';
import {
  buildSanitizeSchema,
  rehypeBlockPlaceholders,
  rehypeSanitizeStyles,
} from './markdown-sanitize';
import {
  escapeMarkdownFallback,
  splitMarkdownSegments,
  splitRenderedHtml,
  type MarkdownSegment,
  type RenderedSegment,
} from './markdown-segments';
import {
  getHighlightLoader,
  highlightCodeLines,
  loadShikiHighlighter,
  setHighlightLoader,
  type HighlightedToken,
  type ShikiHighlighter,
} from './markdown-shiki';

export {
  escapeMarkdownFallback,
  highlightCodeLines,
  splitMarkdownSegments,
  type HighlightedToken,
  type MarkdownSegment,
  type RenderedSegment,
};

export interface MarkdownRenderOptions {
  readonly slashCommands?: boolean;
}

interface MathPluginSet {
  readonly remarkMath: typeof RemarkMathPlugin;
  readonly rehypeKatex: typeof RehypeKatexPlugin;
}

let mathPluginsPromise: Promise<MathPluginSet | null> | null = null;

/**
 * Loads `remark-math`, `rehype-katex`, and KaTeX's stylesheet on first use.
 * KaTeX is ~518 KB of JS and most markdown carries no math, so it stays out of
 * the synchronous pipeline and out of the startup bundle.
 */
function loadMathPlugins(): Promise<MathPluginSet | null> {
  if (mathPluginsPromise === null) {
    mathPluginsPromise = Promise.all([
      import('remark-math'),
      import('rehype-katex'),
      import('katex/dist/katex.min.css'),
    ])
      .then(([remarkMath, rehypeKatex]): MathPluginSet => ({
        remarkMath: remarkMath.default,
        rehypeKatex: rehypeKatex.default,
      }))
      .catch(() => {
        mathPluginsPromise = null;
        return null;
      });
  }
  return mathPluginsPromise;
}

/**
 * Cheap delimiter probe. A false positive only loads the math plugins early;
 * a false negative would drop math, so the probe must stay broad.
 */
function hasMathSyntax(source: string): boolean {
  return source.includes('$') || source.includes('\\(') || source.includes('\\[');
}

function createBasePipeline(math: MathPluginSet | null) {
  const processor = unified()
    .use(remarkParse)
    .use(remarkGfm)
    .use(remarkGemoji)
    .use(remarkAlert)
    .use(remarkRehype)
    .use(rehypeBlockPlaceholders)
    .use(rehypeSanitize, buildSanitizeSchema())
    .use(rehypeSanitizeStyles)
    .use(rehypeFabrikEntityLinks)
    .use(rehypeSlashCommandBadges);
  if (math === null) {
    return processor;
  }
  // `remark-math` only registers parser extensions, which unified collects when
  // it parses, so its position relative to `remark-rehype` does not matter.
  // `rehype-katex` stays last, exactly as it was before.
  return processor.use(math.remarkMath).use(math.rehypeKatex);
}

function createBaseProcessor(math: MathPluginSet | null) {
  return createBasePipeline(math).use(rehypeStringify);
}

async function createHighlightedProcessor(math: MathPluginSet | null) {
  const [{ default: rehypeShikiFromHighlighter }, highlighter] = await Promise.all([
    import('@shikijs/rehype/core'),
    getHighlightLoader()(),
  ]);
  return createBasePipeline(math)
    .use(rehypeShikiFromHighlighter, highlighter, {
      themes: { light: 'github-light', dark: 'github-dark' },
      defaultColor: false,
      fallbackLanguage: 'text',
      addLanguageClass: true,
      onError: () => {},
    })
    .use(rehypeStringify);
}

type MarkdownProcessor = ReturnType<typeof createBaseProcessor>;
type ProcessorVariant = 'plain' | 'math';

function processorVariant(math: MathPluginSet | null): ProcessorVariant {
  return math === null ? 'plain' : 'math';
}

const baseProcessors = new Map<ProcessorVariant, MarkdownProcessor>();
const highlightedProcessors = new Map<ProcessorVariant, Promise<MarkdownProcessor>>();

/**
 * Overrides the async Shiki highlighter loader in unit tests and resets
 * the cached highlighted processors so transient failure recovery can be tested.
 */
export function setHighlightLoaderForTest(
  interceptor: ((next: () => Promise<ShikiHighlighter>) => Promise<ShikiHighlighter>) | null,
): void {
  setHighlightLoader(
    interceptor === null ? loadShikiHighlighter : () => interceptor(loadShikiHighlighter),
  );
  highlightedProcessors.clear();
  clearMarkdownBlockCache();
}

function getBaseProcessor(math: MathPluginSet | null): MarkdownProcessor {
  const variant = processorVariant(math);
  const cached = baseProcessors.get(variant);
  if (cached !== undefined) {
    return cached;
  }
  const processor = createBaseProcessor(math);
  baseProcessors.set(variant, processor);
  return processor;
}

async function getProcessor(math: MathPluginSet | null): Promise<MarkdownProcessor> {
  const variant = processorVariant(math);
  let pending = highlightedProcessors.get(variant);
  if (pending === undefined) {
    pending = createHighlightedProcessor(math).catch((error: unknown) => {
      highlightedProcessors.delete(variant);
      throw error;
    });
    highlightedProcessors.set(variant, pending);
  }
  try {
    return await pending;
  } catch {
    return getBaseProcessor(math);
  }
}

async function renderProcessedHtml(
  source: string,
  streaming: boolean,
  options?: MarkdownRenderOptions,
): Promise<string> {
  const input = streaming ? remend(source) : source;
  const slashCommands = options?.slashCommands === true;
  const math = hasMathSyntax(input) ? await loadMathPlugins() : null;
  try {
    const processor = await getProcessor(math);
    const file = await processor.process({ value: input, data: { slashCommands } });
    return String(file);
  } catch {
    try {
      const file = await getBaseProcessor(math).process({ value: input, data: { slashCommands } });
      return String(file);
    } catch {
      return escapeMarkdownFallback(source);
    }
  }
}

export async function renderMarkdownHtml(
  source: string,
  streaming = false,
  options?: MarkdownRenderOptions,
): Promise<string> {
  return renderProcessedHtml(source, streaming, options);
}

export interface MarkdownBlockSplit {
  /** Top-level blocks already terminated by a blank line or a closing fence. */
  readonly completed: readonly string[];
  /** The still-growing trailing block (includes an unclosed fence). */
  readonly tail: string;
}

function fenceOpen(line: string): { readonly char: string; readonly len: number } | null {
  const match = /^\s*(`{3,}|~{3,})/u.exec(line);
  if (match === null) {
    return null;
  }
  const run = match[1] ?? '';
  return { char: run[0] ?? '`', len: run.length };
}

function fenceClosed(
  line: string,
  fence: { readonly char: string; readonly len: number },
): boolean {
  const match = /^\s*(`{3,}|~{3,})\s*$/u.exec(line);
  if (match === null) {
    return false;
  }
  const run = match[1] ?? '';
  return run[0] === fence.char && run.length >= fence.len;
}

/**
 * Splits streaming markdown into finished top-level blocks and the active
 * trailing block. A completed block is a run of lines ended by a blank line
 * (outside a fence) or by a closing code fence, so only the tail changes as
 * tokens stream in.
 */
export function splitMarkdownBlocks(source: string): MarkdownBlockSplit {
  const completed: string[] = [];
  let current: string[] = [];
  let fence: { readonly char: string; readonly len: number } | null = null;
  const flush = (): void => {
    if (current.length > 0) {
      completed.push(current.join('\n'));
      current = [];
    }
  };
  for (const line of source.split('\n')) {
    if (fence !== null) {
      current.push(line);
      if (fenceClosed(line, fence)) {
        fence = null;
        flush();
      }
      continue;
    }
    const opened = fenceOpen(line);
    if (opened !== null) {
      fence = opened;
      current.push(line);
      continue;
    }
    if (line.trim() === '') {
      flush();
      continue;
    }
    current.push(line);
  }
  return { completed, tail: current.join('\n') };
}

const blockSegmentCache = new Map<string, readonly RenderedSegment[]>();
const BLOCK_CACHE_LIMIT = 256;

/** FNV-1a style 64-bit mix used as the block cache key. */
function blockCacheKey(block: string, slashCommands: boolean): string {
  let h1 = 0x811c9dc5;
  let h2 = 0x01000193;
  for (let i = 0; i < block.length; i += 1) {
    const code = block.charCodeAt(i);
    h1 = Math.imul(h1 ^ code, 0x01000193);
    h2 = Math.imul(h2 ^ code, 0x85ebca6b);
  }
  return `${slashCommands ? 1 : 0}:${block.length}:${(h1 >>> 0).toString(36)}${(h2 >>> 0).toString(36)}`;
}

/** Drops memoized block renders (tests swap the highlighter). */
export function clearMarkdownBlockCache(): void {
  blockSegmentCache.clear();
}

async function renderBlockSegments(
  block: string,
  slashCommands: boolean,
): Promise<readonly RenderedSegment[]> {
  const key = blockCacheKey(block, slashCommands);
  const cached = blockSegmentCache.get(key);
  if (cached !== undefined) {
    // Refresh LRU order: the tail's neighbours stay hot.
    blockSegmentCache.delete(key);
    blockSegmentCache.set(key, cached);
    return cached;
  }
  const html = await renderProcessedHtml(block, false, { slashCommands });
  const segments = splitRenderedHtml(html);
  blockSegmentCache.set(key, segments);
  if (blockSegmentCache.size > BLOCK_CACHE_LIMIT) {
    const oldest = blockSegmentCache.keys().next().value;
    if (oldest !== undefined) {
      blockSegmentCache.delete(oldest);
    }
  }
  return segments;
}

/**
 * Streaming render: completed blocks are parsed and highlighted once (cached by
 * content hash), and only the active tail is re-parsed per update. This keeps a
 * streamed answer O(tail) per delta instead of O(document)².
 */
export async function renderStreamingMarkdownSegments(
  source: string,
  options?: MarkdownRenderOptions,
): Promise<readonly RenderedSegment[]> {
  const slashCommands = options?.slashCommands === true;
  const { completed, tail } = splitMarkdownBlocks(source);
  const blocks = completed.filter((block) => block.trim() !== '');
  const rendered = await Promise.all(
    blocks.map((block) => renderBlockSegments(block, slashCommands)),
  );
  const segments: RenderedSegment[] = rendered.flat();
  if (tail.trim() !== '') {
    const html = await renderProcessedHtml(tail, true, { slashCommands });
    segments.push(...splitRenderedHtml(html));
  }
  return segments;
}

/**
 * Single-pass render: parse the FULL document once with unified so
 * footnotes, reference links, and mermaid blocks resolve together,
 * then split the sanitized HTML on mermaid placeholders.
 */
export async function renderMarkdownSegments(
  source: string,
  streaming = false,
  options?: MarkdownRenderOptions,
): Promise<readonly RenderedSegment[]> {
  const html = await renderProcessedHtml(source, streaming, options);
  return splitRenderedHtml(html);
}

export function renderBaseMarkdownHtmlSync(
  source: string,
  streaming = false,
  options?: MarkdownRenderOptions,
): string {
  const input = streaming ? remend(source) : source;
  const slashCommands = options?.slashCommands === true;
  try {
    // The synchronous path never loads math: KaTeX arrives through a dynamic
    // import, so math-bearing sources render as plain text until the async
    // pipeline upgrades them.
    const file = getBaseProcessor(null).processSync({ value: input, data: { slashCommands } });
    return String(file);
  } catch {
    return escapeMarkdownFallback(source);
  }
}

export function renderBaseMarkdownSegmentsSync(
  source: string,
  streaming = false,
  options?: MarkdownRenderOptions,
): readonly RenderedSegment[] {
  return splitRenderedHtml(renderBaseMarkdownHtmlSync(source, streaming, options));
}
