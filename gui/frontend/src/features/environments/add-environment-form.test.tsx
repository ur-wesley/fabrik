import { afterEach, beforeEach, describe, expect, it, mock, spyOn } from 'bun:test';
import { CancellablePromise } from '@wailsio/runtime';
import { render } from 'solid-js/web';
import { toast } from 'solid-sonner';
import { EnvironmentService } from '../../lib/api/services.gen';
import { AddEnvironmentForm, type AddEnvironmentFormProps } from './add-environment-form';
import { consumePairPrefill, setPairPrefill } from './deeplink-handler';
import { envView, rejectedCall, resetEnvRuntimeForTest, resolvedCall } from './env-test-support';

const flush = async (): Promise<void> => {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 20));
};

/** A call the test settles by hand. */
function deferred<T>(): ReturnType<typeof CancellablePromise.withResolvers<T>> {
  return CancellablePromise.withResolvers<T>();
}

function pending<T>(): CancellablePromise<T> {
  return deferred<T>().promise;
}

function button(text: string): HTMLButtonElement | undefined {
  return Array.from(document.body.querySelectorAll('button')).find(
    (b) => b.textContent?.trim() === text,
  );
}

function input(label: string): HTMLInputElement {
  const el = document.body.querySelector<HTMLInputElement>(`input[aria-label="${label}"]`);
  if (el === null) {
    throw new Error(`input ${label} missing`);
  }
  return el;
}

function setValue(el: HTMLInputElement, value: string): void {
  el.value = value;
  el.dispatchEvent(new Event('input', { bubbles: true }));
}

function modeRadio(value: 'link' | 'address'): HTMLInputElement {
  const el = document.body.querySelector<HTMLInputElement>(`input[type="radio"][value="${value}"]`);
  if (el === null) {
    throw new Error(`mode ${value} missing`);
  }
  return el;
}

/** Switches to address mode, enters a server, and presses Connect. */
async function startWaiting(): Promise<void> {
  modeRadio('address').click();
  await flush();
  setValue(input('Server address'), '192.168.1.10:7420');
  setValue(input('Environment name'), 'Office');
  button('Connect')?.click();
  await flush();
}

