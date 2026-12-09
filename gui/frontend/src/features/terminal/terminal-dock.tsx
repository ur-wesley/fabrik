import { Show, createSignal, onCleanup, onMount, splitProps, type JSX } from 'solid-js';
import { ResizableHandle } from '../../components/layout/resizable-handle';
import { cn } from '../../lib/utils';
import { DEFAULT_DOCK_HEIGHT, MIN_DOCK_HEIGHT, maxDockHeightPx } from '../../stores/terminal-prefs';
import { useTerminalStore } from '../../stores/terminal-store';
import { getWorkbenchScreenPolicy, useWorkbenchStore } from '../../stores/workbench-prefs';
import type { Screen } from '../../types/workspace';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { TerminalSurfaceArea } from './terminal-surface-area';

export interface TerminalDockProps {
  readonly repoPath: string | null;
  readonly screen?: Screen;
  readonly onOpenFile?: (fileRef: string) => void;
  readonly class?: string;
}

export function TerminalDock(props: TerminalDockProps): JSX.Element {
  const [local] = splitProps(props, ['repoPath', 'screen', 'onOpenFile', 'class']);
  const store = useTerminalStore();
  const workbench = useWorkbenchStore();
  const perms = useRemotePermissions();
  const [maxHeight, setMaxHeight] = createSignal(maxDockHeightPx());

  let dragStartHeight = DEFAULT_DOCK_HEIGHT;

  const onResize = (): void => {
    const nextMax = maxDockHeightPx();
    setMaxHeight(nextMax);
    if (store.dock().heightPx > nextMax) {
      store.setDockHeight(nextMax);
    }
  };

  onMount(() => {
    window.addEventListener('resize', onResize);
    onCleanup(() => {
      window.removeEventListener('resize', onResize);
    });
  });

  // A saved open dock never mounts its surface on a machine that may not use the terminal.
  const isBottomVisible = (): boolean =>
    perms.can(Capability.CapTerminal) &&
    store.dock().open &&
    (store.dock().placement ?? 'bottom') === 'bottom';

  const canDockRight = (): boolean =>
    local.screen !== undefined && getWorkbenchScreenPolicy(local.screen).enabled;

  return (
    <Show when={isBottomVisible()}>
      <section
        data-testid="terminal-dock"
        aria-label="Project Terminal"
        style={store.dock().maximized ? undefined : { height: `${store.dock().heightPx}px` }}
        class={cn(
          'flex min-h-0 shrink-0 flex-col border-t border-line bg-base',
          store.dock().maximized ? 'flex-1' : '',
          local.class,
        )}
      >
        <Show when={!store.dock().maximized}>
          <ResizableHandle
            orientation="horizontal"
            label="Resize terminal dock"
            value={store.dock().heightPx}
            min={MIN_DOCK_HEIGHT}
            max={maxHeight()}
            onDragStart={() => {
              dragStartHeight = store.dock().heightPx;
            }}
            onDragDelta={(deltaPx) => {
              store.setDockHeight(dragStartHeight - deltaPx);
            }}
            onStep={(stepPx) => {
              store.setDockHeight(store.dock().heightPx - stepPx);
            }}
            onReset={() => store.setDockHeight(DEFAULT_DOCK_HEIGHT)}
          />
        </Show>

        <TerminalSurfaceArea
          repoPath={local.repoPath}
          placement="bottom"
          onTogglePlacement={
            canDockRight()
              ? () => {
                  store.setPlacement('right');
                  if (local.screen !== undefined) {
                    workbench.openTabForScreen(local.screen, 'terminal');
                  }
                }
              : undefined
          }
          onOpenFile={local.onOpenFile}
        />
      </section>
    </Show>
  );
}
