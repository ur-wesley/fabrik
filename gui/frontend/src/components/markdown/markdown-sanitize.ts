import { defaultSchema } from 'hast-util-sanitize';
import type { Schema } from 'hast-util-sanitize';
import type { Element, ElementContent, Root, RootContent } from 'hast';

type AttributeList = NonNullable<NonNullable<Schema['attributes']>[string]>;

const CLASS_TAGS: readonly string[] = [
  'div',
  'p',
  'span',
  'code',
  'pre',
  'svg',
  'path',
  'section',
  'ul',
  'ol',
  'li',
  'table',
  'thead',
  'tbody',
  'tr',
  'th',
  'td',
];

const STYLE_TAGS: readonly string[] = ['div', 'p', 'span', 'code', 'pre'];

function appendAllowed(tag: string, extra: string): AttributeList {
  const base = defaultSchema.attributes?.[tag] ?? [];
  const names = base.map((entry) => (typeof entry === 'string' ? entry : entry[0]));
  if (names.includes(extra)) {
    return [...base];
  }
  return [...base, extra];
}

function appendUniqueAttr(list: AttributeList, name: string): void {
  const names = list.map((entry) => (typeof entry === 'string' ? entry : entry[0]));
  if (!names.includes(name)) {
    list.push(name);
  }
}

export function buildSanitizeSchema(): Schema {
  const attributes: Record<string, AttributeList> = {};
  for (const tag of Object.keys(defaultSchema.attributes ?? {})) {
    attributes[tag] = appendAllowed(tag, 'data*');
  }
  for (const tag of CLASS_TAGS) {
    const next = appendAllowed(tag, 'className');
    appendUniqueAttr(next, 'data*');
    attributes[tag] = next;
  }
  for (const tag of STYLE_TAGS) {
    const existing = attributes[tag];
    if (existing !== undefined) {
      appendUniqueAttr(existing, 'style');
    }
  }
  // GitHub blockquote alert icons render as <svg><path d="..."/></svg>.
  const svgBase = attributes['svg'] ?? [];
  for (const extra of ['viewBox', 'width', 'height', 'fill', 'ariaHidden', 'aria-hidden']) {
    appendUniqueAttr(svgBase, extra);
  }
  attributes['svg'] = svgBase;

  const pathBase = attributes['path'] ?? [];
  for (const extra of ['d', 'fill', 'fillRule', 'clipRule']) {
    appendUniqueAttr(pathBase, extra);
  }
  attributes['path'] = pathBase;

  for (const tag of ['a', 'code']) {
    const next = appendAllowed(tag, 'className');
    appendUniqueAttr(next, 'data*');
    attributes[tag] = next;
  }

  const tagNames = defaultSchema.tagNames ?? [];
  const baseHrefProtocols = defaultSchema.protocols?.href ?? ['http', 'https', 'mailto', 'tel'];
  const hrefProtocols = baseHrefProtocols.includes('fabrik')
    ? baseHrefProtocols
    : [...baseHrefProtocols, 'fabrik'];

  return {
    ...defaultSchema,
    clobberPrefix: '',
    attributes,
    protocols: {
      ...defaultSchema.protocols,
      href: hrefProtocols,
    },
    tagNames: tagNames.includes('svg') ? tagNames : [...tagNames, 'svg', 'path'],
  };
}

export function encodeBlockPayload(code: string): string {
  const bytes = new TextEncoder().encode(code);
  let binary = '';
  for (const byte of bytes) {
    binary += String.fromCharCode(byte);
  }
  return btoa(binary);
}

export function decodeBlockPayload(payload: string): string {
  try {
    const binary = atob(payload);
    const bytes = new Uint8Array(binary.length);
    for (let index = 0; index < binary.length; index += 1) {
      bytes[index] = binary.charCodeAt(index) ?? 0;
    }
    return new TextDecoder().decode(bytes);
  } catch {
    return '';
  }
}

export function isElementNode(node: RootContent | ElementContent): node is Element {
  return node.type === 'element';
}

function extractNodeText(node: RootContent | ElementContent): string {
  if (node.type === 'text') {
    return node.value;
  }
  if (node.type !== 'element') {
    return '';
  }
  let text = '';
  for (const child of node.children) {
    text += extractNodeText(child);
  }
  return text;
}

