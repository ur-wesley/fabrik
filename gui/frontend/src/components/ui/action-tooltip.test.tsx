import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import { ActionTipButton, FastTip, TruncateTooltip } from './action-tooltip';

describe('action-tooltip wrappers over Tooltip', () => {
  test('ActionTipButton makes the button the trigger when enabled and never sets a native title', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [disabled, setDisabled] = createSignal(false);

    const dispose = render(
      () => (
        <ActionTipButton
          label="Refresh data"
          kbd="R"
          ariaLabel="Refresh data"
          disabled={disabled()}
        >
          <span>R</span>
        </ActionTipButton>
      ),
      host,
    );

    try {
      const btn = host.querySelector('button');
      expect(btn).not.toBeNull();
      expect(btn?.getAttribute('title')).toBeNull();
      expect(host.firstElementChild?.tagName).toBe('BUTTON');

      setDisabled(true);
      expect(host.firstElementChild?.tagName).toBe('SPAN');
      expect(host.querySelector('[title]')).toBeNull();
      expect(host.querySelector('button')?.hasAttribute('disabled')).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('FastTip skips the wrapper when label is empty and never sets a native title', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [label, setLabel] = createSignal('');
    const [disabled, setDisabled] = createSignal(false);

    const dispose = render(
      () => (
        <FastTip label={label()} disabled={disabled()}>
          <button type="button">Action</button>
        </FastTip>
      ),
      host,
    );

    try {
      expect(host.firstElementChild?.tagName).toBe('BUTTON');

      setLabel('Run action');
      expect(host.firstElementChild?.tagName).toBe('SPAN');
      expect(host.querySelector('[title]')).toBeNull();

      setDisabled(true);
      expect(host.firstElementChild?.tagName).toBe('SPAN');
      expect(host.querySelector('[title]')).toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('TruncateTooltip omits wrapper when title is empty and renders trigger when non-empty', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [title, setTitle] = createSignal('');

    const dispose = render(
      () => (
        <TruncateTooltip title={title()} triggerClass="block truncate">
          <span>Long text</span>
        </TruncateTooltip>
      ),
      host,
    );

    try {
      expect(host.firstElementChild?.textContent).toBe('Long text');
      setTitle('Very long text value');
      expect(host.querySelector('span.block.truncate')).not.toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });
});
