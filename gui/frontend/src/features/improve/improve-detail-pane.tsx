import { Show, type JSX } from 'solid-js';
import {
  ActionBar,
  ActionBarButton,
  ActionBarGroup,
  ActionBarSpacer,
} from '../../components/ui/action-bar';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { SectionLabel } from '../../components/ui/section-label';
import type { CanvasImproveItem } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { rangeLabel } from './use-improve-controller';
import { EmptyState } from '../../components/ui/empty-state';

const STATUS_LABELS: Record<string, string> = {
  open: 'open',
  imported: 'imported',
  dismissed: 'dismissed',
};

export interface ImproveDetailPaneProps {
  readonly selected: CanvasImproveItem | null;
  readonly actingId: string | null;
  readonly onImport: (item: CanvasImproveItem, createIssue: boolean) => void;
  readonly onDismiss: (item: CanvasImproveItem) => void;
  readonly onDelete: (item: CanvasImproveItem) => void;
  readonly onUndoDismiss: (item: CanvasImproveItem) => void;
}

export function ImproveDetailPane(props: ImproveDetailPaneProps): JSX.Element {
  return (
    <section aria-label="Improve detail" class="flex h-full min-h-0 flex-col surface-workspace">
      <Show
        when={props.selected}
        fallback={
          <div class="flex flex-1 flex-col items-center justify-center gap-1 px-4 text-center text-muted">
            <span class="i-mdi-text-box-search-outline size-8 opacity-60" aria-hidden="true" />
            <p class="text-meta">Select a suggestion to inspect the code location and rationale.</p>
          </div>
        }
      >
        {(item) => (
          <div class="flex min-h-0 flex-1 flex-col">
            <div class="flex shrink-0 flex-col gap-1.5 border-b border-line-subtle px-3 py-2.5">
              <div class="flex items-center gap-1.5">
                <Badge variant="purple" class="shrink-0 capitalize">
                  {item().category}
                </Badge>
                <FastTip label={STATUS_LABELS[item().status] ?? item().status}>
                  <Badge variant="neutral" class="shrink-0">
                    {STATUS_LABELS[item().status] ?? item().status}
                  </Badge>
                </FastTip>
                <TruncateTooltip
                  title={item().title}
                  triggerClass="min-w-0 flex-1 truncate text-body-strong text-fg"
                >
                  {item().title}
                </TruncateTooltip>
              </div>
              <TruncateTooltip
                title={rangeLabel(item())}
                triggerClass="tnum truncate text-code text-muted"
              >
                {rangeLabel(item())}
              </TruncateTooltip>
            </div>
            <div class="min-h-0 flex-1 overflow-y-auto px-3 py-2">
              <SectionLabel class="mb-1">Code location</SectionLabel>
              <Show
                when={item().code_snippet.trim() !== ''}
                fallback={<EmptyState variant="compact" title="No code snippet available" />}
              >
                <pre class="overflow-x-auto rounded-control border border-line bg-raised p-3 text-code leading-relaxed text-fg">
                  {item().code_snippet}
                </pre>
              </Show>
              <SectionLabel class="mb-1 mt-3">Rationale</SectionLabel>
              <p class="text-sm leading-relaxed text-fg">{item().rationale}</p>
            </div>
            <ActionBar
              variant="footer"
              density="md"
              compactBelow={440}
              aria-label="Improve suggestion actions"
              class="border-card-line bg-transparent"
            >
              <ActionBarGroup variant="attached" label="Adopt suggestion">
                <ActionBarButton
                  label="Adopt as root node in Graph"
                  tooltip="Adopt as root node in Graph"
                  icon="i-mdi-source-commit-start"
                  variant="primary"
                  collapseLabel="never"
                  disabled={props.actingId === item().id}
                  onClick={() => props.onImport(item(), false)}
                />
                <ActionBarButton
                  label="As Fabrik issue + root node"
                  tooltip="As Fabrik issue + root node"
                  icon="i-mdi-checkbox-marked-outline"
                  variant="secondary"
                  collapseLabel="never"
                  disabled={props.actingId === item().id}
                  onClick={() => props.onImport(item(), true)}
                />
              </ActionBarGroup>
              <ActionBarSpacer />
              <ActionBarGroup variant="attached" label="Manage suggestion">
                <ActionBarButton
                  label="Dismiss"
                  tooltip="Dismiss improve item"
                  icon="i-mdi-close"
                  variant="ghost"
                  collapseLabel="auto"
                  disabled={props.actingId === item().id}
                  onClick={() => props.onDismiss(item())}
                  class="text-muted hover:text-danger"
                />
                <ActionBarButton
                  label={`Delete improve item ${item().id}`}
                  tooltip={`Delete improve item ${item().id}`}
                  icon="i-mdi-trash-can-outline"
                  variant="ghost"
                  collapseLabel="always"
                  disabled={props.actingId === item().id}
                  onClick={() => props.onDelete(item())}
                  aria-label={`Delete improve item ${item().id}`}
                  class="text-muted hover:text-danger"
                />
                <Show when={item().status === 'dismissed'}>
                  <ActionBarButton
                    label="Undo"
                    tooltip="Undo dismiss"
                    icon="i-mdi-undo"
                    variant="ghost"
                    collapseLabel="auto"
                    onClick={() => props.onUndoDismiss(item())}
                  />
                </Show>
              </ActionBarGroup>
            </ActionBar>
          </div>
        )}
      </Show>
    </section>
  );
}
