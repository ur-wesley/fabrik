import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type { CanvasQuestionRequest } from '../../types/canvas';
import { InteractiveQuestionCard } from './interactive-prompt-card';

describe('InteractiveQuestionCard component', () => {
  test('renders options, selects an option, and submits or dismisses', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const submitted: Array<{ formID: string; answers: Record<string, unknown> }> = [];
    const rejected: string[] = [];

    const question: CanvasQuestionRequest = {
      id: 'q-1',
      title: 'Choose verification level',
      fields: [
        {
          key: 'mode',
          title: 'Verification mode',
          type: 'string',
          required: true,
          options: [
            { value: 'fast', label: 'Fast tests' },
            { value: 'full', label: 'Full suite' },
          ],
        },
      ],
    };

    const dispose = render(
      () => (
        <InteractiveQuestionCard
          question={question}
          onSubmit={(formID, answers) => submitted.push({ formID, answers })}
          onReject={(formID) => rejected.push(formID)}
        />
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('Choose verification level');
      const fastBtn = Array.from(host.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('Fast tests'),
      );
      expect(fastBtn).toBeDefined();
      fastBtn?.click();

      const submitBtn = host.querySelector<HTMLButtonElement>('button[type="submit"]');
      expect(submitBtn).not.toBeNull();
      submitBtn?.click();
      expect(submitted).toEqual([{ formID: 'q-1', answers: { mode: 'fast' } }]);

      const dismissBtn = Array.from(host.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('Dismiss'),
      );
      dismissBtn?.click();
      expect(rejected).toEqual(['q-1']);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('advances multi-step questions via Next without getting stuck on step 0', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const submitted: Array<{ formID: string; answers: Record<string, unknown> }> = [];

    const question: CanvasQuestionRequest = {
      id: 'q-multi',
      title: 'Two-step form',
      fields: [
        {
          key: 'first',
          title: 'First question',
          type: 'string',
          required: true,
          options: [{ value: 'a', label: 'Choice A' }],
        },
        {
          key: 'second',
          title: 'Second question',
          type: 'string',
          required: true,
          options: [{ value: 'b', label: 'Choice B' }],
        },
      ],
    };

    const dispose = render(
      () => (
        <InteractiveQuestionCard
          question={question}
          onSubmit={(formID, answers) => submitted.push({ formID, answers })}
          onReject={() => {}}
        />
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('First question');
      const choiceA = Array.from(host.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('Choice A'),
      );
      choiceA?.click();

      const nextBtn = Array.from(host.querySelectorAll('button')).find(
        (b) => b.textContent?.trim() === 'Next',
      );
      expect(nextBtn).toBeDefined();
      nextBtn?.click();

      expect(host.textContent).toContain('Second question');
      const choiceB = Array.from(host.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('Choice B'),
      );
      choiceB?.click();

      const submitBtn = host.querySelector<HTMLButtonElement>('button[type="submit"]');
      submitBtn?.click();
      expect(submitted).toEqual([{ formID: 'q-multi', answers: { first: 'a', second: 'b' } }]);
    } finally {
      dispose();
      host.remove();
    }
  });
});
