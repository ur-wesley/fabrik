import { describe, expect, it } from 'bun:test';
import type { RepoTaskItem } from '../../types/workspace';
import { buildRepoTerminalChecks } from './workbench-checks-model';

describe('buildRepoTerminalChecks', () => {
  it('adapts commands for a standard root Go + Python repo without Fabrik paths', () => {
    const checks = buildRepoTerminalChecks(['go.mod', 'pyproject.toml']);
    expect(checks.map((c) => c.command)).toEqual(['git status -sb', 'go test ./...', 'pytest']);
  });

  it('detects Fabrik cli/ + gui/frontend layout plus discovered repo tasks cleanly', () => {
    const tasks: readonly RepoTaskItem[] = [
      {
        id: 't1',
        name: 'guard',
        runner: 'bun',
        runner_bin: 'bun',
        runner_available: true,
        command: 'bun run guard',
        raw_command: 'bun run guard',
        description: 'Design guard',
        source_file: 'gui/frontend/package.json',
        working_dir: 'gui/frontend',
        category: 'check',
      },
    ];
    const checks = buildRepoTerminalChecks(['cli/go.mod', 'gui/frontend/package.json'], tasks);
    expect(checks.map((c) => c.command)).toEqual([
      'git status -sb',
      'cd cli && go test ./...',
      'cd gui/frontend && bun test',
      'cd gui/frontend && bun run guard',
    ]);
  });

  it('uses cargo test for Rust and npm test for Node when bun.lock is absent', () => {
    const checks = buildRepoTerminalChecks(['Cargo.toml', 'package.json']);
    expect(checks.map((c) => c.command)).toEqual(['git status -sb', 'npm test', 'cargo test']);
  });
});
