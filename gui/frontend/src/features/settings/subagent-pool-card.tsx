import { For, Show, createSignal, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';
import { Switch } from '../../components/ui/switch';
import { HighlightText } from './settings-highlight';
import { SettingRow } from './settings-ui';

export interface SubagentPoolSavePatch {
  readonly subagent_pool: string[];
  readonly prefer_cross_provider: boolean;
}

interface SubagentPoolCardProps {
  readonly pool: readonly string[];
  readonly preferCrossProvider: boolean;
  readonly knownTargets: readonly string[];
  readonly saving: boolean;
  readonly onSave: (patch: SubagentPoolSavePatch) => void;
}

/** Cross-provider pool editor: ordered targets a target-less run rotates over. */
export function SubagentPoolCard(props: SubagentPoolCardProps): JSX.Element {
  const [poolDraft, setPoolDraft] = createSignal('');

  const savePool = (pool: readonly string[]): void => {
    props.onSave({ subagent_pool: [...pool], prefer_cross_provider: props.preferCrossProvider });
  };

  const addPoolTarget = (): void => {
    const entry = poolDraft().trim();
    if (entry === '' || props.saving) {
      return;
    }
    const duplicate = props.pool.some((item) => item.toLowerCase() === entry.toLowerCase());
    if (duplicate) {
      setPoolDraft('');
      return;
    }
    setPoolDraft('');
    savePool([...props.pool, entry]);
  };

  const removePoolAt = (index: number): void => {
    savePool(props.pool.filter((_, i) => i !== index));
  };

  const movePoolUp = (index: number): void => {
    if (index <= 0 || index >= props.pool.length) {
      return;
    }
    const next = [...props.pool];
    const prev = next[index - 1];
    const current = next[index];
    if (prev === undefined || current === undefined) {
      return;
    }
    next[index - 1] = current;
    next[index] = prev;
    savePool(next);
  };

  return (
    <>
      <SettingRow
        label="Prefer other providers"
        hint="Route pool subagents to a different provider than the parent chat"
        searchKeywords="subagent pool cross provider prefer other providers round robin delegate targets"
      >
        <Switch
          checked={props.preferCrossProvider}
          disabled={props.saving}
          aria-label="Toggle prefer other providers"
          onChange={(next) => {
            props.onSave({ subagent_pool: [...props.pool], prefer_cross_provider: next });
          }}
        />
      </SettingRow>
      <div
        class="flex flex-col gap-2 border-b border-line px-4 py-3"
        data-testid="subagent-pool-card"
      >
        <div>
          <div class="text-body text-fg">
            <HighlightText text="Subagent pool" />
          </div>
          <div class="text-meta text-muted">
            <HighlightText text="Targets tried round-robin, as provider or provider:model" />
          </div>
        </div>

        <Show
          when={props.pool.length > 0}
          fallback={<p class="text-meta text-muted">No pool targets configured.</p>}
        >
          <ul class="flex flex-col gap-1.5">
            <For each={props.pool}>
              {(target, index) => (
                <li
                  class="flex items-center gap-2 rounded-floating border border-line bg-panel px-3 py-1.5"
                  data-testid="subagent-pool-target"
                >
                  <span class="min-w-0 flex-1 truncate font-mono text-body text-fg">{target}</span>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    disabled={props.saving || index() === 0}
                    aria-label={`Move ${target} up`}
                    onClick={() => {
                      movePoolUp(index());
                    }}
                    class="h-6 w-6 shrink-0"
                  >
                    <span class="i-mdi-arrow-up size-3.5" aria-hidden="true" />
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    disabled={props.saving}
                    aria-label={`Remove ${target}`}
                    onClick={() => {
                      removePoolAt(index());
                    }}
                    class="h-6 w-6 shrink-0"
                  >
                    <span class="i-mdi-close size-3.5" aria-hidden="true" />
                  </Button>
                </li>
              )}
            </For>
          </ul>
        </Show>
        <span class="flex items-center gap-2">
          <Input
            value={poolDraft()}
            onInput={(event) => {
              setPoolDraft(event.currentTarget.value);
            }}
            onKeyDown={(event) => {
              if (event.key === 'Enter') {
                event.preventDefault();
                addPoolTarget();
              }
            }}
            spellcheck={false}
            aria-label="New pool target"
            placeholder="opencode or cursor:composer-1"
            list="subagent-pool-known-targets"
            class="h-9 min-w-0 flex-1 font-mono"
          />
          <datalist id="subagent-pool-known-targets">
            <For each={props.knownTargets}>{(target) => <option value={target} />}</For>
          </datalist>
          <Button
            type="button"
            variant="secondary"
            size="sm"
            disabled={props.saving}
            onClick={addPoolTarget}
          >
            Add
          </Button>
        </span>
      </div>
    </>
  );
}
