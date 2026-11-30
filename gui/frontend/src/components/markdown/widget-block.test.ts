import { describe, expect, test } from 'bun:test';
import { renderMarkdownSegments, splitMarkdownSegments } from './markdown-pipeline';
import { buildWidgetSrcdoc } from './widget-block';

describe('fabrik-widget markdown pipeline', () => {
  test('splits fabrik-widget fence into widget segment while keeping html as markdown', () => {
    const src = [
      'Here is a dashboard:',
      '',
      '```fabrik-widget',
      '<div class="card">42 open</div>',
      '```',
      '',
      'And a normal snippet:',
      '',
      '```html',
      '<button>Click</button>',
      '```',
    ].join('\n');

    const segments = splitMarkdownSegments(src);
    expect(segments.map((s) => s.kind)).toEqual(['markdown', 'widget', 'markdown']);
    expect(segments[1]).toEqual({ kind: 'widget', html: '<div class="card">42 open</div>' });
  });

  test('renderMarkdownSegments extracts widget payload and leaves normal html fence as pre/code', async () => {
    const src = [
      'Intro',
      '',
      '```fabrik-widget',
      '<svg viewBox="0 0 10 10"><circle cx="5" cy="5" r="4"/></svg>',
      '```',
      '',
      '```html',
      '<p>plain code</p>',
      '```',
    ].join('\n');

    const rendered = await renderMarkdownSegments(src);
    expect(rendered.some((s) => s.kind === 'widget')).toBe(true);
    const widget = rendered.find((s) => s.kind === 'widget');
    expect(widget).toEqual({
      kind: 'widget',
      html: '<svg viewBox="0 0 10 10"><circle cx="5" cy="5" r="4"/></svg>',
    });
    const htmlSegs = rendered.filter((s) => s.kind === 'html');
    expect(htmlSegs.some((s) => s.html.includes('<pre'))).toBe(true);
  });

  test('buildWidgetSrcdoc injects strict CSP, theme variables, and resize hook', () => {
    const doc = buildWidgetSrcdoc('<div>hi</div>', 'fabrik-widget-1', true);
    expect(doc).toContain("default-src 'none'");
    expect(doc).toContain('--bg:#18181b');
    expect(doc).toContain('fabrik-widget-resize');
    expect(doc).toContain('<div>hi</div>');
  });
});
