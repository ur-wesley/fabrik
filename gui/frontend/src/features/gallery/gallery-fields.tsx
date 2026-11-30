import { createSignal, For, type JSX } from 'solid-js';
import { Checkbox } from '../../components/ui/checkbox';
import { ComboboxField } from '../../components/ui/combobox';
import { FormField } from '../../components/ui/form-field';
import { Input } from '../../components/ui/input';
import { SelectField } from '../../components/ui/select';
import { Switch } from '../../components/ui/switch';
import { Textarea } from '../../components/ui/textarea';
import { GallerySection, GalleryCell, GalleryRow } from './gallery-shared';

const FRUIT_OPTIONS = [
  { value: 'apple', label: 'Apple' },
  { value: 'pear', label: 'Pear' },
  { value: 'plum', label: 'Plum' },
];

const STATES = ['normal', 'invalid', 'disabled'] as const;

function StatefulSelect(props: { readonly variant: 'default' | 'pill' }): JSX.Element {
  const [value, setValue] = createSignal('apple');
  return (
    <SelectField
      variant={props.variant}
      value={value()}
      onChange={setValue}
      options={FRUIT_OPTIONS}
      aria-label={`Select ${props.variant}`}
    />
  );
}

function StatefulCombobox(props: { readonly variant: 'default' | 'ghost' }): JSX.Element {
  const [value, setValue] = createSignal('pear');
  return (
    <ComboboxField
      variant={props.variant}
      value={value()}
      onChange={setValue}
      options={FRUIT_OPTIONS}
      placeholder="Search fruit"
      aria-label={`Combobox ${props.variant}`}
    />
  );
}

function StatefulCheckbox(props: {
  readonly label: string;
  readonly initial: boolean;
}): JSX.Element {
  const [checked, setChecked] = createSignal(props.initial);
  return (
    <Checkbox
      checked={checked()}
      onChange={(next) => setChecked(next)}
      label={props.label}
      aria-label={props.label}
    />
  );
}

function StatefulSwitch(props: {
  readonly label: string;
  readonly initial: boolean;
  readonly disabled?: boolean;
  readonly size?: 'sm' | 'md';
}): JSX.Element {
  const [checked, setChecked] = createSignal(props.initial);
  return (
    <Switch
      checked={checked()}
      onChange={setChecked}
      label={props.label}
      aria-label={props.label}
      disabled={props.disabled}
      size={props.size}
    />
  );
}

function TextFields(): JSX.Element {
  return (
    <GalleryRow label="Input and Textarea states">
      <For each={STATES}>
        {(state) => (
          <GalleryCell caption={`Input ${state}`}>
            <div class="w-56">
              <Input
                placeholder="Issue title"
                value={state === 'normal' ? 'Ship the gallery' : ''}
                invalid={state === 'invalid'}
                disabled={state === 'disabled'}
                aria-label={`Input ${state}`}
              />
            </div>
          </GalleryCell>
        )}
      </For>
      <GalleryCell caption="Input size sm">
        <div class="w-56">
          <Input size="sm" type="search" placeholder="Search" aria-label="Small search" />
        </div>
      </GalleryCell>
      <For each={STATES}>
        {(state) => (
          <GalleryCell caption={`Textarea ${state}`}>
            <div class="w-56">
              <Textarea
                rows={2}
                placeholder="Describe the change"
                invalid={state === 'invalid'}
                disabled={state === 'disabled'}
                aria-label={`Textarea ${state}`}
              />
            </div>
          </GalleryCell>
        )}
      </For>
    </GalleryRow>
  );
}

function PickerFields(): JSX.Element {
  return (
    <GalleryRow label="SelectField and ComboboxField">
      <GalleryCell caption="Select default">
        <StatefulSelect variant="default" />
      </GalleryCell>
      <GalleryCell caption="Select pill">
        <StatefulSelect variant="pill" />
      </GalleryCell>
      <GalleryCell caption="Select invalid">
        <SelectField
          value="plum"
          onChange={() => undefined}
          options={FRUIT_OPTIONS}
          invalid
          aria-label="Invalid select"
        />
      </GalleryCell>
      <GalleryCell caption="Select disabled">
        <SelectField
          value="apple"
          onChange={() => undefined}
          options={FRUIT_OPTIONS}
          disabled
          aria-label="Disabled select"
        />
      </GalleryCell>
      <GalleryCell caption="Combobox default">
        <StatefulCombobox variant="default" />
      </GalleryCell>
      <GalleryCell caption="Combobox ghost">
        <StatefulCombobox variant="ghost" />
      </GalleryCell>
      <GalleryCell caption="Combobox invalid">
        <ComboboxField
          value=""
          onChange={() => undefined}
          options={FRUIT_OPTIONS}
          invalid
          placeholder="Pick one"
          aria-label="Invalid combobox"
        />
      </GalleryCell>
      <GalleryCell caption="Combobox disabled">
        <ComboboxField
          value="apple"
          onChange={() => undefined}
          options={FRUIT_OPTIONS}
          disabled
          aria-label="Disabled combobox"
        />
      </GalleryCell>
    </GalleryRow>
  );
}

function FormFields(): JSX.Element {
  return (
    <GalleryRow label="FormField with hint and error">
      <div class="flex w-72 max-w-full flex-col gap-3">
        <FormField label="Name" for="gallery-name" helper="Shown in the sidebar">
          <Input id="gallery-name" value="Fabrik" aria-label="Name" />
        </FormField>
        <FormField label="Repo path" for="gallery-path" error="Path does not exist">
          <Input id="gallery-path" value="C:/missing" invalid aria-label="Repo path" />
        </FormField>
        <FormField label="Notes" for="gallery-notes" helper="Optional">
          <Textarea id="gallery-notes" rows={2} aria-label="Notes" />
        </FormField>
      </div>
    </GalleryRow>
  );
}

function BooleanFields(): JSX.Element {
  return (
    <GalleryRow label="Checkbox and Switch">
      <GalleryCell caption="Checkbox md">
        <StatefulCheckbox label="Include archived" initial={true} />
      </GalleryCell>
      <GalleryCell caption="Checkbox sm and lg circle">
        <div class="flex items-center gap-3">
          <Checkbox size="sm" checked aria-label="Small checked" />
          <Checkbox size="lg" shape="circle" checked aria-label="Large circle" />
        </div>
      </GalleryCell>
      <GalleryCell caption="Checkbox indeterminate, disabled, invalid">
        <div class="flex items-center gap-3">
          <Checkbox indeterminate aria-label="Indeterminate" />
          <Checkbox disabled checked aria-label="Disabled checkbox" />
          <Checkbox invalid aria-label="Invalid checkbox" />
        </div>
      </GalleryCell>
      <GalleryCell caption="Switch md and sm">
        <div class="flex items-center gap-3">
          <StatefulSwitch label="Notifications" initial={true} />
          <StatefulSwitch label="Compact" initial={false} size="sm" />
        </div>
      </GalleryCell>
      <GalleryCell caption="Switch disabled">
        <div class="flex items-center gap-3">
          <StatefulSwitch label="Locked on" initial={true} disabled />
          <StatefulSwitch label="Locked off" initial={false} disabled />
        </div>
      </GalleryCell>
    </GalleryRow>
  );
}

export function GalleryFields(): JSX.Element {
  return (
    <GallerySection id="gallery-fields" title="Fields and form controls">
      <TextFields />
      <PickerFields />
      <FormFields />
      <BooleanFields />
    </GallerySection>
  );
}
