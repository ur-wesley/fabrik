import { describe, expect, test } from 'bun:test';
import { buildIconLookupKey, extractActionTarget, resolveQuickReachIcon } from './icons';
import type { QuickReachStackAction } from '../../types/quick-reach';

describe('resolveQuickReachIcon per-app & per-type matching', () => {
  test('maps specific .exe binaries, commands, scripts, and fallback binaries accurately', () => {
    expect(
      resolveQuickReachIcon({
        kind: 'binary',
        target: 'C:\\Users\\dev\\AppData\\Local\\Programs\\Microsoft VS Code\\Code.exe',
      }),
    ).toBe('i-catppuccin-vscode');
    expect(
      resolveQuickReachIcon({
        kind: 'binary',
        target: 'C:\\Program Files\\Git\\cmd\\git.exe',
      }),
    ).toBe('i-catppuccin-git');
    expect(
      resolveQuickReachIcon({
        kind: 'binary',
        target: 'C:\\Tools\\CustomApp\\MyTool.exe',
      }),
    ).toBe('i-catppuccin-exe');
    expect(
      resolveQuickReachIcon({
        kind: 'command',
        target: 'bun run dev',
      }),
    ).toBe('i-catppuccin-bun');
    expect(
      resolveQuickReachIcon({
        kind: 'command',
        target: 'docker compose up -d',
      }),
    ).toBe('i-catppuccin-docker');
    expect(
      resolveQuickReachIcon({
        kind: 'command',
        target: 'pwsh -File build.ps1',
      }),
    ).toBe('i-catppuccin-powershell');
  });

  test('maps well-known URL hosts and respects custom icon override', () => {
    expect(
      resolveQuickReachIcon({
        kind: 'url',
        target: 'https://github.com/ur-wesley/fabrik',
      }),
    ).toBe('i-catppuccin-folder-github');
    expect(
      resolveQuickReachIcon({
        kind: 'url',
        target: 'http://localhost:3000/dashboard',
      }),
    ).toBe('i-catppuccin-http');
    expect(
      resolveQuickReachIcon({
        kind: 'binary',
        target: 'C:\\Tools\\MyApp.exe',
        customIcon: 'i-mdi-star-outline',
      }),
    ).toBe('i-mdi-star-outline');
  });

  test('extractActionTarget reads target and working_directory from stack action JSON', () => {
    const action: QuickReachStackAction = {
      id: 'act-1',
      stack_id: 'stk-1',
      name: 'Run Tool',
      action_type: 'binary',
      config_json: JSON.stringify({
        binary_path: 'C:\\Apps\\Tool.exe',
        working_directory: 'C:\\Apps',
      }),
      dependencies_json: '[]',
      timeout_seconds: 0,
      detached: true,
      track_process: false,
      auto_launch: true,
      os_overrides_json: '{}',
      sort_order: 0,
      created_at: '',
      updated_at: '',
    };
    expect(extractActionTarget(action)).toEqual({
      target: 'C:\\Apps\\Tool.exe',
      workingDir: 'C:\\Apps',
    });
    expect(buildIconLookupKey('Binary', ' C:\\Apps\\Tool.exe ', ' C:\\Apps ')).toBe(
      'binary|C:\\Apps\\Tool.exe|C:\\Apps',
    );
  });
});
