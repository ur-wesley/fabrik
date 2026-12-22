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

  test('auto-expands running scripts with a pending placeholder and keeps Copy outside trigger', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const step: StreamWorkStep = {
      ...execStep(),
      status: 'running',
      outputBody: '',
      timestamp: new Date(Date.now() - 5000).toISOString(),
      exec: { command: 'bun test', running: true },
    };
    const dispose = render(
      () => (
        <AppProvider>
          <InlineExecStepView step={step} streaming={true} />
        </AppProvider>
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('Running');
      expect(host.querySelector('[data-testid="exec-pending-output"]')).not.toBeNull();
      expect(host.textContent).toContain('waiting for output');
      const trigger = host.querySelector<HTMLButtonElement>('button[aria-expanded]');
      expect(trigger?.getAttribute('aria-expanded')).toBe('true');

      const copyBtn = host.querySelector<HTMLButtonElement>('button[aria-label="Copy command"]');
      expect(copyBtn).not.toBeNull();
      expect(trigger?.contains(copyBtn)).toBe(false);
      copyBtn?.click();
      expect(trigger?.getAttribute('aria-expanded')).toBe('true');
      expect(host.querySelectorAll('.animate-spin').length).toBe(0);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('formats exec.duration_ms when step.duration is absent and disables toggle without output', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const step: StreamWorkStep = {
      ...execStep(),
      outputBody: '',
      duration: undefined,
      exec: { command: 'true', exit_code: 0, duration_ms: 142 },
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
      expect(host.textContent).toContain('142ms');
      const trigger = host.querySelector<HTMLButtonElement>('button[aria-expanded]');
      expect(trigger?.disabled).toBe(true);
    } finally {
      dispose();
      host.remove();
    }
  });
});
