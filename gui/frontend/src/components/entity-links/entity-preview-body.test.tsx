import { describe, expect, test } from 'bun:test';
import { createSignal } from 'solid-js';
import { render } from 'solid-js/web';
import type { EntityPreview } from '../../lib/entity-cache';
import { EntityPreviewBody } from './entity-preview-body';

describe('EntityPreviewBody component', () => {
  test('renders issue preview and safely transitions nullable file detail previews', () => {
    const host = document.createElement('div');
    const issuePreview: EntityPreview = {
      kind: 'issue',
      title: 'Audit fix',
      detail: {
        id: 'f-1234abcd',
        title: 'Audit fix',
        status: 'open',
        priority: 0,
        kind: 'bug',
        body: 'Important details',
        blocking: [],
        dependencies: [],
        dependents: [],
        dependency_count: 0,
        dependent_count: 0,
        comment_count: 0,
        comments: [],
        created_at: '',
        updated_at: '',
      },
    };
    const filePreview: EntityPreview = {
      kind: 'file',
      title: 'src/app.ts',
      detail: {
        path: 'src/app.ts',
        abs_path: 'c:/Arbeit/fabrik/src/app.ts',
        exists: true,
        is_dir: false,
        binary: false,
        language: '',
        mime_type: 'text/plain',
        preview_kind: 'code',
        snippet: 'const x = 1;',
        start_line: 1,
        end_line: 1,
        total_lines: 1,
        truncated: false,
        size_bytes: 12,
      },
    };

    const [preview, setPreview] = createSignal<EntityPreview | null>(issuePreview);
    const [entity, setEntity] = createSignal<{
      readonly kind: 'issue' | 'file';
      readonly id: string;
    }>({
      kind: 'issue',
      id: 'f-1234abcd',
    });

    const dispose = render(() => <EntityPreviewBody entity={entity()} preview={preview()} />, host);
    try {
      expect(host.textContent).toContain('Audit fix');
      expect(host.textContent).toContain('Important details');

      setEntity({ kind: 'file', id: 'src/app.ts:1' });
      setPreview(filePreview);
      expect(host.textContent).toContain('src/app.ts');
      expect(host.textContent).toContain('const x = 1;');

      setPreview(null);
      expect(host.textContent).toContain('src/app.ts');
    } finally {
      dispose();
    }
  });

  test('renders Open, Explorer, and Code Editor buttons for file entities and dispatches callbacks', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    let opened = 0;
    let revealed = 0;
    let edited = 0;
    const dispose = render(
      () => (
        <EntityPreviewBody
          entity={{ kind: 'file', id: 'src/app.ts:12' }}
          preview={{
            kind: 'file',
            title: 'src/app.ts',
            detail: {
              path: 'src/app.ts',
              abs_path: 'c:/Arbeit/fabrik/src/app.ts',
              exists: true,
              is_dir: false,
              binary: false,
              language: 'TypeScript',
              mime_type: 'text/plain',
              preview_kind: 'code',
              snippet: 'const x = 1;',
              start_line: 1,
              end_line: 1,
              total_lines: 1,
              truncated: false,
              size_bytes: 12,
            },
          }}
          onOpen={() => {
            opened += 1;
          }}
          onRevealInExplorer={() => {
            revealed += 1;
          }}
          onOpenInEditor={() => {
            edited += 1;
          }}
        />
      ),
      host,
    );
    try {
      const actionGroup = host.querySelector('[role="group"][aria-label="File actions"]');
      expect(actionGroup).not.toBeNull();
      expect(actionGroup?.querySelectorAll('button').length).toBe(3);

      const buttons = [...host.querySelectorAll('button')];
      const findBtn = (text: string) => buttons.find((btn) => btn.textContent?.trim() === text);
      expect(findBtn('Open')).toBeDefined();
      expect(findBtn('Explorer')).toBeDefined();
      expect(findBtn('Code Editor')).toBeDefined();
      findBtn('Open')?.click();
      findBtn('Explorer')?.click();
      findBtn('Code Editor')?.click();
      expect(opened).toBe(1);
      expect(revealed).toBe(1);
      expect(edited).toBe(1);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders explicit empty-file note and highlights TSX snippets with Shiki', async () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const [detail, setDetail] = createSignal({
      path: 'src/empty.ts',
      abs_path: 'c:/Arbeit/fabrik/src/empty.ts',
      exists: true,
      is_dir: false,
      binary: false,
      language: 'TypeScript',
      mime_type: 'text/plain',
      preview_kind: 'code',
      snippet: '',
      start_line: 1,
      end_line: 1,
      total_lines: 0,
      truncated: false,
      size_bytes: 0,
    });
    const dispose = render(
      () => (
        <EntityPreviewBody
          entity={{ kind: 'file', id: 'src/empty.ts' }}
          preview={{ kind: 'file', title: 'src/empty.ts', detail: detail() }}
        />
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('Empty file');

      setDetail({
        path: 'src/view.tsx',
        abs_path: 'c:/Arbeit/fabrik/src/view.tsx',
        exists: true,
        is_dir: false,
        binary: false,
        language: 'TypeScript',
        mime_type: 'text/plain',
        preview_kind: 'code',
        snippet: '   1 | export const View = () => <div />;',
        start_line: 1,
        end_line: 1,
        total_lines: 1,
        truncated: false,
        size_bytes: 34,
      });
      await new Promise((resolve) => setTimeout(resolve, 120));
      const spans = host.querySelectorAll('pre.shiki code span');
      expect(spans.length).toBeGreaterThan(1);
      const hasShikiVar = [...spans].some((el) =>
        (el.getAttribute('style') ?? '').includes('--shiki-light'),
      );
      expect(hasShikiVar).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders hover previews for image thumbnails, PDF metadata, and CSV mini-tables', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <div>
          <EntityPreviewBody
            entity={{ kind: 'file', id: 'assets/dot.png' }}
            preview={{
              kind: 'file',
              title: 'assets/dot.png',
              detail: {
                path: 'assets/dot.png',
                abs_path: 'c:/Arbeit/fabrik/assets/dot.png',
                exists: true,
                is_dir: false,
                binary: true,
                language: 'Image',
                mime_type: 'image/png',
                preview_kind: 'image',
                preview_base64:
                  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
                snippet: 'Image file',
                start_line: 0,
                end_line: 0,
                total_lines: 0,
                truncated: false,
                size_bytes: 68,
              },
            }}
          />
          <EntityPreviewBody
            entity={{ kind: 'file', id: 'docs/spec.pdf' }}
            preview={{
              kind: 'file',
              title: 'docs/spec.pdf',
              detail: {
                path: 'docs/spec.pdf',
                abs_path: 'c:/Arbeit/fabrik/docs/spec.pdf',
                exists: true,
                is_dir: false,
                binary: true,
                language: 'PDF',
                mime_type: 'application/pdf',
                preview_kind: 'pdf',
                snippet: 'PDF document',
                start_line: 0,
                end_line: 0,
                total_lines: 0,
                truncated: false,
                size_bytes: 1024,
              },
            }}
          />
          <EntityPreviewBody
            entity={{ kind: 'file', id: 'data/users.csv' }}
            preview={{
              kind: 'file',
              title: 'data/users.csv',
              detail: {
                path: 'data/users.csv',
                abs_path: 'c:/Arbeit/fabrik/data/users.csv',
                exists: true,
                is_dir: false,
                binary: false,
                language: 'CSV',
                mime_type: 'text/csv',
                preview_kind: 'csv',
                snippet: '   1 | id,name\n   2 | 1,Alice',
                start_line: 1,
                end_line: 2,
                total_lines: 2,
                truncated: false,
                size_bytes: 20,
              },
            }}
          />
        </div>
      ),
      host,
    );
    try {
      expect(host.querySelector('img[alt="assets/dot.png"]')).not.toBeNull();
      expect(host.querySelector('[data-testid="hover-pdf-preview"]')).not.toBeNull();
      const csvTable = host.querySelector('[data-testid="hover-csv-preview"] table');
      expect(csvTable).not.toBeNull();
      expect(csvTable?.textContent).toContain('Alice');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('sizes to rendered content with explicit min-width and max-width bounds', () => {
    const host = document.createElement('div');
    const dispose = render(
      () => (
        <EntityPreviewBody
          entity={{ kind: 'issue', id: 'f-1234abcd' }}
          preview={{
            kind: 'issue',
            title: 'Short',
            detail: {
              id: 'f-1234abcd',
              title: 'Short',
              status: 'open',
              priority: 1,
              kind: 'task',
              body: 'Brief note',
              blocking: [],
              dependencies: [],
              dependents: [],
              dependency_count: 0,
              dependent_count: 0,
              comment_count: 0,
              comments: [],
              created_at: '',
              updated_at: '',
            },
          }}
        />
      ),
      host,
    );
    try {
      const card = host.querySelector('[data-testid="entity-preview-body"]');
      expect(card).not.toBeNull();
      const className = card?.getAttribute('class') ?? '';
      expect(className).toContain('w-max');
      expect(className).toContain('min-w-[min(260px,92vw)]');
      expect(className).toContain('max-w-[min(600px,92vw)]');
      expect(className).not.toContain('w-[520px]');
    } finally {
      dispose();
    }
  });
});
