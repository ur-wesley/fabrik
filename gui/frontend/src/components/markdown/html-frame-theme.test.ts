import { describe, expect, test } from 'bun:test';
import { HTML_FRAME_THEME_KEYS, buildHtmlFrameTheme, graphicColorOn } from './html-frame-theme';

const UNSAFE_VALUE = /[;{}<>]/u;

function relativeLuminance(hex: string): number {
  const value = hex.trim().replace('#', '');
  const channels = [0, 2, 4].map((offset) => {
    const channel = Number.parseInt(value.slice(offset, offset + 2), 16) / 255;
    return channel <= 0.03928 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4;
  });
  const [r = 0, g = 0, b = 0] = channels;
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrastRatio(a: string, b: string): number {
  const [hi = 0, lo = 0] = [relativeLuminance(a), relativeLuminance(b)].toSorted((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

describe('html-frame-theme', () => {
  test('exposes every key in both modes', () => {
    for (const dark of [false, true]) {
      const theme = buildHtmlFrameTheme(dark, () => '');
      expect(theme.variables['--background']).toBeTruthy();
      for (const key of HTML_FRAME_THEME_KEYS) {
        expect(key).toMatch(/^--[a-z0-9-]+$/u);
        expect(theme.variables[key]?.trim()).toBeTruthy();
      }
    }
  });

  test('no legacy names', () => {
    const variables = buildHtmlFrameTheme(true, () => '').variables;
    expect('--bg' in variables).toBe(false);
    expect('--fg' in variables).toBe(false);
    expect('--surface' in variables).toBe(false);
    expect('--danger' in variables).toBe(false);
    expect(Object.keys(variables)).toHaveLength(HTML_FRAME_THEME_KEYS.length);
  });

  test('values are injection-safe', () => {
    for (const dark of [false, true]) {
      const theme = buildHtmlFrameTheme(dark, () => 'red;}</style>');
      for (const value of Object.values(theme.variables)) {
        expect(value).not.toMatch(UNSAFE_VALUE);
      }
    }
  });

  test('appearance follows dark flag', () => {
    expect(buildHtmlFrameTheme(true, () => '').appearance).toBe('dark');
    expect(buildHtmlFrameTheme(false, () => '').appearance).toBe('light');
  });

  test('maps frame variables to host variables', () => {
    const variables = buildHtmlFrameTheme(false, (hostVar) => hostVar).variables;
    expect(variables['--background']).toBe('--theme-bg-app');
    expect(variables['--foreground']).toBe('--theme-text-primary');
    expect(variables['--muted']).toBe('--theme-bg-sunken');
    expect(variables['--muted-foreground']).toBe('--theme-text-secondary');
    expect(variables['--card']).toBe('--theme-surface');
    expect(variables['--popover']).toBe('--theme-surface');
    expect(variables['--secondary']).toBe('--theme-bg-sunken');
    expect(variables['--border']).toBe('--theme-border');
    expect(variables['--input']).toBe('--theme-border');
    expect(variables['--ring']).toBe('--theme-accent');
    expect(variables['--primary']).toBe('--theme-accent-solid');
    expect(variables['--primary-foreground']).toBe('--theme-on-accent');
    expect(variables['--accent']).toBe('--theme-accent');
    expect(variables['--accent-surface']).toBe('--theme-accent-subtle');
    expect(variables['--accent-surface-foreground']).toBe('--theme-accent-ink');
    expect(variables['--destructive']).toBe('--theme-danger');
    expect(variables['--destructive-surface']).toBe('--theme-danger-bg');
    expect(variables['--warning']).toBe('--theme-warning');
    expect(variables['--warning-surface']).toBe('--theme-warning-bg');
    expect(variables['--success']).toBe('--theme-success');
    expect(variables['--info']).toBe('--theme-info');
    expect(variables['--code-background']).toBe('--theme-bg-sunken');
    expect(variables['--chart-1']).toBe('--theme-accent');
  });

  test('falls back to the previous palette when the host is empty', () => {
    const dark = buildHtmlFrameTheme(true, () => '').variables;
    expect(dark['--background']).toBe('#18181b');
    expect(dark['--card']).toBe('#27272a');
    expect(dark['--foreground']).toBe('#f4f4f5');
    expect(dark['--border']).toBe('#3f3f46');

    const light = buildHtmlFrameTheme(false, () => '').variables;
    expect(light['--background']).toBe('#ffffff');
    expect(light['--foreground']).toBe('#18181b');
    expect(light['--border']).toBe('#e4e4e7');
  });

  test('keeps fixed chart, radius and font tokens', () => {
    const dark = buildHtmlFrameTheme(true, () => '').variables;
    expect(dark['--chart-2']).toBe('#2dd4bf');
    expect(dark['--chart-6']).toBe('#a3e635');
    expect(dark['--radius']).toBe('0.5rem');
    expect(dark['--font-sans']).toContain('IBM Plex Sans');
    expect(dark['--font-mono']).toContain('JetBrains Mono Variable');

    const light = buildHtmlFrameTheme(false, () => '').variables;
    expect(light['--chart-2']).toBe('#0d9488');
    expect(light['--chart-6']).toBe('#65a30d');
  });

  test('graphicColorOn lifts low-contrast accent', () => {
    const lifted = graphicColorOn('#222222', '#18181b');
    expect(lifted).toMatch(/^#[0-9a-f]{6}$/u);
    expect(contrastRatio(lifted, '#18181b')).toBeGreaterThanOrEqual(3);
  });

  test('graphicColorOn keeps an accent that already reads', () => {
    expect(graphicColorOn('#38bdf8', '#18181b')).toBe('#38bdf8');
    expect(graphicColorOn('#0284c7', '#ffffff')).toBe('#0284c7');
  });

  test('graphicColorOn darkens against a light canvas', () => {
    const lifted = graphicColorOn('#eeeeee', '#ffffff');
    expect(contrastRatio(lifted, '#ffffff')).toBeGreaterThanOrEqual(3);
    expect(relativeLuminance(lifted)).toBeLessThan(relativeLuminance('#eeeeee'));
  });

  test('graphicColorOn passes unparseable input through sanitized', () => {
    // guard-allow no-color-mix: unsupported CSS input for the sanitiser, not a class or style
    expect(graphicColorOn('color-mix(red, blue)', '#18181b')).toBe('color-mix(red, blue)');
    expect(graphicColorOn('red;}</style>', '#18181b')).toBe('red/style');
  });
});
