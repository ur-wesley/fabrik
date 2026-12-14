import type { HotkeyActionId } from '../../lib/hotkey-format';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import type { WorkbenchTab } from '../../stores/workbench-prefs';
import type { ActionEntry, BuildPaletteActionsInput } from './palette-actions';

const WORKBENCH_ICONS: Readonly<Record<WorkbenchTab, string>> = {
  diff: 'i-mdi-file-compare',
  terminal: 'i-mdi-console',
  files: 'i-mdi-file-tree-outline',
  checks: 'i-mdi-check-circle-outline',
};

function hotkeyKbd(id: HotkeyActionId): string | undefined {
  const formatted = useHotkeyPrefs().format(id, { emptyAsBlank: true });
  return formatted !== '' ? formatted : undefined;
}

export function appendWorkspaceActions(out: ActionEntry[], input: BuildPaletteActionsInput): void {
  if (input.onOpenProjectPicker !== undefined) {
    out.push({
      id: 'open-project-picker',
      label: 'Project: Open Folder…',
      keywords: ['project', 'open', 'folder', 'switch', 'repo', 'workspace', 'browse', 'directory'],
      icon: 'i-mdi-folder-open-outline',
      shortcut: hotkeyKbd('workspace.projectPicker'),
      group: 'action',
      run: () => {
        input.commitPick('action:open-project-picker');
        input.onOpenProjectPicker?.();
      },
    });
  }
  if (input.onNewProject !== undefined) {
    out.push({
      id: 'create-project',
      label: 'Project: New Project…',
      keywords: ['project', 'new', 'create', 'folder', 'workspace', 'init', 'git'],
      icon: 'i-mdi-folder-plus-outline',
      group: 'action',
      run: () => {
        input.commitPick('action:create-project');
        input.onNewProject?.();
      },
    });
  }
  if (input.onReviewDiff !== undefined) {
    out.push({
      id: 'review-working-tree-diff',
      label: 'Review Working Tree Diff',
      keywords: ['diff', 'git', 'review', 'changes', 'patch', 'stage'],
      icon: 'i-mdi-file-compare',
      group: 'action',
      run: () => {
        input.onReviewDiff?.();
        input.commitPick('action:review-working-tree-diff');
      },
    });
  }
  if (input.onToggleTerminal !== undefined) {
    out.push({
      id: 'toggle-terminal-dock',
      label: 'Toggle Terminal Dock',
      keywords: ['terminal', 'console', 'shell', 'ghostty', 'dock'],
      icon: 'i-mdi-console',
      shortcut: hotkeyKbd('workspace.toggleTerminal'),
      group: 'action',
      run: () => {
        input.onToggleTerminal?.();
        input.commitPick('action:toggle-terminal-dock');
      },
    });
  }
  if (input.onNewTerminalTab !== undefined) {
    out.push({
      id: 'new-terminal-tab',
      label: 'New Terminal Tab',
      keywords: ['terminal', 'new', 'tab', 'shell', 'console'],
      icon: 'i-mdi-tab-plus',
      shortcut: hotkeyKbd('workspace.newTerminalTab'),
      group: 'action',
      run: () => {
        input.onNewTerminalTab?.();
        input.commitPick('action:new-terminal-tab');
      },
    });
  }
  if (input.onSplitTerminal !== undefined) {
    out.push({
      id: 'split-terminal-right',
      label: 'Split Terminal Right',
      keywords: ['terminal', 'split', 'pane', 'console'],
      icon: 'i-mdi-view-split-vertical',
      group: 'action',
      run: () => {
        input.onSplitTerminal?.();
        input.commitPick('action:split-terminal-right');
      },
    });
  }
  if (input.onSplitTerminalDown !== undefined) {
    out.push({
      id: 'split-terminal-down',
      label: 'Split Terminal Down',
      keywords: ['terminal', 'split', 'pane', 'console', 'vertical'],
      icon: 'i-mdi-view-split-horizontal',
      group: 'action',
      run: () => {
        input.onSplitTerminalDown?.();
        input.commitPick('action:split-terminal-down');
      },
    });
  }
  if (input.onCloseTerminalPane !== undefined) {
    out.push({
      id: 'close-terminal-pane',
      label: 'Close Terminal Pane',
      keywords: ['terminal', 'close', 'split', 'pane', 'console'],
      icon: 'i-mdi-close-box-outline',
      group: 'action',
      run: () => {
        input.onCloseTerminalPane?.();
        input.commitPick('action:close-terminal-pane');
      },
    });
  }
  if (input.onMaximizeTerminal !== undefined) {
    out.push({
      id: 'maximize-terminal-dock',
      label: 'Maximize / Restore Terminal Dock',
      keywords: ['terminal', 'maximize', 'restore', 'fullscreen'],
      icon: 'i-mdi-arrow-expand-vertical',
      group: 'action',
      run: () => {
        input.onMaximizeTerminal?.();
        input.commitPick('action:maximize-terminal-dock');
      },
    });
  }
  if (input.onToggleRightSidebar !== undefined) {
    out.push({
      id: 'toggle-right-workbench-sidebar',
      label: 'Toggle Right Workbench Sidebar',
      keywords: ['right', 'sidebar', 'workbench', 'panel', 'minimize', 'diff'],
      icon: 'i-mdi-dock-right',
      shortcut: hotkeyKbd('workspace.toggleWorkbench'),
      group: 'action',
      run: () => {
        input.onToggleRightSidebar?.();
        input.commitPick('action:toggle-right-workbench-sidebar');
      },
    });
  }
  if (input.onOpenRightTab !== undefined) {
    for (const tab of input.rightWorkbenchTabs ?? []) {
      const cap = (tab[0]?.toUpperCase() ?? '') + tab.slice(1);
      out.push({
        id: `open-right-${tab}`,
        label: `Right Workbench: ${cap}`,
        keywords: ['right', 'sidebar', tab],
        icon: WORKBENCH_ICONS[tab],
        group: 'action',
        run: () => {
          input.onOpenRightTab?.(tab);
          input.commitPick(`action:open-right-${tab}`);
        },
      });
    }
  }
  if (input.onOpenOverviewSubroute !== undefined) {
    out.push({
      id: 'overview-open-wiki',
      label: 'Overview: Open Wiki',
      keywords: ['overview', 'wiki', 'docs', 'documentation', 'architecture'],
      icon: 'i-mdi-book-open-variant',
      group: input.activeScreen === 'overview' ? 'context' : 'action',
      run: () => {
        input.onOpenOverviewSubroute?.('wiki');
        input.commitPick('action:overview-open-wiki');
      },
    });
    out.push({
      id: 'overview-open-code',
      label: 'Overview: Open Code & Files',
      keywords: ['overview', 'code', 'files', 'readme'],
      icon: 'i-mdi-code-tags',
      group: input.activeScreen === 'overview' ? 'context' : 'action',
      run: () => {
        input.onOpenOverviewSubroute?.('code');
        input.commitPick('action:overview-open-code');
      },
    });
  }
  if (input.onOpenOverviewSubroute !== undefined) {
    out.push({
      id: 'overview-open-git',
      label: 'Overview: Open Git',
      keywords: ['git', 'commit', 'branch', 'changes', 'stage', 'push'],
      icon: 'i-mdi-source-branch',
      group: input.activeScreen === 'overview' ? 'context' : 'action',
      run: () => {
        input.onOpenOverviewSubroute?.('git');
        input.commitPick('action:overview-open-git');
      },
    });
  }
  if (input.onRevealRepoInExplorer !== undefined) {
    out.push({
      id: 'repo-open-explorer',
      label: 'Repo: Reveal in Explorer',
      keywords: ['repo', 'explorer', 'finder', 'folder', 'files', 'reveal'],
      icon: 'i-mdi-folder-open-outline',
      group: 'action',
      run: () => {
        input.onRevealRepoInExplorer?.();
        input.commitPick('action:repo-open-explorer');
      },
    });
  }
  if (input.onOpenRepoInEditor !== undefined) {
    out.push({
      id: 'repo-open-editor',
      label: 'Repo: Open in Code Editor',
      keywords: ['repo', 'editor', 'vscode', 'cursor', 'zed', 'code'],
      icon: 'i-mdi-open-in-new',
      group: 'action',
      run: () => {
        input.onOpenRepoInEditor?.();
        input.commitPick('action:repo-open-editor');
      },
    });
  }
  out.push({
    id: 'check-updates',
    label: 'Check for updates',
    keywords: ['update', 'upgrade', 'version', 'release', 'cli', 'provider', 'app'],
    icon: 'i-mdi-update',
    group: 'action',
    run: () => {
      input.onCheckUpdates?.();
      input.commitPick('action:check-updates');
    },
  });
}
