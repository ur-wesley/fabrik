import { describe, expect, test } from 'bun:test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const css = readFileSync(join(import.meta.dir, 'index.css'), 'utf8');

function extractBlock(header: string, fromIndex = 0): string {
  const start = css.indexOf(header, fromIndex);
  if (start === -1) {
    throw new Error(`Missing CSS block: ${header}`);
  }
  const open = css.indexOf('{', start);
  let depth = 0;
  for (let i = open; i < css.length; i += 1) {
    if (css[i] === '{') {
      depth += 1;
    } else if (css[i] === '}') {
      depth -= 1;
      if (depth === 0) {
        return css.slice(start, i + 1);
      }
    }
  }
  throw new Error(`Unclosed CSS block: ${header}`);
}

describe('Cupertino frosted-glass CSS recipes', () => {
  test('Light and Dark theme blocks define canonical --glass-* tokens', () => {
    const rootBlock = extractBlock(':root {');
    const osDarkStart = css.indexOf('@media (prefers-color-scheme: dark)');
    const osDarkBlock = extractBlock(":root:not([data-theme='light']) {", osDarkStart);
    const explicitDarkBlock = extractBlock(":root[data-theme='dark'] {");

    for (const block of [rootBlock, osDarkBlock, explicitDarkBlock]) {
      for (const token of [
        '--glass-bg:',
        '--glass-sheen:',
        '--glass-border:',
        '--glass-rim:',
        '--glass-shadow:',
        '--glass-dialog-shadow:',
        '--glass-blur:',
      ]) {
        expect(block).toContain(token);
      }
    }
  });

  test('surface-floating, surface-dialog, composer-surface, and sonner toasts all consume --glass-* tokens', () => {
    const floating = extractBlock('@utility surface-floating');
    const dialog = extractBlock('@utility surface-dialog');
    const composer = extractBlock('.composer-surface {');
    const toastBlock = extractBlock(
      ":root [data-sonner-toaster] [data-sonner-toast][data-styled='true']",
    );

    for (const block of [floating, dialog, composer, toastBlock]) {
      expect(block).toContain('var(--glass-bg)');
      expect(block).toContain('var(--glass-sheen)');
      expect(block).toContain('var(--glass-border)');
      expect(block).toContain('var(--glass-rim)');
      expect(block).toContain('var(--glass-blur)');
    }
  });

  test('@supports not fallback resets --glass-* tokens and covers floating, dialog, and toast surfaces', () => {
    const fallback = extractBlock(
      '@supports not ((-webkit-backdrop-filter: blur(1px)) or (backdrop-filter: blur(1px)))',
    );
    expect(fallback).toContain('--glass-bg: var(--fabrik-pop-bg);');
    expect(fallback).toContain('--glass-sheen: none;');
    expect(fallback).toContain('--glass-blur: none;');
    expect(fallback).toContain('.surface-floating');
    expect(fallback).toContain('.surface-dialog');
    expect(fallback).toContain(
      ":root [data-sonner-toaster] [data-sonner-toast][data-styled='true']",
    );
  });
});

describe('Appearance & rendering CSS contract', () => {
  test('dither tokens exist in Light and both Dark theme blocks', () => {
    const rootBlock = extractBlock(':root {');
    const osDarkStart = css.indexOf('@media (prefers-color-scheme: dark)');
    const osDarkBlock = extractBlock(":root:not([data-theme='light']) {", osDarkStart);
    const explicitDarkBlock = extractBlock(":root[data-theme='dark'] {");

    for (const block of [rootBlock, osDarkBlock, explicitDarkBlock]) {
      expect(block).toContain('--dither-blend:');
      expect(block).toContain('--dither-max-opacity:');
    }
  });

  test('whole-UI dither overlay defines bayer, grain and halftone tiles plus a print hide rule', () => {
    expect(css).toContain("html[data-dither]:not([data-dither='off'])::after");
    expect(css).toContain("html[data-dither='bayer']::after");
    expect(css).toContain("html[data-dither='grain']::after");
    expect(css).toContain("html[data-dither='halftone']::after");
    expect(css).toContain('pointer-events: none');
    expect(css).toMatch(/@media print\s*\{[\s\S]*html\[data-dither\]::after[\s\S]*display: none;/);
  });

  test('accent presets and swatch helpers exist', () => {
    for (const accent of ['indigo', 'emerald', 'amber', 'rose', 'graphite']) {
      expect(css).toContain(`:root[data-accent='${accent}']`);
    }
    for (const swatch of ['cobalt', 'indigo', 'emerald', 'amber', 'rose', 'graphite']) {
      expect(css).toContain(`.accent-swatch-${swatch}`);
    }
  });

  test('appearance flag selectors exist', () => {
    expect(css).toContain(":root[data-reduce-transparency='true']");
    expect(css).toContain(":root[data-reduce-motion='reduce']");
    expect(css).toContain(":root[data-ligatures='off']");
    expect(css).toContain(":root[data-density='compact']");
    expect(css).toContain(":root[data-density='comfortable']");
  });

  test('dead legacy surface classes are removed from index.css', () => {
    expect(css).not.toMatch(/\.chrome-toolbar\b/);
    expect(css).not.toMatch(/\.chrome-card\b/);
    expect(css).not.toMatch(/\.glass-sheet\b/);
    expect(css).not.toMatch(/\.glass-dialog\b/);
  });
});
