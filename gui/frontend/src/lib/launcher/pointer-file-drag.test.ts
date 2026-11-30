import { describe, expect, test } from 'bun:test';
import {
  repoFileDragAttrs,
  parseWailsFilesDroppedEvent,
  type PointerFileDropDetail,
} from './drop-intake';
import {
  attachPointerFileDrag,
  parsePointerFileDropDetail,
  type PointerDragState,
} from './pointer-file-drag';

function createPointerEvent(
  type: string,
  opts: {
    readonly clientX: number;
    readonly clientY: number;
    readonly button?: number;
    readonly buttons?: number;
  },
): PointerEvent {
  const ev = new window.Event(type, { bubbles: true, cancelable: true }) as PointerEvent;
  Object.defineProperty(ev, 'clientX', { value: opts.clientX });
  Object.defineProperty(ev, 'clientY', { value: opts.clientY });
  Object.defineProperty(ev, 'button', { value: opts.button ?? 0 });
  Object.defineProperty(ev, 'buttons', { value: opts.buttons ?? (type === 'pointerup' ? 0 : 1) });
  return ev;
}

describe('pointer-file-drag', () => {
  test('repoFileDragAttrs sets declarative attributes and disables native browser drag', () => {
    expect(repoFileDragAttrs('C:\\Arbeit\\fabrik', 'gui/main.go:10', false)).toEqual({
      'data-fabrik-drag-abs': 'C:\\Arbeit\\fabrik\\gui\\main.go',
      'data-fabrik-drag-dir': undefined,
      draggable: false,
    });
    expect(repoFileDragAttrs('C:\\Arbeit\\fabrik', '.', true)).toEqual({
      'data-fabrik-drag-abs': 'C:\\Arbeit\\fabrik',
      'data-fabrik-drag-dir': 'true',
      draggable: false,
    });
    expect(repoFileDragAttrs('', 'gui/main.go', false)).toEqual({});
  });

  test('does not activate on short click (< 6px) and dispatches pointer drop after >= 6px drag', () => {
    const srcEl = document.createElement('button');
    srcEl.setAttribute('data-fabrik-drag-abs', 'C:\\Arbeit\\fabrik\\README.md');
    document.body.appendChild(srcEl);

    const targetDir = document.createElement('li');
    targetDir.setAttribute('data-drop-zone', 'quick-reach-dir');
    targetDir.setAttribute('data-item-id', 'qri-folder');
    targetDir.setAttribute('data-drop-label', 'Docs');
    document.body.appendChild(targetDir);

    let hoveredList: Element[] = [srcEl];
    const states: (PointerDragState | null)[] = [];
    const droppedDetails: PointerFileDropDetail[] = [];
    targetDir.addEventListener('fabrik:pointer-file-drop', (ev) => {
      const parsed = parsePointerFileDropDetail(ev);
      if (parsed !== null) {
        droppedDetails.push(parsed);
      }
    });

    const detach = attachPointerFileDrag({
      getRepoPath: () => 'C:\\Arbeit\\fabrik',
      getElementsAtPoint: () => hoveredList,
      onStateChange: (s) => states.push(s),
    });

    try {
      // Short click (< 6px) does not trigger drag
      srcEl.dispatchEvent(createPointerEvent('pointerdown', { clientX: 10, clientY: 10 }));
      window.dispatchEvent(createPointerEvent('pointermove', { clientX: 12, clientY: 12 }));
      window.dispatchEvent(createPointerEvent('pointerup', { clientX: 12, clientY: 12 }));
      expect(droppedDetails).toEqual([]);
      expect(states.some((s) => s !== null)).toBe(false);

      // Long drag (>= 6px) over targetDir dispatches drop
      srcEl.dispatchEvent(createPointerEvent('pointerdown', { clientX: 10, clientY: 10 }));
      hoveredList = [targetDir];
      window.dispatchEvent(createPointerEvent('pointermove', { clientX: 40, clientY: 40 }));
      expect(targetDir.getAttribute('data-pointer-drop-target')).toBe('true');
      expect(states.at(-1)?.actionLabel).toBe('Copy to Docs');

      window.dispatchEvent(createPointerEvent('pointerup', { clientX: 40, clientY: 40 }));
      expect(targetDir.getAttribute('data-pointer-drop-target')).toBeNull();
      expect(droppedDetails).toEqual([
        {
          sources: ['C:\\Arbeit\\fabrik\\README.md'],
          isDir: false,
          draggedQuickReachId: '',
        },
      ]);
    } finally {
      detach();
      srcEl.remove();
      targetDir.remove();
    }
  });

  test('ignores dnd-sortable Quick Reach rows and handles entity links', () => {
    const sortableRow = document.createElement('li');
    sortableRow.setAttribute('data-dnd-sortable', 'true');
    sortableRow.setAttribute('data-quick-reach-copy-id', 'qri-1');
    sortableRow.setAttribute('data-quick-reach-copy-target', 'DESIGN.md');
    document.body.appendChild(sortableRow);

    const entityLink = document.createElement('a');
    entityLink.className = 'fabrik-entity-link';
    entityLink.setAttribute('data-entity-kind', 'file');
    entityLink.setAttribute('data-entity-id', 'gui/main.go:12');
    document.body.appendChild(entityLink);

    const targetDir = document.createElement('li');
    targetDir.setAttribute('data-drop-zone', 'quick-reach-dir');
    targetDir.setAttribute('data-item-id', 'qri-folder');
    document.body.appendChild(targetDir);

    const dropped: string[] = [];
    targetDir.addEventListener('fabrik:pointer-file-drop', (ev) => {
      const detail = parsePointerFileDropDetail(ev);
      if (detail !== null) {
        dropped.push(...detail.sources);
      }
    });

    const detach = attachPointerFileDrag({
      getRepoPath: () => 'C:\\Arbeit\\fabrik',
      getElementsAtPoint: () => [targetDir],
    });
    try {
      sortableRow.dispatchEvent(createPointerEvent('pointerdown', { clientX: 0, clientY: 0 }));
      window.dispatchEvent(createPointerEvent('pointermove', { clientX: 50, clientY: 50 }));
      window.dispatchEvent(createPointerEvent('pointerup', { clientX: 50, clientY: 50 }));
      expect(dropped).toEqual([]);

      entityLink.dispatchEvent(createPointerEvent('pointerdown', { clientX: 0, clientY: 0 }));
      window.dispatchEvent(createPointerEvent('pointermove', { clientX: 50, clientY: 50 }));
      window.dispatchEvent(createPointerEvent('pointerup', { clientX: 50, clientY: 50 }));
      expect(dropped).toEqual(['C:\\Arbeit\\fabrik\\gui\\main.go']);
    } finally {
      detach();
      sortableRow.remove();
      entityLink.remove();
      targetDir.remove();
      expect(parseWailsFilesDroppedEvent(null)).toBeNull();
    }
  });
});
