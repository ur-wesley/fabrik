import type { RepoTaskItem } from '../../types/workspace';

export interface TerminalCheckCommand {
  readonly id: string;
  readonly label: string;
  readonly title: string;
  readonly command: string;
  readonly icon: string;
}

export const CHECK_MARKER_FILES: readonly string[] = [
  'go.mod',
  'cli/go.mod',
  'gui/go.mod',
  'package.json',
  'gui/frontend/package.json',
  'bun.lock',
  'bun.lockb',
  'Cargo.toml',
  'pyproject.toml',
  'pytest.ini',
  'requirements.txt',
];

function iconForCommand(cmd: string): string {
  const lower = cmd.toLowerCase();
  if (lower.includes('go test')) return 'i-mdi-language-go';
  if (lower.includes('cargo')) return 'i-mdi-language-rust';
  if (lower.includes('pytest') || lower.includes('python')) return 'i-mdi-language-python';
  if (lower.includes('guard')) return 'i-mdi-shield-check-outline';
  if (lower.includes('lint') || lower.includes('fmt')) return 'i-mdi-check-decagram-outline';
  return 'i-mdi-test-tube';
}

function pushUnique(
  out: TerminalCheckCommand[],
  seenCommands: Set<string>,
  entry: TerminalCheckCommand,
): void {
  const key = entry.command.trim();
  if (key === '' || seenCommands.has(key)) {
    return;
  }
  seenCommands.add(key);
  out.push(entry);
}

/**
 * Derive repo-appropriate terminal check commands from detected marker files
 * and discovered repo tasks, without hardcoding Fabrik-only paths.
 */
export function buildRepoTerminalChecks(
  existingFiles: readonly string[],
  discoveredTasks: readonly RepoTaskItem[] = [],
): readonly TerminalCheckCommand[] {
  const present = new Set(existingFiles.map((f) => f.replaceAll('\\', '/')));
  const seenCommands = new Set<string>();
  const out: TerminalCheckCommand[] = [];

  pushUnique(out, seenCommands, {
    id: 'git-status',
    label: 'Git Status',
    title: 'git status',
    command: 'git status -sb',
    icon: 'i-mdi-source-branch',
  });

  if (present.has('cli/go.mod')) {
    pushUnique(out, seenCommands, {
      id: 'go-cli-test',
      label: 'Go Tests (cli)',
      title: 'Go Tests',
      command: 'cd cli && go test ./...',
      icon: 'i-mdi-language-go',
    });
  } else if (present.has('go.mod')) {
    pushUnique(out, seenCommands, {
      id: 'go-test',
      label: 'Go Tests',
      title: 'Go Tests',
      command: 'go test ./...',
      icon: 'i-mdi-language-go',
    });
  }

  const hasBun = present.has('bun.lock') || present.has('bun.lockb');
  if (present.has('gui/frontend/package.json')) {
    pushUnique(out, seenCommands, {
      id: 'frontend-test',
      label: 'Frontend Tests',
      title: 'Frontend Tests',
      command: 'cd gui/frontend && bun test',
      icon: 'i-mdi-test-tube',
    });
  } else if (present.has('package.json')) {
    const cmd = hasBun ? 'bun test' : 'npm test';
    pushUnique(out, seenCommands, {
      id: 'pkg-test',
      label: 'Package Tests',
      title: 'Package Tests',
      command: cmd,
      icon: 'i-mdi-test-tube',
    });
  }

  if (present.has('Cargo.toml')) {
    pushUnique(out, seenCommands, {
      id: 'cargo-test',
      label: 'Cargo Tests',
      title: 'Cargo Tests',
      command: 'cargo test',
      icon: 'i-mdi-language-rust',
    });
  }

  if (
    present.has('pyproject.toml') ||
    present.has('pytest.ini') ||
    present.has('requirements.txt')
  ) {
    pushUnique(out, seenCommands, {
      id: 'pytest',
      label: 'Pytest',
      title: 'Pytest',
      command: 'pytest',
      icon: 'i-mdi-language-python',
    });
  }

  const checkCategories = new Set(['test', 'lint', 'check', 'verify', 'build']);
  for (const task of discoveredTasks) {
    if (out.length >= 6) break;
    if (!task.runner_available) continue;
    const cat = task.category.toLowerCase();
    if (!checkCategories.has(cat) && !/test|lint|check|guard/i.test(task.name)) {
      continue;
    }
    const dir = task.working_dir.trim().replace(/^[./\\]+/u, '');
    const fullCmd = dir !== '' && dir !== '.' ? `cd ${dir} && ${task.command}` : task.command;
    pushUnique(out, seenCommands, {
      id: `task-${task.id}`,
      label: task.name,
      title: task.name,
      command: fullCmd,
      icon: iconForCommand(fullCmd),
    });
  }

  return out;
}
