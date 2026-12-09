import { Show, splitProps, type JSX } from 'solid-js';
import { isLocalEnv } from '../../lib/api/env-runtime';
import { toast } from 'solid-sonner';
import {
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuSeparator,
} from '../../components/ui/context-menu';
import { api } from '../../lib/api';
import { writeClipboardText } from '../../lib/clipboard';
import { shortName } from '../../lib/repo';
import { editorDisplayLabel, getEditorPrefsStore } from '../../stores/editor-prefs';
import { formatCurrentDisplayPath } from '../../stores/path-display-prefs';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { useRemotePermissions } from '../environments/use-remote-permissions';

export interface ProjectTabContextMenuProps {
  readonly tab: string;
  readonly index: number;
  readonly openTabs: readonly string[];
  readonly active: boolean;
  readonly canReopenTab?: boolean;
  readonly onClose: (tab: string) => void;
  readonly onCloseOthers: (tab: string) => void;
  readonly onCloseToRight: (tab: string) => void;
  readonly onCloseAll: () => void;
  readonly onReopenTab: () => void;
  readonly onOpenTerminal: (tab: string) => void;
  readonly onRemoveFromRecents: (tab: string) => void;
}

function editorMenuLabel(): string {
  const preset = getEditorPrefsStore().prefs().preset;
  if (preset === 'auto') {
    return 'Open in Code Editor';
  }
  return `Open in ${editorDisplayLabel(preset)}`;
}

/** Right-click context menu for a project tab in the workspace tab strip. */
export function ProjectTabContextMenu(props: ProjectTabContextMenuProps): JSX.Element {
  const [local] = splitProps(props, [
    'tab',
    'index',
    'openTabs',
    'active',
    'canReopenTab',
    'onClose',
    'onCloseOthers',
    'onCloseToRight',
    'onCloseAll',
    'onReopenTab',
    'onOpenTerminal',
    'onRemoveFromRecents',
  ]);
  const perms = useRemotePermissions();

  const handleOpenInEditor = (): void => {
    const prefs = getEditorPrefsStore().prefs();
    void api.openFileInEditor(local.tab, '.', prefs.preset, prefs.customCommand).then((res) => {
      if (res.isErr()) {
        toast.error(res.error.message);
      }
    });
  };

  const handleRevealInExplorer = (): void => {
    void api.revealInExplorer(local.tab).then((res) => {
      if (res.isErr()) {
        toast.error(res.error.message);
      }
    });
  };

  const handleCopyPath = (): void => {
    const formatted = formatCurrentDisplayPath(local.tab);
    if (formatted === '') {
      return;
    }
    void writeClipboardText(formatted)
      .then(() => toast.success('Project path copied'))
      .catch(() => toast.error('Copy failed'));
  };

  return (
    <ContextMenuContent class="min-w-56">
      <div class="flex items-center gap-2 px-2.5 py-1.5 select-none">
        <span class="i-mdi-source-branch size-3.5 shrink-0 text-muted" aria-hidden="true" />
        <span class="min-w-0 flex-1 truncate text-code font-medium text-pop-fg">
          {shortName(local.tab)}
        </span>
        <Show when={local.active}>
          <span class="shrink-0 text-meta text-muted">Active</span>
        </Show>
      </div>
      <ContextMenuSeparator />

      <Show when={isLocalEnv()}>
        <ContextMenuItem iconClass="i-mdi-open-in-new" onSelect={handleOpenInEditor}>
          {editorMenuLabel()}
        </ContextMenuItem>
        <ContextMenuItem iconClass="i-mdi-folder-open-outline" onSelect={handleRevealInExplorer}>
          Reveal in Explorer
        </ContextMenuItem>
      </Show>
      <ContextMenuItem
        iconClass="i-mdi-console"
        disabled={!perms.can(Capability.CapTerminal)}
        onSelect={() => local.onOpenTerminal(local.tab)}
      >
        Open Terminal
      </ContextMenuItem>
      <ContextMenuItem iconClass="i-mdi-content-copy" onSelect={handleCopyPath}>
        Copy Path
      </ContextMenuItem>

      <ContextMenuSeparator />

      <ContextMenuItem
        iconClass="i-mdi-close"
        shortcut={local.active ? 'Mod+W' : undefined}
        onSelect={() => local.onClose(local.tab)}
      >
        Close
      </ContextMenuItem>
      <ContextMenuItem
        iconClass="i-mdi-close-box-multiple-outline"
        disabled={local.openTabs.length <= 1}
        onSelect={() => local.onCloseOthers(local.tab)}
      >
        Close Others
      </ContextMenuItem>
      <ContextMenuItem
        iconClass="i-mdi-arrow-collapse-right"
        disabled={local.index >= local.openTabs.length - 1}
        onSelect={() => local.onCloseToRight(local.tab)}
      >
        Close to the Right
      </ContextMenuItem>
      <ContextMenuItem iconClass="i-mdi-tab-remove" onSelect={() => local.onCloseAll()}>
        Close All
      </ContextMenuItem>
      <ContextMenuItem
        iconClass="i-mdi-restore"
        shortcut="Mod+Shift+T"
        disabled={local.canReopenTab !== true}
        onSelect={() => local.onReopenTab()}
      >
        Reopen Closed Tab
      </ContextMenuItem>

      <ContextMenuSeparator />

      <ContextMenuItem
        variant="destructive"
        iconClass="i-mdi-trash-can-outline"
        onSelect={() => local.onRemoveFromRecents(local.tab)}
      >
        Remove from Recents
      </ContextMenuItem>
    </ContextMenuContent>
  );
}
