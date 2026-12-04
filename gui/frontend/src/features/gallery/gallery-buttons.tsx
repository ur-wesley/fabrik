import { For, type JSX } from 'solid-js';
import { Button, type ButtonSize, type ButtonVariant } from '../../components/ui/button';
import {
  IconButton,
  type IconButtonSize,
  type IconButtonVariant,
} from '../../components/ui/icon-button';
import { RowButton } from '../../components/ui/row-button';
import { useHotkeyPrefs } from '../../stores/hotkey-prefs';
import { GallerySection, GalleryLine, GalleryCell, GalleryRow } from './gallery-shared';

const BUTTON_VARIANTS: readonly ButtonVariant[] = [
  'default',
  'primary',
  'secondary',
  'outline',
  'ghost',
  'danger',
];
const BUTTON_SIZES: readonly ButtonSize[] = ['sm', 'md', 'lg'];
const ICON_VARIANTS: readonly IconButtonVariant[] = ['ghost', 'toolbar', 'danger'];
const ICON_SIZES: readonly IconButtonSize[] = ['sm', 'md'];

function ButtonMatrix(): JSX.Element {
  return (
    <div class="flex flex-col gap-2">
      <For each={BUTTON_VARIANTS}>
        {(variant) => (
          <GalleryLine label={variant}>
            <For each={BUTTON_SIZES}>
              {(size) => (
                <Button variant={variant} size={size}>
                  {variant} {size}
                </Button>
              )}
            </For>
            <Button variant={variant} size="icon" aria-label={`${variant} icon`}>
              <span class="i-mdi-plus size-4" aria-hidden="true" />
            </Button>
          </GalleryLine>
        )}
      </For>
    </div>
  );
}

function ButtonStates(): JSX.Element {
  return (
    <GalleryRow label="Button states and icons">
      <GalleryCell caption="with icon">
        <Button variant="primary">
          <span class="i-mdi-plus size-3.5" aria-hidden="true" />
          New issue
        </Button>
      </GalleryCell>
      <GalleryCell caption="icon trailing">
        <Button variant="outline">
          Open
          <span class="i-mdi-arrow-top-right size-3.5" aria-hidden="true" />
        </Button>
      </GalleryCell>
      <GalleryCell caption="disabled">
        <Button variant="primary" disabled>
          Primary
        </Button>
      </GalleryCell>
      <GalleryCell caption="disabled secondary">
        <Button variant="secondary" disabled>
          Secondary
        </Button>
      </GalleryCell>
      <GalleryCell caption="disabled danger">
        <Button variant="danger" disabled>
          Delete
        </Button>
      </GalleryCell>
    </GalleryRow>
  );
}

function IconButtonMatrix(): JSX.Element {
  return (
    <div class="flex flex-col gap-2">
      <For each={ICON_VARIANTS}>
        {(variant) => (
          <GalleryLine label={variant}>
            <For each={ICON_SIZES}>
              {(size) => (
                <IconButton
                  icon="i-mdi-magnify"
                  label={`Search ${variant} ${size}`}
                  variant={variant}
                  size={size}
                />
              )}
            </For>
            <IconButton
              icon="i-mdi-pin"
              label={`Pinned ${variant}`}
              variant={variant}
              size="md"
              active
            />
            <IconButton
              icon="i-mdi-pin-off"
              label={`Disabled ${variant}`}
              variant={variant}
              size="md"
              disabled
            />
          </GalleryLine>
        )}
      </For>
    </div>
  );
}

function IconButtonShortcut(): JSX.Element {
  return (
    <GalleryRow label="IconButton with shortcut and hotkey">
      <GalleryCell caption="shortcut">
        <IconButton icon="i-mdi-cog-outline" label="Settings" shortcut="Mod+," />
      </GalleryCell>
      <GalleryCell caption="hotkey (catalog)">
        <IconButton
          icon="i-mdi-console-line"
          label="Command palette"
          shortcut={
            useHotkeyPrefs().format('workspace.commandPalette', { emptyAsBlank: true }) || undefined
          }
        />
      </GalleryCell>
      <GalleryCell caption="active toggle">
        <IconButton icon="i-mdi-view-column" label="Split view" variant="toolbar" active />
      </GalleryCell>
    </GalleryRow>
  );
}

function RowButtons(): JSX.Element {
  return (
    <GalleryRow label="RowButton">
      <div class="flex w-72 max-w-full flex-col gap-0.5 rounded-card border border-line-subtle p-1">
        <RowButton class="h-row gap-2 px-2 text-body">
          <span class="i-mdi-file-document-outline size-3.5 text-muted" aria-hidden="true" />
          Default row
        </RowButton>
        <RowButton class="h-row gap-2 bg-accent/12 px-2 text-body-strong text-fg">
          <span class="i-mdi-file-document-outline size-3.5 text-accent-text" aria-hidden="true" />
          Selected row
        </RowButton>
        <RowButton disabled class="h-row gap-2 px-2 text-body text-muted opacity-50">
          Disabled row
        </RowButton>
      </div>
    </GalleryRow>
  );
}

export function GalleryButtons(): JSX.Element {
  return (
    <GallerySection id="gallery-buttons" title="Buttons">
      <ButtonMatrix />
      <ButtonStates />
      <IconButtonMatrix />
      <IconButtonShortcut />
      <RowButtons />
    </GallerySection>
  );
}
