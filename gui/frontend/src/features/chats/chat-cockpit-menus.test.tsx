import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { ChatShipMenu } from './chat-ship-menu';
import { ChatWorktreeMenu } from './chat-worktree-menu';

describe('ChatWorktreeMenu', () => {
  test('disables the chip without a thread', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ChatWorktreeMenu boardId={null} sessionId={null} />, host);
    try {
      const trigger = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Thread worktree actions"]',
      );
      expect(trigger).not.toBeNull();
      expect(trigger?.disabled).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('disables the chip on Home boards without a repo', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <ChatWorktreeMenu boardId="cb-1" sessionId="cas-1" homeMode={true} />,
      host,
    );
    try {
      const trigger = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Thread worktree actions"]',
      );
      expect(trigger).not.toBeNull();
      expect(trigger?.disabled).toBe(true);
      expect(trigger?.textContent).toContain('Worktree');
    } finally {
      dispose();
      host.remove();
    }
  });
});

describe('ChatShipMenu', () => {
  test('disables the Ship menu without a thread', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(() => <ChatShipMenu boardId={null} sessionId={null} />, host);
    try {
      const trigger = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Ship thread work"]',
      );
      expect(trigger).not.toBeNull();
      expect(trigger?.disabled).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('disables the Ship menu on Home boards without a repo', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => <ChatShipMenu boardId="cb-1" sessionId="cas-1" homeMode={true} />,
      host,
    );
    try {
      const trigger = host.querySelector<HTMLButtonElement>(
        'button[aria-label="Ship thread work"]',
      );
      expect(trigger).not.toBeNull();
      expect(trigger?.disabled).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });
});
