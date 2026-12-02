import { createEffect, createSignal, Show, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import {
  PopoverBody,
  PopoverContent,
  PopoverHeader,
  PopoverRoot,
  PopoverTrigger,
} from '../../components/ui/popover';
import { SectionLabel } from '../../components/ui/section-label';
import { SegmentedControl } from '../../components/ui/segmented-control';
import { Spinner } from '../../components/ui/spinner';
import type { ACPModelSelection } from '../../lib/use-acp-model-selection';
import type { UseWikiBuild } from './wiki-build-store';
import { requestNavigate, status } from './wiki-ui-store';
import {
  exportWikiSite,
  startWikiAIBuild,
  startWikiQuickBuild,
  WikiModelPicker,
} from './overview-wiki-header-actions';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

type BuildKind = 'ai' | 'quick';
type BuildScope = 'update' | 'replan' | 'fresh';

const exists = (): boolean => status()?.exists === true;
const isStale = (): boolean => exists() && status()?.stale === true;
const needsAttention = (): boolean => !exists() || (isStale() && (status()?.stale_pages ?? 0) > 0);

export interface WikiBuildPopoverProps {
  readonly repo: string;
  readonly acp: ACPModelSelection;
  readonly build: UseWikiBuild;
}

export function WikiBuildPopover(props: WikiBuildPopoverProps): JSX.Element {
  const perms = useRemotePermissions();
  const [open, setOpen] = createSignal(false);
  const [kind, setKind] = createSignal<BuildKind>('ai');
  const [scope, setScope] = createSignal<BuildScope>('update');

  const building = (): boolean => props.build.active();

  createEffect(() => {
    if (props.acp.allProvidersDisabled() && kind() === 'ai') {
      setKind('quick');
    }
  });

  createEffect(() => {
    if (kind() === 'quick' && scope() === 'replan') {
      setScope('update');
    }
  });

  const triggerLabel = (): string => {
    if (building()) {
      const current = props.build.state();
      if (current === null || current.totalPages <= 0) {
        return 'Building…';
      }
      return `Building… ${current.completedPages}/${current.totalPages}`;
    }
    if (!exists()) {
      return 'Generate';
    }
    const stalePages = status()?.stale_pages ?? 0;
    if (status()?.stale === true && stalePages > 0) {
      return `Update · ${stalePages} stale`;
    }
    return 'Rebuild';
  };

  const actionLabel = (): string => {
    if (kind() === 'quick') {
      return scope() === 'fresh' ? 'Quick rebuild (all pages)' : 'Quick build (no AI)';
    }
    if (!exists()) {
      return 'Generate AI Wiki';
    }
    if (scope() === 'replan') {
      return 'Re-plan outline & update';
    }
    if (scope() === 'fresh') {
      return 'Regenerate all pages (fresh)';
    }
    return 'Update AI Wiki';
  };

  const runBuild = (): void => {
    if (building()) {
      return;
    }
    setOpen(false);
    if (kind() === 'quick') {
      void startWikiQuickBuild(props.build, props.repo, scope() === 'fresh');
      return;
    }
    void startWikiAIBuild(props.build, props.acp, props.repo, {
      replan: scope() === 'replan',
      fresh: scope() === 'fresh',
    });
  };

  return (
    <PopoverRoot open={open()} onOpenChange={setOpen} placement="bottom-end" gutter={6} flip>
      <PopoverTrigger
        as={Button}
        variant={needsAttention() || building() ? 'primary' : 'secondary'}
        size="sm"
        disabled={building() || !perms.can(Capability.CapRun)}
        title={perms.deniedTitle(Capability.CapRun)}
        data-testid="wiki-build-trigger"
        aria-label="Build wiki options"
      >
        <Show
          when={building()}
          fallback={<span class="i-mdi-sparkles size-3.5" aria-hidden="true" />}
        >
          <Spinner size="sm" />
        </Show>
        <span>{triggerLabel()}</span>
        <span class="i-mdi-chevron-down size-3.5 opacity-75" aria-hidden="true" />
      </PopoverTrigger>

      <PopoverContent
        size="md"
        onInteractOutside={(e) => {
          if (
            e.target instanceof Element &&
            /* guard-allow no-role-widgets: selector string probes nested dialog/listbox, not a widget role */ e.target.closest(
              '[role="dialog"], [role="listbox"]',
            ) !== null
          ) {
            e.preventDefault();
          }
        }}
      >
        <PopoverHeader title="Build Wiki" />
        <PopoverBody class="flex flex-col gap-3">
          <div class="flex flex-col gap-1.5">
            <SectionLabel>Kind</SectionLabel>
            <SegmentedControl
              size="sm"
              fullWidth
              aria-label="Wiki build kind"
              value={kind()}
              onChange={(next) => {
                if (next === 'ai' || next === 'quick') {
                  setKind(next);
                }
              }}
              options={[
                { value: 'ai', label: 'AI Wiki' },
                { value: 'quick', label: 'Quick (No AI)' },
              ]}
            />
          </div>

          <div class="flex flex-col gap-1.5">
            <SectionLabel>Scope</SectionLabel>
            <SegmentedControl
              size="sm"
              fullWidth
              aria-label="Wiki build scope"
              value={scope()}
              onChange={(next) => {
                if (next === 'update' || next === 'replan' || next === 'fresh') {
                  setScope(next);
                }
              }}
              options={
                kind() === 'ai'
                  ? [
                      { value: 'update', label: 'Update' },
                      { value: 'replan', label: 'Re-plan' },
                      { value: 'fresh', label: 'Fresh' },
                    ]
                  : [
                      { value: 'update', label: 'Update' },
                      { value: 'fresh', label: 'Fresh' },
                    ]
              }
            />
          </div>

          <Show when={kind() === 'ai'}>
            <div class="flex flex-col gap-1.5">
              <SectionLabel>Model</SectionLabel>
              <div class="w-full">
                <WikiModelPicker acp={props.acp} disabled={building()} fullWidth />
              </div>
            </div>
          </Show>

          <Button
            variant="primary"
            size="sm"
            disabled={building()}
            data-testid="wiki-build-run"
            onClick={runBuild}
            class="w-full justify-center"
          >
            <span
              class={
                kind() === 'ai'
                  ? 'i-mdi-sparkles size-3.5'
                  : 'i-mdi-lightning-bolt-outline size-3.5'
              }
              aria-hidden="true"
            />
            <span>{actionLabel()}</span>
          </Button>

          <div class="flex items-center justify-between gap-2 border-t border-line pt-2">
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                setOpen(false);
                void exportWikiSite(props.repo);
              }}
              class="h-7 px-2 text-meta text-muted hover:text-fg"
            >
              <span class="i-mdi-export-variant size-3.5" aria-hidden="true" />
              <span>Export site</span>
            </Button>
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                setOpen(false);
                requestNavigate('llms');
              }}
              class="h-7 px-2 font-mono text-meta text-muted hover:text-fg"
            >
              <span>llms.txt</span>
            </Button>
          </div>
        </PopoverBody>
      </PopoverContent>
    </PopoverRoot>
  );
}