function codeLanguage(node: Element): string | null {
  const className: unknown = node.properties['className'];
  if (!Array.isArray(className)) {
    return null;
  }
  for (const entry of className) {
    const lower = String(entry).toLowerCase();
    if (lower.startsWith('language-')) {
      return lower.slice('language-'.length);
    }
  }
  return null;
}

function placeholderForPre(node: Element): Element | null {
  if (node.tagName !== 'pre') {
    return null;
  }
  const codeNode = node.children.find(
    (entry): entry is Element => entry.type === 'element' && entry.tagName === 'code',
  );
  if (codeNode === undefined) {
    return null;
  }
  const lang = codeLanguage(codeNode);
  if (lang === 'mermaid') {
    return {
      type: 'element',
      tagName: 'div',
      properties: { dataFabrikMermaid: encodeBlockPayload(extractNodeText(codeNode).trim()) },
      children: [],
    };
  }
  if (lang === 'fabrik-widget') {
    return {
      type: 'element',
      tagName: 'div',
      properties: { dataFabrikWidget: encodeBlockPayload(extractNodeText(codeNode).trim()) },
      children: [],
    };
  }
  return null;
}

function visitPlaceholders(children: (RootContent | ElementContent)[]): void {
  for (let index = 0; index < children.length; index += 1) {
    const child = children[index];
    if (child === undefined || !isElementNode(child)) {
      continue;
    }
    const replacement = placeholderForPre(child);
    if (replacement !== null) {
      children[index] = replacement;
      continue;
    }
    visitPlaceholders(child.children);
  }
}

/**
 * Replace `<pre><code class="language-mermaid|language-fabrik-widget">` with
 * sanitize-safe `<div data-fabrik-mermaid|data-fabrik-widget="<base64>">`
 * placeholders. Runs BEFORE rehypeSanitize and rehypeShiki.
 */
export function rehypeBlockPlaceholders(): (tree: Root) => void {
  return (tree: Root): void => {
    visitPlaceholders(tree.children);
  };
}

const SAFE_STYLE_PROPS: ReadonlySet<string> = new Set([
  'color',
  'background-color',
  'font-weight',
  'font-style',
  'text-decoration',
  'text-align',
  'white-space',
]);

const UNSAFE_CSS_VALUE_RE =
  /url\s*\(|expression\s*\(|javascript:|vbscript:|@import|behavior\s*:|-moz-binding|\/\*/iu;

export function sanitizeInlineStyle(raw: string): string {
  if (raw.trim() === '') {
    return '';
  }
  const safeParts: string[] = [];
  for (const chunk of raw.split(';')) {
    const colon = chunk.indexOf(':');
    if (colon <= 0) {
      continue;
    }
    const prop = chunk.slice(0, colon).trim().toLowerCase();
    const val = chunk.slice(colon + 1).trim();
    if (
      val !== '' &&
      !UNSAFE_CSS_VALUE_RE.test(val) &&
      (SAFE_STYLE_PROPS.has(prop) || prop.startsWith('--shiki-'))
    ) {
      safeParts.push(`${prop}: ${val}`);
    }
  }
  return safeParts.join('; ');
}

function visitSanitizeStyles(children: (RootContent | ElementContent)[]): void {
  for (const child of children) {
    if (!isElementNode(child)) {
      continue;
    }
    const rawStyle: unknown = child.properties['style'];
    if (typeof rawStyle === 'string') {
      const cleaned = sanitizeInlineStyle(rawStyle);
      if (cleaned === '') {
        delete child.properties['style'];
      } else {
        child.properties['style'] = cleaned;
      }
    } else if (rawStyle !== undefined) {
      delete child.properties['style'];
    }
    visitSanitizeStyles(child.children);
  }
}

/**
 * Strips non-allowlisted or dangerous CSS properties from user inline `style` attributes
 * immediately after `rehypeSanitize` and before trusted KaTeX/Shiki plugins add styles.
 */
export function rehypeSanitizeStyles(): (tree: Root) => void {
  return (tree: Root): void => {
    visitSanitizeStyles(tree.children);
  };
}
