import { For, Show, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { GlassSurface } from '../../components/ui/glass-surface';
import { IconButton } from '../../components/ui/icon-button';
import type { HomeChange, HomeChangeSet, HomeRisk } from '../../types/home';
import { useHomeChanges } from './use-home-changes';

export interface ChangeSetCardViewProps {
  readonly pending: readonly HomeChangeSet[];
  readonly recent: readonly HomeChangeSet[];
  readonly onApply: (id: string) => void;
  readonly onDiscard: (id: string) => void;
  readonly onUndo: (id: string) => void;
  readonly onDismiss: (id: string) => void;
}

const RISK_MARK: Record<HomeRisk, string> = {
  read: '·',
  additive: '+',
  change: '~',
  destructive: '−',
};

function ChangeRows(props: { readonly changes: readonly HomeChange[] }): JSX.Element {
  return (
    <ul class="mt-1.5 flex flex-col gap-1 text-meta text-fg">
      <For each={props.changes}>
        {(change) => (
          <li class="flex min-w-0 items-baseline gap-2">
            <span aria-hidden="true" class="w-3 shrink-0 text-center font-medium text-muted">
              {RISK_MARK[change.risk]}
            </span>
            <span class="min-w-0 truncate">{change.summary}</span>
          </li>
        )}
      </For>
    </ul>
  );
}

export function ChangeSetCardView(props: ChangeSetCardViewProps): JSX.Element {
  return (
    <Show when={props.pending.length > 0 || props.recent.length > 0}>
      <GlassSurface
        tag="section"
        data-testid="change-set-card"
        class="pointer-events-auto mx-auto mb-2 w-full max-w-3xl p-3"
      >
        <For each={props.pending}>
          {(cs) => (
            <div class="flex flex-col gap-1">
              <div class="flex items-center justify-between gap-2">
                <p class="text-title text-fg">Proposed changes</p>
                <div class="flex items-center gap-2">
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    onClick={() => props.onDiscard(cs.id)}
                  >
                    Discard
                  </Button>
                  <Button
                    type="button"
                    size="sm"
                    variant="primary"
                    onClick={() => props.onApply(cs.id)}
                  >
                    Apply
                  </Button>
                </div>
              </div>
              <div data-testid="proposed-changes">
                <ChangeRows changes={cs.changes.filter((c) => c.status === 'pending')} />
              </div>
              <Show when={cs.changes.some((c) => c.status !== 'pending')}>
                <div class="mt-1 flex flex-col gap-0.5">
                  <p class="text-code text-muted">Already applied</p>
                  <ChangeRows changes={cs.changes.filter((c) => c.status !== 'pending')} />
                </div>
              </Show>
            </div>
          )}
        </For>
        <For each={props.recent}>
          {(cs) => (
            <div class="mt-2 flex flex-col gap-1">
              <div class="flex items-center justify-between gap-2">
                <p class="text-title text-fg">Applied</p>
                <div class="flex items-center gap-1">
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    onClick={() => props.onUndo(cs.id)}
                  >
                    Undo
                  </Button>
                  <IconButton
                    type="button"
                    size="sm"
                    variant="ghost"
                    icon="i-mdi-close"
                    label="Dismiss"
                    onClick={() => props.onDismiss(cs.id)}
                  />
                </div>
              </div>
              <ChangeRows changes={cs.changes} />
            </div>
          )}
        </For>
      </GlassSurface>
    </Show>
  );
}

export function ChangeSetCard(): JSX.Element {
  const home = useHomeChanges();
  return (
    <ChangeSetCardView
      pending={home.pending()}
      recent={home.recent()}
      onApply={(id) => void home.apply(id)}
      onDiscard={(id) => void home.discard(id)}
      onUndo={(id) => void home.undo(id)}
      onDismiss={(id) => home.dismiss(id)}
    />
  );
}
