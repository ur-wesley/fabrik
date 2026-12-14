import { describe, expect, test } from 'bun:test';
import { splitMarkdownBlocks } from './markdown-pipeline';

describe('splitMarkdownBlocks', () => {
  test('splits closed paragraphs into completed blocks and keeps the last one as tail', () => {
    const { completed, tail } = splitMarkdownBlocks('# Title\n\nFirst para\n\nStill typ');
    expect(completed).toEqual(['# Title', 'First para']);
    expect(tail).toBe('Still typ');
  });

  test('keeps a closed fenced code block whole even with blank lines inside', () => {
    const source = 'Intro\n\n```ts\nconst a = 1;\n\nconst b = 2;\n```\n\nTail';
    const { completed, tail } = splitMarkdownBlocks(source);
    expect(completed).toEqual(['Intro', '```ts\nconst a = 1;\n\nconst b = 2;\n```']);
    expect(tail).toBe('Tail');
  });

  test('keeps a closed fabrik-widget fence whole as a plain code block', () => {
    const source = 'Intro\n\n```fabrik-widget\n<div>chart</div>\n```\n\nTail';
    const { completed, tail } = splitMarkdownBlocks(source);
    expect(completed).toEqual(['Intro', '```fabrik-widget\n<div>chart</div>\n```']);
    expect(tail).toBe('Tail');
  });

  test('treats an unclosed fence and everything after it as the tail', () => {
    const source = 'Done\n\n```ts\nconst a = 1;\n\nconst b =';
    const { completed, tail } = splitMarkdownBlocks(source);
    expect(completed).toEqual(['Done']);
    expect(tail).toBe('```ts\nconst a = 1;\n\nconst b =');
  });

  test('returns the whole document as tail when no block is terminated yet', () => {
    const { completed, tail } = splitMarkdownBlocks('just one growing line');
    expect(completed).toEqual([]);
    expect(tail).toBe('just one growing line');
  });

  test('closes a ~~~ fence only on a matching closing run', () => {
    const source = '~~~md\nbody\n~~~\n\nnext';
    const { completed, tail } = splitMarkdownBlocks(source);
    expect(completed).toEqual(['~~~md\nbody\n~~~']);
    expect(tail).toBe('next');
  });
});
