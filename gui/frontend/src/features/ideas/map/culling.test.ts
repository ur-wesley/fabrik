import { describe, expect, test } from 'bun:test';
import type { IdeaLink } from '../../../types/ideas';
import { cullLinks, cullNodes, findNodeAtPoint, type MapNodeBox } from './culling';

const VIEWPORT = { x: 0, y: 0, width: 500, height: 400 };

function box(id: string, x: number, y: number): MapNodeBox {
  return { id, x, y, width: 120, height: 50 };
}

function link(a: string, b: string): IdeaLink {
  return { a_id: a, b_id: b, state: 'own', relation: '', reason: '' };
}

describe('cullNodes', () => {
  test('keeps nodes in the viewport and drops far off-screen ones', () => {
    const nodes = [
      box('inside', 100, 100),
      box('edge', -100, -40),
      box('past-margin', 900, 900),
      box('far-left', -2000, 50),
    ];
    const visible = cullNodes(nodes, VIEWPORT, 1440 / 4);
    expect(visible.map((node) => node.id)).toEqual(['inside', 'edge']);
  });

  test('uses the margin around the viewport', () => {
    const nodes = [box('near', 520, 100), box('huge', 9000, 100)];
    expect(cullNodes(nodes, VIEWPORT, 100).map((node) => node.id)).toEqual(['near']);
    expect(cullNodes(nodes, VIEWPORT, 0)).toEqual([]);
  });

  test('handles 500 nodes quickly and deterministically', () => {
    const nodes: MapNodeBox[] = [];
    for (let i = 0; i < 500; i += 1) {
      nodes.push(box(`n-${String(i)}`, (i % 25) * 200, Math.floor(i / 25) * 120));
    }
    const visible = cullNodes(nodes, VIEWPORT, 100);
    expect(visible.length).toBeLessThan(nodes.length);
    expect(cullNodes(nodes, VIEWPORT, 100)).toEqual(visible);
  });
});

describe('cullLinks', () => {
  const boxes = new Map<string, MapNodeBox>([
    ['a', box('a', 0, 100)],
    ['b', box('b', 700, 100)],
    ['c', box('c', 1000, 100)],
    ['d', box('d', 1010, 100)],
    ['e', box('e', 100, 800)],
  ]);

  test('keeps a long link crossing the viewport even when both ends are off-screen', () => {
    const links = [link('a', 'b')];
    expect(cullLinks(links, boxes, VIEWPORT, 50).length).toBe(1);
  });

  test('drops links entirely off-screen and links to missing nodes', () => {
    const links = [link('c', 'd'), link('d', 'e'), link('a', 'missing')];
    expect(cullLinks(links, boxes, VIEWPORT, 0)).toEqual([]);
  });

  test('handles 800 links with the same result on repeated calls', () => {
    const links: IdeaLink[] = [];
    for (let i = 0; i < 800; i += 1) {
      links.push(link('a', i % 2 === 0 ? 'b' : 'c'));
    }
    const first = cullLinks(links, boxes, VIEWPORT, 50);
    expect(first.length).toBe(800);
    expect(cullLinks(links, boxes, VIEWPORT, 50)).toEqual(first);
  });

  test('filters a mixed set of 800 links down to the visible half', () => {
    const links: IdeaLink[] = [];
    for (let i = 0; i < 800; i += 1) {
      links.push(i % 2 === 0 ? link('a', 'b') : link('c', 'd'));
    }
    const visible = cullLinks(links, boxes, VIEWPORT, 0);
    expect(visible.length).toBe(400);
  });
});

describe('findNodeAtPoint', () => {
  const boxes = new Map<string, MapNodeBox>([
    ['a', box('a', 0, 0)],
    ['b', box('b', 200, 200)],
  ]);

  test('finds the node under a world point', () => {
    expect(findNodeAtPoint(boxes, { x: 20, y: 20 })?.id).toBe('a');
    expect(findNodeAtPoint(boxes, { x: 250, y: 210 })?.id).toBe('b');
  });

  test('returns undefined outside all nodes', () => {
    expect(findNodeAtPoint(boxes, { x: 150, y: 150 })).toBeUndefined();
    expect(findNodeAtPoint(boxes, { x: -10, y: 0 })).toBeUndefined();
  });
});
