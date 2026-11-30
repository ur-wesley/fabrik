import type { PageRecord } from '../../../bindings/github.com/ur-wesley/fabrik/cli/internal/wiki/models';

export interface PageTreeNode<T> {
  readonly page: T;
  // Outline number: "1" for a top-level page, "2.1" for its first child.
  readonly number: string;
  readonly depth: number;
}

// Builds the numbered page tree in display order. Children follow their parent in planner order. A page
// whose parent is unknown, or whose parents form a cycle, is listed at top level so no page disappears.
export function buildPageTree<T extends { readonly slug: string; readonly parentSlug?: string }>(
  pages: readonly T[],
): PageTreeNode<T>[] {
  const known = new Set(pages.map((page) => page.slug));
  const children = new Map<string, T[]>();
  const roots: T[] = [];
  for (const page of pages) {
    const parent = page.parentSlug ?? '';
    if (parent !== '' && parent !== page.slug && known.has(parent)) {
      children.set(parent, [...(children.get(parent) ?? []), page]);
    } else {
      roots.push(page);
    }
  }

  const out: PageTreeNode<T>[] = [];
  const visited = new Set<string>();
  const visit = (page: T, number: string, depth: number): void => {
    if (visited.has(page.slug)) {
      return;
    }
    visited.add(page.slug);
    out.push({ page, number, depth });
    (children.get(page.slug) ?? []).forEach((child, index) => {
      visit(child, `${number}.${index + 1}`, depth + 1);
    });
  };
  roots.forEach((page, index) => visit(page, String(index + 1), 0));
  for (const page of pages) {
    if (!visited.has(page.slug)) {
      const topLevel = out.filter((node) => node.depth === 0).length;
      visit(page, String(topLevel + 1), 0);
    }
  }
  return out;
}

export interface WikiTreeNode {
  readonly page: PageRecord;
  readonly number: string;
  readonly children: readonly WikiTreeNode[];
}

interface MutableWikiTreeNode {
  readonly page: PageRecord;
  readonly number: string;
  readonly children: MutableWikiTreeNode[];
}

// The nested nav tree for the manifest pages, in `order`. Numbers come from buildPageTree, the one
// numbering implementation shared with the build panel.
export function buildWikiTree(pages: readonly PageRecord[]): readonly WikiTreeNode[] {
  const ordered = [...pages].toSorted((a, b) => a.order - b.order);
  const flat = buildPageTree(
    ordered.map((record) => ({
      slug: record.slug,
      parentSlug: record.parent_slug ?? '',
      record,
    })),
  );

  const top: MutableWikiTreeNode[] = [];
  // Pre-order listing: the nearest earlier node one level up is always the parent.
  const open: { readonly depth: number; readonly node: MutableWikiTreeNode }[] = [];
  for (const entry of flat) {
    const node: MutableWikiTreeNode = {
      page: entry.page.record,
      number: entry.number,
      children: [],
    };
    while (open.length > 0 && (open[open.length - 1]?.depth ?? 0) >= entry.depth) {
      open.pop();
    }
    const parent = open[open.length - 1];
    if (parent === undefined) {
      top.push(node);
    } else {
      parent.node.children.push(node);
    }
    open.push({ depth: entry.depth, node });
  }
  return top;
}

// Slugs of the ancestors of `slug`, outermost first. Empty for a top-level or unknown page.
export function wikiTreeAncestorSlugs(nodes: readonly WikiTreeNode[], slug: string): string[] {
  const walk = (list: readonly WikiTreeNode[], trail: readonly string[]): string[] | null => {
    for (const node of list) {
      if (node.page.slug === slug) {
        return [...trail];
      }
      const found = walk(node.children, [...trail, node.page.slug]);
      if (found !== null) {
        return found;
      }
    }
    return null;
  };
  return walk(nodes, []) ?? [];
}

const URL_SCHEME = /^[a-z][a-z0-9+.-]*:/iu;

// Splits a citation href into its path and fragment after normalising Windows separators. Null for
// hrefs that cannot name a file: empty, in-page anchors, protocol-relative, rooted, drive-letter, or
// any other scheme such as http(s) or mailto.
function localPathParts(href: string): { readonly path: string } | null {
  const normalised = href.trim().replaceAll('\\', '/');
  if (
    normalised === '' ||
    normalised.startsWith('#') ||
    normalised.startsWith('/') ||
    URL_SCHEME.test(normalised)
  ) {
    return null;
  }
  const hash = normalised.indexOf('#');
  const path = hash >= 0 ? normalised.slice(0, hash) : normalised;
  try {
    return { path: decodeURIComponent(path) };
  } catch {
    return { path };
  }
}

// Collapses `.` and `..` segments. Leading `..` that would climb above `base` are dropped.
function joinSegments(base: readonly string[], path: string): string[] {
  const segments = [...base];
  for (const segment of path.split('/')) {
    if (segment === '' || segment === '.') {
      continue;
    }
    if (segment === '..') {
      segments.pop();
      continue;
    }
    segments.push(segment);
  }
  return segments;
}

// The repo-relative file a code citation names, e.g. `../../cli/x.go#L3-L9` gives `cli/x.go`.
// Citations are repo-relative by convention, so leading `..` segments are dropped. Null for wiki
// `*.md` links (see resolveWikiLink) and for anything that is not a local path.
export function repoLinkTarget(href: string): string | null {
  const parts = localPathParts(href);
  if (parts === null || /\.md$/iu.test(parts.path) || /^[a-z]:/iu.test(parts.path)) {
    return null;
  }
  const segments = joinSegments([], parts.path);
  return segments.length > 0 ? segments.join('/') : null;
}

// The wiki page slug a `*.md` link points to. Relative links resolve against the directory of the
// current page's file (`path`, e.g. `gui/features/graph.md`), the way RelLink builds them. Null for
// anything that is not a relative wiki page link.
export function resolveWikiLink(href: string, currentRelPath: string): string | null {
  const parts = localPathParts(href);
  if (parts === null || !/\.md$/iu.test(parts.path) || /^[a-z]:/iu.test(parts.path)) {
    return null;
  }
  const dirSegments = currentRelPath.includes('/')
    ? currentRelPath.slice(0, currentRelPath.lastIndexOf('/')).split('/')
    : [];
  const segments = joinSegments(dirSegments, parts.path.replace(/\.md$/iu, ''));
  return segments.length > 0 ? segments.join('/') : null;
}
