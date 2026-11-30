import { splitProps, type JSX } from 'solid-js';
import { Input } from '../ui/input';
import { SelectField } from '../ui/select';
import { FormField } from '../ui/form-field';

export interface QuickReachGroupFieldsProps {
  readonly name: string;
  readonly projectKey: string;
  readonly activeProjectKey: string;
  readonly activeProjectLabel: string;
  readonly onChangeName: (name: string) => void;
  readonly onChangeProjectKey: (key: string) => void;
}

export function QuickReachGroupFields(props: QuickReachGroupFieldsProps): JSX.Element {
  const [local] = splitProps(props, [
    'name',
    'projectKey',
    'activeProjectKey',
    'activeProjectLabel',
    'onChangeName',
    'onChangeProjectKey',
  ]);

  return (
    <div class="grid grid-cols-2 gap-2.5">
      <FormField label="Group Name" for="qr-group-name" class="flex flex-col gap-1">
        <Input
          id="qr-group-name"
          value={local.name}
          onInput={(e) => local.onChangeName(e.currentTarget.value)}
          placeholder="e.g. Binaries, Docs, Links"
        />
      </FormField>
      <FormField label="Scope" class="flex flex-col gap-1">
        <SelectField
          value={local.projectKey}
          onChange={local.onChangeProjectKey}
          aria-label="Group scope"
          options={[
            { value: '', label: 'Global' },
            ...(local.activeProjectKey !== ''
              ? [
                  {
                    value: local.activeProjectKey,
                    label: `Project: ${local.activeProjectLabel}`,
                  },
                ]
              : []),
          ]}
        />
      </FormField>
    </div>
  );
}
