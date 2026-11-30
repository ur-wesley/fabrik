import { createSignal, type JSX } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from '../../components/ui/card';
import { Listbox, type ListboxGroup } from '../../components/ui/listbox';
import { GallerySection, GalleryCell, GalleryRow } from './gallery-shared';

interface GalleryOption {
  readonly id: string;
  readonly label: string;
  readonly hint: string;
}

const FLAT_OPTIONS: readonly GalleryOption[] = [
  { id: 'graph', label: 'Graph', hint: 'Symbols and edges' },
  { id: 'tracker', label: 'Tracker', hint: 'Issues by status' },
  { id: 'memory', label: 'Memory', hint: 'Notes and decisions' },
];

const GROUPED: readonly ListboxGroup<GalleryOption, 'active' | 'archived'>[] = [
  {
    key: 'active',
    label: 'Active',
    options: [{ id: 'build', label: 'Build queue', hint: 'Running now' }],
  },
  {
    key: 'archived',
    label: 'Archived',
    options: [{ id: 'old', label: 'Old runs', hint: 'Read only' }],
  },
];

function FlatListbox(): JSX.Element {
  const [value, setValue] = createSignal<string | null>('tracker');
  return (
    <Listbox<GalleryOption>
      aria-label="Gallery views"
      class="w-64 max-w-full"
      options={FLAT_OPTIONS}
      optionValue={(option) => option.id}
      optionTextValue={(option) => option.label}
      value={value()}
      onChange={setValue}
      renderItem={(option, state) => (
        <div class="flex min-w-0 flex-1 items-center justify-between gap-2">
          <span class={state.selected ? 'text-body-strong text-fg' : 'text-body text-fg'}>
            {option.label}
          </span>
          <span class="text-meta text-muted">{option.hint}</span>
        </div>
      )}
    />
  );
}

function GroupedListbox(): JSX.Element {
  const [value, setValue] = createSignal<string | null>(null);
  return (
    <Listbox<GalleryOption, 'active' | 'archived'>
      aria-label="Gallery builds"
      class="w-64 max-w-full"
      groups={GROUPED}
      optionValue={(option) => option.id}
      optionTextValue={(option) => option.label}
      value={value()}
      onChange={setValue}
      renderGroupHeader={(_key, label) => <p class="text-label px-2 pt-1">{label}</p>}
      renderItem={(option) => <span class="text-body text-fg">{option.label}</span>}
    />
  );
}

function CardSamples(): JSX.Element {
  return (
    <GalleryRow label="Card (flat surface-card)">
      <div class="w-72 max-w-full">
        <Card>
          <CardHeader>
            <CardTitle>Card title</CardTitle>
            <CardDescription>Flat card with header, content and footer.</CardDescription>
          </CardHeader>
          <CardContent>
            <p class="px-1 text-body text-card-fg">Body copy sits on the card wash.</p>
          </CardContent>
          <CardFooter>
            <Badge variant="info">Linked</Badge>
            <Button variant="ghost" size="sm">
              Details
            </Button>
          </CardFooter>
        </Card>
      </div>
    </GalleryRow>
  );
}

export function GalleryData(): JSX.Element {
  return (
    <GallerySection id="gallery-data" title="Cards and listboxes">
      <CardSamples />
      <GalleryRow label="Listbox (flat and grouped)">
        <GalleryCell caption="Flat, single selection">
          <FlatListbox />
        </GalleryCell>
        <GalleryCell caption="Grouped, empty selection">
          <GroupedListbox />
        </GalleryCell>
      </GalleryRow>
    </GallerySection>
  );
}
