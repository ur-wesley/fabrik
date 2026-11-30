import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { ChatSidebar, ChatSidebarToggle } from './chat-sidebar-shell';

function queryToggle(host: HTMLElement): HTMLButtonElement | null {
  return host.querySelector<HTMLButtonElement>('button[aria-expanded]');
}

describe('ChatSidebarToggle', () => {
  test('left side shows chevron-left when expanded and chevron-right when collapsed', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <ChatSidebarToggle
          collapsed={false}
          side="left"
          paneId="pane-left"
          expandLabel="Expand left"
          collapseLabel="Collapse left"
          shortcut="Ctrl+B"
          variant="header"
        />
      ),
      host,
    );
    try {
      const button = queryToggle(host);
      expect(button?.getAttribute('aria-label')).toBe('Collapse left');
      expect(button?.getAttribute('aria-expanded')).toBe('true');
      expect(button?.getAttribute('aria-controls')).toBe('pane-left');
      expect(button?.querySelector('span')?.className).toContain('i-mdi-chevron-left');
    } finally {
      dispose();
      host.remove();
    }

    const host2 = document.createElement('div');
    document.body.appendChild(host2);
    const dispose2 = render(
      () => (
        <ChatSidebarToggle
          collapsed
          side="left"
          paneId="pane-left"
          expandLabel="Expand left"
          collapseLabel="Collapse left"
          shortcut="Ctrl+B"
          variant="rail"
        />
      ),
      host2,
    );
    try {
      const button = queryToggle(host2);
      expect(button?.getAttribute('aria-label')).toBe('Expand left');
      expect(button?.getAttribute('aria-expanded')).toBe('false');
      expect(button?.querySelector('span')?.className).toContain('i-mdi-chevron-right');
    } finally {
      dispose2();
      host2.remove();
    }
  });

  test('right side mirrors the chevron direction', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <ChatSidebarToggle
          collapsed
          side="right"
          paneId="pane-right"
          expandLabel="Expand right"
          collapseLabel="Collapse right"
          shortcut="Ctrl+."
          variant="rail"
        />
      ),
      host,
    );
    try {
      const button = queryToggle(host);
      expect(button?.getAttribute('aria-label')).toBe('Expand right');
      expect(button?.getAttribute('aria-expanded')).toBe('false');
      expect(button?.querySelector('span')?.className).toContain('i-mdi-chevron-left');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('toggle click invokes onToggle', () => {
    let calls = 0;
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <ChatSidebarToggle
          collapsed={false}
          side="left"
          expandLabel="Expand left"
          collapseLabel="Collapse left"
          onToggle={() => {
            calls += 1;
          }}
        />
      ),
      host,
    );
    try {
      queryToggle(host)?.click();
      expect(calls).toBe(1);
    } finally {
      dispose();
      host.remove();
    }
  });
});

describe('ChatSidebar', () => {
  test('expanded renders children with header toggle, collapsed renders the icon rail', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <ChatSidebar
          side="left"
          collapsed={false}
          paneId="pane-left"
          expandLabel="Expand thread list"
          collapseLabel="Collapse thread list"
          shortcut="Ctrl+B"
          railIcon="i-mdi-forum-outline"
        >
          <p>thread body</p>
        </ChatSidebar>
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('thread body');
      expect(queryToggle(host)).toBeNull();
    } finally {
      dispose();
      host.remove();
    }

    const railHost = document.createElement('div');
    document.body.appendChild(railHost);
    const disposeRail = render(
      () => (
        <ChatSidebar
          side="right"
          collapsed
          paneId="pane-right"
          expandLabel="Expand chat context"
          collapseLabel="Collapse chat context"
          shortcut="Ctrl+."
          railIcon="i-mdi-graph-outline"
        >
          <p>context body</p>
        </ChatSidebar>
      ),
      railHost,
    );
    try {
      expect(railHost.textContent).not.toContain('context body');
      const button = queryToggle(railHost);
      expect(button?.getAttribute('aria-label')).toBe('Expand chat context');
      expect(button?.getAttribute('aria-expanded')).toBe('false');
      expect(button?.getAttribute('aria-controls')).toBe('pane-right');
    } finally {
      disposeRail();
      railHost.remove();
    }
  });
});
