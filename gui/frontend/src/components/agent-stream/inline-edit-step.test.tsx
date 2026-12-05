import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { AppProvider } from '../../context/app-context';
import { InlineEditStepView } from './inline-edit-step';
import type { StreamWorkStep } from './stream-coalescer';

function editStep(): StreamWorkStep {
  return {
    id: 's1',
    stepKind: 'tool',
    label: 'Edit src/app.ts',
    body: '',
    preview: '',
    inputSummary: 'src/app.ts',
    outputBody: '',
    tool: 'edit',
    status: 'done',
    children: [],
    edit: {
      path: 'src/app.ts',
      operation: 'edit',
      diff: '@@ -1,2 +1,3 @@\n-  run();\n+  setup();\n+  run();',
      adds: 2,
      dels: 1,
      truncated: false,
    },
  };
}

describe('InlineEditStepView', () => {
  test('renders path, counts, and inline diff', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <InlineEditStepView step={editStep()} />
        </AppProvider>
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('src/app.ts');
      expect(host.textContent).toContain('+2');
      expect(host.textContent).toContain('−1');
      host.querySelector('button')?.click();
      expect(host.textContent).toContain('setup();');
      expect(host.querySelector('pre')).not.toBeNull();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders new_text preview when diff is empty', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const step: StreamWorkStep = {
      ...editStep(),
      edit: {
        path: 'src/new.ts',
        operation: 'create',
        diff: '',
        new_text: 'export const x = 1;',
        adds: 1,
        dels: 0,
      },
    };
    const dispose = render(
      () => (
        <AppProvider>
          <InlineEditStepView step={step} />
        </AppProvider>
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('src/new.ts');
      host.querySelector('button')?.click();
      expect(host.textContent).toContain('export const x = 1;');
    } finally {
      dispose();
      host.remove();
    }
  });
});
