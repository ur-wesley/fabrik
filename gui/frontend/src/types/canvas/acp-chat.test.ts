import { describe, expect, test } from 'bun:test';
import bxlCollection from '@iconify-json/bxl/icons.json';
import mdiCollection from '@iconify-json/mdi/icons.json';
import simpleIconsCollection from '@iconify-json/simple-icons/icons.json';
import {
  CANVAS_ACP_PROVIDERS,
  KNOWN_CANVAS_ACP_PROVIDERS,
  acpProviderIcon,
  acpProviderIconColor,
  acpProviderLabel,
  isCanvasACPProvider,
  normalizeCanvasACPProvider,
} from './acp-chat';

function assertIconifyClassExists(
  cls: string,
  icons: Record<string, unknown>,
  aliases: Record<string, unknown>,
): void {
  const match = /^i-(simple-icons|bxl|mdi)-(.+)$/.exec(cls);
  expect(match).not.toBeNull();
  const name = match?.[2] ?? '';
  expect(Object.hasOwn(icons, name) || Object.hasOwn(aliases, name)).toBe(true);
}

describe('acpProviderIcon', () => {
  const simpleIcons: Record<string, unknown> = simpleIconsCollection.icons;
  const simpleAliases: Record<string, unknown> =
    'aliases' in simpleIconsCollection && typeof simpleIconsCollection.aliases === 'object'
      ? (simpleIconsCollection.aliases as Record<string, unknown>)
      : {};
  const bxlIcons: Record<string, unknown> = bxlCollection.icons;
  const bxlAliases: Record<string, unknown> =
    'aliases' in bxlCollection && typeof bxlCollection.aliases === 'object'
      ? (bxlCollection.aliases as Record<string, unknown>)
      : {};
  const mdiIcons: Record<string, unknown> = mdiCollection.icons;
  const mdiAliases: Record<string, unknown> =
    'aliases' in mdiCollection && typeof mdiCollection.aliases === 'object'
      ? (mdiCollection.aliases as Record<string, unknown>)
      : {};

  test('every harness icon exists in installed Iconify collections', () => {
    for (const provider of KNOWN_CANVAS_ACP_PROVIDERS) {
      const cls = acpProviderIcon(provider);
      if (cls.startsWith('i-simple-icons-')) {
        assertIconifyClassExists(cls, simpleIcons, simpleAliases);
        continue;
      }
      if (cls.startsWith('i-bxl-')) {
        assertIconifyClassExists(cls, bxlIcons, bxlAliases);
        continue;
      }
      if (cls.startsWith('i-mdi-')) {
        assertIconifyClassExists(cls, mdiIcons, mdiAliases);
        continue;
      }
      throw new Error(`unexpected provider icon class ${cls}`);
    }
  });

  test('lists every core t3code provider in CANVAS_ACP_PROVIDERS', () => {
    expect(CANVAS_ACP_PROVIDERS).toEqual([
      'opencode',
      'claude',
      'codex',
      'cursor',
      'antigravity',
      'grok',
      'acp',
      'kiro',
      'pi',
      'fx',
      'muse',
    ]);
  });

  test('maps known harness ids to brand icon classes', () => {
    expect(acpProviderIcon('opencode')).toBe('i-simple-icons-opencode');
    expect(acpProviderIcon('cursor')).toBe('i-simple-icons-cursor');
    expect(acpProviderIcon('claude')).toBe('i-simple-icons-claude');
    expect(acpProviderIcon('codex')).toBe('i-simple-icons-openai');
    expect(acpProviderIcon('antigravity')).toBe('i-bxl-google-antigravity');
    expect(acpProviderIcon('grok')).toBe('i-mdi-robot-outline');
    expect(acpProviderIcon('acp')).toBe('i-mdi-lan-connect');
    expect(acpProviderIcon('kiro')).toBe('i-mdi-sparkles');
    expect(acpProviderIcon('pi')).toBe('i-mdi-console');
    expect(acpProviderIcon('fx')).toBe('i-mdi-flash-outline');
    expect(acpProviderIcon('muse')).toBe('i-mdi-auto-fix');
  });

  test('uses a generic robot glyph for dynamic providers', () => {
    expect(acpProviderIcon('zed-agent')).toBe('i-mdi-robot-outline');
  });
});

