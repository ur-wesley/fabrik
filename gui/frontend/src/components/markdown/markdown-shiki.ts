import type { bundledLanguages } from 'shiki/langs';
import { resolveFiletypeFromFileName } from './shiki-filetype';

export interface HighlightedToken {
  readonly content: string;
  readonly htmlStyle?: Readonly<Record<string, string>>;
}

const PLAIN_LANGS: ReadonlySet<string> = new Set(['', 'text', 'txt', 'plain', 'plaintext']);
const LANG_ALIASES: Readonly<Record<string, string>> = {
  'c++': 'cpp',
  'c#': 'csharp',
  'f#': 'fsharp',
  shell: 'bash',
  sh: 'bash',
  'objective-c': 'objc',
  'objective-c++': 'cpp',
  'protocol buffer': 'proto',
  'protocol buffer text format': 'proto',
  batchfile: 'bat',
  'visual basic .net': 'vb',
  'common lisp': 'lisp',
  'emacs lisp': 'emacs-lisp',
  'java properties': 'properties',
  restructuredtext: 'rst',
  'git commit': 'git-commit',
  'git rebase': 'git-rebase',
  webassembly: 'wasm',
  'wolfram language': 'wolfram',
  cuda: 'cpp',
};
const CHUNKED_HIGHLIGHT_CHAR_THRESHOLD = 200_000;
const CHUNKED_HIGHLIGHT_LINE_BATCH = 400;

type BundledLangLoader = (typeof bundledLanguages)[keyof typeof bundledLanguages];

let bundledLangMapPromise: Promise<ReadonlyMap<string, BundledLangLoader>> | null = null;

/**
 * Lazily loads the Shiki grammar registry. Importing `shiki/langs` eagerly
 * pulled the full 1.6 MB language table into every markdown consumer, so the
 * lookup is now fetched only when a fence requests a language it lacks.
 */
function loadBundledLangMap(): Promise<ReadonlyMap<string, BundledLangLoader>> {
  if (bundledLangMapPromise === null) {
    bundledLangMapPromise = import('shiki/langs')
      .then((module) => new Map(Object.entries(module.bundledLanguages)))
      .catch((error: unknown) => {
        bundledLangMapPromise = null;
        throw error;
      });
  }
  return bundledLangMapPromise;
}

async function createCoreShikiHighlighter() {
  const [
    { createHighlighterCore },
    { createJavaScriptRegexEngine },
    githubLight,
    githubDark,
    typescript,
    tsx,
    javascript,
    jsx,
    go,
    json,
    bash,
    yaml,
    toml,
    sql,
    markdown,
    css,
    html,
    python,
    rust,
    diff,
  ] = await Promise.all([
    import('shiki/core'),
    import('shiki/engine/javascript'),
    import('shiki/themes/github-light.mjs'),
    import('shiki/themes/github-dark.mjs'),
    import('shiki/langs/typescript.mjs'),
    import('shiki/langs/tsx.mjs'),
    import('shiki/langs/javascript.mjs'),
    import('shiki/langs/jsx.mjs'),
    import('shiki/langs/go.mjs'),
    import('shiki/langs/json.mjs'),
    import('shiki/langs/bash.mjs'),
    import('shiki/langs/yaml.mjs'),
    import('shiki/langs/toml.mjs'),
    import('shiki/langs/sql.mjs'),
    import('shiki/langs/markdown.mjs'),
    import('shiki/langs/css.mjs'),
    import('shiki/langs/html.mjs'),
    import('shiki/langs/python.mjs'),
    import('shiki/langs/rust.mjs'),
    import('shiki/langs/diff.mjs'),
  ]);

  return createHighlighterCore({
    themes: [githubLight.default, githubDark.default],
    langs: [
      typescript.default,
      tsx.default,
      javascript.default,
      jsx.default,
      go.default,
      json.default,
      bash.default,
      yaml.default,
      toml.default,
      sql.default,
      markdown.default,
      css.default,
      html.default,
      python.default,
      rust.default,
      diff.default,
    ],
    engine: createJavaScriptRegexEngine({ forgiving: true }),
  });
}

export type ShikiHighlighter = Awaited<ReturnType<typeof createCoreShikiHighlighter>>;

let cachedHighlighterPromise: Promise<ShikiHighlighter> | null = null;
const inflightLangLoads = new WeakMap<ShikiHighlighter, Map<string, Promise<string>>>();

export async function loadShikiHighlighter(): Promise<ShikiHighlighter> {
  if (cachedHighlighterPromise === null) {
    cachedHighlighterPromise = createCoreShikiHighlighter().catch((error: unknown) => {
      cachedHighlighterPromise = null;
      throw error;
    });
  }
  return cachedHighlighterPromise;
}

let highlightLoader: () => Promise<ShikiHighlighter> = loadShikiHighlighter;

export function getHighlightLoader(): () => Promise<ShikiHighlighter> {
  return highlightLoader;
}

