import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { DockedPanel, DockedPanelHeader, DockedPanelTitle } from './docked-panel';

describe('DockedPanel', () => {
  test('edge sheet floats without scrim and closes via Escape or close button', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [open, setOpen] = createSignal(true);
    let closeCalls = 0;

    const dispose = render(
      () => (
        <DockedPanel
          open={open()}
          onClose={() => {
            closeCalls += 1;
            setOpen(false);
          }}
          ariaLabel="Sample edge sheet"
          defaultSize={420}
          data-testid="sample-edge-sheet"
        >
          <DockedPanelHeader
            onClose={() => {
              closeCalls += 1;
              setOpen(false);
            }}
            closeLabel="Close sample sheet"
          >
            <DockedPanelTitle>Sample Edge Sheet</DockedPanelTitle>
          </DockedPanelHeader>
          <div class="p-3">Sheet body</div>
        </DockedPanel>
      ),
      host,
    );

    try {
      await Promise.resolve();
      const panel = document.body.querySelector('[data-testid="sample-edge-sheet"]');
      expect(panel).not.toBeNull();
      expect(panel?.classList.contains('surface-floating')).toBe(true);
      expect(document.body.querySelector('[role="dialog"]')).toBeNull();
      expect(document.body.querySelector('.scrim-blur')).toBeNull();
      expect(panel?.querySelector('[role="separator"]')).not.toBeNull();

      window.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      await Promise.resolve();
      expect(closeCalls).toBe(1);
      expect(document.body.querySelector('[data-testid="sample-edge-sheet"]')).toBeNull();

      setOpen(true);
      await Promise.resolve();
      const closeBtn = document.body.querySelector<HTMLButtonElement>(
        'button[aria-label="Close sample sheet"]',
      );
      expect(closeBtn).not.toBeNull();
      closeBtn?.click();
      await Promise.resolve();
      expect(closeCalls).toBe(2);
      expect(document.body.querySelector('[data-testid="sample-edge-sheet"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('peek sheet dims lightly and dismisses on backdrop click', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [open, setOpen] = createSignal(true);
    let closeCalls = 0;

    const dispose = render(
      () => (
        <DockedPanel
          open={open()}
          onClose={() => {
            closeCalls += 1;
            setOpen(false);
          }}
          variant="peek"
          ariaLabel="Sample peek sheet"
          defaultSize={720}
          data-testid="sample-peek-sheet"
        >
          <div class="p-3">Peek body</div>
        </DockedPanel>
      ),
      host,
    );

    try {
      await Promise.resolve();
      const panel = document.body.querySelector('[data-testid="sample-peek-sheet"]');
      const backdrop = document.body.querySelector<HTMLElement>(
        '[data-testid="sample-peek-sheet-backdrop"]',
      );
      expect(panel).not.toBeNull();
      expect(backdrop).not.toBeNull();
      expect(document.body.querySelector('.scrim-blur')).toBeNull();

      backdrop?.click();
      await Promise.resolve();
      expect(closeCalls).toBe(1);
      expect(document.body.querySelector('[data-testid="sample-peek-sheet"]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });
});