describe('AddEnvironmentForm connect by address', () => {
  let host: HTMLDivElement | undefined;
  let dispose: (() => void) | undefined;
  let cancel: ReturnType<typeof spyOn>;

  /** Renders the form into a fresh host. Unmounting it with dispose() is the test's own job. */
  function mount(props: AddEnvironmentFormProps = {}): void {
    host = document.createElement('div');
    document.body.appendChild(host);
    dispose = render(() => <AddEnvironmentForm {...props} />, host);
  }

  function unmount(): void {
    dispose?.();
    dispose = undefined;
    host?.remove();
    host = undefined;
  }

  beforeEach(() => {
    spyOn(EnvironmentService, 'List').mockImplementation(() =>
      resolvedCall([envView({ id: 'x' })]),
    );
    cancel = spyOn(EnvironmentService, 'CancelPairRequest').mockImplementation(() =>
      resolvedCall(undefined),
    );
    mount();
  });

  afterEach(async () => {
    unmount();
    await resetEnvRuntimeForTest();
  });

  it('shows the code large and a Cancel button while waiting for approval', async () => {
    spyOn(EnvironmentService, 'StartPairRequest').mockImplementation(() =>
      resolvedCall({ request_id: 'req-1', code: '482913', fingerprint: 'ab' }),
    );
    spyOn(EnvironmentService, 'AwaitPairRequest').mockImplementation(() => pending());
    await startWaiting();
    expect(document.body.textContent).toContain('Waiting for approval on 192.168.1.10:7420');
    expect(document.body.textContent).toContain('482 913');
    expect(button('Cancel')).toBeDefined();
  });

  it('Cancel stops the wait and forgets the request', async () => {
    spyOn(EnvironmentService, 'StartPairRequest').mockImplementation(() =>
      resolvedCall({ request_id: 'req-1', code: '482913', fingerprint: 'ab' }),
    );
    spyOn(EnvironmentService, 'AwaitPairRequest').mockImplementation(() => pending());
    await startWaiting();
    button('Cancel')?.click();
    await flush();
    expect(cancel).toHaveBeenCalledWith('req-1');
    expect(document.body.textContent).not.toContain('Waiting for approval');
    expect(document.body.textContent).not.toContain('Request denied');
  });

  it('the mode switch is off while a request is opening, so the request cannot be left behind another form', async () => {
    spyOn(EnvironmentService, 'StartPairRequest').mockImplementation(() => pending());
    modeRadio('address').click();
    await flush();
    setValue(input('Server address'), '192.168.1.10:7420');
    setValue(input('Environment name'), 'Office');
    button('Connect')?.click();
    await flush();
    expect(document.body.textContent).toContain('Cancel');
    expect(modeRadio('link').disabled).toBe(true);
    expect(modeRadio('address').disabled).toBe(true);
  });

  it('switches to a code field when this machine cannot approve requests', async () => {
    spyOn(EnvironmentService, 'StartPairRequest').mockImplementation(() =>
      resolvedCall({ request_id: 'req-1', code: '482913', fingerprint: 'ab' }),
    );
    spyOn(EnvironmentService, 'AwaitPairRequest').mockImplementation(() =>
      rejectedCall(new Error('approval_unavailable')),
    );
    await startWaiting();
    expect(document.body.textContent).toContain(
      "This machine can't approve requests. Enter a pair code from fabrik-server pair.",
    );
    expect(input('Pair code')).toBeDefined();
  });

  it('adds with the typed code when approval is unavailable', async () => {
    spyOn(EnvironmentService, 'StartPairRequest').mockImplementation(() =>
      rejectedCall(new Error('approval_unavailable')),
    );
    const addWithCode = spyOn(EnvironmentService, 'AddWithCode').mockImplementation(() =>
      resolvedCall(envView({ id: 'office', name: 'Office' })),
    );
    modeRadio('address').click();
    await flush();
    setValue(input('Server address'), '192.168.1.10:7420');
    button('Connect')?.click();
    await flush();
    const code = input('Pair code');
    expect(code.placeholder).toBe('Pair code (fbk-… or 739-418)');
    expect(code.getAttribute('inputmode')).toBeNull();
    setValue(code, 'fbk-abcdefghijklmnopqrstuvwxyz');
    button('Add environment')?.click();
    await flush();
    expect(addWithCode).toHaveBeenCalledWith(
      '192.168.1.10:7420',
      'fbk-abcdefghijklmnopqrstuvwxyz',
      '',
    );
  });

  it('treats a console-logged code as a hint, not an error, and submits it with Enter', async () => {
    const startRequest = spyOn(EnvironmentService, 'StartPairRequest').mockImplementation(() =>
      resolvedCall({ request_id: '', code: '', fingerprint: 'ab', code_logged: true }),
    );
    const awaitRequest = spyOn(EnvironmentService, 'AwaitPairRequest');
    const addWithCode = spyOn(EnvironmentService, 'AddWithCode').mockImplementation(() =>
      resolvedCall(envView({ id: 'office', name: 'Office' })),
    );
    await startWaiting();
    expect(startRequest).toHaveBeenCalledWith('192.168.1.10:7420', 'Office');
    expect(awaitRequest).not.toHaveBeenCalled();
    expect(document.body.textContent).toContain(
      'A pair code was logged to the server console. Paste it below.',
    );
    expect(document.body.querySelector('[role="alert"]')).toBeNull();
    expect(document.body.textContent).not.toContain('Waiting for approval');
    const code = input('Pair code');
    expect(code.placeholder).toBe('Pair code (fbk-… or 739-418)');
    expect(code.getAttribute('inputmode')).toBeNull();
    setValue(code, 'fbk-abcdefghijklmnopqrstuvwxyz');
    code.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
    await flush();
    expect(addWithCode).toHaveBeenCalledWith(
      '192.168.1.10:7420',
      'fbk-abcdefghijklmnopqrstuvwxyz',
      'Office',
    );
  });

  it('unmounting while waiting cancels the request', async () => {
    spyOn(EnvironmentService, 'StartPairRequest').mockImplementation(() =>
      resolvedCall({ request_id: 'req-9', code: '111222', fingerprint: 'ab' }),
    );
    spyOn(EnvironmentService, 'AwaitPairRequest').mockImplementation(() => pending());
    await startWaiting();
    unmount();
    await flush();
    expect(cancel).toHaveBeenCalledWith('req-9');
  });

  it('unmounting while the request is opening cancels it once it exists, and adds nothing', async () => {
    const started = deferred<unknown>();
    spyOn(EnvironmentService, 'StartPairRequest').mockImplementation(
      () => started.promise as never,
    );
    spyOn(EnvironmentService, 'AwaitPairRequest').mockImplementation(() => pending());
    const onAdded = mock(() => undefined);
    unmount();
    mount({ onAdded });
    await startWaiting();
    unmount();
    started.resolve({ request_id: 'req-7', code: '482913', fingerprint: 'ab' });
    await flush();
    expect(cancel).toHaveBeenCalledWith('req-7');
    expect(onAdded).not.toHaveBeenCalled();
  });

  it('Cancel while the request is opening returns to the form and cancels it once it exists', async () => {
    const started = deferred<unknown>();
    spyOn(EnvironmentService, 'StartPairRequest').mockImplementation(
      () => started.promise as never,
    );
    modeRadio('address').click();
    await flush();
    setValue(input('Server address'), '192.168.1.10:7420');
    button('Connect')?.click();
    await flush();
    button('Cancel')?.click();
    await flush();
    expect(button('Connect')).toBeDefined();
    started.resolve({ request_id: 'req-8', code: '482913', fingerprint: 'ab' });
    await flush();
    expect(cancel).toHaveBeenCalledWith('req-8');
    expect(document.body.textContent).not.toContain('Waiting for approval');
  });

  it('a host approval that lands at the moment of Cancel refreshes the list, with no toast and no onAdded', async () => {
    const awaited = deferred<unknown>();
    spyOn(EnvironmentService, 'StartPairRequest').mockImplementation(() =>
      resolvedCall({ request_id: 'req-1', code: '482913', fingerprint: 'ab' }),
    );
    spyOn(EnvironmentService, 'AwaitPairRequest').mockImplementation(
      () => awaited.promise as never,
    );
    const list = spyOn(EnvironmentService, 'List').mockImplementation(() =>
      resolvedCall([envView({ id: 'office', name: 'Office' })]),
    );
    const success = spyOn(toast, 'success').mockImplementation(() => '');
    const onAdded = mock(() => undefined);
    unmount();
    mount({ onAdded });
    await startWaiting();
    button('Cancel')?.click();
    await flush();
    list.mockClear();
    awaited.resolve(envView({ id: 'office', name: 'Office' }));
    await flush();
    expect(cancel).toHaveBeenCalledWith('req-1');
    expect(list).toHaveBeenCalled();
    expect(success).not.toHaveBeenCalled();
    expect(onAdded).not.toHaveBeenCalled();
    success.mockRestore();
  });

  it('maps expired and limited requests to clear messages', async () => {
    spyOn(EnvironmentService, 'StartPairRequest').mockImplementation(() =>
      resolvedCall({ request_id: 'req-1', code: '482913', fingerprint: 'ab' }),
    );
    const awaitSpy = spyOn(EnvironmentService, 'AwaitPairRequest').mockImplementation(() =>
      rejectedCall(new Error('approval_expired')),
    );
    await startWaiting();
    expect(document.body.textContent).toContain('Request expired — try again');
    awaitSpy.mockImplementation(() => rejectedCall(new Error('approval_limited')));
    button('Connect')?.click();
    await flush();
    expect(document.body.textContent).toContain('Too many requests — wait a few minutes');
  });

  it('maps a denied request to a clear message', async () => {
    spyOn(EnvironmentService, 'StartPairRequest').mockImplementation(() =>
      resolvedCall({ request_id: 'req-1', code: '482913', fingerprint: 'ab' }),
    );
    spyOn(EnvironmentService, 'AwaitPairRequest').mockImplementation(() =>
      rejectedCall(new Error('approval_denied')),
    );
    await startWaiting();
    expect(document.body.textContent).toContain('Request denied');
  });
});

