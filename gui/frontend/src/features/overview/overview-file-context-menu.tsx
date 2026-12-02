import { Show, splitProps, type JSX } from 'solid-js';
import { isLocalEnv } from '../../lib/api/env-runtime';
import { toast } from 'solid-sonner';
import {
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
} from '../../components/ui/context-menu';
import { repoDisplayName } from '../../lib/canvas-project';
import { writeClipboardText } from '../../lib/clipboard';
import { resolveFileIconClass, ROOT_FOLDER_OPEN_ICON } from '../../lib/file-icons';
import { cn } from '../../lib/utils';
import { editorDisplayLabel, getEditorPrefsStore } from '../../stores/editor-prefs';
import { formatCurrentDisplayPath } from '../../stores/path-display-prefs';
import { isMarkdownFilename, resolveOverviewFullPath } from './overview-model';
import type { OverviewController } from './use-overview-controller';

export interface OverviewFileContextMenuProps {
  readonly path: string;
  readonly isDir?: boolean;
  readonly isActiveMarkdown?: boolean;
  readonly ctrl: OverviewController;
}

function editorMenuLabel(): string {
  const preset = getEditorPrefsStore().prefs().preset;
  if (preset === 'auto') {
    return 'Open in Code Editor';
  }
  return `Open in ${editorDisplayLabel(preset)}`;
}

function copyToClipboard(text: string, successLabel: string): void {
  if (text === '') {
    return;
  }
  void writeClipboardText(text)
    .then(() => toast.success(successLabel))
    .catch(() => toast.error('Copy failed'));
}

export function OverviewFileContextMenu(props: OverviewFileContextMenuProps): JSX.Element {
  const [local] = splitProps(props, ['path', 'isDir', 'isActiveMarkdown', 'ctrl']);

  const isDir = (): boolean => local.isDir === true;
  const isRoot = (): boolean => local.path.trim() === '';
  const targetRef = (): string => (isRoot() ? '.' : local.path);
  const isCurrentDir = (): boolean => isDir() && local.path === local.ctrl.currentDir();
  const isMarkdown = (): boolean => !isDir() && isMarkdownFilename(local.path);
  const showPrimarySection = (): boolean => !isDir() || !isCurrentDir();
  const cleanRelPath = (): string => local.path.trim().replace(/^[/\\]+|[/\\]+$/gu, '');
  const entryName = (): string => {
    if (isRoot()) {
      return repoDisplayName(local.ctrl.repo()) || 'Repository';
    }
    const idx = cleanRelPath().lastIndexOf('/');
    return idx >= 0 ? cleanRelPath().slice(idx + 1) : cleanRelPath();
  };
  const entryMeta = (): string => {
    if (isRoot()) {
      return 'Root';
    }
    const idx = cleanRelPath().lastIndexOf('/');
    if (idx >= 0) {
      return cleanRelPath().slice(0, idx);
    }
    return isDir() ? 'Folder' : 'File';
  };
  const headerIconClass = (): string => {
    if (isRoot()) {
      return ROOT_FOLDER_OPEN_ICON;
    }
    return resolveFileIconClass(entryName(), { isDir: isDir() });
  };

  const handleRevealInExplorer = (): void => {
    if (isRoot()) {
      local.ctrl.handleRevealInExplorer();
      return;
    }
    void local.ctrl.actions.revealFileInExplorer(local.path);
  };

  const handleCopyFullPath = (): void => {
    const full = resolveOverviewFullPath(local.ctrl.repo(), local.path);
    copyToClipboard(
      formatCurrentDisplayPath(full),
      isRoot() ? 'Project path copied' : 'Full path copied',
    );
  };

  return (
    <ContextMenuContent class="min-w-56">
      <div class="flex items-center gap-2 px-2.5 py-1.5 select-none">
        <span class={cn(headerIconClass(), 'size-3.5 shrink-0')} aria-hidden="true" />
        <span class="min-w-0 flex-1 truncate text-code font-medium text-pop-fg">{entryName()}</span>
        <span class="max-w-24 shrink-0 truncate text-meta text-muted">{entryMeta()}</span>
      </div>
      <ContextMenuSeparator />

      <Show when={isDir() && !isCurrentDir()}>
        <ContextMenuItem
          iconClass="i-mdi-folder-outline"
          onSelect={() => local.ctrl.openDir(local.path)}
        >
          Open Folder
        </ContextMenuItem>
      </Show>

      <Show when={!isDir()}>
        <Show when={isMarkdown()}>
          <ContextMenuItem
            iconClass="i-mdi-file-document-outline"
            disabled={local.isActiveMarkdown === true}
            onSelect={() => local.ctrl.selectMarkdownFile(local.path)}
          >
            Preview in Markdown Reader
          </ContextMenuItem>
        </Show>
        <ContextMenuItem
          iconClass="i-mdi-file-eye-outline"
          onSelect={() => local.ctrl.handleOpenFile(local.path)}
        >
          Open in File Viewer
        </ContextMenuItem>
      </Show>

      <Show when={showPrimarySection()}>
        <ContextMenuSeparator />
      </Show>

      <Show when={isLocalEnv()}>
        <ContextMenuItem
          iconClass="i-mdi-open-in-new"
          onSelect={() => void local.ctrl.actions.openFileInExternalEditor(targetRef())}
        >
          {editorMenuLabel()}
        </ContextMenuItem>
        <ContextMenuItem iconClass="i-mdi-folder-open-outline" onSelect={handleRevealInExplorer}>
          Reveal in Explorer
        </ContextMenuItem>
      </Show>

      <ContextMenuSeparator />

      <Show when={!isRoot()}>
        <ContextMenuItem
          iconClass="i-mdi-content-copy"
          onSelect={() => copyToClipboard(formatCurrentDisplayPath(local.path), 'Path copied')}
        >
          Copy Path
        </ContextMenuItem>
      </Show>

      <ContextMenuItem iconClass="i-mdi-link-variant" onSelect={handleCopyFullPath}>
        {isRoot() ? 'Copy Repository Path' : 'Copy Full Path'}
      </ContextMenuItem>
    </ContextMenuContent>
  );
}
