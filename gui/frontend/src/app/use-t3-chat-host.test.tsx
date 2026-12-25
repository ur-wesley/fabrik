import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { applyT3ShellChangedEvent, PersistentT3ChatHost } from './use-t3-chat-host';

const flush = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 0));

describe('PersistentT3ChatHost', () => {
  test('mounts on first visit, hides without unmounting, and remounts only after deactivation', async () => {
    const [active, setActive] = createSignal(true);
    const [visible, setVisible] = createSignal(true);
    let mounts = 0;
    const Probe = () => {
      mounts += 1;
      return <div data-testid="probe">alive</div>;
    };
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <PersistentT3ChatHost active={active()} visible={visible()}>
          <Probe />
        </PersistentT3ChatHost>
      ),
      host,
    );
    try {
      await flush();
      expect(mounts).toBe(1);
      const wrapper = () => host.querySelector<HTMLElement>('[data-testid="t3-chat-host"]');
      expect(wrapper()?.classList.contains('invisible')).toBe(false);

      // Switch Fabrik screen: hidden, still mounted (no reload / lost drafts).
      setVisible(false);
      await flush();
      expect(wrapper()?.classList.contains('invisible')).toBe(true);
      // It keeps its layout: display:none breaks T3's message measuring.
      expect(wrapper()?.hidden).toBe(false);
      expect(wrapper()?.classList.contains('hidden')).toBe(false);
      expect(host.querySelector('[data-testid="probe"]')).not.toBeNull();
      expect(mounts).toBe(1);

      setVisible(true);
      await flush();
      expect(mounts).toBe(1);

      // Turning the T3 surface off unmounts; coming back mounts fresh.
      setActive(false);
      await flush();
      expect(host.querySelector('[data-testid="probe"]')).toBeNull();
      setActive(true);
      setVisible(true);
      await flush();
      expect(mounts).toBe(2);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('does not mount before the first visible visit', async () => {
    let mounts = 0;
    const Probe = () => {
      mounts += 1;
      return <div>probe</div>;
    };
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <PersistentT3ChatHost active={true} visible={false}>
          <Probe />
        </PersistentT3ChatHost>
      ),
      host,
    );
    try {
      await flush();
      expect(mounts).toBe(0);
    } finally {
      dispose();
      host.remove();
    }
  });
});

describe('applyT3ShellChangedEvent', () => {
  test('merges project paths and bumps refresh only when the selected thread changed', () => {
    const paths: (readonly string[])[] = [];
    let refreshes = 0;
    const payload = {
      projects: [
        { id: 'p1', title: 'One', path: 'C:/Repo/One' },
        { id: 'p2', title: 'Two', path: 'C:/Repo/Two' },
      ],
      threadIds: ['t-1'],
    };
    applyT3ShellChangedEvent(payload, {
      selectedThreadId: 't-2',
      onProjects: (next) => paths.push(next),
      onRefresh: () => {
        refreshes += 1;
      },
    });
    expect(paths).toEqual([['C:/Repo/One', 'C:/Repo/Two']]);
    expect(refreshes).toBe(0);

    applyT3ShellChangedEvent(payload, {
      selectedThreadId: 't-1',
      onProjects: () => {},
      onRefresh: () => {
        refreshes += 1;
      },
    });
    expect(refreshes).toBe(1);
  });

  test('ignores malformed payloads', () => {
    let called = 0;
    expect(
      applyT3ShellChangedEvent(null, {
        selectedThreadId: 't-1',
        onProjects: () => {
          called += 1;
        },
        onRefresh: () => {
          called += 1;
        },
      }),
    ).toBeNull();
    expect(called).toBe(0);
  });
});
