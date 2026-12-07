import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { StatusBadge } from './status-badge';

function mount(view: () => unknown): { host: HTMLElement; dispose: () => void } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(view as () => ReturnType<typeof StatusBadge>, host);
  return {
    host,
    dispose: () => {
      dispose();
      host.remove();
    },
  };
}

function badge(host: HTMLElement): HTMLElement {
  const el = host.firstElementChild;
  if (!(el instanceof HTMLElement)) {
    throw new Error('status badge not rendered');
  }
  return el;
}

describe('StatusBadge', () => {
  test('issue kind maps the status to a tone and spaces underscores in the label', () => {
    const { host, dispose } = mount(() => <StatusBadge kind="issue" value="in_progress" />);
    try {
      const el = badge(host);
      expect(el.textContent).toBe('in progress');
      expect(el.classList.contains('text-warning')).toBe(true);
    } finally {
      dispose();
    }
  });

  test('unknown issue status falls back to the accent tone (info badge)', () => {
    const { host, dispose } = mount(() => <StatusBadge kind="issue" value="mystery" />);
    try {
      expect(badge(host).classList.contains('text-accent-text')).toBe(true);
    } finally {
      dispose();
    }
  });

  test('run kind resolves failed to danger and unknown to neutral', () => {
    const { host, dispose } = mount(() => (
      <div>
        <StatusBadge kind="run" value="failed" />
        <StatusBadge kind="run" value="whatever" />
      </div>
    ));
    try {
      const [failed, unknown] = Array.from(host.querySelectorAll('span'));
      expect(failed?.classList.contains('text-danger')).toBe(true);
      expect(unknown?.classList.contains('text-muted')).toBe(true);
    } finally {
      dispose();
    }
  });

  test('priority kind renders P<n> and maps P0 to danger', () => {
    const { host, dispose } = mount(() => <StatusBadge kind="priority" value={0} />);
    try {
      const el = badge(host);
      expect(el.textContent).toBe('P0');
      expect(el.classList.contains('text-danger')).toBe(true);
    } finally {
      dispose();
    }
  });

  test('kind adds capitalize and renders the raw value with underscores spaced', () => {
    const { host, dispose } = mount(() => <StatusBadge kind="kind" value="feature_request" />);
    try {
      const el = badge(host);
      expect(el.textContent).toBe('feature request');
      expect(el.classList.contains('capitalize')).toBe(true);
    } finally {
      dispose();
    }
  });

  test('diff kind shows the raw git status letter and maps M to warning', () => {
    const { host, dispose } = mount(() => <StatusBadge kind="diff" value="M" />);
    try {
      const el = badge(host);
      expect(el.textContent).toBe('M');
      expect(el.classList.contains('text-warning')).toBe(true);
      expect(el.classList.contains('capitalize')).toBe(false);
    } finally {
      dispose();
    }
  });

  test('label overrides the default text', () => {
    const { host, dispose } = mount(() => <StatusBadge kind="priority" value={2} label="Medium" />);
    try {
      expect(badge(host).textContent).toBe('Medium');
    } finally {
      dispose();
    }
  });

  test('dot and caller class are forwarded to the Badge', () => {
    const { host, dispose } = mount(() => (
      <StatusBadge kind="run" value="running" dot class="ml-1" />
    ));
    try {
      const el = badge(host);
      expect(el.classList.contains('ml-1')).toBe(true);
      expect(el.classList.contains('text-success')).toBe(true);
      expect(el.querySelector('[aria-hidden="true"]')).not.toBeNull();
    } finally {
      dispose();
    }
  });
});
