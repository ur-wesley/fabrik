import { For, type JSX } from 'solid-js';
import { HotkeyKbd } from '../../components/hotkey-kbd';
import { Button } from '../../components/ui/button';
import { IconButton } from '../../components/ui/icon-button';
import { Kbd } from '../../components/ui/kbd';
import { Tooltip, type TooltipPlacement } from '../../components/ui/tooltip';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import { GallerySection, GalleryCell, GalleryRow } from './gallery-shared';

const PLACEMENTS = [
  'top',
  'bottom',
  'left',
  'right',
] as const satisfies readonly NonNullable<TooltipPlacement>[];

function TooltipSamples(): JSX.Element {
  return (
    <GalleryRow label="Tooltip placements and shortcuts">
      <For each={PLACEMENTS}>
        {(placement) => (
          <GalleryCell caption={placement}>
            <Tooltip content={`Tooltip ${placement}`} placement={placement}>
              <Button variant="outline" size="sm">
                Hover {placement}
              </Button>
            </Tooltip>
          </GalleryCell>
        )}
      </For>
      <GalleryCell caption="with shortcut">
        <Tooltip content="Open palette" shortcut="Mod+K">
          <Button variant="secondary" size="sm">
            Palette
          </Button>
        </Tooltip>
      </GalleryCell>
      <GalleryCell caption="hotkey (catalog)">
        <Tooltip
          content="Command palette"
          shortcut={useHotkeyPrefs().format('workspace.commandPalette', { emptyAsBlank: true })}
        >
          <IconButton icon="i-mdi-console-line" label="Command palette" />
        </Tooltip>
      </GalleryCell>
      <GalleryCell caption="disabled trigger">
        <Tooltip content="Unavailable offline" triggerAs="span">
          <Button variant="secondary" size="sm" disabled>
            Sync
          </Button>
        </Tooltip>
      </GalleryCell>
    </GalleryRow>
  );
}

function KbdSamples(): JSX.Element {
  return (
    <GalleryRow label="Kbd: cap and inline, combo and hotkey">
      <GalleryCell caption="cap combo">
        <Kbd combo="Mod+Shift+P" variant="cap" />
      </GalleryCell>
      <GalleryCell caption="cap single">
        <Kbd combo="Esc" variant="cap" />
      </GalleryCell>
      <GalleryCell caption="cap sequence">
        <Kbd combo="g c" variant="cap" />
      </GalleryCell>
      <GalleryCell caption="cap hotkey">
        <HotkeyKbd hotkey="workspace.commandPalette" variant="cap" />
      </GalleryCell>
      <GalleryCell caption="inline combo">
        <Kbd combo="Shift+Enter" variant="inline" />
      </GalleryCell>
      <GalleryCell caption="inline hotkey">
        <HotkeyKbd hotkey="workspace.quickReach" variant="inline" />
      </GalleryCell>
      <GalleryCell caption="inline with text">
        <span class="flex items-center gap-2 text-meta text-fg">
          Save changes <Kbd combo="Mod+S" variant="inline" />
        </span>
      </GalleryCell>
    </GalleryRow>
  );
}

export function GalleryHints(): JSX.Element {
  return (
    <GallerySection id="gallery-hints" title="Tooltips and keyboard hints">
      <TooltipSamples />
      <KbdSamples />
    </GallerySection>
  );
}
