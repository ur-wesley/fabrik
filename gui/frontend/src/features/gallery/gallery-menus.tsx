import { createSignal, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import {
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuRoot,
  ContextMenuSeparator,
  ContextMenuSub,
  ContextMenuSubContent,
  ContextMenuSubTrigger,
  ContextMenuTrigger,
} from '../../components/ui/context-menu';
import {
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from '../../components/ui/dropdown-menu';
import { GallerySection, GalleryCell, GalleryRow } from './gallery-shared';

function DropdownSample(): JSX.Element {
  const [wrap, setWrap] = createSignal(true);
  const [density, setDensity] = createSignal('comfortable');
  return (
    <DropdownMenuRoot>
      <DropdownMenuTrigger as={Button} variant="outline" size="sm">
        Dropdown menu
      </DropdownMenuTrigger>
      <DropdownMenuContent>
        <DropdownMenuItem iconClass="i-mdi-pencil-outline" shortcut="F2">
          Rename
        </DropdownMenuItem>
        <DropdownMenuItem iconClass="i-mdi-content-copy" shortcut="Mod+C">
          Copy id
        </DropdownMenuItem>
        <DropdownMenuItem disabled iconClass="i-mdi-link-variant">
          Disabled item
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuCheckboxItem checked={wrap()} onChange={setWrap}>
          Wrap lines
        </DropdownMenuCheckboxItem>
        <DropdownMenuRadioGroup value={density()} onChange={setDensity}>
          <DropdownMenuRadioItem value="comfortable">Comfortable</DropdownMenuRadioItem>
          <DropdownMenuRadioItem value="compact">Compact</DropdownMenuRadioItem>
        </DropdownMenuRadioGroup>
        <DropdownMenuSeparator />
        <DropdownMenuSub>
          <DropdownMenuSubTrigger iconClass="i-mdi-folder-outline">Move to</DropdownMenuSubTrigger>
          <DropdownMenuSubContent>
            <DropdownMenuItem>Backlog</DropdownMenuItem>
            <DropdownMenuItem>Ready</DropdownMenuItem>
          </DropdownMenuSubContent>
        </DropdownMenuSub>
        <DropdownMenuSeparator />
        <DropdownMenuItem variant="destructive" iconClass="i-mdi-trash-can-outline">
          Delete
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenuRoot>
  );
}

function ContextSample(): JSX.Element {
  return (
    <ContextMenuRoot>
      <ContextMenuTrigger class="flex h-24 w-64 max-w-full items-center justify-center rounded-card border border-dashed border-line text-meta text-muted">
        Right-click this area
      </ContextMenuTrigger>
      <ContextMenuContent>
        <ContextMenuItem iconClass="i-mdi-content-copy" shortcut="Mod+C">
          Copy
        </ContextMenuItem>
        <ContextMenuItem iconClass="i-mdi-content-paste" shortcut="Mod+V">
          Paste
        </ContextMenuItem>
        <ContextMenuItem disabled>Disabled</ContextMenuItem>
        <ContextMenuSeparator />
        <ContextMenuSub>
          <ContextMenuSubTrigger iconClass="i-mdi-export-variant">Export</ContextMenuSubTrigger>
          <ContextMenuSubContent>
            <ContextMenuItem>Markdown</ContextMenuItem>
            <ContextMenuItem>JSON</ContextMenuItem>
          </ContextMenuSubContent>
        </ContextMenuSub>
        <ContextMenuSeparator />
        <ContextMenuItem variant="destructive" iconClass="i-mdi-trash-can-outline">
          Remove
        </ContextMenuItem>
      </ContextMenuContent>
    </ContextMenuRoot>
  );
}

export function GalleryMenus(): JSX.Element {
  return (
    <GallerySection id="gallery-menus" title="Dropdown and context menus">
      <GalleryRow label="DropdownMenu (items, checkbox, radio, submenu, destructive)">
        <DropdownSample />
      </GalleryRow>
      <GalleryRow label="ContextMenu (right-click target)">
        <GalleryCell caption="Right-click target">
          <ContextSample />
        </GalleryCell>
      </GalleryRow>
    </GallerySection>
  );
}