describe('AddEnvironmentForm pair-link prefill', () => {
  const LINK =
    'fabrik://pair?u=wss%3A%2F%2Fpair.example.test%3A7420&fp=' +
    'abababababababababababababababababababababababababababababababab' +
    '&c=fbk-abcdefghijklmnopqrstuvwxyz';

  it('shows the host and short fingerprint and pairs only when Pair is clicked', async () => {
    spyOn(EnvironmentService, 'List').mockImplementation(() => resolvedCall([]));
    const add = spyOn(EnvironmentService, 'Add').mockImplementation(() =>
      resolvedCall(envView({ id: 'new' })),
    );
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <AddEnvironmentForm />, host);
    try {
      setPairPrefill({
        raw: LINK,
        host: 'pair.example.test:7420',
        fingerprintShort: 'abababababa…ababab',
      });
      await flush();

      expect(input('Pair link').value).toBe(LINK);
      expect(host.textContent).toContain('pair.example.test:7420');
      expect(host.textContent).toContain('abababababa…ababab');
      expect(add).not.toHaveBeenCalled();

      button('Pair')?.click();
      await flush();
      expect(add).toHaveBeenCalledTimes(1);
      expect(add).toHaveBeenCalledWith(LINK, '');
    } finally {
      dispose();
      host.remove();
      mock.restore();
      consumePairPrefill();
    }
  });
});
