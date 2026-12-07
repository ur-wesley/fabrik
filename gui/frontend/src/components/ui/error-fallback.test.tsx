import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { ErrorFallback } from './error-fallback';

function mount(view: () => unknown): { host: HTMLElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(view as () => ReturnType<typeof ErrorFallback>, host);
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

function buttonNamed(host: HTMLElement, text: string): HTMLButtonElement | undefined {
  return Array.from(host.querySelectorAll('button')).find((b) => b.textContent?.trim() === text);
}

describe('ErrorFallback panel variant', () => {
  test('renders an alert with title, message and no action buttons by default', () => {
    const { host, dispose } = mount(() => (
      <ErrorFallback title="Something broke" message="Could not load the file" />
    ));
    try {
      const alert = host.querySelector('[role="alert"]');
      expect(alert).not.toBeNull();
      expect(host.querySelector('h2')?.textContent).toBe('Something broke');
      expect(host.textContent).toContain('Could not load the file');
      expect(buttonNamed(host, 'Retry')).toBeUndefined();
      expect(buttonNamed(host, 'Close')).toBeUndefined();
      expect(buttonNamed(host, 'Copy')).not.toBeUndefined();
    } finally {
      dispose();
    }
  });

  test('Retry and dismiss buttons call their handlers with a custom dismiss label', () => {
    let retries = 0;
    let dismisses = 0;
    const { host, dispose } = mount(() => (
      <ErrorFallback
        title="Failed"
        message="boom"
        onRetry={() => (retries += 1)}
        onDismiss={() => (dismisses += 1)}
        dismissLabel="Dismiss error"
      />
    ));
    try {
      buttonNamed(host, 'Retry')?.click();
      expect(retries).toBe(1);
      buttonNamed(host, 'Dismiss error')?.click();
      expect(dismisses).toBe(1);
    } finally {
      dispose();
    }
  });

  test('onCopy takes precedence over the clipboard and "Copied" follows the copied prop', () => {
    let copies = 0;
    const { host, dispose } = mount(() => (
      <ErrorFallback title="Failed" message="boom" copied onCopy={() => (copies += 1)} />
    ));
    try {
      expect(buttonNamed(host, 'Copied')).not.toBeUndefined();
      buttonNamed(host, 'Copied')?.click();
      expect(copies).toBe(1);
    } finally {
      dispose();
    }
  });

  test('details are hidden until toggled, then show the details text', () => {
    const { host, dispose } = mount(() => (
      <ErrorFallback title="Failed" message="short" details="stack trace line 1" />
    ));
    try {
      expect(host.querySelector('pre')).toBeNull();
      const toggle = buttonNamed(host, 'Show details');
      expect(toggle).not.toBeUndefined();
      toggle?.click();
      expect(host.querySelector('pre')?.textContent).toBe('stack trace line 1');
      expect(buttonNamed(host, 'Hide details')).not.toBeUndefined();
    } finally {
      dispose();
    }
  });

  test('details fall back to the message when details is blank', () => {
    const { host, dispose } = mount(() => (
      <ErrorFallback title="Failed" message="the message" details="   " />
    ));
    try {
      buttonNamed(host, 'Show details')?.click();
      expect(host.querySelector('pre')?.textContent).toBe('the message');
    } finally {
      dispose();
    }
  });
});

describe('ErrorFallback compact variant', () => {
  test('renders a single-line alert with title and message', () => {
    const { host, dispose } = mount(() => (
      <ErrorFallback variant="compact" title="Sync" message="Offline" />
    ));
    try {
      const alert = host.querySelector('[role="alert"]');
      expect(alert).not.toBeNull();
      expect(alert?.classList.contains('rounded-control')).toBe(true);
      expect(alert?.textContent).toContain('Sync:');
      expect(alert?.textContent).toContain('Offline');
      expect(host.querySelector('h2')).toBeNull();
    } finally {
      dispose();
    }
  });

  test('dismiss is an icon button labelled "Dismiss" by default', () => {
    let dismisses = 0;
    const { host, dispose } = mount(() => (
      <ErrorFallback
        variant="compact"
        title="Sync"
        message="Offline"
        onDismiss={() => (dismisses += 1)}
      />
    ));
    try {
      const dismiss = host.querySelector<HTMLButtonElement>('button[aria-label="Dismiss"]');
      expect(dismiss).not.toBeNull();
      dismiss?.click();
      expect(dismisses).toBe(1);
    } finally {
      dispose();
    }
  });

  test('retry is shown only when onRetry is provided', () => {
    const without = mount(() => <ErrorFallback variant="compact" title="T" message="M" />);
    try {
      expect(buttonNamed(without.host, 'Retry')).toBeUndefined();
    } finally {
      without.dispose();
    }
    const withRetry = mount(() => (
      <ErrorFallback variant="compact" title="T" message="M" onRetry={() => {}} />
    ));
    try {
      expect(buttonNamed(withRetry.host, 'Retry')).not.toBeUndefined();
    } finally {
      withRetry.dispose();
    }
  });
});
