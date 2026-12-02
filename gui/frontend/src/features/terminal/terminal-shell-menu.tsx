import { For, Show, splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { FastTip } from '../../components/ui/action-tooltip';
import { IconButton } from '../../components/ui/icon-button';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '../../components/ui/dropdown-menu';
import { cn } from '../../lib/utils';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import { useTerminalStore } from '../../stores/terminal-store';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export interface TerminalShellMenuProps {
  readonly onNewTab: (opts?: { shellId?: string; command?: string; title?: string }) => void;
}

interface QuickPreset {
  readonly label: string;
  readonly command: string;
  readonly icon: string;
}

const QUICK_PRESETS: readonly QuickPreset[] = [
  {
    label: 'fabrik issue ready',
    command: 'fabrik issue ready',
    icon: 'i-mdi-checkbox-marked-outline',
  },
  { label: 'git status', command: 'git status', icon: 'i-mdi-source-branch' },
  { label: 'go test ./...', command: 'go test ./...', icon: 'i-mdi-test-tube' },
  { label: 'bun test', command: 'bun test', icon: 'i-mdi-flask-outline' },
];

export function TerminalShellMenu(props: TerminalShellMenuProps): JSX.Element {
  const perms = useRemotePermissions();
  const [local] = splitProps(props, ['onNewTab']);
  const store = useTerminalStore();
  const hotkeys = useHotkeyPrefs();

  const defaultShell = () => store.effectiveDefaultShell();

  return (
    <Show when={perms.can(Capability.CapTerminal)}>
      <div class="flex shrink-0 items-center rounded-control border border-line bg-card/70 p-0.5">
        <IconButton
          label={
            defaultShell() !== null
              ? `New ${defaultShell()?.label ?? 'Terminal'} tab`
              : 'New terminal tab'
          }
          shortcut={hotkeys.format('workspace.newTerminalTab', { emptyAsBlank: true }) || undefined}
          aria-label="New terminal tab"
          onClick={() => local.onNewTab()}
          class="flex size-5 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
        >
          <span class="i-mdi-plus size-3.5" aria-hidden="true" />
        </IconButton>

        <DropdownMenuRoot placement="top-start">
          <FastTip label="Select shell profile or run command" triggerClass="inline-flex shrink-0">
            <DropdownMenuTrigger
              aria-label="Select shell profile"
              class="flex h-5 cursor-pointer items-center gap-1 rounded-control px-1.5 text-meta transition-colors hover:bg-panel hover:text-fg focus:outline-none"
            >
              <span
                class={cn('size-3.5 shrink-0', defaultShell()?.icon ?? 'i-mdi-console')}
                aria-hidden="true"
              />
              <Show when={defaultShell() !== null}>
                <span class="hidden max-w-28 truncate sm:inline">{defaultShell()?.label}</span>
              </Show>
              <span class="i-mdi-chevron-down size-3.5 shrink-0" aria-hidden="true" />
            </DropdownMenuTrigger>
          </FastTip>
          <DropdownMenuContent class="min-w-60">
            <div class="flex items-center justify-between px-2 py-1 text-label">
              <span>Launch shell</span>
              <span>Default</span>
            </div>
            <Show
              when={store.shells().length > 0}
              fallback={<div class="px-2 py-1.5 text-body text-muted">Detecting shells…</div>}
            >
              <For each={store.shells()}>
                {(sh) => {
                  const isDefault = (): boolean => defaultShell()?.id === sh.id;
                  return (
                    <div class="flex items-center gap-1">
                      <DropdownMenuItem
                        class="min-w-0 flex-1"
                        iconClass={sh.icon}
                        onSelect={() => local.onNewTab({ shellId: sh.id, title: sh.label })}
                      >
                        {sh.label}
                      </DropdownMenuItem>
                      <IconButton
                        label={
                          isDefault() ? `${sh.label} is default` : `Set ${sh.label} as default`
                        }
                        aria-label={`Set ${sh.label} as default`}
                        active={isDefault()}
                        onClick={(e) => {
                          e.stopPropagation();
                          store.setDefaultShellId(sh.id);
                          toast.success(`Default shell: ${sh.label}`);
                        }}
                        class={cn(
                          'flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-control transition-colors hover:bg-panel',
                          isDefault() ? 'text-accent-text' : 'text-muted hover:text-fg',
                        )}
                      >
                        <span
                          class={cn('size-3.5', isDefault() ? 'i-mdi-star' : 'i-mdi-star-outline')}
                          aria-hidden="true"
                        />
                      </IconButton>
                    </div>
                  );
                }}
              </For>
            </Show>
            <DropdownMenuSeparator />
            <div class="px-2 py-1 text-label">Run command</div>
            <For each={QUICK_PRESETS}>
              {(preset) => (
                <DropdownMenuItem
                  iconClass={preset.icon}
                  onSelect={() => local.onNewTab({ command: preset.command, title: preset.label })}
                >
                  <span class="font-mono">{preset.label}</span>
                </DropdownMenuItem>
              )}
            </For>
          </DropdownMenuContent>
        </DropdownMenuRoot>
      </div>
    </Show>
  );
}
