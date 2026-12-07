import { type JSX, Show } from 'solid-js';
import { DockedPanelHeader, DockedPanelTitle } from '../../components/layout/docked-panel';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { Input } from '../../components/ui/input';
import { FastTip } from '../../components/ui/action-tooltip';
import { formatIssueStatusLabel } from './issue-form-model';
import type { IssueDetail } from '../../types/issue';
import { useRemotePermissions } from '../../features/environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';
import { WorkingChip } from './working-chip';

export interface DetailModalHeaderProps {
  readonly detail: IssueDetail;
  readonly parentId: string;
  readonly isClosed: boolean;
  readonly copied: boolean;
  readonly editing: boolean;
  readonly draftTitle: string;
  readonly navBusy: boolean;
  readonly navError: string | null;
  readonly workingName?: string | null;
  readonly workingRunning?: boolean;
  readonly onOpenRun?: () => void;
  readonly onNavigate: (id: string) => void;
  readonly onCopyId: (id: string) => void;
  readonly onBeginEdit: () => void;
  readonly onCancelEdit: () => void;
  readonly onDraftTitleChange: (value: string) => void;
  readonly onClose: () => void;
}

export function DetailModalHeader(props: DetailModalHeaderProps): JSX.Element {
  const perms = useRemotePermissions();
  return (
    <DockedPanelHeader
      onClose={props.onClose}
      closeLabel="Close issue detail"
      class="px-4 pb-2.5 pt-3"
    >
      <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
        <Show when={props.parentId !== ''}>
          <FastTip label="Open parent ticket">
            <Button
              variant="ghost"
              size="sm"
              onClick={() => props.onNavigate(props.parentId)}
              class="h-auto gap-0.5 px-1 py-0 text-code font-semibold hover:underline"
            >
              <span class="i-mdi-arrow-top-right mr-0.5 inline-block size-3" aria-hidden="true" />
              {props.parentId}
            </Button>
          </FastTip>
        </Show>
        <span class="text-code font-semibold text-muted">{props.detail.id}</span>
        <FastTip label={props.copied ? 'Copied to clipboard!' : 'Copy issue ID'}>
          <IconButton
            icon={props.copied ? 'i-mdi-check' : 'i-mdi-content-copy'}
            label="Copy issue ID"
            tooltip={false}
            variant="ghost"
            size="sm"
            onClick={() => props.onCopyId(props.detail.id)}
          />
        </FastTip>
        <Badge variant="purple" class="capitalize">
          {props.detail.kind}
        </Badge>
        <Badge variant={props.isClosed ? 'neutral' : 'info'}>
          {formatIssueStatusLabel(props.detail.status)}
        </Badge>
        <Show when={props.detail.ready === true}>
          <Badge variant="success">Ready</Badge>
        </Show>
        <Show when={props.workingName !== undefined && props.workingName !== null}>
          <WorkingChip
            name={props.workingName ?? ''}
            running={props.workingRunning ?? true}
            detail="Open live run in Tracker"
            onOpen={props.onOpenRun}
          />
        </Show>
        <div class="ml-auto">
          <Show
            when={props.editing}
            fallback={
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={!perms.can(Capability.CapEdit)}
                title={perms.deniedTitle(Capability.CapEdit)}
                onClick={() => props.onBeginEdit()}
                class="h-6 px-2 text-meta"
              >
                <span class="i-mdi-pencil-outline size-3.5" aria-hidden="true" />
                <span>Edit</span>
              </Button>
            }
          >
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => props.onCancelEdit()}
              class="h-6 px-2 text-meta"
            >
              Cancel edit
            </Button>
          </Show>
        </div>
      </div>
      <Show
        when={props.editing}
        fallback={
          <DockedPanelTitle class="mt-1 text-heading leading-snug">
            {props.detail.title}
          </DockedPanelTitle>
        }
      >
        <Input
          aria-label="Edit title"
          value={props.draftTitle}
          onInput={(e) => props.onDraftTitleChange(e.currentTarget.value)}
          class="mt-1.5 h-8 text-heading"
        />
      </Show>
      <Show when={props.navBusy}>
        <p class="mt-1 text-meta italic text-muted">loading issue…</p>
      </Show>
      <Show when={props.navError !== null}>
        <p role="alert" class="mt-1 text-meta text-danger">
          {props.navError ?? ''}
        </p>
      </Show>
    </DockedPanelHeader>
  );
}
