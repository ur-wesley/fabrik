import { describe, expect, test } from 'bun:test';
import {
  buildRepoFileRefPayload,
  extractDroppedEntriesFromDataTransfer,
  FABRIK_DROP_MIME,
  FABRIK_FILE_REF_MIME,
  isExternalIntakeDrag,
  parseWailsFilesDroppedEvent,
} from './drop-intake';

function makeMockDT(
  entries: Readonly<Record<string, string>>,
  files: readonly File[] = [],
): DataTransfer {
  const types = [...Object.keys(entries), ...(files.length > 0 ? ['Files'] : [])];
  return {
    types,
    files: files as unknown as FileList,
    getData: (type: string) => entries[type] ?? '',
    setData: () => {},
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
      pin_to_rail: true,
      files: ['C:\\Tools\\Code.exe'],
    });
  });
});
