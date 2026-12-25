import type { JSX } from 'solid-js';
import { createSignal, onCleanup, onMount, Show } from 'solid-js';
import { Window } from '@wailsio/runtime';
import { IconButton } from '../../components/ui/icon-button';
import { hasNativeWindow, onWailsRuntimeReady } from '../../lib/api';

function refreshMaximised(setMaximised: (value: boolean) => void): void {
  void Window.IsMaximised().then(setMaximised);
}

/**
 * Native-looking window controls. The `wails-nc-*` classes must stay on the buttons:
 * Windows snap layouts and caption hit-testing depend on them.
 */
export function WindowChrome(): JSX.Element | null {
  const [wailsActive, setWailsActive] = createSignal(hasNativeWindow());
  const [maximised, setMaximised] = createSignal(false);

  const syncRuntime = (): void => {
    const active = hasNativeWindow();
    setWailsActive(active);
    if (active) {
      refreshMaximised(setMaximised);
    }
  };

  onMount(() => {
    syncRuntime();

    const offReady = onWailsRuntimeReady(syncRuntime);
    let resizeRaf = 0;
    const handleResize = (): void => {
      if (!wailsActive()) {
        return;
      }
      if (resizeRaf !== 0) {
        window.cancelAnimationFrame(resizeRaf);
      }
      resizeRaf = window.requestAnimationFrame(() => {
        resizeRaf = 0;
        refreshMaximised(setMaximised);
      });
    };

    window.addEventListener('resize', handleResize);
    onCleanup(() => {
      offReady();
      window.removeEventListener('resize', handleResize);
      if (resizeRaf !== 0) {
        window.cancelAnimationFrame(resizeRaf);
      }
    });
  });

  return (
    <Show when={wailsActive()}>
      <div class="wails-no-drag flex shrink-0 items-center gap-0.5">
        <IconButton
          icon="i-mdi-window-minimize"
          label="Minimize window"
          class="wails-nc-minimize hover:text-accent-fg"
          onClick={() => {
            void Window.Minimise();
          }}
        />
        <IconButton
          icon={maximised() ? 'i-mdi-window-restore' : 'i-mdi-window-maximize'}
          label={maximised() ? 'Restore window' : 'Maximize window'}
          class="wails-nc-maximize hover:text-accent-fg"
          onClick={() => {
            void Window.ToggleMaximise().then(() => refreshMaximised(setMaximised));
          }}
        />
        <IconButton
          icon="i-mdi-close"
          label="Close window"
          class="wails-nc-close hover:text-danger"
          onClick={() => {
            void Window.Close();
          }}
        />
      </div>
    </Show>
  );
}
