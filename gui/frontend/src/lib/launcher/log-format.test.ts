import { describe, expect, test } from 'bun:test';
import { ansiSegmentClass, parseAnsiSpans, stripAnsiAndControl } from './log-format';

describe('log-format ANSI & control sequence handling', () => {
  test('strips Vite ANSI escape codes into clean text', () => {
    const raw =
      '\u001b[32m\u001b[1mVITE\u001b[22m v8.2.1\u001b[39m  \u001b[2mready in \u001b[0m\u001b[1m27521\u001b[22m\u001b[0m\u001b[2m ms\u001b[22m';
    expect(stripAnsiAndControl(raw)).toBe('VITE v8.2.1  ready in 27521 ms');

    const urlLine =
      '\u001b[32m➜\u001b[39m  \u001b[1mLocal\u001b[22m:   \u001b[36mhttp://localhost:\u001b[1m8888\u001b[22m/\u001b[39m';
    expect(stripAnsiAndControl(urlLine)).toBe('➜  Local:   http://localhost:8888/');
  });

  test('parses SGR codes into semantic tone spans without leaving control bytes', () => {
    const raw =
      '\u001b[32m\u001b[1mVITE\u001b[22m v8.2.1\u001b[39m \u001b[36mhttp://localhost:8888/\u001b[39m';
    const spans = parseAnsiSpans(raw);
    expect(spans.some((s) => s.text === 'VITE' && s.tone === 'success' && s.bold)).toBe(true);
    expect(spans.some((s) => s.text === 'http://localhost:8888/' && s.tone === 'info')).toBe(true);
    expect(spans.every((s) => !s.text.includes('\u001b'))).toBe(true);
    const viteSpan = spans.find((s) => s.text === 'VITE');
    expect(viteSpan).toBeDefined();
    if (viteSpan !== undefined) {
      expect(ansiSegmentClass(viteSpan)).toContain('text-success');
    }
  });

  test('strips OSC hyperlinks and resolves backspaces cleanly', () => {
    const osc = '\u001b]8;;https://example.com\u0007Docs\u001b]8;;\u0007';
    expect(stripAnsiAndControl(osc)).toBe('Docs');
    expect(stripAnsiAndControl('ab\bc')).toBe('ac');
  });
});
