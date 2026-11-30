import { describe, expect, spyOn, test } from 'bun:test';
import { okAsync } from '@ur-wesley/ts-prelude/result';
import { api } from '../../lib/api';
import { createPromptReplyMachine } from './chat-prompt-machines';
import {
  buildQuestionSubmissionPayload,
  createQuestionWizardMachine,
} from './question-wizard-machine';
import type { CanvasQuestionRequest } from '../../types/canvas';

describe('createQuestionWizardMachine', () => {
  test('prunes hidden conditional answers when controlling field flips', () => {
    const question: CanvasQuestionRequest = {
      id: 'q-cond',
      title: 'Conditional deploy',
      fields: [
        {
          key: 'mode',
          title: 'Mode',
          type: 'string',
          required: true,
          options: [
            { value: 'local', label: 'Local' },
            { value: 'remote', label: 'Remote' },
          ],
        },
        {
          key: 'host',
          title: 'Host',
          type: 'string',
          required: true,
          when: [{ key: 'mode', op: 'eq', value: 'remote' }],
        },
        {
          key: 'confirm',
          title: 'Confirm',
          type: 'boolean',
          required: true,
        },
      ],
    };

    const wiz = createQuestionWizardMachine(question);
    wiz.send({ type: 'SET_VALUE', key: 'mode', value: 'remote' });
    wiz.send({ type: 'NEXT' });
    expect(wiz.context().stepIndex).toBe(1);

    wiz.send({ type: 'SET_VALUE', key: 'host', value: 'prod.internal' });
    wiz.send({ type: 'NEXT' });
    expect(wiz.context().stepIndex).toBe(2);

    wiz.send({ type: 'SET_VALUE', key: 'mode', value: 'local' });
    expect(wiz.context().answers.host).toBe('');
    expect(wiz.context().stepIndex).toBe(1);

    const payload = buildQuestionSubmissionPayload(question, wiz.context().answers);
    expect(payload).toEqual({ mode: 'local', confirm: false });
    wiz.dispose();
  });
});

describe('createPromptReplyMachine', () => {
  test('blocks duplicate permission submits and drops stale session completions', async () => {
    let calls = 0;
    let resolveFirst!: () => void;

    const spy = spyOn(api, 'canvasChatReplyPermission').mockImplementation((() => {
      calls += 1;
      return new Promise((resolve) => {
        resolveFirst = () => {
          resolve(
            okAsync(undefined) as unknown as Awaited<
              ReturnType<typeof api.canvasChatReplyPermission>
            >,
          );
        };
      }) as unknown as ReturnType<typeof api.canvasChatReplyPermission>;
    }) as typeof api.canvasChatReplyPermission);

    const resolved: string[] = [];
    const machine = createPromptReplyMachine({
      onResolved: (action) => resolved.push(`${action.sessionId}:${action.promptId}`),
      onFailed: () => undefined,
    });

    try {
      machine.send({ type: 'SYNC_SESSION', sessionId: 'sess-1' });
      const first = machine.send({
        type: 'SUBMIT',
        action: {
          kind: 'permission_reply',
          sessionId: 'sess-1',
          promptId: 'perm-1',
          decision: 'always',
        },
      });
      const dup = machine.send({
        type: 'SUBMIT',
        action: {
          kind: 'permission_reply',
          sessionId: 'sess-1',
          promptId: 'perm-1',
          decision: 'always',
        },
      });

      expect(first.accepted).toBe(true);
      expect(dup.accepted).toBe(false);
      expect(calls).toBe(1);

      // Switching sessions mid-flight must cancel/drop stale sess-1 resolution
      machine.send({ type: 'SYNC_SESSION', sessionId: 'sess-2' });
      resolveFirst();
      await new Promise((r) => setTimeout(r, 0));

      expect(resolved).toEqual([]);
      expect(machine.status()).toBe('idle');
    } finally {
      spy.mockRestore();
      machine.dispose();
    }
  });
});
