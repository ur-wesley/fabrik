import { afterEach, describe, expect, test } from 'bun:test';
import {
  buildRepoFileRefPayload,
  extractCopyableSourcesFromDataTransfer,
  extractDroppedEntriesFromDataTransfer,
  FABRIK_DROP_MIME,
  FABRIK_FILE_REF_MIME,
  FABRIK_NATIVE_DRAG_EVENT,
  installNativeDragBridge,
  isExternalIntakeDrag,
  parseWailsFilesDroppedEvent,
  startRepoFileDrag,
  type NativeDragHoverDetail,
} from './drop-intake';

function setNativeDpr(value: number): void {
  Object.defineProperty(window, 'devicePixelRatio', { value, configurable: true });
}

function makeNativeHit(attrs: Record<string, string>): HTMLElement {
  const el = document.createElement('div');
  el.setAttribute('data-file-drop-target', 'true');
  for (const [key, value] of Object.entries(attrs)) {
    el.setAttribute(key, value);
  }
  document.body.appendChild(el);
  return el;
}

type NativeWailsCalls = {
  enter: number[];
  over: Array<readonly [number, number]>;
  leave: number[];
  drop: Array<{ readonly items: unknown; readonly x: number; readonly y: number }>;
};

function installNativeWailsMock(calls: NativeWailsCalls): void {
  Reflect.set(window, '_wails', {
    handleDragEnter: () => {
      calls.enter.push(1);
    },
    handleDragOver: (x: number, y: number) => {
      calls.over.push([x, y] as const);
    },
    handleDragLeave: () => {
      calls.leave.push(1);
    },
    handlePlatformFileDrop: (items: unknown, x: number, y: number) => {
      calls.drop.push({ items, x, y });
    },
  });
}

function latestNativeDetail(
  events: Array<NativeDragHoverDetail | null>,
): NativeDragHoverDetail | null {
  return events.at(-1) ?? null;
}

function makeMockDT(
  entries: Readonly<Record<string, string>>,
  files: readonly File[] = [],
): DataTransfer {
  const store: Record<string, string> = { ...entries };
  return {
    get types() {
      return [...Object.keys(store), ...(files.length > 0 ? ['Files'] : [])];
    },
    files: files as unknown as FileList,
    getData: (type: string) => store[type] ?? '',
    setData: (type: string, val: string) => {
      store[type] = val;
    },
    clearData: () => {},
    setDragImage: () => {},
    dropEffect: 'none',
    effectAllowed: 'all',
    items: [] as unknown as DataTransferItemList,
  };
}

