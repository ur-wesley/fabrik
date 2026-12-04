import { For, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { FastTip } from '../../components/ui/action-tooltip';
import {
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '../../components/ui/dropdown-menu';
import { IconButton } from '../../components/ui/icon-button';
import { useTerminalStore } from '../../stores/terminal-store';

const TERMINAL_CURSOR_STYLES = ['bar', 'block', 'underline'] as const;

/** Dropdown menu for terminal font, shell, cursor, and copy-on-select settings. */
export function TerminalSettingsMenu(): JSX.Element {
  const store = useTerminalStore();

  return (
    <DropdownMenuRoot placement="top-end">
      <FastTip label="Terminal settings" triggerClass="inline-flex shrink-0">
        <DropdownMenuTrigger
          aria-label="Terminal settings"
          class="flex size-6 cursor-pointer items-center justify-center rounded-control text-muted hover:bg-panel hover:text-fg focus:outline-none"
        >
          <span class="i-mdi-tune-variant size-3.5" aria-hidden="true" />
        </DropdownMenuTrigger>
      </FastTip>
      <DropdownMenuContent class="min-w-52">
        <div class="flex items-center justify-between px-2 py-1">
          <span class="text-muted">Font size</span>
          <div class="flex items-center gap-1">
            <IconButton
              label="Decrease font size"
              aria-label="Decrease font size"
              onClick={() => store.zoomFont(-1)}
              class="flex size-5 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
            >
              <span class="i-mdi-minus size-3" aria-hidden="true" />
            </IconButton>
            <span class="w-8 text-center font-mono tabular-nums tnum">
              {store.prefs().fontSize}
            </span>
            <IconButton
              label="Increase font size"
              aria-label="Increase font size"
              onClick={() => store.zoomFont(1)}
              class="flex size-5 cursor-pointer items-center justify-center rounded-control text-muted transition-colors hover:bg-panel hover:text-fg"
            >
              <span class="i-mdi-plus size-3" aria-hidden="true" />
            </IconButton>
          </div>
        </div>
        <DropdownMenuSeparator />
        <div class="px-2 py-1 text-label">Default shell</div>
        <DropdownMenuRadioGroup
          value={store.effectiveDefaultShell()?.id ?? ''}
          onChange={(shellId) => {
            const sh = store.shells().find((s) => s.id === shellId);
            if (sh === undefined) {
              return;
            }
            store.setDefaultShellId(sh.id);
            toast.success(`Default shell: ${sh.label}`);
          }}
        >
          <For each={store.shells()}>
            {(sh) => (
              <DropdownMenuRadioItem value={sh.id} iconClass={sh.icon}>
                {sh.label}
              </DropdownMenuRadioItem>
            )}
          </For>
        </DropdownMenuRadioGroup>
        <DropdownMenuSeparator />
        <DropdownMenuRadioGroup
          value={store.prefs().cursorStyle}
          onChange={(value) => {
            const style = TERMINAL_CURSOR_STYLES.find((s) => s === value);
            if (style !== undefined) {
              store.setCursorStyle(style);
            }
          }}
        >
          <For each={TERMINAL_CURSOR_STYLES}>
            {(style) => (
              <DropdownMenuRadioItem value={style}>
                <span class="capitalize">Cursor: {style}</span>
              </DropdownMenuRadioItem>
            )}
          </For>
        </DropdownMenuRadioGroup>
        <DropdownMenuSeparator />
        <DropdownMenuCheckboxItem
          checked={store.prefs().cursorBlink}
          onChange={(next) => {
            if (next !== store.prefs().cursorBlink) {
              store.toggleCursorBlink();
            }
          }}
        >
          Cursor blink
        </DropdownMenuCheckboxItem>
        <DropdownMenuCheckboxItem
          checked={store.prefs().copyOnSelect}
          onChange={(next) => {
            if (next !== store.prefs().copyOnSelect) {
              store.toggleCopyOnSelect();
            }
          }}
        >
          Copy on selection
        </DropdownMenuCheckboxItem>
      </DropdownMenuContent>
    </DropdownMenuRoot>
  );
}
