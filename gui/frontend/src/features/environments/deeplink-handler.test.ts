import { afterEach, beforeEach, describe, expect, it, mock, spyOn } from 'bun:test';
import { toast } from 'solid-sonner';
import { EnvironmentService } from '../../lib/api/services.gen';
import { resolvedCall } from './env-test-support';
import {
  consumePairPrefill,
  createDeepLinkHandler,
  pairPrefill,
  startDeepLinkListener,
  type DeepLinkDeps,
} from './deeplink-handler';

const PAIR_LINK =
  'fabrik://pair?u=wss%3A%2F%2Fpair.example.test%3A7420&fp=' +
  'abababababababababababababababababababababababababababababababab' +
  '&c=fbk-abcdefghijklmnopqrstuvwxyz';

const PARSED = { host: 'pair.example.test:7420', fingerprint_short: 'abababababa…ababab' };

/** Test double for the handler's dependencies. A link that is not a pair link fails to parse. */
function fakeDeps(
  overrides: Partial<DeepLinkDeps> = {},
): DeepLinkDeps & { settingsOpened: number } {
  const deps = {
    settingsOpened: 0,
    parsePairLink: (raw: string) =>
      raw.startsWith('fabrik://pair?') && raw.includes('&fp=')
        ? Promise.resolve(PARSED)
        : Promise.reject(new Error('pair link must start with fabrik://pair')),
    openSettings: () => {
      deps.settingsOpened += 1;
    },
    now: () => 0,
    ...overrides,
  };
  return deps;
}

const flush = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));

describe('deep link handler', () => {
  let add: ReturnType<typeof spyOn>;
  let errorToast: ReturnType<typeof spyOn>;

  beforeEach(() => {
    add = spyOn(EnvironmentService, 'Add').mockImplementation(() => resolvedCall({} as never));
    errorToast = spyOn(toast, 'error').mockImplementation(() => '');
  });

  afterEach(() => {
    mock.restore();
    consumePairPrefill();
  });

  it('opens Settings with the pair form prefilled and never pairs until the user clicks', async () => {
    const deps = fakeDeps();
    await createDeepLinkHandler(deps)(PAIR_LINK);

    expect(deps.settingsOpened).toBe(1);
    expect(pairPrefill()).toEqual({
      raw: PAIR_LINK,
      host: PARSED.host,
      fingerprintShort: PARSED.fingerprint_short,
    });
    expect(add).not.toHaveBeenCalled();
    expect(errorToast).not.toHaveBeenCalled();
  });

  it('shows Unsupported Fabrik link for other actions and malformed links, and opens nothing', async () => {
    const deps = fakeDeps();
    const handle = createDeepLinkHandler(deps);
    await handle('fabrik://open?repo=x');
    await handle('fabrik://pair?u=not-a-server');

    expect(errorToast).toHaveBeenCalledTimes(2);
    expect(errorToast).toHaveBeenCalledWith('Unsupported Fabrik link');
    expect(deps.settingsOpened).toBe(0);
    expect(pairPrefill()).toBeNull();
    expect(add).not.toHaveBeenCalled();
  });

  it('handles an identical link received twice within two seconds once', async () => {
    let clock = 1_000;
    const deps = fakeDeps({ now: () => clock });
    const handle = createDeepLinkHandler(deps);

    await handle(PAIR_LINK);
    clock += 1_500;
    await handle(PAIR_LINK);
    expect(deps.settingsOpened).toBe(1);

    clock += 3_000;
    await handle(PAIR_LINK);
    expect(deps.settingsOpened).toBe(2);
  });

  it('drains links queued before the frontend was ready, then handles live events', async () => {
    const listeners = new Map<string, (data: unknown) => void>();
    const ready = mock(() => Promise.resolve([PAIR_LINK]));
    const deps = fakeDeps();

    startDeepLinkListener({
      ...deps,
      ready,
      on: (name, cb) => {
        listeners.set(name, cb);
        return () => listeners.delete(name);
      },
    });
    await flush();

    expect(ready).toHaveBeenCalledTimes(1);
    expect(deps.settingsOpened).toBe(1);

    listeners.get('deeplink:open')?.({ url: 'fabrik://open?repo=x' });
    await flush();
    expect(errorToast).toHaveBeenCalledWith('Unsupported Fabrik link');
    expect(add).not.toHaveBeenCalled();
  });
});
