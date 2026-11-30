import { toast } from 'solid-sonner';
import { getEditorPrefsStore } from '../../stores/editor-prefs';
import type { QuickReachItem } from '../../types/quick-reach';
import { api } from '../api';
import { repoPathKey } from '../repo';

export interface QuickReachLaunchCallbacks {
  readonly repoPath: string | null;
  readonly onOpenInTerminal?: (opts: {
    readonly title: string;
    readonly command?: string;
    readonly cwd: string;
  }) => void;
  readonly onOpenInViewer?: (fileRef: string) => void;
  readonly onUsed?: (itemId: string) => void;
}

function isInsideRepo(absTarget: string, repoPath: string | null): string | null {
  if (repoPath === null || repoPath.trim() === '') {
    return null;
  }
  const cleanRepo = repoPathKey(repoPath).replaceAll('\\', '/').replace(/\/+$/u, '');
  const normTarget = absTarget.trim().replaceAll('\\', '/');
  if (normTarget.toLowerCase().startsWith(`${cleanRepo.toLowerCase()}/`)) {
    return normTarget.slice(cleanRepo.length + 1);
  }
  return null;
}

function resolveTerminalCwd(item: QuickReachItem, repoPath: string | null): string {
  if (item.kind === 'dir') {
    return item.target;
  }
  if (item.working_dir.trim() !== '') {
    return item.working_dir.trim();
  }
  return repoPath ?? '';
}

function resolveTerminalCommand(item: QuickReachItem): string | undefined {
  if (item.kind === 'dir') {
    return undefined;
  }
  if (item.args.trim() !== '') {
    return `${item.target} ${item.args.trim()}`;
  }
  return item.target;
}

/**
 * Modular, reusable launch dispatcher shared by Quick Reach rows, collapsed rail icons,
 * Command Palette items, and Workspace Stacks.
 */
export async function launchQuickReachTarget(
  item: QuickReachItem,
  callbacks: QuickReachLaunchCallbacks,
  actionOverride?: 'default' | 'open' | 'editor' | 'reveal' | 'terminal' | 'viewer',
): Promise<boolean> {
  const mode = actionOverride ?? (item.open_with || 'default');

  if (mode === 'terminal') {
    callbacks.onOpenInTerminal?.({
      title: item.label,
      command: resolveTerminalCommand(item),
      cwd: resolveTerminalCwd(item, callbacks.repoPath),
    });
    callbacks.onUsed?.(item.id);
    return true;
  }

  if (mode === 'viewer') {
    const rel = isInsideRepo(item.target, callbacks.repoPath);
    if (rel !== null && callbacks.onOpenInViewer !== undefined) {
      callbacks.onOpenInViewer(rel);
      callbacks.onUsed?.(item.id);
      return true;
    }
  }

  const editorPrefs = getEditorPrefsStore().prefs();
  const res = await api.qrLaunchItem({
    itemId: item.id,
    actionOverride: mode === 'viewer' ? 'open' : mode,
    repoPath: callbacks.repoPath ?? '',
    editorPreset: editorPrefs.preset,
    customEditor: editorPrefs.customCommand,
  });

  if (res.isErr()) {
    toast.error(`Launch failed: ${res.error.message}`);
    return false;
  }
  if (!res.value.success) {
    toast.error(res.value.message || `Failed to launch ${item.label}`);
    return false;
  }

  callbacks.onUsed?.(item.id);
  if (item.kind === 'binary' || item.kind === 'command' || item.kind === 'stack') {
    toast.success(res.value.message);
  }
  return true;
}

export function canPreviewInRepoViewer(target: string, repoPath: string | null): boolean {
  return isInsideRepo(target, repoPath) !== null;
}

export function copyTargetToClipboard(target: string): void {
  void navigator.clipboard
    .writeText(target)
    .then(() => toast.success('Copied to clipboard'))
    .catch(() => toast.error('Copy failed'));
}