describe('drop-intake helpers', () => {
  test('ignores internal quick reach reorder drags', () => {
    const dt = makeMockDT({
      'application/x-fabrik-quickreach-item': 'qri-1',
      'text/plain': 'C:\\temp\\foo.exe',
    });
    expect(isExternalIntakeDrag(dt)).toBe(false);
    expect(extractDroppedEntriesFromDataTransfer(dt)).toEqual([]);
  });

  test('extracts repo file ref, drop card @path, text/uri-list, and plain paths', () => {
    const refDt = makeMockDT({
      [FABRIK_FILE_REF_MIME]: buildRepoFileRefPayload('C:\\Arbeit\\fabrik', 'gui/main.go', false),
    });
    expect(isExternalIntakeDrag(refDt)).toBe(true);
    expect(extractDroppedEntriesFromDataTransfer(refDt)).toEqual([
      'C:\\Arbeit\\fabrik\\gui\\main.go',
    ]);

    const dropCardDt = makeMockDT({
      [FABRIK_DROP_MIME]: JSON.stringify({
        id: 'd-1',
        body: '@C:\\Tools\\MyApp.exe',
        kind: 'note',
      }),
    });
    expect(extractDroppedEntriesFromDataTransfer(dropCardDt)).toEqual(['C:\\Tools\\MyApp.exe']);

    const uriDt = makeMockDT({
      'text/uri-list':
        '# comment\nfile:///C:/Tools/App%20One.exe\nhttps://github.com/ur-wesley/fabrik\n',
    });
    expect(extractDroppedEntriesFromDataTransfer(uriDt)).toEqual([
      'C:/Tools/App One.exe',
      'https://github.com/ur-wesley/fabrik',
    ]);
  });

  test('parses Wails desktop:files-dropped payloads cleanly', () => {
    expect(parseWailsFilesDroppedEvent(null)).toBeNull();
    expect(parseWailsFilesDroppedEvent({ zone: 'quick-reach', files: [] })).toBeNull();
    expect(
      parseWailsFilesDroppedEvent({
        zone: 'quick-reach',
        group_id: 'qrg-tools',
        pin_to_rail: true,
        files: [' C:\\Tools\\Code.exe ', ''],
      }),
    ).toEqual({
      zone: 'quick-reach',
      group_id: 'qrg-tools',
      item_id: '',
      pin_to_rail: true,
      files: ['C:\\Tools\\Code.exe'],
    });

    expect(
      parseWailsFilesDroppedEvent({
        zone: 'quick-reach-dir',
        item_id: 'qri-repo',
        files: ['C:\\Temp\\note.txt'],
      }),
    ).toEqual({
      zone: 'quick-reach-dir',
      group_id: '',
      item_id: 'qri-repo',
      pin_to_rail: false,
      files: ['C:\\Temp\\note.txt'],
    });
  });

  test('startRepoFileDrag populates FABRIK_FILE_REF_MIME and strips line suffixes', () => {
    const dt = makeMockDT({});
    startRepoFileDrag(
      { dataTransfer: dt } as unknown as DragEvent,
      'C:\\Arbeit\\fabrik',
      '@gui/app.go:42:5',
      false,
    );
    expect(dt.effectAllowed).toBe('copy');
    expect(extractCopyableSourcesFromDataTransfer(dt)).toEqual(['C:\\Arbeit\\fabrik\\gui\\app.go']);
  });

  test('extractCopyableSourcesFromDataTransfer filters out web URLs', () => {
    const dt = makeMockDT({
      'text/uri-list': 'https://example.com\nfile:///C:/Docs/plan.md\n',
    });
    expect(extractCopyableSourcesFromDataTransfer(dt)).toEqual(['C:/Docs/plan.md']);
  });

  test('startRepoFileDrag resolves repo root when filePath is "." or ""', () => {
    const dtDot = makeMockDT({});
    startRepoFileDrag(
      { dataTransfer: dtDot } as unknown as DragEvent,
      'C:\\Arbeit\\fabrik\\',
      '.',
      true,
    );
    expect(extractCopyableSourcesFromDataTransfer(dtDot)).toEqual(['C:\\Arbeit\\fabrik']);

    const dtEmpty = makeMockDT({});
    startRepoFileDrag({ dataTransfer: dtEmpty } as unknown as DragEvent, '/work/repo', '', true);
    expect(extractCopyableSourcesFromDataTransfer(dtEmpty)).toEqual(['/work/repo']);
  });

  test('startRepoFileDrag preserves Windows absolute file/folder paths', () => {
    const dt = makeMockDT({});
    startRepoFileDrag(
      { dataTransfer: dt } as unknown as DragEvent,
      'C:\\Arbeit\\fabrik',
      'C:\\Temp\\exports\\report.md:12',
      false,
    );
    expect(extractCopyableSourcesFromDataTransfer(dt)).toEqual(['C:\\Temp\\exports\\report.md']);
  });
});

