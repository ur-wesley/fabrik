import { describe, expect, test } from 'bun:test';
import bxlCollection from '@iconify-json/bxl/icons.json';
import mdiCollection from '@iconify-json/mdi/icons.json';
import simpleIconsCollection from '@iconify-json/simple-icons/icons.json';
import {
  CANVAS_ACP_PROVIDERS,
  acpProviderIcon,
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
    for (const provider of CANVAS_ACP_PROVIDERS) {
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

  test('maps known harness ids to brand icon classes', () => {
    expect(acpProviderIcon('opencode')).toBe('i-simple-icons-opencode');
    expect(acpProviderIcon('cursor')).toBe('i-simple-icons-cursor');
    expect(acpProviderIcon('claude')).toBe('i-simple-icons-claude');
    expect(acpProviderIcon('antigravity')).toBe('i-bxl-google-antigravity');
    expect(acpProviderIcon('acp')).toBe('i-mdi-lan-connect');
  });

  test('normalizeCanvasACPProvider falls back to opencode', () => {
    expect(normalizeCanvasACPProvider('')).toBe('opencode');
    expect(isCanvasACPProvider('claude')).toBe(true);
  });
});
