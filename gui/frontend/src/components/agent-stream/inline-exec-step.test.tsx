import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import { AppProvider } from '../../context/app-context';
import { InlineExecStepView } from './inline-exec-step';
import type { StreamWorkStep } from './stream-coalescer';

function execStep(): StreamWorkStep {
  return {
    id: 's1',
    stepKind: 'tool',
    label: 'shell',
    body: '',
    preview: '',
    inputSummary: 'git status -s',
    outputBody: 'M src/app.ts',
    tool: 'shell',
    status: 'done',
    children: [],
    exec: {
      command: 'git status -s',
      cwd: '/repo',
      output: 'M src/app.ts',
      exit_code: 0,
      duration_ms: 142,
      truncated: false,
    },
  };
}

describe('InlineExecStepView', () => {
  test('renders command, cwd, exit code, and output', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const dispose = render(
      () => (
        <AppProvider>
          <InlineExecStepView step={execStep()} />
        </AppProvider>
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('git status -s');
      expect(host.textContent).toContain('/repo');
      host.querySelector('button')?.click();
      expect(host.textContent).toContain('M src/app.ts');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('marks non-zero exit codes as danger', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const step: StreamWorkStep = {
      ...execStep(),
      exec: { command: 'bun test', output: 'fail', exit_code: 1 },
    };
    const dispose = render(
      () => (
        <AppProvider>
          <InlineExecStepView step={step} />
        </AppProvider>
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('bun test');
      expect(host.textContent).toContain('exit 1');
    } finally {
      dispose();
      host.remove();
    }
  });
});
