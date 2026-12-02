import { RowButton } from '../../components/ui/row-button';
import { type JSX, For, Show } from 'solid-js';
import { toast } from 'solid-sonner';
import { FastTip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { SectionLabel } from '../../components/ui/section-label';
import { SectionTitle } from '../../components/issues/detail-sections';
import { MarkdownText } from '../../components/issues/detail-markdown';
import { Button } from '../../components/ui/button';
import type { MemTimeline, Observation } from '../../types/memory';
import { kindBadge, shortProject } from './memory-helpers';
import { Skeleton } from '../../components/ui/skeleton';
import { EmptyState } from '../../components/ui/empty-state';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export interface MemoryDetailProps {
  readonly obs: Observation;
  readonly detailLoading: boolean;
  readonly timeline: MemTimeline | null;
  readonly timelineGap: boolean;
  readonly timelineFallback: readonly Observation[];
  readonly totalCount: number;
  readonly sessionCount: number;
  readonly deleteConfirm: string | null;
  readonly writeBusy: boolean;
  readonly writeError: string | null;
  readonly onClose: () => void;
  readonly onEdit: () => void;
  readonly onDeleteRequest: () => void;
  readonly onDeleteCancel: () => void;
  readonly onDeleteConfirm: () => void;
  readonly onSelectObservation: (obs: Observation) => void;
}

function copyBody(body: string): void {
  void navigator.clipboard
    .writeText(body)
    .then(() => {
      toast.success('Body copied');
    })
    .catch(() => {
      toast.error('Copy failed');
    });
}

function TimelineButton(props: {
  readonly obs: Observation;
  readonly onPick: (obs: Observation) => void;
}): JSX.Element {
  return (
    <FastTip label="Open observation" triggerClass="block w-full">
      <RowButton
        onClick={() => props.onPick(props.obs)}
        aria-label={`Open observation ${props.obs.id}`}
        class="block w-full cursor-pointer truncate px-1 py-1 text-left text-code text-muted hover:text-fg"
      >
        {props.obs.id} · {props.obs.title || '(untitled)'}
      </RowButton>
    </FastTip>
  );
}

export function MemoryDetail(props: MemoryDetailProps): JSX.Element {
  const perms = useRemotePermissions();
  const pick = (obs: Observation): void => {
    props.onSelectObservation(obs);
  };

  return (
    <div class="divide-y divide-card-line">
      <Show
        when={!props.detailLoading}
        fallback={
          <div class="py-2" aria-label="Loading detail">
            <Skeleton variant="line" class="h-4 w-1/2" />
            <Skeleton variant="line" class="mt-1" />
            <Skeleton variant="line" class="mt-1" />
            <Skeleton variant="line" class="mt-1 w-2/3" />
          </div>
        }
      >
        <div class="flex items-start justify-between gap-2 py-2">
          <div class="min-w-0">
            <Badge variant={kindBadge(props.obs.kind).variant}>
              {kindBadge(props.obs.kind).label}
            </Badge>
            <h3 class="mt-1 text-body-strong break-words text-card-fg">
              {props.obs.title || props.obs.id}
            </h3>
            <p class="mt-0.5 text-code text-muted">
              {shortProject(props.obs.project)} · {props.obs.created_at ?? 'undated'}
              <Show when={props.obs.updated_at !== undefined}>
                {' '}
                · updated {props.obs.updated_at}
              </Show>
            </p>
          </div>
          <div class="flex shrink-0 items-center gap-1">
            <FastTip label="Copy body">
              <Button
                size="sm"
                variant="ghost"
                onClick={() => copyBody(props.obs.body)}
                aria-label="Copy body"
              >
                <span class="i-mdi-content-copy size-4" aria-hidden="true" />
              </Button>
            </FastTip>
            <FastTip label="Edit observation">
              <Button
                size="sm"
                variant="ghost"
                disabled={!perms.can(Capability.CapEdit)}
                title={perms.deniedTitle(Capability.CapEdit)}
                onClick={props.onEdit}
                aria-label="Edit observation"
              >
                <span class="i-mdi-pencil-outline size-4" aria-hidden="true" />
              </Button>
            </FastTip>
            <FastTip label="Delete observation">
              <Button
                size="sm"
                variant="ghost"
                onClick={props.onDeleteRequest}
                aria-label="Delete observation"
              >
                <span class="i-mdi-trash-can-outline size-4" aria-hidden="true" />
              </Button>
            </FastTip>
            <FastTip label="Close detail">
              <Button size="sm" variant="ghost" onClick={props.onClose} aria-label="Close detail">
                <span class="i-mdi-close size-4" aria-hidden="true" />
              </Button>
            </FastTip>
          </div>
        </div>

        <div class="flex flex-wrap gap-1 py-1.5">
          <Show when={props.obs.topic_key}>
            {(t) => <Badge variant="neutral">topic:{t()}</Badge>}
          </Show>
          <Show when={props.obs.symbol_id}>
            {(s) => <Badge variant="neutral">sym:{s()}</Badge>}
          </Show>
          <Show when={props.obs.session_id}>
            {(s) => (
              <FastTip label={`sess:${s()}`}>
                <Badge variant="neutral">sess:{s().slice(0, 12)}</Badge>
              </FastTip>
            )}
          </Show>
          <Show when={props.obs.project}>{(p) => <Badge variant="neutral">{p()}</Badge>}</Show>
        </div>

        <div class="py-2">
          <SectionTitle quiet icon="i-mdi-text-box-outline" label="Notes" />
          <Show
            when={props.obs.body.trim() !== ''}
            fallback={<EmptyState variant="compact" title="No body recorded" />}
          >
            <div class="rounded-card border border-card-line bg-card p-3">
              <MarkdownText text={props.obs.body} />
            </div>
          </Show>
        </div>

        <div class="py-2">
          <SectionLabel as="h5">Timeline</SectionLabel>
          <Show
            when={props.timeline}
            fallback={
              <Show
                when={props.timelineGap}
                fallback={<p class="mt-1 text-meta italic">loading timeline…</p>}
              >
                <p class="mt-1 text-meta italic">
                  Backend timeline unavailable — showing recent context.
                </p>
                <div class="mt-1 max-h-32 divide-y divide-card-line overflow-y-auto">
                  <For each={props.timelineFallback}>
                    {(n) => <TimelineButton obs={n} onPick={pick} />}
                  </For>
                </div>
              </Show>
            }
          >
            {(t) => (
              <div class="mt-1 max-h-32 divide-y divide-card-line overflow-y-auto">
                <For each={[...t().before, ...t().after]}>
                  {(n) => <TimelineButton obs={n} onPick={pick} />}
                </For>
              </div>
            )}
          </Show>
        </div>

        <div class="py-1.5">
          <SectionLabel as="h5">Stats</SectionLabel>
          <p class="mt-0.5 text-code text-muted">
            {props.totalCount} observations · {props.sessionCount} sessions
          </p>
        </div>

        <Show when={props.deleteConfirm === props.obs.id}>
          <div class="border-l-2 border-danger/40 py-2 pl-2">
            <p class="text-body-strong text-card-fg">Delete {props.obs.id}?</p>
            <p class="mt-0.5 text-meta">Soft-deletes the observation (fabrik mem delete --id …).</p>
            <Show when={props.writeError}>
              {(e) => <p class="mt-0.5 text-meta text-danger">{e()}</p>}
            </Show>
            <div class="mt-1.5 flex items-center gap-2">
              <Show
                when={props.writeBusy}
                fallback={
                  <>
                    <FastTip label="Cancel delete">
                      <Button size="sm" variant="outline" onClick={props.onDeleteCancel}>
                        Cancel
                      </Button>
                    </FastTip>
                    <FastTip label="Confirm delete observation">
                      <Button size="sm" variant="primary" onClick={props.onDeleteConfirm}>
                        Delete
                      </Button>
                    </FastTip>
                  </>
                }
              >
                <p class="text-meta italic">Deleting…</p>
              </Show>
            </div>
          </div>
        </Show>
      </Show>
    </div>
  );
}