export function setHighlightLoader(loader: () => Promise<ShikiHighlighter>): void {
  highlightLoader = loader;
}

/**
 * Resolves a file path or backend language label to a canonical Shiki language ID.
 */
export function resolveShikiLanguage(pathOrLang: string): string {
  const trimmed = pathOrLang.trim();
  if (trimmed === '') {
    return 'text';
  }
  const lower = trimmed.toLowerCase();
  const aliased = LANG_ALIASES[lower];
  if (aliased !== undefined) {
    return aliased;
  }
  const fromPath = resolveFiletypeFromFileName(trimmed);
  if (fromPath !== 'text') {
    return fromPath;
  }
  if (trimmed.includes('/') || trimmed.includes('\\') || trimmed.includes('.')) {
    return 'text';
  }
  if (PLAIN_LANGS.has(lower)) {
    return 'text';
  }
  return lower;
}

async function ensureShikiLanguage(
  highlighter: ShikiHighlighter,
  langOrPath: string,
): Promise<string> {
  const target = resolveShikiLanguage(langOrPath);
  if (target === 'text') {
    return 'text';
  }
  if (highlighter.getLoadedLanguages().includes(target)) {
    return target;
  }
  let perHighlighter = inflightLangLoads.get(highlighter);
  if (perHighlighter === undefined) {
    perHighlighter = new Map<string, Promise<string>>();
    inflightLangLoads.set(highlighter, perHighlighter);
  }
  const pending = perHighlighter.get(target);
  if (pending !== undefined) {
    return pending;
  }
  const job = loadBundledLangMap()
    .then((map) => map.get(target))
    .then((loader) =>
      loader === undefined ? 'text' : highlighter.loadLanguage(loader).then(() => target),
    )
    .catch(() => 'text')
    .finally(() => {
      perHighlighter?.delete(target);
    });
  perHighlighter.set(target, job);
  return job;
}

function mapTokens(
  highlighter: ShikiHighlighter,
  code: string,
  lang: string,
): readonly (readonly HighlightedToken[])[] {
  const result = highlighter.codeToTokens(code, {
    lang,
    themes: { light: 'github-light', dark: 'github-dark' },
    defaultColor: false,
  });
  return result.tokens.map((line) =>
    line.map((tok) => ({
      content: tok.content,
      htmlStyle: tok.htmlStyle,
    })),
  );
}

export async function highlightCodeLines(
  code: string,
  langOrPath: string,
): Promise<readonly (readonly HighlightedToken[])[] | null> {
  try {
    const highlighter = await highlightLoader();
    const resolvedLang = await ensureShikiLanguage(highlighter, langOrPath);
    return mapTokens(highlighter, code, resolvedLang);
  } catch {
    return null;
  }
}

export interface ChunkedHighlightOptions {
  readonly shouldCancel?: () => boolean;
  readonly onProgress?: (lines: readonly (readonly HighlightedToken[])[]) => void;
}

/**
 * Highlights code lines, yielding across bounded line batches on very large files
 * so UI interactions remain responsive.
 */
export async function highlightCodeLinesChunked(
  code: string,
  langOrPath: string,
  opts?: ChunkedHighlightOptions,
): Promise<readonly (readonly HighlightedToken[])[] | null> {
  if (code === '') {
    return [];
  }
  if (code.length <= CHUNKED_HIGHLIGHT_CHAR_THRESHOLD) {
    const result = await highlightCodeLines(code, langOrPath);
    if (opts?.shouldCancel?.() === true) {
      return null;
    }
    return result;
  }
  try {
    const highlighter = await highlightLoader();
    if (opts?.shouldCancel?.() === true) {
      return null;
    }
    const resolvedLang = await ensureShikiLanguage(highlighter, langOrPath);
    if (opts?.shouldCancel?.() === true || resolvedLang === 'text') {
      return null;
    }
    const rawLines = code.split('\n');
    const out: (readonly HighlightedToken[])[] = rawLines.map((line) => [{ content: line }]);
    for (let start = 0; start < rawLines.length; start += CHUNKED_HIGHLIGHT_LINE_BATCH) {
      if (opts?.shouldCancel?.() === true) {
        return null;
      }
      const slice = rawLines.slice(start, start + CHUNKED_HIGHLIGHT_LINE_BATCH).join('\n');
      const chunkTokens = mapTokens(highlighter, slice, resolvedLang);
      for (let j = 0; j < chunkTokens.length && start + j < out.length; j += 1) {
        out[start + j] = chunkTokens[j] ?? [{ content: rawLines[start + j] ?? '' }];
      }
      opts?.onProgress?.(out.slice());
      if (start + CHUNKED_HIGHLIGHT_LINE_BATCH < rawLines.length) {
        await new Promise<void>((resolve) => {
          globalThis.setTimeout(resolve, 0);
        });
      }
    }
    return opts?.shouldCancel?.() === true ? null : out;
  } catch {
    return null;
  }
}
