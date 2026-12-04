import { describe, expect, it } from 'bun:test';
import type { Root } from 'hast';
import { renderMarkdownHtml } from './markdown-pipeline';
import { rehypeSanitizeStyles, sanitizeInlineStyle } from './markdown-sanitize';

describe('markdown style sanitization', () => {
  it('allows safe typography/shiki properties and strips dangerous CSS', () => {
    expect(
      sanitizeInlineStyle(
        'position: fixed; z-index: 9999; background: url(https://evil); color: red',
      ),
    ).toBe('color: red');
    expect(sanitizeInlineStyle('background: expression(alert(1)); width: 100vw')).toBe('');
    expect(sanitizeInlineStyle('--shiki-dark: #ff0000; color: #111')).toBe(
      '--shiki-dark: #ff0000; color: #111',
    );
  });

  it('sanitizes HAST element style properties via rehypeSanitizeStyles', () => {
    const tree: Root = {
      type: 'root',
      children: [
        {
          type: 'element',
          tagName: 'span',
          properties: { style: 'position:fixed;background:url(https://evil);color:red' },
          children: [{ type: 'text', value: 'hi' }],
        },
        {
          type: 'element',
          tagName: 'div',
          properties: { style: 'z-index:9999' },
          children: [],
        },
      ],
    };
    rehypeSanitizeStyles()(tree);
    const first = tree.children[0];
    const second = tree.children[1];
    expect(first?.type === 'element' ? first.properties['style'] : undefined).toBe('color: red');
    expect(second?.type === 'element' ? second.properties['style'] : 'err').toBeUndefined();
  });

  it('strips raw HTML inline styles in rendered HTML while preserving math', async () => {
    const html = await renderMarkdownHtml(
      '<span style="position:fixed;inset:0;background:url(https://evil);color:red">hi</span>\n\n$x^2$',
    );
    expect(html).not.toContain('position:fixed');
    expect(html).not.toContain('url(https://evil)');
    expect(html).toContain('katex');
  });
});
