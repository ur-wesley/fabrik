import { splitProps, type JSX } from 'solid-js';
import { toast } from 'solid-sonner';
import { Button } from '../ui/button';
import { Textarea } from '../ui/textarea';

export interface QuickReachBundleBodyProps {
  readonly bundleJson: string;
  readonly onChange: (value: string) => void;
  readonly onImport: () => void;
}

export function QuickReachBundleBody(props: QuickReachBundleBodyProps): JSX.Element {
  const [local] = splitProps(props, ['bundleJson', 'onChange', 'onImport']);

  return (
    <>
      <p class="text-meta">
        Copy this JSON to back up your Quick Reach shortcuts, groups, and Workspace Stacks, or paste
        exported JSON below and click Import.
      </p>
      <Textarea
        value={local.bundleJson}
        onInput={(e) => local.onChange(e.currentTarget.value)}
        rows={12}
        aria-label="Quick Reach bundle JSON"
        class="text-code"
      />
      <div class="flex items-center justify-end gap-2">
        <Button
          variant="secondary"
          size="sm"
          onClick={() => {
            void navigator.clipboard
              .writeText(local.bundleJson)
              .then(() => toast.success('Bundle JSON copied'))
              .catch(() => toast.error('Copy failed'));
          }}
        >
          Copy JSON
        </Button>
        <Button variant="primary" size="sm" onClick={local.onImport}>
          Import JSON
        </Button>
      </div>
    </>
  );
}