describe('acpProviderLabel', () => {
  test('labels known providers', () => {
    expect(acpProviderLabel('opencode')).toBe('OpenCode');
    expect(acpProviderLabel('claude')).toBe('Claude Code');
    expect(acpProviderLabel('codex')).toBe('Codex');
    expect(acpProviderLabel('cursor')).toBe('Cursor');
    expect(acpProviderLabel('antigravity')).toBe('Antigravity');
    expect(acpProviderLabel('grok')).toBe('Grok');
    expect(acpProviderLabel('acp')).toBe('ACP (Generic)');
    expect(acpProviderLabel('kiro')).toBe('Kiro');
    expect(acpProviderLabel('pi')).toBe('Pi');
    expect(acpProviderLabel('fx')).toBe('fx');
    expect(acpProviderLabel('muse')).toBe('Muse Code');
  });

  test('title-cases dynamic provider slugs', () => {
    expect(acpProviderLabel('zed-agent')).toBe('Zed Agent');
    expect(acpProviderLabel('my.custom.provider')).toBe('My Custom Provider');
    expect(acpProviderLabel('claudeAgent')).toBe('Claude Code');
  });
});

describe('acpProviderIconColor', () => {
  test('maps brand colors and keeps dynamic providers neutral', () => {
    expect(acpProviderIconColor('opencode')).toBe('text-emerald-500');
    expect(acpProviderIconColor('claude')).toBe('text-orange-500');
    expect(acpProviderIconColor('codex')).toBe('text-fg');
    expect(acpProviderIconColor('grok')).toBe('text-fg');
    expect(acpProviderIconColor('pi')).toBe('text-purple-500');
    expect(acpProviderIconColor('kiro')).toBe('text-amber-500');
    expect(acpProviderIconColor('fx')).toBe('text-sky-500');
    expect(acpProviderIconColor('muse')).toBe('text-pink-500');
    expect(acpProviderIconColor('zed-agent')).toBe('text-fg');
  });
});

describe('normalizeCanvasACPProvider', () => {
  test('falls back to opencode for blank input', () => {
    expect(normalizeCanvasACPProvider('')).toBe('opencode');
    expect(normalizeCanvasACPProvider(null)).toBe('opencode');
    expect(normalizeCanvasACPProvider('   ')).toBe('opencode');
  });

  test('normalizes Claude aliases to claude', () => {
    expect(normalizeCanvasACPProvider('claudeAgent')).toBe('claude');
    expect(normalizeCanvasACPProvider('claude-agent')).toBe('claude');
    expect(normalizeCanvasACPProvider('claude_agent')).toBe('claude');
    expect(normalizeCanvasACPProvider('Claude Code')).toBe('claude');
  });

  test('passes through dynamic provider slugs instead of forcing opencode', () => {
    expect(normalizeCanvasACPProvider('codex')).toBe('codex');
    expect(normalizeCanvasACPProvider('  Zed-Agent  ')).toBe('zed-agent');
    expect(normalizeCanvasACPProvider('my.custom_harness')).toBe('my.custom_harness');
  });
});

describe('isCanvasACPProvider', () => {
  test('accepts known providers, aliases and dynamic slugs', () => {
    expect(isCanvasACPProvider('claude')).toBe(true);
    expect(isCanvasACPProvider('codex')).toBe(true);
    expect(isCanvasACPProvider('claudeAgent')).toBe(true);
    expect(isCanvasACPProvider('zed-agent')).toBe(true);
  });

  test('rejects blank values and non-slug strings', () => {
    expect(isCanvasACPProvider('')).toBe(false);
    expect(isCanvasACPProvider('   ')).toBe(false);
    expect(isCanvasACPProvider('claude:claude-sonnet')).toBe(false);
    expect(isCanvasACPProvider('has spaces')).toBe(false);
  });
});
