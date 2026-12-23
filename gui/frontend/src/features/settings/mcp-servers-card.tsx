import { For, Show, createEffect, createSignal, onCleanup, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import type { MCPToolInfo } from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import { TruncateTip } from '../../components/ui/action-tooltip';
import { Badge, type BadgeVariant } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import { Checkbox } from '../../components/ui/checkbox';
import { IconButton } from '../../components/ui/icon-button';
import { Spinner } from '../../components/ui/spinner';
import { api } from '../../lib/api';
import { queryClient } from '../../lib/query-client';
import { cn } from '../../lib/utils';
import type { CanvasChatMCPStatus } from '../../types/canvas';
import type { MCPHostRegistration } from '../../types/workspace';
import { HighlightText, searchRowClass, useSettingsSearch } from './settings-highlight';
import { matchesSearchQuery } from './settings-search';
import { GroupLabel, SettingCard } from './settings-ui';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

function isRepoScopedHost(app: string): boolean {
  return app === 'opencode' || app === 't3code';
}

export interface McpServersCardProps {
  readonly repoPath?: string | null;
  /** False pauses the repo probes while Settings is not on screen. Defaults to true. */
  readonly active?: boolean;
}

function serverStatusBadge(server: CanvasChatMCPStatus): {
  readonly variant: BadgeVariant;
  readonly label: string;
} {
  if (server.repo_local === true && server.probe_state === 'untrusted') {
    return { variant: 'warning', label: 'untrusted' };
  }
  if (!server.enabled && server.available) {
    return { variant: 'neutral', label: 'off in config' };
  }
  if (server.available) {
    return { variant: 'success', label: 'connected' };
  }
  return { variant: 'danger', label: 'unavailable' };
}

export function McpServersCard(props: McpServersCardProps): JSX.Element {
  const perms = useRemotePermissions();
  const [local] = splitProps(props, ['repoPath', 'active']);
  const search = useSettingsSearch();

  const [servers, setServers] = createSignal<readonly CanvasChatMCPStatus[]>([]);
  const [warnings, setWarnings] = createSignal<readonly string[]>([]);
  const [serversLoading, setServersLoading] = createSignal(false);
  const [serversError, setServersError] = createSignal<string | null>(null);
  const [rechecking, setRechecking] = createSignal(false);

  const [expandedTools, setExpandedTools] = createSignal<Readonly<Record<string, boolean>>>({});
  const [toolsLoading, setToolsLoading] = createSignal<Readonly<Record<string, boolean>>>({});
  const [toolsByServer, setToolsByServer] = createSignal<
    Readonly<Record<string, readonly MCPToolInfo[]>>
  >({});
  const [toolErrors, setToolErrors] = createSignal<Readonly<Record<string, string>>>({});

  const [hosts, setHosts] = createSignal<readonly MCPHostRegistration[]>([]);
  const [hostsLoading, setHostsLoading] = createSignal(false);
  const [hostsError, setHostsError] = createSignal<string | null>(null);
  const [selectedApps, setSelectedApps] = createSignal<Readonly<Record<string, boolean>>>({});
  const [registering, setRegistering] = createSignal(false);

  const repo = (): string => (local.repoPath ?? '').trim();
  const visible = (): boolean => local.active !== false;

  // Read-only probes: cached for half a minute so a hidden or revisited pane does not re-ask.
  const READ_STALE_MS = 30_000;

  // Late replies from an earlier probe (or from an unmounted card) must not overwrite state.
  let disposed = false;
  let serversSeq = 0;
  let hostsSeq = 0;

  onCleanup(() => {
    disposed = true;
  });

  const loadServers = async (): Promise<void> => {
    const seq = ++serversSeq;
    setServersLoading(true);
    setServersError(null);
    const res = await queryClient.fetchQuery({
      queryKey: ['settings', 'mcp-session-tools', repo()] as const,
      queryFn: () => api.canvasChatGetSessionTools('', repo()),
      staleTime: READ_STALE_MS,
    });
    if (disposed || seq !== serversSeq) {
      return;
    }
    setServersLoading(false);
    if (res.isErr()) {
      setServersError(res.error.message);
      setServers([]);
      setWarnings([]);
      return;
    }
    setServers(res.value.mcp ?? []);
    setWarnings(res.value.discovery_warnings ?? []);
  };

  const loadHosts = async (): Promise<void> => {
    const seq = ++hostsSeq;
    setHostsLoading(true);
    setHostsError(null);
    const res = await queryClient.fetchQuery({
      queryKey: ['settings', 'mcp-host-status', repo()] as const,
      queryFn: () => api.getMCPHostStatus(repo()),
      staleTime: READ_STALE_MS,
    });
    if (disposed || seq !== hostsSeq) {
      return;
    }
    setHostsLoading(false);
    if (res.isErr()) {
      setHostsError(res.error.message);
      setHosts([]);
      return;
    }
    setHosts(res.value);
    setSelectedApps((prev) => {
      if (Object.keys(prev).length > 0) {
        return prev;
      }
      const next: Record<string, boolean> = {};
      for (const host of res.value) {
        if (!host.registered && (!isRepoScopedHost(host.app) || repo() !== '')) {
          next[host.app] = true;
        }
      }
      return next;
    });
  };

  // Repo switches are deferred while Settings is hidden: the tracked `active` flag re-runs this
  // effect when the pane is shown again, so the newest repo still loads then.
  createEffect(() => {
    repo();
    if (!visible()) {
      return;
    }
    void loadServers();
    void loadHosts();
  });

  const handleRecheckAll = async (): Promise<void> => {
    if (rechecking()) {
      return;
    }
    setRechecking(true);
    setServersError(null);
    const res = await api.canvasChatRecheckSessionMCP('', repo(), '');
    setRechecking(false);
    if (res.isErr()) {
      setServersError(res.error.message);
      toast.error(res.error.message);
      return;
    }
    setServers(res.value.mcp ?? []);
    setWarnings(res.value.discovery_warnings ?? []);
    setToolsByServer({});
    toast.success('Rechecked all MCP servers');
  };

  const toggleServerTools = async (serverName: string): Promise<void> => {
    const nextOpen = !expandedTools()[serverName];
    setExpandedTools((prev) => ({ ...prev, [serverName]: nextOpen }));
    if (!nextOpen || toolsByServer()[serverName] !== undefined || toolsLoading()[serverName]) {
      return;
    }
    setToolsLoading((prev) => ({ ...prev, [serverName]: true }));
    setToolErrors((prev) => {
      const next = { ...prev };
      delete next[serverName];
      return next;
    });
    const res = await api.canvasListMCPTools(repo(), serverName);
    setToolsLoading((prev) => ({ ...prev, [serverName]: false }));
    if (res.isErr()) {
      setToolErrors((prev) => ({ ...prev, [serverName]: res.error.message }));
      return;
    }
    setToolsByServer((prev) => ({ ...prev, [serverName]: res.value }));
  };

  const selectedAppList = (): string[] =>
    hosts()
      .filter((h) => selectedApps()[h.app] === true)
      .map((h) => h.app);

  const handleRegisterSelected = async (): Promise<void> => {
    const picked = selectedAppList();
    if (picked.length === 0 || registering()) {
      return;
    }
    setRegistering(true);
    setHostsError(null);
    const res = await api.registerFabrikMCP(picked, repo());
    setRegistering(false);
    if (res.isErr()) {
      setHostsError(res.error.message);
      toast.error(res.error.message);
      return;
    }
    setHosts(res.value);
    toast.success(`Registered fabrik MCP in ${picked.join(', ')}`);
  };

  const sectionMatchServers = (): boolean =>
    search.query().trim() !== '' &&
    matchesSearchQuery(
      search.query(),
      'Discovered MCP Servers',
      'mcp',
      'tools',
      'recheck',
      'repo-local',
    );

  const sectionMatchHosts = (): boolean =>
    search.query().trim() !== '' &&
    matchesSearchQuery(
      search.query(),
      'IDE & Harness MCP Registration',
      'cursor',
      'opencode',
      'antigravity',
      'gemini',
      'deepseek',
      'register',
    );

  return (
    <>
      <div class="mt-6" data-search-match={sectionMatchServers() ? 'true' : undefined}>
        <div class="mb-2 flex items-center justify-between gap-2">
          <GroupLabel>Discovered MCP Servers</GroupLabel>
          <Button
            type="button"
            size="sm"
            variant="secondary"
            disabled={rechecking() || serversLoading()}
            onClick={() => void handleRecheckAll()}
          >
            <Show when={!rechecking()} fallback={<Spinner size="xs" />}>
              <span class="i-mdi-refresh size-3.5" aria-hidden="true" />
            </Show>
            <span>Recheck all</span>
          </Button>
        </div>

        <Show when={warnings().length > 0}>
          <div
            role="alert"
            class="mb-2 flex flex-col gap-0.5 rounded-card border border-warning/30 bg-warning/10 px-3 py-2 text-meta text-fg"
          >
            <span class="font-medium text-warning">Config discovery warnings</span>
            <For each={warnings()}>
              {(warn) => <span class="text-code text-muted">{warn}</span>}
            </For>
          </div>
        </Show>

        <Show when={serversError() !== null}>
          <p role="alert" class="mb-2 text-meta text-danger">
            {serversError() ?? ''}
          </p>
        </Show>

        <SettingCard>
          <Show
            when={!serversLoading() || servers().length > 0}
            fallback={
              <div class="flex items-center gap-2 px-4 py-3 text-meta text-muted">
                <Spinner size="xs" />
                <span>Discovering MCP servers…</span>
              </div>
            }
          >
            <Show
              when={servers().length > 0}
              fallback={
                <p class="px-4 py-3 text-meta text-muted">No MCP servers configured yet.</p>
              }
            >
              <ul class="divide-y divide-line">
                <For each={servers()}>
                  {(server) => {
                    const badge = (): ReturnType<typeof serverStatusBadge> =>
                      serverStatusBadge(server);
                    const isOpen = (): boolean => expandedTools()[server.name] === true;
                    const rowMatch = (): boolean =>
                      search.query().trim() !== '' &&
                      matchesSearchQuery(
                        search.query(),
                        server.name,
                        server.source,
                        server.config_path ?? '',
                      );
                    return (
                      <li
                        data-search-match={rowMatch() ? 'true' : undefined}
                        class={cn(
                          'flex flex-col gap-1.5 px-4 py-2.5',
                          searchRowClass(search.query(), rowMatch()),
                        )}
                      >
                        <div class="flex items-center justify-between gap-2">
                          <div class="min-w-0 flex-1">
                            <div class="flex flex-wrap items-center gap-1.5">
                              <span class="font-mono text-meta font-medium text-fg">
                                <HighlightText text={server.name} />
                              </span>
                              <Badge variant={badge().variant}>{badge().label}</Badge>
                              <Show when={server.repo_local === true}>
                                <Badge variant="warning">repo-local</Badge>
                              </Show>
                              <Badge variant="neutral">{server.transport || 'stdio'}</Badge>
                            </div>
                            <div class="mt-0.5 flex flex-wrap items-center gap-2 text-code text-muted">
                              <span>{server.source}</span>
                              <Show when={(server.config_path ?? '') !== ''}>
                                <TruncateTip
                                  title={server.config_path ?? ''}
                                  triggerClass="max-w-md truncate font-mono text-code text-muted"
                                >
                                  {server.config_path ?? ''}
                                </TruncateTip>
                              </Show>
                            </div>
                            <Show when={(server.error ?? '') !== ''}>
                              <p class="mt-0.5 text-code text-danger">{server.error}</p>
                            </Show>
                          </div>

                          <IconButton
                            label={
                              isOpen()
                                ? `Hide tools for ${server.name}`
                                : `Inspect tools for ${server.name}`
                            }
                            aria-label={`Inspect tools for ${server.name}`}
                            aria-expanded={isOpen()}
                            onClick={() => void toggleServerTools(server.name)}
                          >
                            <span
                              class={cn(
                                'size-4 transition-transform',
                                isOpen() ? 'i-mdi-chevron-up' : 'i-mdi-chevron-down',
                              )}
                              aria-hidden="true"
                            />
                          </IconButton>
                        </div>

                        <Show when={isOpen()}>
                          <div class="ml-2 border-l border-line-subtle pl-3">
                            <Show when={toolsLoading()[server.name] === true}>
                              <div class="flex items-center gap-1.5 py-1 text-code text-muted">
                                <Spinner size="xs" />
                                <span>Loading tools…</span>
                              </div>
                            </Show>
                            <Show when={toolErrors()[server.name] !== undefined}>
                              <p class="py-1 text-code text-danger">{toolErrors()[server.name]}</p>
                            </Show>
                            <Show when={toolsByServer()[server.name]}>
                              {(list) => (
                                <Show
                                  when={list().length > 0}
                                  fallback={
                                    <p class="py-1 text-code text-muted">No tools advertised</p>
                                  }
                                >
                                  <ul class="flex max-h-40 flex-col gap-1 overflow-y-auto py-1">
                                    <For each={list()}>
                                      {(tool) => (
                                        <li class="flex items-center justify-between gap-2 text-code">
                                          <TruncateTip
                                            title={tool.description || tool.name}
                                            triggerClass="min-w-0 truncate font-mono text-fg"
                                          >
                                            {tool.name}
                                          </TruncateTip>
                                          <div class="flex shrink-0 items-center gap-1">
                                            <Show when={(tool.resource_uri ?? '') !== ''}>
                                              <Badge variant="info">UI</Badge>
                                            </Show>
                                            <Badge variant={tool.read_only ? 'success' : 'warning'}>
                                              {tool.read_only ? 'read' : 'write'}
                                            </Badge>
                                          </div>
                                        </li>
                                      )}
                                    </For>
                                  </ul>
                                </Show>
                              )}
                            </Show>
                          </div>
                        </Show>
                      </li>
                    );
                  }}
                </For>
              </ul>
            </Show>
          </Show>
        </SettingCard>
      </div>

      <div class="mt-6" data-search-match={sectionMatchHosts() ? 'true' : undefined}>
        <div class="mb-2 flex items-center justify-between gap-2">
          <GroupLabel>IDE &amp; Harness MCP Registration</GroupLabel>
          <Button
            type="button"
            size="sm"
            variant="primary"
            disabled={
              registering() ||
              selectedAppList().length === 0 ||
              !perms.can(Capability.CapMachineSetup)
            }
            title={perms.deniedTitle(Capability.CapMachineSetup)}
            onClick={() => void handleRegisterSelected()}
          >
            <Show when={!registering()} fallback={<Spinner size="xs" />}>
              <span class="i-mdi-puzzle-plus-outline size-3.5" aria-hidden="true" />
            </Show>
            <span>Register fabrik MCP</span>
          </Button>
        </div>

        <Show when={hostsError() !== null}>
          <p role="alert" class="mb-2 text-meta text-danger">
            {hostsError() ?? ''}
          </p>
        </Show>

        <SettingCard>
          <Show
            when={!hostsLoading() || hosts().length > 0}
            fallback={
              <div class="flex items-center gap-2 px-4 py-3 text-meta text-muted">
                <Spinner size="xs" />
                <span>Inspecting IDE configs…</span>
              </div>
            }
          >
            <ul class="divide-y divide-line">
              <For each={hosts()}>
                {(host) => {
                  const hostMatch = (): boolean =>
                    search.query().trim() !== '' &&
                    matchesSearchQuery(search.query(), host.label, host.app, host.config_path);
                  return (
                    <li
                      data-search-match={hostMatch() ? 'true' : undefined}
                      class={cn(
                        'flex items-center justify-between gap-3 px-4 py-2.5',
                        searchRowClass(search.query(), hostMatch()),
                      )}
                    >
                      <div class="min-w-0 flex-1">
                        <Checkbox
                          size="sm"
                          checked={selectedApps()[host.app] === true}
                          disabled={isRepoScopedHost(host.app) && repo() === ''}
                          onChange={(checked) =>
                            setSelectedApps((prev) => ({ ...prev, [host.app]: checked }))
                          }
                          label={
                            <span class="inline-flex flex-wrap items-center gap-1.5">
                              <span class="text-meta font-medium text-fg">
                                <HighlightText text={host.label} />
                              </span>
                              <Badge variant={host.registered ? 'success' : 'neutral'}>
                                {host.registered ? 'Registered' : 'Not registered'}
                              </Badge>
                              <Badge variant="neutral">{host.scope}</Badge>
                            </span>
                          }
                        />
                        <p class="mt-0.5 pl-6 font-mono text-code text-muted">{host.config_path}</p>
                        <Show when={(host.error ?? '') !== ''}>
                          <p class="mt-0.5 pl-6 text-code text-warning">{host.error}</p>
                        </Show>
                      </div>
                    </li>
                  );
                }}
              </For>
            </ul>
          </Show>
        </SettingCard>
      </div>
    </>
  );
}
