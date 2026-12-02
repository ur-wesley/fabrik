import { messageOf } from '../../lib/error-message';
import QRCode from 'qrcode';
import { createEffect, createSignal, on, onCleanup, Show, type JSX } from 'solid-js';
import type { PairCodeView } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { Button } from '../../components/ui/button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '../../components/ui/dialog';
import { IconButton } from '../../components/ui/icon-button';
import { ShareService } from '../../lib/api/services.gen';
import { copyToClipboard } from './env-clipboard';
import { formatCountdown } from './env-format';

export interface PairDeviceDialogProps {
  readonly open: boolean;
  readonly onOpenChange: (open: boolean) => void;
}

const COUNTDOWN_TICK_MS = 1000;
const QR_SIZE_PX = 176;

/** Renders the pair link as a QR code. Dark modules on a white quiet zone in both themes. */
function drawQr(canvas: HTMLCanvasElement, link: string): void {
  try {
    const drawn: unknown = QRCode.toCanvas(canvas, link, {
      errorCorrectionLevel: 'M',
      margin: 2,
      width: QR_SIZE_PX,
      color: { dark: '#000000FF', light: '#FFFFFFFF' },
    });
    void Promise.resolve(drawn).catch(() => {
      // Canvas unavailable (for example in a headless test DOM): the link text is still shown.
    });
  } catch {
    // Same fallback as above for synchronous failures.
  }
}

/** Issues a single-use pair code and shows it as a link, a QR code and a ten-minute countdown. */
export function PairDeviceDialog(props: PairDeviceDialogProps): JSX.Element {
  const [pair, setPair] = createSignal<PairCodeView | null>(null);
  const [error, setError] = createSignal<string | null>(null);
  const [loading, setLoading] = createSignal(false);
  const [now, setNow] = createSignal(Date.now());
  const [canvas, setCanvas] = createSignal<HTMLCanvasElement | undefined>(undefined);

  const remainingMs = (): number => {
    const current = pair();
    return current === null ? 0 : Date.parse(current.expires_at) - now();
  };
  const expired = (): boolean => pair() !== null && remainingMs() <= 0;

  const requestCode = (): void => {
    setLoading(true);
    setError(null);
    setPair(null);
    ShareService.CreatePairCode()
      .then((next) => {
        setNow(Date.now());
        setPair(next);
      })
      .catch((err: unknown) => {
        setError(messageOf(err));
      })
      .finally(() => {
        setLoading(false);
      });
  };

  createEffect(
    on(
      () => props.open,
      (open) => {
        if (!open) {
          setPair(null);
          setError(null);
          return;
        }
        requestCode();
        const timer = setInterval(() => {
          setNow(Date.now());
        }, COUNTDOWN_TICK_MS);
        onCleanup(() => {
          clearInterval(timer);
        });
      },
    ),
  );

  // Keyed on the code and the canvas only: countdown ticks must not redraw the QR.
  createEffect(
    on([pair, canvas], ([current, target]) => {
      if (current !== null && target !== undefined) {
        drawQr(target, current.link);
      }
    }),
  );

  return (
    <Dialog open={props.open} onOpenChange={props.onOpenChange}>
      <DialogContent size="md">
        <DialogHeader>
          <DialogTitle>Pair a device</DialogTitle>
          <DialogDescription>
            Open the link on the other device, or enter the code there. A code works once.
          </DialogDescription>
        </DialogHeader>
        <DialogBody class="flex flex-col gap-4">
          <Show when={error()}>
            {(message) => (
              <p
                role="alert"
                class="surface-banner rounded-control border-danger/40 bg-danger-bg px-3 py-2 text-body text-danger"
              >
                {message()}
              </p>
            )}
          </Show>

          <Show when={pair()}>
            {(current) => (
              <>
                <div class="flex flex-wrap items-center gap-5">
                  <Show
                    when={!expired()}
                    fallback={
                      <div class="flex w-44 flex-col items-start gap-2">
                        <span class="text-body text-danger">
                          Pair code expired — create a new code.
                        </span>
                        <Button variant="secondary" size="sm" onClick={requestCode}>
                          Create new code
                        </Button>
                      </div>
                    }
                  >
                    <div class="rounded-control bg-white p-3" data-testid="pair-qr">
                      <canvas
                        ref={setCanvas}
                        width={QR_SIZE_PX}
                        height={QR_SIZE_PX}
                        aria-label="Pairing QR code"
                        class="block size-44"
                      />
                    </div>
                  </Show>
                  <div class="flex min-w-0 flex-1 flex-col gap-2">
                    <span class="text-meta text-muted">Code</span>
                    <span
                      class="text-heading font-mono tracking-widest text-fg"
                      data-testid="pair-code"
                    >
                      {current().code}
                    </span>
                    <Show when={!expired()}>
                      <span class="text-body text-muted tabular-nums" data-testid="pair-countdown">
                        Expires in {formatCountdown(remainingMs())}
                      </span>
                    </Show>
                  </div>
                </div>

                <div class="flex items-center gap-2 rounded-control border border-line bg-field px-3 py-2">
                  <code class="min-w-0 flex-1 truncate text-code text-fg" title={current().link}>
                    {current().link}
                  </code>
                  <IconButton
                    icon="i-mdi-content-copy"
                    label="Copy pair link"
                    size="sm"
                    onClick={() => copyToClipboard(current().link, 'pair link')}
                  />
                </div>
              </>
            )}
          </Show>

          <Show when={loading() && pair() === null}>
            <span class="text-body text-muted">Creating a pair code…</span>
          </Show>
        </DialogBody>
      </DialogContent>
    </Dialog>
  );
}