describe('installNativeDragBridge', () => {
  const originalElementFromPoint = document.elementFromPoint.bind(document);
  const originalDpr = window.devicePixelRatio;

  afterEach(() => {
    try {
      Reflect.deleteProperty(window, '__fabrikNativeDrag');
    } catch {
      // ignore
    }
    Reflect.deleteProperty(window, '_wails');
    document.elementFromPoint = originalElementFromPoint;
    try {
      Object.defineProperty(window, 'devicePixelRatio', {
        value: originalDpr,
        configurable: true,
      });
    } catch {
      // ignore
    }
    document.body.innerHTML = '';
  });

  test('enter scales physical pixels by DPR and dispatches hover detail', () => {
    const calls = { enter: [], over: [], leave: [], drop: [] } as {
      enter: number[];
      over: Array<readonly [number, number]>;
      leave: number[];
      drop: Array<{ readonly items: unknown; readonly x: number; readonly y: number }>;
    };
    installNativeWailsMock(calls);
    setNativeDpr(2);
    const hit = makeNativeHit({
      'data-drop-zone': 'quick-reach',
      'data-group-id': 'qrg-tools',
      'data-item-id': '',
      'data-drop-label': 'Tools',
      'data-pin-to-rail': 'false',
    });
    document.elementFromPoint = (() => hit) as typeof document.elementFromPoint;

    const seen: Array<NativeDragHoverDetail | null> = [];
    const listener = (ev: Event): void => {
      seen.push((ev as CustomEvent<NativeDragHoverDetail | null>).detail);
    };
    window.addEventListener(FABRIK_NATIVE_DRAG_EVENT, listener);
    try {
      const cleanup = installNativeDragBridge();
      try {
        const bridge = Reflect.get(window, '__fabrikNativeDrag') as (
          phase: string,
          x: number,
          y: number,
          items?: unknown,
        ) => void;
        expect(typeof bridge).toBe('function');
        bridge('enter', 100, 60);
        expect(calls.enter.length).toBe(1);
        expect(calls.over).toEqual([[50, 30]]);
        const detail = latestNativeDetail(seen);
        expect(detail).toEqual({
          zone: 'quick-reach',
          groupId: 'qrg-tools',
          itemId: '',
          label: 'Tools',
          pinToRail: false,
        });
      } finally {
        cleanup();
      }
      expect(Reflect.get(window, '__fabrikNativeDrag')).toBeUndefined();
    } finally {
      window.removeEventListener(FABRIK_NATIVE_DRAG_EVENT, listener);
    }
  });

  test('over dispatches rail pin detail without re-calling enter', () => {
    const calls = { enter: [], over: [], leave: [], drop: [] } as {
      enter: number[];
      over: Array<readonly [number, number]>;
      leave: number[];
      drop: Array<{ readonly items: unknown; readonly x: number; readonly y: number }>;
    };
    installNativeWailsMock(calls);
    setNativeDpr(1);
    const hit = makeNativeHit({
      'data-drop-zone': 'quick-reach',
      'data-group-id': '',
      'data-item-id': '',
      'data-drop-label': '',
      'data-pin-to-rail': 'true',
    });
    document.elementFromPoint = (() => hit) as typeof document.elementFromPoint;
    const seen: Array<NativeDragHoverDetail | null> = [];
    const listener = (ev: Event): void => {
      seen.push((ev as CustomEvent<NativeDragHoverDetail | null>).detail);
    };
    window.addEventListener(FABRIK_NATIVE_DRAG_EVENT, listener);
    try {
      const cleanup = installNativeDragBridge();
      try {
        const bridge = Reflect.get(window, '__fabrikNativeDrag') as (
          phase: string,
          x: number,
          y: number,
          items?: unknown,
        ) => void;
        bridge('over', 10, 20);
        expect(calls.enter.length).toBe(0);
        expect(calls.over).toEqual([[10, 20]]);
        expect(latestNativeDetail(seen)?.pinToRail).toBe(true);
      } finally {
        cleanup();
      }
    } finally {
      window.removeEventListener(FABRIK_NATIVE_DRAG_EVENT, listener);
    }
  });

  test('leave and null hit dispatch null and call handleDragLeave', () => {
    const calls = { enter: [], over: [], leave: [], drop: [] } as {
      enter: number[];
      over: Array<readonly [number, number]>;
      leave: number[];
      drop: Array<{ readonly items: unknown; readonly x: number; readonly y: number }>;
    };
    installNativeWailsMock(calls);
    setNativeDpr(1);
    document.elementFromPoint = (() => null) as unknown as typeof document.elementFromPoint;
    const seen: Array<NativeDragHoverDetail | null> = [];
    const listener = (ev: Event): void => {
      seen.push((ev as CustomEvent<NativeDragHoverDetail | null>).detail);
    };
    window.addEventListener(FABRIK_NATIVE_DRAG_EVENT, listener);
    try {
      const cleanup = installNativeDragBridge();
      try {
        const bridge = Reflect.get(window, '__fabrikNativeDrag') as (
          phase: string,
          x: number,
          y: number,
          items?: unknown,
        ) => void;
        bridge('enter', 5, 5);
        expect(latestNativeDetail(seen)).toBeNull();
        bridge('leave', 5, 5);
        expect(calls.leave.length).toBe(1);
        expect(latestNativeDetail(seen)).toBeNull();
      } finally {
        cleanup();
      }
    } finally {
      window.removeEventListener(FABRIK_NATIVE_DRAG_EVENT, listener);
    }
  });

  test('drop clears hover and forwards files with CSS pixels', () => {
    const calls = { enter: [], over: [], leave: [], drop: [] } as {
      enter: number[];
      over: Array<readonly [number, number]>;
      leave: number[];
      drop: Array<{ readonly items: unknown; readonly x: number; readonly y: number }>;
    };
    installNativeWailsMock(calls);
    setNativeDpr(2);
    const hit = makeNativeHit({
      'data-drop-zone': 'quick-reach',
      'data-group-id': '',
      'data-item-id': '',
      'data-drop-label': '',
      'data-pin-to-rail': 'false',
    });
    document.elementFromPoint = (() => hit) as typeof document.elementFromPoint;
    const seen: Array<NativeDragHoverDetail | null> = [];
    const listener = (ev: Event): void => {
      seen.push((ev as CustomEvent<NativeDragHoverDetail | null>).detail);
    };
    window.addEventListener(FABRIK_NATIVE_DRAG_EVENT, listener);
    try {
      const cleanup = installNativeDragBridge();
      try {
        const bridge = Reflect.get(window, '__fabrikNativeDrag') as (
          phase: string,
          x: number,
          y: number,
          items?: unknown,
        ) => void;
        bridge('drop', 80, 40, ['C:\\Temp\\a.exe']);
        expect(calls.leave.length).toBe(1);
        expect(calls.drop.length).toBe(1);
        expect(calls.drop[0]?.x).toBe(40);
        expect(calls.drop[0]?.y).toBe(20);
        expect(calls.drop[0]?.items).toEqual(['C:\\Temp\\a.exe']);
        expect(latestNativeDetail(seen)).toBeNull();
        bridge('drop', 10, 10, []);
        expect(calls.drop.length).toBe(1);
      } finally {
        cleanup();
      }
    } finally {
      window.removeEventListener(FABRIK_NATIVE_DRAG_EVENT, listener);
    }
  });
});
