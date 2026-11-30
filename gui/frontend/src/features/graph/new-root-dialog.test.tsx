import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { NewRootPanel } from './new-root-dialog';

interface CreatedCall {
  readonly title: string;
  readonly body: string;
  readonly kind: string;
}

async function flushMicrotasks(): Promise<void> {
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 20));
}

function setFieldValue(el: HTMLInputElement | HTMLTextAreaElement, value: string): void {
  el.value = value;
  el.dispatchEvent(new Event('input', { bubbles: true }));
}

describe('NewRootPanel', () => {
  test('defaults kind to idea, renders larger textarea, and posts on Create button', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const created: CreatedCall[] = [];
    const [open] = createSignal(true);

    const dispose = render(
      () => (
        <NewRootPanel
          open={open()}
          defaultKind="idea"
          onCancel={() => undefined}
          onCreate={(title, body, kind) => {
            created.push({ title, body, kind });
          }}
        />
      ),
      host,
    );

    try {
      await flushMicrotasks();
      const panel = document.body.querySelector('[data-testid="new-root-panel"]');
      expect(panel).not.toBeNull();

      const kindTrigger = panel?.querySelector('[data-testid="new-root-kind"]');
      expect(kindTrigger?.textContent).toContain('Idea');

      const textarea = panel?.querySelector<HTMLTextAreaElement>(
        'textarea[aria-label="Node description"]',
      );
      expect(textarea).not.toBeNull();
      expect(Number(textarea?.getAttribute('rows') ?? '0')).toBeGreaterThanOrEqual(10);
      expect(textarea?.className).toContain('min-h-56');

      const titleInput = panel?.querySelector<HTMLInputElement>('input[aria-label="Node title"]');
      expect(titleInput).not.toBeNull();
      if (
        titleInput !== null &&
        titleInput !== undefined &&
        textarea !== null &&
        textarea !== undefined
      ) {
        setFieldValue(titleInput, 'Canvas UX');
        setFieldValue(textarea, 'Add kind selector and Ctrl+Enter submit');
      }

      const createBtn = Array.from(panel?.querySelectorAll('button') ?? []).find(
        (btn) => btn.textContent?.trim() === 'Create',
      );
      expect(createBtn).toBeDefined();
      createBtn?.click();
      await flushMicrotasks();

      expect(created).toEqual([
        {
          title: 'Canvas UX',
          body: 'Add kind selector and Ctrl+Enter submit',
          kind: 'idea',
        },
      ]);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('submits with Ctrl+Enter inside description textarea and derives title from body when blank', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const created: CreatedCall[] = [];

    const dispose = render(
      () => (
        <NewRootPanel
          open={true}
          defaultKind="root"
          onCancel={() => undefined}
          onCreate={(title, body, kind) => {
            created.push({ title, body, kind });
          }}
        />
      ),
      host,
    );

    try {
      await flushMicrotasks();
      const panel = document.body.querySelector('[data-testid="new-root-panel"]');
      const kindTrigger = panel?.querySelector('[data-testid="new-root-kind"]');
      expect(kindTrigger?.textContent).toContain('Root');

      const textarea = panel?.querySelector<HTMLTextAreaElement>(
        'textarea[aria-label="Node description"]',
      );
      expect(textarea).not.toBeNull();
      if (textarea !== null && textarea !== undefined) {
        setFieldValue(textarea, 'Quick idea body only\nSecond line');
        textarea.dispatchEvent(
          new KeyboardEvent('keydown', { key: 'Enter', ctrlKey: true, bubbles: true }),
        );
      }
      await flushMicrotasks();

      expect(created).toEqual([
        {
          title: 'Quick idea body only',
          body: 'Quick idea body only\nSecond line',
          kind: 'root',
        },
      ]);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('allows selecting another kind before creating and blocks empty submit with alert', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const created: CreatedCall[] = [];

    const dispose = render(
      () => (
        <NewRootPanel
          open={true}
          defaultKind="idea"
          onCancel={() => undefined}
          onCreate={(title, body, kind) => {
            created.push({ title, body, kind });
          }}
        />
      ),
      host,
    );

    try {
      await flushMicrotasks();
      const panel = document.body.querySelector('[data-testid="new-root-panel"]');
      const createBtn = Array.from(panel?.querySelectorAll('button') ?? []).find(
        (btn) => btn.textContent?.trim() === 'Create',
      );
      createBtn?.click();
      await flushMicrotasks();
      expect(created).toHaveLength(0);
      expect(panel?.querySelector('[role="alert"]')?.textContent).toContain('required');

      const kindTrigger = panel?.querySelector<HTMLButtonElement>('[data-testid="new-root-kind"]');
      expect(kindTrigger).not.toBeNull();
      kindTrigger?.dispatchEvent(
        new PointerEvent('pointerdown', { bubbles: true, cancelable: true, button: 0 }),
      );
      kindTrigger?.click();
      await flushMicrotasks();

      const featureOption = Array.from(document.body.querySelectorAll('[role="option"]')).find(
        (opt) => opt.textContent?.trim() === 'Feature',
      ) as HTMLElement | undefined;
      expect(featureOption).toBeDefined();
      featureOption?.dispatchEvent(
        new PointerEvent('pointerdown', { bubbles: true, cancelable: true, button: 0 }),
      );
      featureOption?.click();
      await flushMicrotasks();

      const titleInput = panel?.querySelector<HTMLInputElement>('input[aria-label="Node title"]');
      if (titleInput !== null && titleInput !== undefined) {
        setFieldValue(titleInput, 'Notification center');
      }
      createBtn?.click();
      await flushMicrotasks();

      expect(created).toEqual([
        {
          title: 'Notification center',
          body: '',
          kind: 'feature',
        },
      ]);
    } finally {
      dispose();
      host.remove();
    }
  });
});
