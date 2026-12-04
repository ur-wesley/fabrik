import { createSignal, For, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { GlassSurface } from '../../components/ui/glass-surface';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  type DialogSize,
} from '../../components/ui/dialog';
import {
  Command,
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from '../../components/ui/command';
import {
  PopoverBody,
  PopoverContent,
  PopoverFooter,
  PopoverHeader,
  PopoverRoot,
  PopoverTrigger,
  type PopoverContentSize,
} from '../../components/ui/popover';
import { Input } from '../../components/ui/input';
import { GallerySection, GalleryCell, GalleryRow } from './gallery-shared';

const DIALOG_SIZES: readonly DialogSize[] = ['sm', 'md', 'lg', 'xl'];
const POPOVER_SIZES: readonly PopoverContentSize[] = ['sm', 'md', 'lg'];
const PICK_ITEMS = ['Build queue', 'Tracker board', 'Graph lattice', 'Memory notes'];

function PopoverSample(props: { readonly size: PopoverContentSize }): JSX.Element {
  return (
    <PopoverRoot>
      <PopoverTrigger as={Button} variant="outline" size="sm">
        Popover {props.size}
      </PopoverTrigger>
      <PopoverContent size={props.size}>
        <PopoverHeader title="Popover title" description="Helper text" showClose />
        <PopoverBody>
          <p class="text-body text-pop-fg">Body content inside a floating panel.</p>
        </PopoverBody>
        <PopoverFooter>
          <Button variant="ghost" size="sm">
            Cancel
          </Button>
          <Button variant="primary" size="sm">
            Apply
          </Button>
        </PopoverFooter>
      </PopoverContent>
    </PopoverRoot>
  );
}

function PickerInPopover(): JSX.Element {
  return (
    <PopoverRoot>
      <PopoverTrigger as={Button} variant="secondary" size="sm">
        Command picker
      </PopoverTrigger>
      <PopoverContent size="sm" class="p-0">
        <Command label="Gallery picker">
          <CommandInput placeholder="Filter items" aria-label="Filter items" />
          <CommandList>
            <CommandEmpty>No matches</CommandEmpty>
            <CommandGroup heading="Destinations">
              <For each={PICK_ITEMS}>
                {(item) => <CommandItem value={item}>{item}</CommandItem>}
              </For>
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </PopoverRoot>
  );
}

function DialogSample(props: { readonly size: DialogSize }): JSX.Element {
  const [open, setOpen] = createSignal(false);
  return (
    <>
      <Button variant="outline" size="sm" onClick={() => setOpen(true)}>
        Dialog {props.size}
      </Button>
      <Dialog open={open()} onOpenChange={setOpen}>
        <DialogContent size={props.size}>
          <DialogHeader closeLabel="Close gallery dialog">
            <DialogTitle>Dialog {props.size}</DialogTitle>
            <DialogDescription>Sized shell with header, body and footer.</DialogDescription>
          </DialogHeader>
          <DialogBody>
            <Input aria-label="Dialog field" placeholder="Field inside dialog" />
          </DialogBody>
          <DialogFooter>
            <Button variant="ghost" size="sm" onClick={() => setOpen(false)}>
              Cancel
            </Button>
            <Button variant="primary" size="sm" onClick={() => setOpen(false)}>
              Save
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}

function CommandDialogSample(): JSX.Element {
  const [open, setOpen] = createSignal(false);
  return (
    <>
      <Button variant="outline" size="sm" onClick={() => setOpen(true)}>
        CommandDialog
      </Button>
      <CommandDialog open={open()} onOpenChange={setOpen} label="Gallery command dialog">
        <CommandInput placeholder="Run a command" aria-label="Dialog command input" />
        <CommandList>
          <CommandItem value="reload" onSelect={() => setOpen(false)}>
            Reload view
          </CommandItem>
          <CommandEmpty>Nothing found</CommandEmpty>
        </CommandList>
      </CommandDialog>
    </>
  );
}

function CommandPanel(): JSX.Element {
  return (
    <GlassSurface class="w-80 max-w-full overflow-hidden text-pop-fg">
      <Command label="Inline command">
        <CommandInput placeholder="Type a command" aria-label="Inline command input" />
        <CommandList>
          <CommandGroup heading="Actions">
            <CommandItem value="new-issue" keywords={['create']}>
              New issue
            </CommandItem>
            <CommandItem value="open-graph" disabled>
              Open graph (disabled)
            </CommandItem>
          </CommandGroup>
          <CommandEmpty>Nothing found</CommandEmpty>
        </CommandList>
      </Command>
    </GlassSurface>
  );
}

export function GalleryOverlays(): JSX.Element {
  return (
    <GallerySection id="gallery-overlays" title="Popovers, dialogs and command">
      <GalleryRow label="Popover sizes (opens via trigger)">
        <For each={POPOVER_SIZES}>{(size) => <PopoverSample size={size} />}</For>
        <PickerInPopover />
      </GalleryRow>
      <GalleryRow label="Dialog sizes (sm, md, lg, xl)">
        <For each={DIALOG_SIZES}>{(size) => <DialogSample size={size} />}</For>
      </GalleryRow>
      <GalleryRow label="Command (inline, grouped) and CommandDialog">
        <GalleryCell caption="Command inline">
          <CommandPanel />
        </GalleryCell>
        <GalleryCell caption="CommandDialog">
          <CommandDialogSample />
        </GalleryCell>
      </GalleryRow>
    </GallerySection>
  );
}
