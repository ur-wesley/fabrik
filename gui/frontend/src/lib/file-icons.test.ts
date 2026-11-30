import { describe, expect, test } from 'bun:test';
import catppuccinCollection from '@iconify-json/catppuccin/icons.json';
import {
  COMPOUND_EXT_ICONS,
  EXACT_FILE_ICONS,
  EXT_ICONS,
  FILE_DEFAULT_ICON,
  FOLDER_CLOSED_ICONS,
  FOLDER_DEFAULT_ICON,
  FOLDER_DEFAULT_OPEN_ICON,
  FOLDER_OPEN_ICONS,
  ROOT_FOLDER_OPEN_ICON,
  resolveFileIconClass,
} from './file-icons';

function assertCatppuccinClassExists(cls: string): void {
  const icons: Record<string, unknown> = catppuccinCollection.icons;
  const aliases: Record<string, unknown> =
    'aliases' in catppuccinCollection && typeof catppuccinCollection.aliases === 'object'
      ? (catppuccinCollection.aliases as Record<string, unknown>)
      : {};
  expect(cls.startsWith('i-catppuccin-')).toBe(true);
  const name = cls.slice('i-catppuccin-'.length);
  expect(Object.hasOwn(icons, name) || Object.hasOwn(aliases, name)).toBe(true);
}

describe('file-icons Catppuccin registry', () => {
  test('every registered folder and file icon exists in @iconify-json/catppuccin', () => {
    assertCatppuccinClassExists(FOLDER_DEFAULT_ICON);
    assertCatppuccinClassExists(FOLDER_DEFAULT_OPEN_ICON);
    assertCatppuccinClassExists(ROOT_FOLDER_OPEN_ICON);
    assertCatppuccinClassExists(FILE_DEFAULT_ICON);

    for (const cls of Object.values(FOLDER_CLOSED_ICONS)) {
      assertCatppuccinClassExists(cls);
    }
    for (const cls of Object.values(FOLDER_OPEN_ICONS)) {
      assertCatppuccinClassExists(cls);
    }
    for (const cls of Object.values(EXACT_FILE_ICONS)) {
      assertCatppuccinClassExists(cls);
    }
    for (const [, cls] of COMPOUND_EXT_ICONS) {
      assertCatppuccinClassExists(cls);
    }
    for (const cls of Object.values(EXT_ICONS)) {
      assertCatppuccinClassExists(cls);
    }
  });

  test('resolves folder, exact manifest, compound test/dts, extension, and fallback icons', () => {
    expect(resolveFileIconClass('gui/src', { isDir: true })).toBe('i-catppuccin-folder-src');
    expect(resolveFileIconClass('docs', { isDir: true, isOpen: true })).toBe(
      'i-catppuccin-folder-docs-open',
    );
    expect(resolveFileIconClass('unknown-folder', { isDir: true })).toBe('i-catppuccin-folder');

    expect(resolveFileIconClass('go.mod')).toBe('i-catppuccin-go-mod');
    expect(resolveFileIconClass('README.md')).toBe('i-catppuccin-readme');
    expect(resolveFileIconClass('package.json')).toBe('i-catppuccin-package-json');
    expect(resolveFileIconClass('src/features/overview/overview-view.test.tsx')).toBe(
      'i-catppuccin-typescript-test',
    );
    expect(resolveFileIconClass('bindings/models.d.ts')).toBe('i-catppuccin-typescript-def');
    expect(resolveFileIconClass('overview-hero.tsx')).toBe('i-catppuccin-typescript-react');
    expect(resolveFileIconClass('overview.go')).toBe('i-catppuccin-go');
    expect(resolveFileIconClass('unknown.xyz')).toBe('i-catppuccin-file');
  });
});
