import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import {
  GlassHint,
  GlassSheetBody,
  glassSheetHintClass,
  glassSheetPopoverClass,
} from './glass-sheet';

describe('GlassSheet reactivity', () => {
  test('GlassSheetBody updates compact margins when variant switches cleanly', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [variant, setVariant] = createSignal<'sheet' | 'hint'>('sheet');

    const dispose = render(
      () => (
        <GlassSheetBody
          iconClass="i-mdi-console"
          title="Terminal"
          purpose="Run project shell commands."
          command="Ctrl+`"
          variant={variant()}
        />
      ),
      host,
    );
    try {
      const purposeEl = Array.from(host.querySelectorAll('p')).find((p) =>
        p.textContent?.includes('Run project shell commands.'),
      );
      expect(purposeEl?.className.split(/\s+/)).toContain('mt-1.5');
      expect(purposeEl?.className.split(/\s+/)).not.toContain('mt-1');

      setVariant('hint');
      expect(purposeEl?.className.split(/\s+/)).toContain('mt-1');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('GlassHint toggles wrapper span cleanly when disabled changes', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [disabled, setDisabled] = createSignal(true);

    const dispose = render(
      () => (
        <GlassHint
          iconClass="i-mdi-play"
          title="Run checks"
          purpose="Run unit tests."
          command="bun test"
          aria-label="Run checks"
          disabled={disabled()}
        >
          <span>Run</span>
        </GlassHint>
      ),
      host,
    );
    try {
      expect(host.firstElementChild?.tagName).toBe('SPAN');
      setDisabled(false);
      expect(host.firstElementChild?.tagName).toBe('BUTTON');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('glassSheetPopoverClass and glassSheetHintClass preserve surface-floating glass edge without shadow-lg clobber', () => {
    for (const cls of [glassSheetPopoverClass, glassSheetHintClass]) {
      const tokens = cls.split(/\s+/);
      expect(tokens).toContain('surface-floating');
      expect(tokens).not.toContain('shadow-lg');
    }
  });
});
