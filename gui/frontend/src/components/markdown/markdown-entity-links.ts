import type { Element, ElementContent, Root, RootContent, Text } from 'hast';
import {
  fabrikEntityHref,
  matchEntityIdsInPlainText,
  parseFabrikUri,
  type AppEntityRef,
} from '../../lib/entity-links';

type HastParent = Root | Element;

const BLOCKED_TAGS: ReadonlySet<string> = new Set([
  'pre',
  'code',
  'svg',
  'a',
  'script',
  'style',
  'math',
]);

function readClassNames(node: Element): string[] {
  const className: unknown = node.properties['className'];
  if (Array.isArray(className)) {
    return className.map((entry) => String(entry));
  }
  if (typeof className === 'string' && className !== '') {
    return [className];
  }
  return [];
}

function isBlockedEntityAncestor(ancestors: readonly HastParent[]): boolean {
  for (const ancestor of ancestors) {
    if (ancestor.type !== 'element') {
      continue;
    }
    if (BLOCKED_TAGS.has(ancestor.tagName)) {
      return true;
    }
    const classes = readClassNames(ancestor);
    if (classes.some((entry) => entry === 'katex' || entry.includes('katex'))) {
      return true;
    }
  }
  return false;
}

function isInPreChain(ancestors: readonly HastParent[]): boolean {
  return ancestors.some((ancestor) => ancestor.type === 'element' && ancestor.tagName === 'pre');
}

function singleTextChildValue(node: Element): string | null {
  if (node.children.length !== 1) {
    return null;
  }
  const child = node.children[0];
  return child?.type === 'text' ? child.value : null;
}

function entityLinkElement(ref: AppEntityRef, label: string, originCode = false): Element {
  return {
    type: 'element',
    tagName: 'a',
    properties: {
      href: fabrikEntityHref(ref),
      className: ['fabrik-entity-link'],
      dataEntityKind: ref.kind,
      dataEntityId: ref.id,
      ...(ref.kind === 'file' ? { draggable: 'true' } : {}),
      ...(originCode ? { dataOriginCode: 'true' } : {}),
    },
    children: [{ type: 'text', value: label }],
  };
}

function linkifyTextValue(value: string): {
  readonly nodes: ElementContent[];
  readonly changed: boolean;
} {
  const matches = matchEntityIdsInPlainText(value);
  if (matches.length === 0) {
    return { nodes: [{ type: 'text', value }], changed: false };
  }
  const nodes: ElementContent[] = [];
  let cursor = 0;
  for (const match of matches) {
    if (match.start > cursor) {
      nodes.push({ type: 'text', value: value.slice(cursor, match.start) });
    }
    const label = value.slice(match.start, match.end);
    nodes.push(entityLinkElement(match.ref, label));
    cursor = match.end;
  }
  if (cursor < value.length) {
    nodes.push({ type: 'text', value: value.slice(cursor) });
  }
  const changed = nodes.some((entry) => entry.type === 'element');
  return { nodes, changed };
}

function ensureFabrikEntityAttrs(node: Element): void {
  if (node.tagName !== 'a') {
    return;
  }
  const href = typeof node.properties['href'] === 'string' ? node.properties['href'] : '';
  if (!href.startsWith('fabrik://')) {
    return;
  }
  const ref = parseFabrikUri(href);
  if (ref === null) {
    return;
  }
  const classes = readClassNames(node);
  if (!classes.includes('fabrik-entity-link')) {
    classes.push('fabrik-entity-link');
  }
  node.properties = {
    ...node.properties,
    className: classes,
    dataEntityKind: ref.kind,
    dataEntityId: ref.id,
    ...(ref.kind === 'file' ? { draggable: 'true' } : {}),
  };
}

function tryLinkifyInlineCode(
  node: Element,
  parent: HastParent,
  ancestors: readonly HastParent[],
): boolean {
  if (
    node.tagName !== 'code' ||
    parent.type !== 'element' ||
    isInPreChain(ancestors) ||
    isBlockedEntityAncestor(ancestors)
  ) {
    return false;
  }
  const text = singleTextChildValue(node);
  if (text === null) {
    return false;
  }
  const matches = matchEntityIdsInPlainText(text);
  if (matches.length !== 1) {
    return false;
  }
  const only = matches[0];
  if (only === undefined || only.start !== 0 || only.end !== text.length) {
    return false;
  }
  const index = parent.children.indexOf(node);
  if (index < 0) {
    return false;
  }
  parent.children[index] = entityLinkElement(only.ref, text, true);
  return true;
}

function tryLinkifyTextNode(
  node: Text,
  parent: HastParent,
  ancestors: readonly HastParent[],
): boolean {
  if (parent.type !== 'element' || isBlockedEntityAncestor(ancestors)) {
    return false;
  }
  const { nodes, changed } = linkifyTextValue(node.value);
  if (!changed) {
    return false;
  }
  const index = parent.children.indexOf(node);
  if (index < 0) {
    return false;
  }
  parent.children.splice(index, 1, ...nodes);
  return true;
}

function visitEntityNodes(
  node: Root | RootContent | ElementContent,
  parent: HastParent | null,
  ancestors: readonly HastParent[],
): void {
  if (node.type === 'text' && parent !== null) {
    tryLinkifyTextNode(node, parent, ancestors);
    return;
  }
  if (node.type !== 'element' && node.type !== 'root') {
    return;
  }
  if (node.type === 'element' && parent !== null) {
    if (tryLinkifyInlineCode(node, parent, ancestors)) {
      return;
    }
    if (node.tagName === 'a') {
      ensureFabrikEntityAttrs(node);
    }
  }
  const nextAncestors: readonly HastParent[] = [...ancestors, node];
  for (let index = 0; index < node.children.length; index += 1) {
    const child = node.children[index];
    if (child !== undefined) {
      visitEntityNodes(child, node, nextAncestors);
    }
  }
}

export function rehypeFabrikEntityLinks(): (tree: Root) => void {
  return (tree: Root): void => {
    visitEntityNodes(tree, null, []);
  };
}
