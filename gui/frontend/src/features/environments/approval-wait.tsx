import type { JSX } from 'solid-js';
import { Button } from '../../components/ui/button';
import { formatPairCode } from './approval-flow';

export interface ApprovalWaitProps {
  /** The server address the request was sent to, shown as "Waiting for approval on <host>". */
  readonly host: string;
  /** The six-digit code from startApprovalFlow. */
  readonly code: string;
  readonly onCancel: () => void;
}

/** The guest's wait view: the code to compare with the server's screen, and Cancel. */
export function ApprovalWait(props: ApprovalWaitProps): JSX.Element {
  return (
    <div class="flex flex-col items-start gap-3">
      <p class="text-body text-fg">Waiting for approval on {props.host}</p>
      <p class="text-meta text-muted">
        Check that the other screen shows the same code, then allow it there.
      </p>
      <p class="font-mono text-3xl tracking-widest text-fg" data-testid="approval-code">
        {formatPairCode(props.code)}
      </p>
      <Button variant="ghost" size="sm" onClick={() => props.onCancel()}>
        Cancel
      </Button>
    </div>
  );
}
