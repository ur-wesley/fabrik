import { For, Show, splitProps, type JSX } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import type { AgentMcpServer, McpGatewayServer, McpStartupFailure } from '../../types/canvas';

function isFabrikServerName(name: string): boolean {
  return name.trim().toLowerCase() === 'fabrik';
}

export interface T3McpLiveServersProps {
  readonly engineReachable: boolean;
  readonly gatewayEnabled: boolean;
  readonly agentServers: readonly AgentMcpServer[];
  readonly gatewayServers: readonly McpGatewayServer[];
  readonly startupFailures: readonly McpStartupFailure[];
}

/**
 * Live T3 engine MCP inspection section: startup failures, agent MCP servers,
 * and MCP gateway servers.
 */
export function T3McpLiveServers(props: T3McpLiveServersProps): JSX.Element {
  const [local] = splitProps(props, [
    'engineReachable',
    'gatewayEnabled',
    'agentServers',
    'gatewayServers',
    'startupFailures',
  ]);

  return (
    <div class="px-4 py-3" data-testid="t3-mcp-live-section">
      <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
        <span class="text-body-strong text-fg">Live T3 Engine MCP Servers</span>
        <Show when={local.gatewayEnabled}>
          <Badge variant="info">MCP gateway</Badge>
        </Show>
      </div>

      <Show
        when={local.engineReachable}
        fallback={
          <p class="text-meta text-muted" data-testid="t3-mcp-engine-offline">
            Live T3 server inspection is available once T3 Code is running.
          </p>
        }
      >
        <Show when={local.startupFailures.length > 0}>
          <div
            role="alert"
            data-testid="t3-mcp-startup-failures"
            class="mb-3 flex flex-col gap-1.5 rounded-control border border-danger/30 bg-danger/10 px-3 py-2 text-meta"
          >
            <span class="font-medium text-danger">MCP startup failures</span>
            <For each={local.startupFailures}>
              {(failure) => (
                <div class="flex flex-col gap-0.5 text-code">
                  <div class="flex flex-wrap items-center gap-1.5">
                    <span class="font-medium text-fg">{failure.name}</span>
                    <Badge variant="neutral">{failure.definedBy}</Badge>
                    <Show when={failure.signIn !== null && failure.signIn !== undefined}>
                      <Badge variant="warning">sign-in required</Badge>
                    </Show>
                  </div>
                  <span class="text-danger">{failure.message || failure.error}</span>
                </div>
              )}
            </For>
          </div>
        </Show>

        <Show
          when={local.agentServers.length > 0 || local.gatewayServers.length > 0}
          fallback={
            <p class="text-meta text-muted">No live MCP servers reported by T3 Code yet.</p>
          }
        >
          <div class="flex flex-col gap-2">
            <Show when={local.agentServers.length > 0}>
              <ul class="divide-y divide-line">
                <For each={local.agentServers}>
                  {(srv) => {
                    const isFabrik = (): boolean => isFabrikServerName(srv.name);
                    return (
                      <li
                        class="flex flex-wrap items-center justify-between gap-2 py-1.5"
                        data-testid={`t3-mcp-agent-server-${srv.name}`}
                      >
                        <div class="flex flex-wrap items-center gap-1.5">
                          <span class="font-mono text-meta font-medium text-fg">{srv.name}</span>
                          <Show when={isFabrik()}>
                            <Badge variant="success">Fabrik</Badge>
                          </Show>
                          <Badge variant="neutral">{srv.transport?.type || 'stdio'}</Badge>
                        </div>
                        <Show when={(srv.sources?.length ?? 0) > 0}>
                          <span class="font-mono text-code text-muted">
                            {(srv.sources ?? [])
                              .map((src) => src.file || src.agent || src.driver || '')
                              .filter((s) => s !== '')
                              .join(', ')}
                          </span>
                        </Show>
                      </li>
                    );
                  }}
                </For>
              </ul>
            </Show>

            <Show when={local.gatewayServers.length > 0}>
              <ul class="divide-y divide-line border-t border-line pt-2">
                <For each={local.gatewayServers}>
                  {(gw) => (
                    <li
                      class="flex flex-wrap items-center justify-between gap-2 py-1.5"
                      data-testid={`t3-mcp-gateway-server-${gw.name}`}
                    >
                      <div class="min-w-0 flex-1">
                        <div class="flex flex-wrap items-center gap-1.5">
                          <span class="font-mono text-meta font-medium text-fg">{gw.name}</span>
                          <Badge variant="info">gateway</Badge>
                          <Show when={gw.signIn !== ''}>
                            <Badge variant="warning">{gw.signIn}</Badge>
                          </Show>
                          <Show when={(gw.unavailable ?? '') !== ''}>
                            <Badge variant="danger">{gw.unavailable}</Badge>
                          </Show>
                        </div>
                        <Show when={gw.summary !== ''}>
                          <p class="mt-0.5 text-code text-muted">{gw.summary}</p>
                        </Show>
                      </div>
                    </li>
                  )}
                </For>
              </ul>
            </Show>
          </div>
        </Show>
      </Show>
    </div>
  );
}
