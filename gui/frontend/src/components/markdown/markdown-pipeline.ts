import rehypeKatex from 'rehype-katex';
import rehypeSanitize from 'rehype-sanitize';
import rehypeStringify from 'rehype-stringify';
import remarkGemoji from 'remark-gemoji';
import remarkGfm from 'remark-gfm';
import { remarkAlert } from 'remark-github-blockquote-alert';
import remarkMath from 'remark-math';
import remarkParse from 'remark-parse';
import remarkRehype from 'remark-rehype';
import { unified } from 'unified';
import { default as remend } from 'remend';
import { rehypeFabrikEntityLinks } from './markdown-entity-links';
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

function createBasePipeline() {
  return unified()
    .use(remarkParse)
    .use(remarkGfm)
    .use(remarkMath)
    .use(remarkGemoji)
    .use(remarkAlert)
    .use(remarkRehype)
    .use(rehypeBlockPlaceholders)
    .use(rehypeSanitize, buildSanitizeSchema())
    .use(rehypeSanitizeStyles)
    .use(rehypeFabrikEntityLinks)
    .use(rehypeKatex);
}

function createBaseProcessor() {
  return createBasePipeline().use(rehypeStringify);
}

async function createHighlightedProcessor() {
  const [{ default: rehypeShikiFromHighlighter }, highlighter] = await Promise.all([
    import('@shikijs/rehype/core'),
    getHighlightLoader()(),
  ]);
  return createBasePipeline()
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

let cachedBaseProcessor: MarkdownProcessor | null = null;
let cachedProcessorPromise: Promise<MarkdownProcessor> | null = null;

/**
 * Overrides the async Shiki highlighter loader in unit tests and resets
 * the cached highlighted processor so transient failure recovery can be tested.
 */
export function setHighlightLoaderForTest(
  interceptor: ((next: () => Promise<ShikiHighlighter>) => Promise<ShikiHighlighter>) | null,
): void {
  setHighlightLoader(
    interceptor === null ? loadShikiHighlighter : () => interceptor(loadShikiHighlighter),
  );
  cachedProcessorPromise = null;
}

function getBaseProcessor(): MarkdownProcessor {
  if (cachedBaseProcessor === null) {
    cachedBaseProcessor = createBaseProcessor();
  }
  return cachedBaseProcessor;
}

async function getProcessor(): Promise<MarkdownProcessor> {
  if (cachedProcessorPromise === null) {
    cachedProcessorPromise = createHighlightedProcessor().catch((error: unknown) => {
      cachedProcessorPromise = null;
      throw error;
    });
  }
  try {
    return await cachedProcessorPromise;
  } catch {
    return getBaseProcessor();
  }
}

async function renderProcessedHtml(source: string, streaming: boolean): Promise<string> {
  const input = streaming ? remend(source) : source;
  try {
    const processor = await getProcessor();
    const file = await processor.process(input);
    return String(file);
  } catch {
    try {
      const file = await getBaseProcessor().process(input);
      return String(file);
    } catch {
      return escapeMarkdownFallback(source);
    }
  }
}

export async function renderMarkdownHtml(source: string, streaming = false): Promise<string> {
  return renderProcessedHtml(source, streaming);
}

/**
 * Single-pass render: parse the FULL document once with unified so
 * footnotes, reference links, and mermaid blocks resolve together,
 * then split the sanitized HTML on mermaid placeholders.
 */
export async function renderMarkdownSegments(
  source: string,
  streaming = false,
): Promise<readonly RenderedSegment[]> {
  const html = await renderProcessedHtml(source, streaming);
  return splitRenderedHtml(html);
}

export function renderBaseMarkdownHtmlSync(source: string, streaming = false): string {
  const input = streaming ? remend(source) : source;
  try {
    const file = getBaseProcessor().processSync(input);
    return String(file);
  } catch {
    return escapeMarkdownFallback(source);
  }
}

export function renderBaseMarkdownSegmentsSync(
  source: string,
  streaming = false,
): readonly RenderedSegment[] {
  return splitRenderedHtml(renderBaseMarkdownHtmlSync(source, streaming));
}
