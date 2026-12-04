import { Show, splitProps, type JSX } from 'solid-js';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';

export interface FlowDescriptionBarProps {
  readonly scope?: string;
  readonly description?: string;
  readonly onEditDetails: () => void;
}

export function FlowDescriptionBar(props: FlowDescriptionBarProps): JSX.Element {
  const [local] = splitProps(props, ['scope', 'description', 'onEditDetails']);

  return (
    <div class="flex shrink-0 items-center justify-between gap-3 border-b border-line bg-panel/30 px-3 py-1.5 text-body">
      <div class="flex min-w-0 flex-1 items-center gap-2">
        <Show when={local.scope}>{(scope) => <Badge variant="neutral">{scope()}</Badge>}</Show>
        <span class="truncate text-muted">
          {local.description || 'No workflow description yet — add one in the Inspector.'}
        </span>
      </div>
      <Button
        variant="ghost"
        size="sm"
        onClick={() => local.onEditDetails()}
        class="shrink-0 text-accent-text"
      >
        Edit Details
      </Button>
    </div>
  );
}
