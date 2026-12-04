import { createSignal, onCleanup, type JSX } from 'solid-js';
import { formatSentAgo, formatTimeLabel } from './stream-console-helpers';

/** Refresh cadence for "5m ago" labels; coarse enough that many bubbles stay cheap. */
const TICK_MS = 30_000;

/** Relative time since a message was sent; the full clock time is on hover. */
export function SentTime(props: { readonly timestamp: string | undefined }): JSX.Element {
  const [now, setNow] = createSignal(Date.now());
  const timer = setInterval(() => {
    setNow(Date.now());
  }, TICK_MS);
  onCleanup(() => {
    clearInterval(timer);
  });
  return (
    <time
      dateTime={props.timestamp}
      title={formatTimeLabel(props.timestamp)}
      class="whitespace-nowrap tabular-nums"
    >
      {formatSentAgo(props.timestamp, now())}
    </time>
  );
}
