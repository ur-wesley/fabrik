import { For, Show, splitProps, type JSX } from 'solid-js';
import { TruncateTip } from '../../components/ui/action-tooltip';
import { Badge, type BadgeVariant } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { Checkbox } from '../../components/ui/checkbox';
import { Spinner } from '../../components/ui/spinner';
import { cn } from '../../lib/utils';
import type { MCPConfigStatus } from '../../types/canvas';
import { HighlightText, searchRowClass, useSettingsSearch } from './settings-highlight';
import { matchesSearchQuery } from './settings-search';

const TARGET_LABELS: Readonly<Record<string, string>> = {
  project_mcp_json: '.mcp.json (T3 Code & Claude)',
  project_opencode_json: 'opencode.json',
  project_cursor_mcp_json: '.cursor/mcp.json',
  claude_user: 'Claude Code (user)',
  cursor_user: 'Cursor (user)',
  opencode_user: 'OpenCode (user)',
};

function targetLabel(kind: string): string {
  return TARGET_LABELS[kind] ?? kind;
}

function configStatusBadge(cfg: MCPConfigStatus): {
  readonly variant: BadgeVariant;
  readonly label: string;
} {
  if ((cfg.error ?? '').trim() !== '') {
    return { variant: 'danger', label: 'Error' };
  }
  if (cfg.wired) {
    return { variant: 'success', label: 'Wired' };
  }
  return { variant: 'neutral', label: 'Not wired' };
}

export interface T3McpConfigListProps {
  readonly configs: readonly MCPConfigStatus[];
  readonly repoPath: string;
  readonly selectedTargets: Readonly<Record<string, boolean>>;
  readonly checkedCount: number;
  readonly canSetup: boolean;
  readonly busy: boolean;
  readonly wiring: boolean;
  readonly hasCheckedProjectWithoutRepo: boolean;
  readonly wireSelectedDisabledTitle: string | undefined;
  readonly onToggleTarget: (kind: string, checked: boolean) => void;
  readonly onWireSelected: () => void;
}

/**
 * Config target rows (project + user MCP files) with multi-select checkboxes,
 * scope/wiring badges, and the "Wire selected" batch action.
 */
export function T3McpConfigList(props: T3McpConfigListProps): JSX.Element {
  const [local] = splitProps(props, [
    'configs',
    'repoPath',
    'selectedTargets',
    'checkedCount',
    'canSetup',
    'busy',
    'wiring',
    'hasCheckedProjectWithoutRepo',
    'wireSelectedDisabledTitle',
    'onToggleTarget',
    'onWireSelected',
  ]);
  const search = useSettingsSearch();

  return (
    <>
      <div class="border-b border-line px-4 py-2.5">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span class="text-body-strong text-fg">Config targets</span>
          <Show when={local.checkedCount > 0}>
            <Button
              type="button"
              size="sm"
              variant="secondary"
              disabled={!local.canSetup || local.busy || local.hasCheckedProjectWithoutRepo}
              title={local.wireSelectedDisabledTitle}
              onClick={() => local.onWireSelected()}
              data-testid="t3-mcp-wire-selected-btn"
            >
              <Show when={!local.wiring} fallback={<Spinner size="xs" />}>
                <span class="i-mdi-check-all size-3.5" aria-hidden="true" />
              </Show>
              <span>Wire selected ({local.checkedCount})</span>
            </Button>
          </Show>
        </div>
      </div>

      <Show
        when={local.configs.length > 0}
        fallback={
          <p class="border-b border-line px-4 py-3 text-meta text-muted">
            No MCP config targets available.
          </p>
        }
      >
        <ul class="divide-y divide-line border-b border-line">
          <For each={local.configs}>
            {(cfg) => {
              const badge = (): ReturnType<typeof configStatusBadge> => configStatusBadge(cfg);
              const label = (): string => targetLabel(cfg.kind);
              const rowMatch = (): boolean =>
                search.query().trim() !== '' &&
                matchesSearchQuery(search.query(), label(), cfg.kind, cfg.path, cfg.scope);
              const projectUnavailable = (): boolean =>
                cfg.scope === 'project' && local.repoPath === '';
              return (
                <li
                  data-testid={`t3-mcp-target-${cfg.kind}`}
                  data-search-match={rowMatch() ? 'true' : undefined}
                  class={cn(
                    'flex flex-col gap-1 px-4 py-2.5',
                    searchRowClass(search.query(), rowMatch()),
                  )}
                >
                  <div class="flex flex-wrap items-center justify-between gap-2">
                    <Checkbox
                      size="sm"
                      checked={local.selectedTargets[cfg.kind] === true}
                      disabled={!local.canSetup || local.wiring || projectUnavailable()}
                      onChange={(checked) => local.onToggleTarget(cfg.kind, checked)}
                      label={
                        <span class="inline-flex flex-wrap items-center gap-1.5">
                          <span class="text-meta font-medium text-fg">
                            <HighlightText text={label()} />
                          </span>
                          <Badge variant="neutral">{cfg.scope}</Badge>
                          <Badge variant={badge().variant}>{badge().label}</Badge>
                        </span>
                      }
                    />
                  </div>
                  <div class="pl-6">
                    <TruncateTip
                      title={cfg.path}
                      triggerClass="block max-w-full truncate font-mono text-code text-muted"
                    >
                      {cfg.path}
                    </TruncateTip>
                    <Show when={(cfg.error ?? '').trim() !== ''}>
                      <p class="mt-0.5 text-code text-danger">{cfg.error}</p>
                    </Show>
                  </div>
                </li>
              );
            }}
          </For>
        </ul>
      </Show>
    </>
  );
}
