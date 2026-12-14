import { describe, expect, test } from 'bun:test';
import { HTML_FRAME_BASE_CSS, HTML_FRAME_CSP, buildHtmlFrameDocument } from './html-frame-document';
import { buildHtmlFrameTheme } from './html-frame-theme';

function themedDocument(html: string, dark = true): string {
  return buildHtmlFrameDocument({ html, theme: buildHtmlFrameTheme(dark, () => '') });
}

describe('html-frame-document', () => {
  test('wraps fragment in themed document', () => {
    const fragment = '<p class="fabrik-probe">hello chart</p>';
    const srcdoc = themedDocument(fragment);
    expect(srcdoc.startsWith('<!DOCTYPE html>')).toBe(true);
    expect(srcdoc).toContain('id="fabrik-theme"');
    expect(srcdoc).toContain('--foreground:');
    expect(srcdoc.split(fragment)).toHaveLength(2);
    expect(srcdoc).toContain('<body>');
    expect(srcdoc).toContain('color-scheme:dark');
  });

  test('injects theme into existing head of full document', () => {
    const html = '<!doctype html><html><head><title>x</title></head><body><p>hi</p></body></html>';
    const srcdoc = themedDocument(html, false);
    expect(srcdoc.match(/<html/giu)).toHaveLength(1);
    expect(srcdoc.indexOf('fabrik-theme')).toBeGreaterThan(srcdoc.indexOf('<head>'));
    expect(srcdoc.indexOf('fabrik-theme')).toBeLessThan(srcdoc.indexOf('<title>'));
    expect(srcdoc).toContain('<p>hi</p>');
    expect(srcdoc).toContain('color-scheme:light');
  });

  test('adds head when full document lacks one', () => {
    const srcdoc = themedDocument('<html lang="en"><body><p>x</p></body></html>');
    expect(srcdoc.match(/<html/giu)).toHaveLength(1);
    expect(srcdoc).toContain('<head>');
    expect(srcdoc.indexOf('<head>')).toBeLessThan(srcdoc.indexOf('fabrik-theme'));
    expect(srcdoc.indexOf('fabrik-theme')).toBeLessThan(srcdoc.indexOf('<body>'));
  });

  test('injects into a head carrying attributes', () => {
    const srcdoc = themedDocument(
      '<html><head data-page="1"><title>t</title></head><body></body></html>',
    );
    expect(srcdoc).toContain('<head data-page="1">');
    expect(srcdoc.indexOf('fabrik-theme')).toBeLessThan(srcdoc.indexOf('<title>'));
  });

  test('embeds exact CSP', () => {
    const srcdoc = themedDocument('<p>x</p>');
    expect(srcdoc).toContain(HTML_FRAME_CSP);
    expect(HTML_FRAME_CSP).toContain("connect-src 'none'");
    expect(HTML_FRAME_CSP).toContain("form-action 'none'");
    expect(HTML_FRAME_CSP).toContain("base-uri 'none'");
    expect(HTML_FRAME_CSP).toContain("frame-ancestors 'none'");
    expect(HTML_FRAME_CSP).toContain('https://cdn.jsdelivr.net');
    expect(HTML_FRAME_CSP).toContain('https://cdnjs.cloudflare.com');
    expect(HTML_FRAME_CSP).toContain('https://unpkg.com');
    expect(HTML_FRAME_CSP).toContain('https://fonts.gstatic.com');
    expect(srcdoc).toContain('http-equiv="Content-Security-Policy"');
  });

  test('wraps fragments whose html and head appear inside script, code, or comments', () => {
    const samples = [
      '<script>document.write("<html><head></head><body>x</body></html>");</script>',
      '<code><html><head></head></code>',
      '<!-- <html><head></head><body>x</body></html> --><p>fragment</p>',
    ];
    for (const sample of samples) {
      const srcdoc = themedDocument(sample);
      expect(srcdoc.startsWith('<!DOCTYPE html>')).toBe(true);
      expect(srcdoc).toContain(`<body>${sample}</body>`);
    }
  });

  test('does not inject into a head inside a comment or script of a full document', () => {
    const commented = themedDocument('<html lang="en"><!-- <head> --><body><p>x</p></body></html>');
    expect(commented).toContain('<html lang="en"><head><meta charset="utf-8">');
    expect(commented.indexOf('fabrik-theme')).toBeLessThan(commented.indexOf('<body>'));
    expect(commented.indexOf('fabrik-theme')).toBeLessThan(commented.indexOf('<!-- <head> -->'));
    expect(commented).toContain('<!-- <head> -->');

    const scripted = themedDocument(
      '<html><script>const fake = "<head>";</script><body><p>y</p></body></html>',
    );
    expect(scripted).toContain('<html><head><meta charset="utf-8">');
    expect(scripted.indexOf('fabrik-theme')).toBeLessThan(scripted.indexOf('<script>'));
    expect(scripted).toContain('const fake = "<head>";');
  });

  test('base sheet is transparent and T3 itself', () => {
    expect(HTML_FRAME_BASE_CSS).toContain('padding:8px');
    expect(HTML_FRAME_BASE_CSS).toContain('background:transparent');
    expect(HTML_FRAME_BASE_CSS).toContain('font-size:14px');
    expect(HTML_FRAME_BASE_CSS).toContain('line-height:1.5');
    expect(HTML_FRAME_BASE_CSS).toContain('var(--font-sans)');
    expect(HTML_FRAME_BASE_CSS).toContain('var(--font-mono)');
    expect(HTML_FRAME_BASE_CSS).toContain('var(--ring)');
    const srcdoc = themedDocument('<p>x</p>');
    expect(srcdoc).toContain(HTML_FRAME_BASE_CSS);
  });

  test('bootstrap speaks MCP-Apps only', () => {
    const srcdoc = themedDocument('<p>x</p>');
    expect(srcdoc).toContain('ui/notifications/size-changed');
    expect(srcdoc).toContain('ui/open-link');
    expect(srcdoc).toContain('ui/notifications/host-context-changed');
    expect(srcdoc).toContain('fabrik/notifications/keydown');
    expect(srcdoc).toContain('ResizeObserver');
    expect(srcdoc).toContain('postMessage(');
    expect(srcdoc).not.toContain('fabrik-widget-resize');
    expect(srcdoc).not.toContain('fabrik-widget');
    expect(srcdoc).not.toContain('window.fabrik');
    expect(srcdoc).not.toContain('fabrik-mcp-call');
    expect(srcdoc).not.toContain('fabrik-theme-update');
  });

  test('keeps the theme variables out of the page markup', () => {
    const srcdoc = themedDocument('<p>x</p>');
    const themeBlock = srcdoc.slice(srcdoc.indexOf('id="fabrik-theme"'));
    expect(themeBlock).toContain('--chart-6:');
    expect(themeBlock.indexOf('</style>')).toBeLessThan(themeBlock.indexOf('<script>'));
  });

  test('does not escape the script tag inside the page', () => {
    const srcdoc = themedDocument('<p>x</p>');
    expect(srcdoc.split('<script>')).toHaveLength(2);
    expect(srcdoc).toContain('</script>');
  });
});
