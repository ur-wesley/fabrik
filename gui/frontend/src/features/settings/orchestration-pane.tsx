import { Show, onMount, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { BuildOrchestrationCard } from './build-orchestration-card';
import { useSettingsConfigStore } from './settings-config-store';
import { PaneTitle, sectionById } from './settings-ui';
import { Spinner } from '../../components/ui/spinner';

export function OrchestrationPane(): JSX.Element {
  const store = useSettingsConfigStore();

  onMount(() => {
    store.ensureLoaded();
  });

  return (
    <section data-testid="settings-orchestration">
      <PaneTitle
        section={sectionById('orchestration')}
        actions={
          <Button
            type="button"
            variant="secondary"
            size="sm"
            disabled={store.saving()}
            onClick={() => {
              void store.refreshConfig();
              void store.refreshDiscovery();
            }}
          >
            <Show
              when={store.discovering() || store.saving()}
              fallback={<span class="i-mdi-refresh size-4" aria-hidden="true" />}
            >
              <Spinner size="md" />
            </Show>
            Refresh
          </Button>
        }
      />
      <Show when={store.loadError() !== null}>
        <p
          class="surface-banner mb-4 rounded-floating px-4 py-3 text-body text-danger"
          role="alert"
        >
          {store.loadError()}
        </p>
      </Show>
      <Show when={store.saveError() !== null}>
        <p
          class="surface-banner mb-4 rounded-floating px-4 py-3 text-body text-danger"
          role="alert"
        >
          {store.saveError()}
        </p>
      </Show>
      <BuildOrchestrationCard
        config={store.config()}
        discovery={store.discovery()}
        saving={store.saving()}
        onSave={store.persistBuild}
      />
    </section>
  );
}
