import { describe, expect, it } from 'bun:test';
import { createSignal, onCleanup, onMount } from 'solid-js';
import { render } from 'solid-js/web';
import { latticeLayout, latticeTabs } from './lattice-builders';
import type { LatticeViewDefinition, LatticeWorkspaceState } from './lattice-types';
import { LatticeWorkspace } from './lattice-workspace';

describe('LatticeWorkspace keep-alive, zoom button, and scroll-into-frame', () => {
  it('preserves live DOM and reactive state without unmounting across tab, zoom button click, wheel scroll-into-frame, and Escape', async () => {
    let mounts = 0;
    let cleanups = 0;
    const [probeCounter, setProbeCounter] = createSignal(0);

    const views: readonly LatticeViewDefinition[] = [
      {
        id: 'probe',
        title: 'Probe',
        icon: 'i-mdi-pulse',
        render: () => {
          onMount(() => {
            mounts += 1;
          });
          onCleanup(() => {
            cleanups += 1;
          });
          return (
            <div data-testid="probe-body">
              <span data-testid="probe-count">{probeCounter()}</span>
              <input data-testid="probe-input" value="initial" />
            </div>
          );
        },
      },
      {
        id: 'notes',
        title: 'Notes',
        icon: 'i-mdi-note-text-outline',
        render: () => <div data-testid="notes-body">Notes content</div>,
      },
    ];

    const initialState: LatticeWorkspaceState = {
      version: 1,
      focusedNodeId: 'tabs-main',
      zoomStack: [],
      hiddenViewIds: [],
      floating: [],
      root: {
        id: 'split-root',
        kind: 'split',
        direction: 'row',
        sizes: [40, 60],
        children: [
          {
            id: 'tabs-main',
            kind: 'tabs',
            tabs: ['probe', 'notes'],
            activeTab: 'probe',
          },
          {
            id: 'tabs-side',
            kind: 'tabs',
            tabs: [],
            activeTab: null,
          },
        ],
      },
    };
    // Ensure tabs-side has a valid view so normalization keeps split-root intact
    const stateWithBoth: LatticeWorkspaceState = {
      ...initialState,
      root: {
        id: 'split-root',
        kind: 'split',
        direction: 'row',
        sizes: [40, 60],
        children: [
          {
            id: 'tabs-main',
            kind: 'tabs',
            tabs: ['probe'],
            activeTab: 'probe',
          },
          {
            id: 'tabs-side',
            kind: 'tabs',
            tabs: ['notes'],
            activeTab: 'notes',
          },
        ],
      },
    };

    const host = document.createElement('div');
    document.body.appendChild(host);

    const dispose = render(
      () => <LatticeWorkspace views={views} initialState={stateWithBoth} persist={false} />,
      host,
    );

    await Promise.resolve();

    expect(mounts).toBe(1);
    expect(cleanups).toBe(0);

    const inputBefore = host.querySelector<HTMLInputElement>('[data-testid="probe-input"]');
    expect(inputBefore).not.toBeNull();
    if (inputBefore !== null) {
      inputBefore.value = 'edited-live-text';
    }
    setProbeCounter(42);
    await Promise.resolve();

    // Click the Zoom panel button on the UNFOCUSED second panel (tabs-side)
    // This triggers pointerdown (focusNode) + click (zoomInto) and must NOT unmount the button mid-click!
    const sidePanel = host.querySelector<HTMLElement>('[data-lattice-panel="tabs-side"]');
    const zoomBtn = sidePanel?.querySelector<HTMLButtonElement>('button[aria-label="Zoom panel"]');
    expect(zoomBtn).not.toBeNull();
    zoomBtn?.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }));
    zoomBtn?.click();
    await Promise.resolve();

    expect(host.querySelector('[data-testid="lattice-zoom-breadcrumbs"]')).not.toBeNull();
    const stage = host.querySelector<HTMLElement>('[data-lattice-camera-stage="true"]');
    expect(stage?.style.width).toBe('166.6667%');

    // Escape steps back out to 100%
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await Promise.resolve();
    expect(host.querySelector('[data-testid="lattice-zoom-breadcrumbs"]')).toBeNull();
    expect(stage?.style.width).toBe('100%');

    // Default focus mode: single Ctrl+Wheel notch directly snaps onto tabs-side (60% -> 166.6667%)
    expect(sidePanel).not.toBeNull();
    const wheelInEvent = Object.assign(
      new window.MouseEvent('wheel', {
        ctrlKey: true,
        clientX: 150,
        clientY: 100,
        bubbles: true,
        cancelable: true,
      }),
      { deltaY: -120 },
    );
    sidePanel?.dispatchEvent(wheelInEvent);
    await Promise.resolve();

    expect(host.querySelector('[data-testid="lattice-zoom-breadcrumbs"]')).not.toBeNull();
    expect(stage?.style.width).toBe('166.6667%');
    expect(stage?.style.transform).toBe('translate3d(-40.0000%, 0.0000%, 0)');

    // Reverse notch snaps directly back out to Root
    const wheelOutEvent = Object.assign(
      new window.MouseEvent('wheel', {
        ctrlKey: true,
        clientX: 150,
        clientY: 100,
        bubbles: true,
        cancelable: true,
      }),
      { deltaY: 120 },
    );
    sidePanel?.dispatchEvent(wheelOutEvent);
    await Promise.resolve();
    expect(host.querySelector('[data-testid="lattice-zoom-breadcrumbs"]')).toBeNull();
    expect(stage?.style.width).toBe('100%');

    // Probe stayed mounted once with zero cleanups and preserved live input
    expect(mounts).toBe(1);
    expect(cleanups).toBe(0);
    const inputAfter = host.querySelector<HTMLInputElement>('[data-testid="probe-input"]');
    expect(inputAfter === inputBefore).toBe(true);
    expect(inputAfter?.value).toBe('edited-live-text');

    dispose();
    host.remove();
  });

  it('keeps Probe mounted at 1 mount across programmatic split, float, hide, and restore', async () => {
    let mounts = 0;
    let cleanups = 0;

    const views: readonly LatticeViewDefinition[] = [
      {
        id: 'probe',
        title: 'Probe',
        icon: 'i-mdi-pulse',
        render: () => {
          onMount(() => {
            mounts += 1;
          });
          onCleanup(() => {
            cleanups += 1;
          });
          return <input data-testid="keep-input" value="hello" />;
        },
      },
      {
        id: 'secondary',
        title: 'Secondary',
        icon: 'i-mdi-layers-outline',
        render: () => <div>Secondary</div>,
      },
    ];

    const [controlled, setControlled] = createSignal<LatticeWorkspaceState>({
      version: 1,
      focusedNodeId: 'tabs-1',
      zoomStack: [],
      hiddenViewIds: [],
      floating: [],
      root: {
        id: 'tabs-1',
        kind: 'tabs',
        tabs: ['probe', 'secondary'],
        activeTab: 'probe',
      },
    });

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <LatticeWorkspace
          views={views}
          initialState={controlled()}
          controlledState={controlled()}
          onStateChange={setControlled}
          persist={false}
        />
      ),
      host,
    );

    await Promise.resolve();
    const initialInput = host.querySelector<HTMLInputElement>('[data-testid="keep-input"]');
    expect(mounts).toBe(1);
    expect(cleanups).toBe(0);

    setControlled((prev) => ({
      ...prev,
      root: { id: 'tabs-1', kind: 'tabs', tabs: ['secondary'], activeTab: 'secondary' },
      floating: [
        {
          id: 'float-1',
          rect: { x: 20, y: 20, width: 320, height: 220 },
          zIndex: 25,
          node: { id: 'tabs-float', kind: 'tabs', tabs: ['probe'], activeTab: 'probe' },
        },
      ],
    }));
    await Promise.resolve();
    expect(mounts).toBe(1);
    expect(cleanups).toBe(0);
    expect(
      host.querySelector<HTMLInputElement>('[data-testid="keep-input"]') === initialInput,
    ).toBe(true);

    setControlled((prev) => ({
      ...prev,
      floating: [],
      hiddenViewIds: ['probe'],
    }));
    await Promise.resolve();
    expect(mounts).toBe(1);
    expect(cleanups).toBe(0);
    expect(
      host.querySelector<HTMLInputElement>('[data-testid="keep-input"]') === initialInput,
    ).toBe(true);

    dispose();
    host.remove();
  });

  it('snaps directly through multi-level nested splits on consecutive Ctrl+Wheel notches', async () => {
    const views: readonly LatticeViewDefinition[] = [
      { id: 'v1', title: 'Left', icon: 'i-mdi-pulse', render: () => <div>Left</div> },
      { id: 'v2', title: 'TopRight', icon: 'i-mdi-pulse', render: () => <div>TopRight</div> },
      { id: 'v3', title: 'DeepLeaf', icon: 'i-mdi-pulse', render: () => <div>DeepLeaf</div> },
    ];
    const nested: LatticeWorkspaceState = {
      version: 1,
      focusedNodeId: 'tabs-left',
      zoomStack: [],
      hiddenViewIds: [],
      floating: [],
      root: {
        id: 'split-outer',
        kind: 'split',
        direction: 'row',
        sizes: [50, 50],
        children: [
          { id: 'tabs-left', kind: 'tabs', tabs: ['v1'], activeTab: 'v1' },
          {
            id: 'split-inner',
            kind: 'split',
            direction: 'col',
            sizes: [50, 50],
            children: [
              { id: 'tabs-top', kind: 'tabs', tabs: ['v2'], activeTab: 'v2' },
              { id: 'tabs-deep', kind: 'tabs', tabs: ['v3'], activeTab: 'v3' },
            ],
          },
        ],
      },
    };

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <LatticeWorkspace views={views} initialState={nested} persist={false} />,
      host,
    );
    await Promise.resolve();

    const deepPanel = host.querySelector<HTMLElement>('[data-lattice-panel="tabs-deep"]');
    const stage = host.querySelector<HTMLElement>('[data-lattice-camera-stage="true"]');
    expect(deepPanel).not.toBeNull();

    const dispatchWheel = (deltaY: number): void => {
      deepPanel?.dispatchEvent(
        Object.assign(
          new window.MouseEvent('wheel', {
            ctrlKey: true,
            clientX: 200,
            clientY: 200,
            bubbles: true,
            cancelable: true,
          }),
          { deltaY },
        ),
      );
    };

    // Notch 1: Root -> split-inner (50% wide, 100% tall)
    dispatchWheel(-120);
    await Promise.resolve();
    expect(stage?.style.width).toBe('200.0000%');
    expect(stage?.style.height).toBe('100.0000%');

    // Notch 2: split-inner -> tabs-deep (50% wide, 50% tall -> 200% x 200%)
    dispatchWheel(-120);
    await Promise.resolve();
    expect(stage?.style.width).toBe('200.0000%');
    expect(stage?.style.height).toBe('200.0000%');

    // Notch 3 (down): tabs-deep -> split-inner
    dispatchWheel(120);
    await Promise.resolve();
    expect(stage?.style.width).toBe('200.0000%');
    expect(stage?.style.height).toBe('100.0000%');

    // Notch 4 (down): split-inner -> Root (100%)
    dispatchWheel(120);
    await Promise.resolve();
    expect(stage?.style.width).toBe('100%');
    expect(host.querySelector('[data-testid="lattice-zoom-breadcrumbs"]')).toBeNull();

    dispose();
    host.remove();
  });

  it('supports zero-config auto layout, live reactive render context, and floating wheel isolation', async () => {
    const observedZoomed: boolean[] = [];
    const views: readonly LatticeViewDefinition[] = [
      {
        id: 'alpha',
        title: 'Alpha',
        icon: 'i-mdi-pulse',
        render: (ctx) => (
          <div data-testid="alpha-view">
            <span data-testid="alpha-zoomed">{String(ctx.isZoomed)}</span>
            <span data-testid="alpha-active">{String(ctx.isActive)}</span>
            <button
              type="button"
              data-testid="alpha-zoom-trigger"
              onClick={() => {
                ctx.zoomPanel();
                observedZoomed.push(ctx.isZoomed);
              }}
            >
              Zoom
            </button>
          </div>
        ),
      },
      {
        id: 'beta',
        title: 'Beta',
        icon: 'i-mdi-note-text-outline',
        render: () => <div data-testid="beta-view">Beta</div>,
      },
    ];

    // Zero-config render without initialState auto-creates root tabs
    const autoHost = document.createElement('div');
    document.body.appendChild(autoHost);
    const autoDispose = render(() => <LatticeWorkspace views={views} persist={false} />, autoHost);
    await Promise.resolve();
    expect(autoHost.querySelector('[data-testid="alpha-view"]')).not.toBeNull();
    expect(autoHost.querySelector('[data-testid="alpha-zoomed"]')?.textContent).toBe('false');
    autoDispose();
    autoHost.remove();

    // Floating wheel isolation + reactive context getter check + controlled camera sync
    const [controlled, setControlled] = createSignal<LatticeWorkspaceState>(
      latticeLayout({
        root: latticeTabs(['alpha'], { id: 'tabs-docked' }),
        floating: [
          {
            id: 'float-box',
            rect: { x: 10, y: 10, width: 280, height: 180 },
            zIndex: 21,
            node: latticeTabs(['beta'], { id: 'tabs-floating-beta' }),
          },
        ],
      }),
    );

    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <LatticeWorkspace
          views={views}
          controlledState={controlled()}
          onStateChange={setControlled}
          persist={false}
        />
      ),
      host,
    );
    await Promise.resolve();

    // Trigger live reactive getter update without unmounting
    host.querySelector<HTMLButtonElement>('[data-testid="alpha-zoom-trigger"]')?.click();
    await Promise.resolve();
    expect(observedZoomed).toEqual([true]);
    expect(host.querySelector('[data-testid="alpha-zoomed"]')?.textContent).toBe('true');

    // Ctrl+Wheel over floating window must NOT zoom out the docked stage
    const floatPanel = host.querySelector<HTMLElement>('[data-lattice-panel="tabs-floating-beta"]');
    expect(floatPanel).not.toBeNull();
    floatPanel?.dispatchEvent(
      Object.assign(
        new window.MouseEvent('wheel', {
          ctrlKey: true,
          clientX: 40,
          clientY: 40,
          bubbles: true,
          cancelable: true,
        }),
        { deltaY: 120 },
      ),
    );
    await Promise.resolve();
    expect(host.querySelector('[data-testid="alpha-zoomed"]')?.textContent).toBe('true');

    // Replacing controlledState resets camera cleanly
    setControlled(latticeLayout({ root: latticeTabs(['alpha'], { id: 'tabs-reset' }) }));
    await Promise.resolve();
    expect(host.querySelector('[data-testid="alpha-zoomed"]')?.textContent).toBe('false');

    dispose();
    host.remove();
  });
});
