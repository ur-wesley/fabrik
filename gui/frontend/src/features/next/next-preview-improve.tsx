/**
 * Improve suggestion preview panel for Next triage inbox.
 */

import { Show, type JSX } from 'solid-js';
import type { CanvasImproveItem } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { ActionBarButton, ActionBarGroup, ActionBarSpacer } from '../../components/ui/action-bar';
import { TruncateTooltip } from '../../components/ui/action-tooltip';
import { Badge } from '../../components/ui/badge';
import { SectionLabel } from '../../components/ui/section-label';
import { ActionBar, copyText, DismissButton } from './next-preview-outcome';
import type { TriageSelection } from './triage-model';

export interface ImprovePreviewProps {
  readonly selection: Extract<TriageSelection, { kind: 'improve' }>;
  readonly busy: boolean;
  readonly onAdoptImprove: (item: CanvasImproveItem, createIssue: boolean) => void;
  readonly onOpenImprove: () => void;
  readonly onDismiss: (selection: TriageSelection) => void;
}

function improveLocationLabel(item: CanvasImproveItem): string {
  const file = item.file_path.trim();
  if (file === '') {
    return 'workspace';
  }
  if (item.line_start <= 0) {
    return file;
  }
  if (item.line_end > item.line_start) {
    return `${file}:${item.line_start}-${item.line_end}`;
  }
  return `${file}:${item.line_start}`;
}

function categoryBadgeVariant(
  category: string,
): 'danger' | 'warning' | 'info' | 'purple' | 'default' {
  switch (category.toLowerCase()) {
    case 'security':
      return 'danger';
    case 'performance':
      return 'warning';
    case 'tests':
      return 'info';
    case 'tech-debt':
      return 'purple';
    default:
      return 'default';
  }
}

export function ImprovePreview(props: ImprovePreviewProps): JSX.Element {
  const item = (): CanvasImproveItem => props.selection.item;
  const location = (): string => improveLocationLabel(item());

  return (
    <div class="flex min-h-0 flex-1 flex-col gap-3 overflow-y-auto px-3 py-2.5">
      <div class="flex flex-wrap items-center gap-2">
        <span class="i-mdi-wrench-outline size-4 shrink-0 text-accent-text" aria-hidden="true" />
        <SectionLabel class="flex-1">Improve Suggestion</SectionLabel>
        <Badge variant={categoryBadgeVariant(item().category)}>{item().category}</Badge>
        <Badge variant="default" class="capitalize">
          {item().status}
        </Badge>
      </div>
      <h4 class="m-0 text-body font-semibold leading-snug text-fg">{item().title}</h4>
      <div class="flex min-w-0 items-center gap-1.5 text-code text-muted">
        <span class="i-mdi-file-code-outline size-3.5 shrink-0" aria-hidden="true" />
        <TruncateTooltip title={location()} triggerClass="min-w-0 flex-1 truncate font-mono">
          {location()}
        </TruncateTooltip>
      </div>
      <Show when={item().rationale.trim() !== ''}>
        <p class="whitespace-pre-wrap text-body leading-relaxed text-fg">{item().rationale}</p>
      </Show>
      <Show when={item().code_snippet.trim() !== ''}>
        <pre class="max-h-48 overflow-auto rounded-card border border-card-line bg-card p-2 text-code text-muted">
          {item().code_snippet}
        </pre>
      </Show>
      <ActionBar>
        <ActionBarGroup variant="attached" label="Improve triage actions">
          <ActionBarButton
            label="Adopt as root"
            tooltip="Create root node in graph from improve item"
            icon="i-mdi-source-commit-start"
            variant="primary"
            collapseLabel="never"
            disabled={props.busy}
            onClick={() => props.onAdoptImprove(item(), false)}
          />
          <ActionBarButton
            label="Issue + Root"
            tooltip="Create Fabrik issue and linked graph root"
            icon="i-mdi-playlist-plus"
            variant="secondary"
            collapseLabel="auto"
            disabled={props.busy}
            onClick={() => props.onAdoptImprove(item(), true)}
          />
          <ActionBarButton
            label="Open Improve"
            tooltip="Open in Improve screen"
            icon="i-mdi-open-in-new"
            variant="outline"
            collapseLabel="auto"
            onClick={() => props.onOpenImprove()}
          />
          <Show when={item().file_path.trim() !== ''}>
            <ActionBarButton
              label="Copy path"
              tooltip="Copy file location"
              icon="i-mdi-content-copy"
              variant="ghost"
              collapseLabel="auto"
              onClick={() => copyText(location(), 'Location')}
            />
          </Show>
        </ActionBarGroup>
        <ActionBarSpacer />
        <DismissButton selection={props.selection} busy={props.busy} onDismiss={props.onDismiss} />
      </ActionBar>
    </div>
  );
}
