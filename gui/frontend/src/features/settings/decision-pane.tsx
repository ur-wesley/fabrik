import { Show, onMount, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { DecisionModelsCard } from './decision-models-card';
import { WorkflowGatesCard } from './workflow-gates-card';
import { useSettingsConfigStore } from './settings-config-store';
import { PaneTitle, sectionById } from './settings-ui';
import { Spinner } from '../../components/ui/spinner';

export function DecisionPane(): JSX.Element {
  const store = useSettingsConfigStore();

  onMount(() => {
    store.ensureLoaded();
  });

  return (
    <section data-testid="settings-decision">
      <PaneTitle
        section={sectionById('decision')}
        actions={
          <Button
            type="button"
            variant="secondary"
            size="sm"
            disabled={store.saving()}
            onClick={() => {
              void store.refreshConfig();
            }}
          >
            <Show
              when={store.saving()}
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
      <DecisionModelsCard
        config={store.config()}
        saving={store.saving()}
        onSave={store.persistDecision}
      />
      <div class="mt-4">
        <WorkflowGatesCard />
      </div>
    </section>
  );
}
