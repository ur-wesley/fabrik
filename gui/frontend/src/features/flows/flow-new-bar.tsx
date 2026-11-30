import { Show, splitProps, type JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { Input } from '../../components/ui/input';

export interface FlowNewBarProps {
  readonly open: boolean;
  readonly title: string;
  readonly description: string;
  readonly onTitleInput: (value: string) => void;
  readonly onDescriptionInput: (value: string) => void;
  readonly onSubmit: () => void;
  readonly onCancel: () => void;
}

export function FlowNewBar(props: FlowNewBarProps): JSX.Element {
  const [local] = splitProps(props, [
    'open',
    'title',
    'description',
    'onTitleInput',
    'onDescriptionInput',
    'onSubmit',
    'onCancel',
  ]);

  return (
    <Show when={local.open}>
      <div class="flex shrink-0 flex-wrap items-center gap-2 border-b border-line bg-panel/60 px-3 py-2">
        <Input
          class="h-7 w-52 text-body"
          placeholder="New workflow title…"
          value={local.title}
          onInput={(e) => local.onTitleInput(e.currentTarget.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') local.onSubmit();
          }}
        />
        <Input
          class="h-7 min-w-64 flex-1 text-body"
          placeholder="Short description of what this flow checks or automates…"
          value={local.description}
          onInput={(e) => local.onDescriptionInput(e.currentTarget.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') local.onSubmit();
          }}
        />
        <Button
          size="sm"
          variant="primary"
          disabled={!local.title.trim()}
          onClick={() => local.onSubmit()}
        >
          Create
        </Button>
        <Button size="sm" variant="ghost" onClick={() => local.onCancel()}>
          Cancel
        </Button>
      </div>
    </Show>
  );
}
