import type { Element, ElementContent, Root, RootContent, Text } from 'hast';
import type { VFile } from 'vfile';
import {
  SLASH_COMMAND_BY_ID,
  matchSlashCommandsInText,
  parseSlashCommandCodeToken,
} from '../../lib/slash-commands';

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

function isBlockedSlashAncestor(ancestors: readonly HastParent[]): boolean {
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

function slashBadgeElement(id: string, label: string, originCode = false): Element {
  return {
    type: 'element',
    tagName: 'span',
    properties: {
      className: ['fabrik-slash-badge'],
      dataSlashCommand: id,
      title: SLASH_COMMAND_BY_ID.get(id)?.desc ?? id,
      ...(originCode ? { dataOriginCode: 'true' } : {}),
    },
    children: [{ type: 'text', value: label }],
  };
}

function badgeNodesForText(value: string): {
  readonly nodes: ElementContent[];
  readonly changed: boolean;
} {
  const matches = matchSlashCommandsInText(value);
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
    nodes.push(slashBadgeElement(match.id, label));
    cursor = match.end;
  }
  if (cursor < value.length) {
    nodes.push({ type: 'text', value: value.slice(cursor) });
  }
  const changed = nodes.some((entry) => entry.type === 'element');
  return { nodes, changed };
}

function tryBadgeInlineCode(
  node: Element,
  parent: HastParent,
  ancestors: readonly HastParent[],
): boolean {
  if (
    node.tagName !== 'code' ||
    parent.type !== 'element' ||
    isInPreChain(ancestors) ||
    isBlockedSlashAncestor(ancestors)
  ) {
    return false;
  }
  const text = singleTextChildValue(node);
  if (text === null) {
    return false;
  }
  const id = parseSlashCommandCodeToken(text);
  if (id === null) {
    return false;
  }
  const index = parent.children.indexOf(node);
  if (index < 0) {
    return false;
  }
  parent.children[index] = slashBadgeElement(id, text, true);
  return true;
}

function tryBadgeTextNode(
  node: Text,
  parent: HastParent,
  ancestors: readonly HastParent[],
): boolean {
  if (parent.type !== 'element' || isBlockedSlashAncestor(ancestors)) {
    return false;
  }
  const { nodes, changed } = badgeNodesForText(node.value);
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

function visitSlashNodes(
  node: Root | RootContent | ElementContent,
  parent: HastParent | null,
  ancestors: readonly HastParent[],
): void {
  if (node.type === 'text' && parent !== null) {
    tryBadgeTextNode(node, parent, ancestors);
    return;
  }
  if (node.type !== 'element' && node.type !== 'root') {
    return;
  }
  if (node.type === 'element' && parent !== null) {
    if (tryBadgeInlineCode(node, parent, ancestors)) {
      return;
    }
  }
  const nextAncestors: readonly HastParent[] = [...ancestors, node];
  for (let index = 0; index < node.children.length; index += 1) {
    const child = node.children[index];
    if (child !== undefined) {
      visitSlashNodes(child, node, nextAncestors);
    }
  }
}

/**
 * Render recognized `/command` tokens as accent badges. Opt-in per render via
 * `file.data.slashCommands`; user bubbles and terminal rows enable it while
 * assistant prose leaves it off. Runs after sanitize/entity links so the
 * badges keep their `data-*` attributes.
 */
export function rehypeSlashCommandBadges(): (tree: Root, file: VFile) => void {
  return (tree: Root, file: VFile): void => {
    const data: unknown = file.data;
    if (typeof data !== 'object' || data === null || !('slashCommands' in data)) {
      return;
    }
    if (data.slashCommands !== true) {
      return;
    }
    visitSlashNodes(tree, null, []);
  };
}
