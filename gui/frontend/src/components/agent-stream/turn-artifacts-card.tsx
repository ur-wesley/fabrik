import { createEffect, For, on, onCleanup, Show, type JSX } from 'solid-js';
import {
  createDecisionMachine,
  invokeTask,
  type MachineSnapshot,
} from '../../lib/decision-machine';
import { cn } from '../../lib/utils';
import {
  artifactKindBadgeVariant,
  artifactKindIcon,
  artifactKindLabel,
} from '../../lib/artifact-kinds';
import type { CanvasChatArtifact } from '../../types/canvas';
import { useAppContext } from '../../context/app-context';
import { Badge } from '../ui/badge';
import { RowButton } from '../ui/row-button';
import { loadSessionArtifacts, subscribeSessionArtifacts } from './turn-artifacts-cache';

export interface TurnArtifactsCardProps {
  readonly sessionId: string;
  readonly userMessageId: string;
}

function artifactRowSubtitle(art: CanvasChatArtifact): string {
  const summary = art.summary.trim();
  if (summary !== '') {
    return summary;
  }
  if (art.title.trim() !== '' && art.path.trim() !== '' && art.path !== art.title) {
    return art.path;
  }
  return '';
}

type CardLoadState = 'idle' | 'loading' | 'ready';

interface CardLoadContext {
  readonly sessionId: string;
  readonly artifacts: readonly CanvasChatArtifact[] | null;
}

type CardLoadEvent =
  | { readonly type: 'LOAD'; readonly sessionId: string }
  | { readonly type: 'CLEAR' }
  | { readonly type: '$OK'; readonly artifacts: readonly CanvasChatArtifact[] }
  | { readonly type: '$ERR' };

function createCardLoadMachine() {
  const loadRule = {
    target: 'loading' as const,
    reenter: true,
    reduce: (
      snap: MachineSnapshot<CardLoadState, CardLoadContext>,
      ev: Extract<CardLoadEvent, { readonly type: 'LOAD' }>,
    ) => ({
      context: {
        ...snap.context,
        sessionId: ev.sessionId,
      },
      effects: [
        invokeTask<CardLoadContext, CardLoadEvent, readonly CanvasChatArtifact[]>({
          id: 'turn-artifacts-card:read',
          cancelPrevious: true,
          run: (ctx) => loadSessionArtifacts(ctx.sessionId),
          onOk: (artifacts) => ({ type: '$OK', artifacts }),
          onErr: () => ({ type: '$ERR' }),
        }),
      ],
    }),
  };

  const okRule = {
    target: 'ready' as const,
    reduce: (
      snap: MachineSnapshot<CardLoadState, CardLoadContext>,
      ev: Extract<CardLoadEvent, { readonly type: '$OK' }>,
    ) => ({ context: { ...snap.context, artifacts: ev.artifacts } }),
  };

  return createDecisionMachine<CardLoadState, CardLoadContext, CardLoadEvent>({
    id: 'turn-artifacts-card:load',
    initial: 'idle',
    initialContext: () => ({ sessionId: '', artifacts: null }),
    states: {
      idle: { on: { LOAD: loadRule } },
      loading: { on: { LOAD: loadRule, $OK: okRule, $ERR: { target: 'ready' } } },
      ready: { on: { LOAD: loadRule } },
    },
    onAny: {
      CLEAR: {
        target: 'idle',
        reenter: true,
        reduce: () => ({
          context: { sessionId: '', artifacts: null },
        }),
      },
    },
  });
}

/**
 * What one finished turn produced as reviewable deliverables (plans, walkthroughs, docs, media).
 * Renders nothing when the turn recorded no artifacts.
 */
export function TurnArtifactsCard(props: TurnArtifactsCardProps): JSX.Element {
  const [, appActions] = useAppContext();
  const machine = createCardLoadMachine();

  const artifacts = (): readonly CanvasChatArtifact[] => machine.context().artifacts ?? [];
  const visible = (): readonly CanvasChatArtifact[] =>
    artifacts().filter((art) => art.message_id === props.userMessageId);

  const load = (): void => {
    if (props.sessionId === '') {
      machine.send({ type: 'CLEAR' });
      return;
    }
    machine.send({ type: 'LOAD', sessionId: props.sessionId });
  };

  createEffect(
    on(
      () => props.sessionId,
      (sessionId) => {
        machine.send({ type: 'CLEAR' });
        if (sessionId === '') {
          return;
        }
        // A later turn recording an artifact invalidates the whole session: this card re-reads.
        onCleanup(subscribeSessionArtifacts(sessionId, load));
        load();
      },
    ),
  );

  const openArtifact = (art: CanvasChatArtifact): void => {
    appActions.openArtifactViewer({
      sessionId: art.session_id,
      artifactId: art.id,
      title: art.title,
      path: art.path,
      kind: art.kind,
      scope: art.scope,
      revision: art.revision,
    });
  };

  return (
    <Show when={visible().length > 0}>
      <div
        class="mt-2 flex flex-col gap-1.5 rounded-card border border-line bg-panel/40 px-3 py-2"
        data-testid="turn-artifacts-card"
      >
        <For each={visible()}>
          {(art) => (
            <RowButton
              onClick={() => openArtifact(art)}
              aria-label={`Open artifact ${art.title.trim() !== '' ? art.title : art.path}`}
              class="gap-2 rounded-control px-2 py-1.5"
            >
              <span
                class={cn(artifactKindIcon(art.kind), 'size-4 shrink-0 text-muted')}
                aria-hidden="true"
              />
              <span class="flex min-w-0 flex-1 flex-col">
                <span class="truncate text-body-strong text-fg">
                  {art.title.trim() !== '' ? art.title : art.path}
                </span>
                <Show when={artifactRowSubtitle(art) !== ''}>
                  <span class="truncate text-code text-muted">{artifactRowSubtitle(art)}</span>
                </Show>
              </span>
              <Badge variant={artifactKindBadgeVariant(art.kind)} class="shrink-0">
                {artifactKindLabel(art.kind)}
              </Badge>
              <Show when={art.revision > 1}>
                <Badge variant="neutral" class="shrink-0">
                  v{art.revision}
                </Badge>
              </Show>
              <Show when={art.request_feedback}>
                <Badge variant="warning" class="shrink-0">
                  Review
                </Badge>
              </Show>
              <span class="i-mdi-open-in-new size-3.5 shrink-0 text-muted" aria-hidden="true" />
            </RowButton>
          )}
        </For>
      </div>
    </Show>
  );
}
