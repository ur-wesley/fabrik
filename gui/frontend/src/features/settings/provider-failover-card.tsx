import { createSignal, For, Show, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';
import { Switch } from '../../components/ui/switch';
import { SettingCard, SettingRow } from './settings-ui';

export interface FailoverChainSavePatch {
  readonly failover_chain: string[];
  readonly auto_failover: boolean;
}

interface ProviderFailoverCardProps {
  readonly chain: readonly string[];
  readonly autoFailover: boolean;
  readonly saving: boolean;
  readonly onSave: (patch: FailoverChainSavePatch) => void;
}

/** Ordered failover chain editor: provider targets tried in order after a failed turn. */
export function ProviderFailoverCard(props: ProviderFailoverCardProps): JSX.Element {
  const [targetDraft, setTargetDraft] = createSignal('');

  const saveChain = (chain: readonly string[]): void => {
    props.onSave({ failover_chain: [...chain], auto_failover: props.autoFailover });
  };

  const addTarget = (): void => {
    const entry = targetDraft().trim();
    if (entry === '' || props.saving) {
      return;
    }
    const duplicate = props.chain.some((item) => item.toLowerCase() === entry.toLowerCase());
    if (duplicate) {
      setTargetDraft('');
      return;
    }
    setTargetDraft('');
    saveChain([...props.chain, entry]);
  };

  const removeAt = (index: number): void => {
    saveChain(props.chain.filter((_, i) => i !== index));
  };

  const moveUp = (index: number): void => {
    if (index <= 0 || index >= props.chain.length) {
      return;
    }
    const next = [...props.chain];
    const prev = next[index - 1];
    const current = next[index];
    if (prev === undefined || current === undefined) {
      return;
    }
    next[index - 1] = current;
    next[index] = prev;
    saveChain(next);
  };

  return (
    <SettingCard>
      <SettingRow
        label="Automatic failover"
        hint="Continue a failed background CLI job or workflow step on the next chain target instead of pausing the queue"
      >
        <Switch
          checked={props.autoFailover}
          disabled={props.saving}
          aria-label="Toggle automatic provider failover"
          onChange={(next) => {
            props.onSave({ failover_chain: [...props.chain], auto_failover: next });
          }}
        />
      </SettingRow>
      <div class="border-b border-line px-4 py-3" data-testid="failover-chain-card">
        <p class="text-body font-medium text-fg">Failover chain</p>
        <p class="text-meta text-muted">
          Targets tried in order for background CLI jobs and workflows, as provider or
          provider:model
        </p>
        <Show
          when={props.chain.length > 0}
          fallback={<p class="mt-2 text-meta text-muted">No fallback targets configured.</p>}
        >
          <ul class="mt-2 flex flex-col gap-1.5">
            <For each={props.chain}>
              {(target, index) => (
                <li
                  class="flex items-center gap-2 rounded-floating border border-line bg-panel px-3 py-1.5"
                  data-testid="failover-target"
                >
                  <span class="min-w-0 flex-1 truncate font-mono text-body text-fg">{target}</span>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    disabled={props.saving || index() === 0}
                    aria-label={`Move ${target} up`}
                    onClick={() => {
                      moveUp(index());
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
                      removeAt(index());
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
        <span class="mt-2 flex items-center gap-2">
          <Input
            value={targetDraft()}
            onInput={(event) => {
              setTargetDraft(event.currentTarget.value);
            }}
            onKeyDown={(event) => {
              if (event.key === 'Enter') {
                event.preventDefault();
                addTarget();
              }
            }}
            spellcheck={false}
            aria-label="New failover target"
            placeholder="claude or cursor:composer-1"
            class="h-9 min-w-0 flex-1 font-mono"
          />
          <Button
            type="button"
            variant="secondary"
            size="sm"
            disabled={props.saving}
            onClick={addTarget}
          >
            Add
          </Button>
        </span>
      </div>
    </SettingCard>
  );
}
