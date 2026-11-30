import { describe, expect, it } from 'bun:test';
import type { PageRecord } from '../../../bindings/github.com/ur-wesley/fabrik/cli/internal/wiki/models';
import {
  buildPageTree,
  buildWikiTree,
  repoLinkTarget,
  resolveWikiLink,
  wikiTreeAncestorSlugs,
} from './wiki-tree';

function record(slug: string, order: number, parentSlug?: string): PageRecord {
  return {
    slug,
    title: slug,
    kind: 'section',
    path: `${slug}.md`,
    summary: '',
    order,
    tokens_est: 0,
    ...(parentSlug !== undefined ? { parent_slug: parentSlug } : {}),
  };
}

describe('buildWikiTree', () => {
  it('numbers nested pages overview 1, cli 2, cli/wiki 2.1', () => {
    const tree = buildWikiTree([
      record('index', 0),
      record('cli', 1),
      record('cli/wiki', 2, 'cli'),
      record('gui', 3),
    ]);
    expect(tree.map((node) => [node.page.slug, node.number])).toEqual([
      ['index', '1'],
      ['cli', '2'],
      ['gui', '3'],
    ]);
    expect(tree[1]?.children.map((node) => [node.page.slug, node.number])).toEqual([
      ['cli/wiki', '2.1'],
    ]);
  });

  it('orders siblings by order and lists orphans as roots', () => {
    const tree = buildWikiTree([
      record('late', 5),
      record('orphan', 4, 'ghost'),
      record('early', 1),
    ]);
    expect(tree.map((node) => node.page.slug)).toEqual(['early', 'orphan', 'late']);
    expect(tree.every((node) => node.children.length === 0)).toBe(true);
  });
});

describe('buildPageTree', () => {
  it('numbers top-level pages 1, 2, ... and their children 1.1, 1.2 in order', () => {
    const tree = buildPageTree([
      { slug: 'index' },
      { slug: 'cli' },
      { slug: 'cli/graph', parentSlug: 'cli' },
      { slug: 'cli/tasks', parentSlug: 'cli' },
      { slug: 'gui' },
      { slug: 'gui/store', parentSlug: 'gui' },
    ]);
    expect(tree.map((node) => [node.page.slug, node.number, node.depth])).toEqual([
      ['index', '1', 0],
      ['cli', '2', 0],
      ['cli/graph', '2.1', 1],
      ['cli/tasks', '2.2', 1],
      ['gui', '3', 0],
      ['gui/store', '3.1', 1],
    ]);
  });

  it('places a child after its parent even when the child is listed first', () => {
    const tree = buildPageTree([{ slug: 'child', parentSlug: 'root' }, { slug: 'root' }]);
    expect(tree.map((node) => [node.page.slug, node.number])).toEqual([
      ['root', '1'],
      ['child', '1.1'],
    ]);
  });

  it('treats a page whose parent is unknown as top level', () => {
    const tree = buildPageTree([{ slug: 'index' }, { slug: 'orphan', parentSlug: 'ghost' }]);
    expect(tree.map((node) => [node.page.slug, node.number, node.depth])).toEqual([
      ['index', '1', 0],
      ['orphan', '2', 0],
    ]);
  });

  it('lists every page once even when parents form a cycle', () => {
    const tree = buildPageTree([
      { slug: 'x', parentSlug: 'y' },
      { slug: 'y', parentSlug: 'x' },
    ]);
    expect(tree.map((node) => node.page.slug).toSorted()).toEqual(['x', 'y']);
  });
});

describe('wikiTreeAncestorSlugs', () => {
  it('returns the parent chain of a nested page', () => {
    const tree = buildWikiTree([record('cli', 0), record('cli/wiki', 1, 'cli')]);
    expect(wikiTreeAncestorSlugs(tree, 'cli/wiki')).toEqual(['cli']);
    expect(wikiTreeAncestorSlugs(tree, 'cli')).toEqual([]);
  });
});

describe('repoLinkTarget', () => {
  const cases: readonly [string, string | null][] = [
    ['cli/internal/wiki/build.go', 'cli/internal/wiki/build.go'],
    ['cli/internal/wiki/build.go#L12', 'cli/internal/wiki/build.go'],
    ['cli/internal/wiki/build.go#L12-L40', 'cli/internal/wiki/build.go'],
    ['./cli/x.go', 'cli/x.go'],
    ['../../cli/x.go#L3', 'cli/x.go'],
    ['cli/../gui/y.ts', 'gui/y.ts'],
    ['cli\\internal\\x.go#L3-L9', 'cli/internal/x.go'],
    ['https://example.com/docs', null],
    ['mailto:someone@example.com', null],
    ['#summary', null],
    ['../cli/wiki.md', null],
    ['/cli/x.go', null],
    ['C:\\repo\\x.go', null],
    ['..', null],
  ];
  for (const [href, expected] of cases) {
    it(`maps ${href} to ${String(expected)}`, () => {
      expect(repoLinkTarget(href)).toBe(expected);
    });
  }
});

describe('resolveWikiLink', () => {
  it('resolves nested links against the current page directory', () => {
    expect(resolveWikiLink('../../cli/internal/wiki.md', 'gui/features/graph.md')).toBe(
      'cli/internal/wiki',
    );
    expect(resolveWikiLink('../graph.md', 'gui/features/graph.md')).toBe('gui/graph');
    expect(resolveWikiLink('graph.md', 'cli/wiki.md')).toBe('cli/graph');
    expect(resolveWikiLink('../cli/wiki.md', 'cli/wiki.md')).toBe('cli/wiki');
    expect(resolveWikiLink('./sibling.md#top', 'cli/wiki.md')).toBe('cli/sibling');
  });

  it('treats ".." above the wiki root as a no-op and keeps top-level pages', () => {
    expect(resolveWikiLink('../../cli/internal/wiki.md', 'index.md')).toBe('cli/internal/wiki');
    expect(resolveWikiLink('architecture.md', 'index.md')).toBe('architecture');
  });

  it('accepts Windows separators', () => {
    expect(resolveWikiLink('cli\\wiki.md', 'index.md')).toBe('cli/wiki');
  });

  it('returns null for links that are not relative wiki pages', () => {
    expect(resolveWikiLink('cli/internal/wiki/build.go#L1', 'index.md')).toBeNull();
    expect(resolveWikiLink('https://example.com/a.md', 'index.md')).toBeNull();
    expect(resolveWikiLink('/cli/wiki.md', 'cli/x.md')).toBeNull();
    expect(resolveWikiLink('C:\\repo\\wiki.md', 'index.md')).toBeNull();
    expect(resolveWikiLink('#summary', 'index.md')).toBeNull();
  });
});
