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
