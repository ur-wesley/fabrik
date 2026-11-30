import { describe, expect, test } from 'bun:test';
import {
  buildRepoFileRefPayload,
  extractCopyableSourcesFromDataTransfer,
  extractDroppedEntriesFromDataTransfer,
  FABRIK_DROP_MIME,
  FABRIK_FILE_REF_MIME,
  isExternalIntakeDrag,
  parseWailsFilesDroppedEvent,
  startRepoFileDrag,
} from './drop-intake';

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
