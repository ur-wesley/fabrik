import { afterEach, describe, expect, test } from 'bun:test';
import { onMount, type JSX } from 'solid-js';
import { render } from 'solid-js/web';
import { STORAGE_DROP_OPEN_KEY } from '../../core/constants';
import { readBoolean, removeKey, writeBoolean } from '../../core/storage';
import { setActiveEnvForTest } from '../../lib/api/env-runtime';
import { useAppNavigation } from './use-app-navigation';

const remoteKey = `${STORAGE_DROP_OPEN_KEY}@env:remote-1`;

type Nav = ReturnType<typeof useAppNavigation>;

function NavProbe(props: { readonly onReady: (nav: Nav) => void }): JSX.Element {
  const nav = useAppNavigation({
    initialRepo: null,
    getCurrentRepo: () => null,
    onSwitchRepo: () => undefined,
  });
  onMount(() => {
    props.onReady(nav);
  });
  return null;
}

/** Mounts the navigation hook and hands its accessors to `run` once effects have flushed. */
function withNav(run: (nav: Nav) => void): () => void {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(() => <NavProbe onReady={run} />, host);
  return () => {
    dispose();
    host.remove();
  };
}

describe('Drop drawer state per environment', () => {
  let unmount: (() => void) | undefined;

  afterEach(() => {
    unmount?.();
    unmount = undefined;
    setActiveEnvForTest('local');
    removeKey(STORAGE_DROP_OPEN_KEY);
    removeKey(remoteKey);
  });

  test('hydrates from the key of the active environment, not the local one', () => {
    writeBoolean(STORAGE_DROP_OPEN_KEY, true);

    setActiveEnvForTest('local');
    unmount = withNav((nav) => expect(nav.dropDrawerOpen()).toBe(true));

    setActiveEnvForTest('remote-1');
    unmount = withNav((nav) => expect(nav.dropDrawerOpen()).toBe(false));

    writeBoolean(remoteKey, true);
    unmount = withNav((nav) => expect(nav.dropDrawerOpen()).toBe(true));
  });

  test('persists to the key of the active environment and leaves the local one alone', async () => {
    setActiveEnvForTest('remote-1');
    unmount = withNav((nav) => nav.setDropDrawerOpen(true));
    await new Promise((resolve) => setTimeout(resolve, 10));

    expect(readBoolean(remoteKey, false)).toBe(true);
    expect(readBoolean(STORAGE_DROP_OPEN_KEY, false)).toBe(false);
  });
});
