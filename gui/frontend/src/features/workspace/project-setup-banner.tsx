import { type JSX, Show } from 'solid-js';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { useAppContext } from '../../context/app-context';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import { Spinner } from '../../components/ui/spinner';
import { useRemotePermissions } from '../environments/use-remote-permissions';

// Shown when the active repo is not an initialized Fabrik project
// (mirrors gui project_setup_banner.rs): path + git hint + init flow.
export function ProjectSetupBanner(): JSX.Element {
  const [state, actions] = useAppContext();
  const perms = useRemotePermissions();

  return (
    <Show
      when={
        state.screen !== 'graph' &&
        state.screen !== 'overview' &&
        state.currentRepo !== null &&
        !state.repoInitialized
      }
    >
      <div class="surface-banner mx-4 mt-3 rounded-floating p-3 shrink-0">
        <div class="flex items-start gap-3">
          <span
            class="i-mdi-folder-alert-outline size-5 mt-0.5 text-muted shrink-0"
            aria-hidden="true"
          />
          <div class="flex-1 min-w-0">
            <p class="text-body-strong text-pop-fg">Set up this project</p>
            <p class="text-code text-muted mt-0.5">
              <TruncateTooltip title={state.currentRepo ?? ''} triggerClass="block truncate">
                <span>{state.currentRepo ?? ''} is not initialized for Fabrik yet.</span>
              </TruncateTooltip>
            </p>
            <Show when={!state.repoIsGit}>
              <p class="text-body text-warning mt-1">
                No .git folder — run git init first for best results.
              </p>
            </Show>
            <div class="mt-3 flex flex-wrap items-center gap-2">
              <FastTip label="Initialize project with Fabrik" disabled={state.initInProgress}>
                <Button
                  size="sm"
                  variant="primary"
                  disabled={state.initInProgress || !perms.can(Capability.CapEdit)}
                  title={perms.deniedTitle(Capability.CapEdit)}
                  onClick={() => {
                    void actions.initProject();
                  }}
                >
                  <Show
                    when={state.initInProgress}
                    fallback={
                      <>
                        <span class="i-mdi-rocket-launch-outline size-4" aria-hidden="true" />
                        <span>Initialize Fabrik</span>
                      </>
                    }
                  >
                    <Spinner size="md" />
                    <span>Initializing…</span>
                  </Show>
                </Button>
              </FastTip>
            </div>
          </div>
        </div>
      </div>
    </Show>
  );
}
