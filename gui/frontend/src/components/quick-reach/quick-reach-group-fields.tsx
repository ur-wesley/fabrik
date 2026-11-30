import { splitProps, type JSX } from 'solid-js';
import { Input } from '../ui/input';
import { SelectField } from '../ui/select';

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
      <div class="flex flex-col gap-1">
        <label class="text-meta" for="qr-group-name">
          Group Name
        </label>
        <Input
          id="qr-group-name"
          value={local.name}
          onInput={(e) => local.onChangeName(e.currentTarget.value)}
          placeholder="e.g. Binaries, Docs, Links"
        />
      </div>
      <div class="flex flex-col gap-1">
        <label class="text-meta">Scope</label>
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
      </div>
    </div>
  );
}
