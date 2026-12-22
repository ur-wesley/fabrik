import { describe, expect, test } from 'bun:test';
import { render } from 'solid-js/web';
import type {
  CanvasPermissionRequest,
  CanvasQuestionRecommendation,
  CanvasQuestionRequest,
} from '../../types/canvas';
import { InteractivePermissionCard, InteractiveQuestionCard } from './interactive-prompt-card';

function buttonStartingWith(host: HTMLElement, text: string): HTMLButtonElement | undefined {
  return Array.from(host.querySelectorAll('button')).find((button) =>
    button.textContent?.trim().startsWith(text),
  );
}

function buttonNamed(host: HTMLElement, text: string): HTMLButtonElement | undefined {
  return Array.from(host.querySelectorAll('button')).find(
    (button) => button.textContent?.trim() === text,
  );
}

function optionRow(host: HTMLElement, label: string): HTMLButtonElement {
  const row = Array.from(host.querySelectorAll('button[aria-pressed]')).find((button) =>
    button.textContent?.includes(label),
  );
  expect(row).toBeDefined();
  return row as HTMLButtonElement;
}

describe('InteractiveQuestionCard component', () => {
  test('stacks option rows vertically with a gap between label row and description', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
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
            {
              value: 'fast',
              label: 'Fast tests',
              description: 'Just the unit suite.',
            },
            {
              value: 'full',
              label: 'Full suite',
              description: 'Unit, integration and e2e.',
            },
          ],
        },
      ],
    };

    const dispose = render(
      () => (
        <InteractiveQuestionCard
          question={question}
          onSubmit={() => undefined}
          onReject={() => undefined}
        />
      ),
      host,
    );
    try {
      const row = optionRow(host, 'Fast tests');
      expect(row.className).toContain('flex-col');
      expect(row.className).toContain('items-stretch');
      expect(row.className).toContain('gap-1');
      expect(row.getAttribute('aria-pressed')).toBe('false');

      const [labelRow, description] = Array.from(row.querySelectorAll('div'));
      expect(labelRow?.textContent).toContain('Fast tests');
      expect(labelRow?.className).toContain('text-body-strong');
      expect(labelRow?.className).toContain('justify-between');
      expect(description?.textContent).toContain('Just the unit suite.');
      expect(description?.className).toContain('text-meta');
      expect(description?.className).toContain('leading-snug');
      expect(description?.className).toContain('select-text');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders Recommended instead of Jev confidence, and Recommending while loading', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const question: CanvasQuestionRequest = {
      id: 'q-rec',
      title: 'Pick a path',
      fields: [
        {
          key: 'mode',
          title: 'Verification mode',
          type: 'string',
          required: true,
          options: [
            { value: 'fast', label: 'Fast tests', description: 'Quick pass.' },
            { value: 'full', label: 'Full suite', description: 'Everything.' },
          ],
        },
      ],
    };
    const recommendation: CanvasQuestionRecommendation = {
      question_id: 'q-rec',
      fields: {
        mode: {
          key: 'mode',
          recommended_value: 'fast',
          probabilities: { fast: 0.91, full: 0.09 },
          confidence: 0.91,
        },
      },
    };

    const dispose = render(
      () => (
        <InteractiveQuestionCard
          question={question}
          recommendation={recommendation}
          recommending
          onSubmit={() => undefined}
          onReject={() => undefined}
        />
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('Recommended');
      expect(host.textContent).toContain('Recommending…');
      expect(host.textContent).not.toContain('Jev');
      expect(host.textContent).not.toContain('Asking');
      expect(host.textContent).not.toContain('%');

      const recommendedRow = optionRow(host, 'Fast tests');
      expect(recommendedRow.textContent).toContain('Recommended');
      expect(optionRow(host, 'Full suite').textContent).not.toContain('Recommended');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('locks in a single-select click, advances immediately, and keeps Back working', () => {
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
          options: [
            { value: 'a', label: 'Alpha' },
            { value: 'b', label: 'Beta' },
          ],
        },
        {
          key: 'second',
          title: 'Second question',
          type: 'string',
          required: true,
          options: [{ value: 'g', label: 'Gamma' }],
        },
      ],
    };

    const dispose = render(
      () => (
        <InteractiveQuestionCard
          question={question}
          onSubmit={(formID, answers) => submitted.push({ formID, answers })}
          onReject={() => undefined}
        />
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('First question');
      expect(buttonNamed(host, 'Back')).toBeUndefined();
      expect(buttonNamed(host, 'Next')).toBeDefined();

      optionRow(host, 'Alpha').click();
      expect(host.textContent).toContain('Second question');
      expect(host.textContent).not.toContain('First question');

      buttonNamed(host, 'Back')?.click();
      expect(host.textContent).toContain('First question');
      expect(optionRow(host, 'Alpha').getAttribute('aria-pressed')).toBe('true');
      expect(optionRow(host, 'Beta').getAttribute('aria-pressed')).toBe('false');

      optionRow(host, 'Beta').click();
      expect(host.textContent).toContain('Second question');
      expect(host.textContent).not.toContain('First question');

      buttonNamed(host, 'Back')?.click();
      expect(optionRow(host, 'Beta').getAttribute('aria-pressed')).toBe('true');
      expect(optionRow(host, 'Alpha').getAttribute('aria-pressed')).toBe('false');
      buttonNamed(host, 'Next')?.click();
      expect(host.textContent).toContain('Second question');

      const submitBtn = host.querySelector<HTMLButtonElement>('button[type="submit"]');
      expect(submitBtn?.disabled).toBe(true);
      optionRow(host, 'Gamma').click();
      expect(host.textContent).toContain('Second question');
      expect(buttonNamed(host, 'Back')).toBeDefined();
      expect(buttonNamed(host, 'Submit answer')).toBeDefined();
      expect(submitBtn?.disabled).toBe(false);
      submitBtn?.click();
      expect(submitted).toEqual([{ formID: 'q-multi', answers: { first: 'b', second: 'g' } }]);

      const dismissBtn = buttonNamed(host, 'Dismiss');
      dismissBtn?.click();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('boolean Yes advances on click and marks Recommended without a Jev number', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const question: CanvasQuestionRequest = {
      id: 'q-bool',
      title: 'Confirm and choose',
      fields: [
        { key: 'confirm', title: 'Confirm?', type: 'boolean', required: true },
        {
          key: 'target',
          title: 'Target',
          type: 'string',
          required: true,
          options: [{ value: 't', label: 'Target option' }],
        },
      ],
    };
    const recommendation: CanvasQuestionRecommendation = {
      question_id: 'q-bool',
      fields: {
        confirm: { key: 'confirm', recommended_value: 'true', confidence: 0.82 },
      },
    };

    const dispose = render(
      () => (
        <InteractiveQuestionCard
          question={question}
          recommendation={recommendation}
          onSubmit={() => undefined}
          onReject={() => undefined}
        />
      ),
      host,
    );
    try {
      const yes = buttonStartingWith(host, 'Yes');
      const no = buttonStartingWith(host, 'No');
      expect(yes?.textContent).toContain('Recommended');
      expect(no?.textContent).not.toContain('Recommended');
      expect(host.textContent).not.toContain('%');

      yes?.click();
      expect(host.textContent).toContain('Target option');
      expect(host.textContent).not.toContain('Confirm?');
      expect(buttonNamed(host, 'Back')).toBeDefined();
    } finally {
      dispose();
      host.remove();
    }
  });

  test('multiselect options toggle without auto-advancing', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const question: CanvasQuestionRequest = {
      id: 'q-ms',
      title: 'Tags and target',
      fields: [
        {
          key: 'tags',
          title: 'Pick tags',
          type: 'multiselect',
          required: true,
          options: [
            { value: 'x', label: 'Tag X' },
            { value: 'y', label: 'Tag Y' },
          ],
        },
        {
          key: 'target',
          title: 'Target',
          type: 'string',
          required: true,
          options: [{ value: 't', label: 'Target option' }],
        },
      ],
    };

    const dispose = render(
      () => (
        <InteractiveQuestionCard
          question={question}
          onSubmit={() => undefined}
          onReject={() => undefined}
        />
      ),
      host,
    );
    try {
      optionRow(host, 'Tag X').click();
      expect(host.textContent).toContain('Pick tags');
      expect(host.textContent).not.toContain('Target option');
      expect(optionRow(host, 'Tag X').getAttribute('aria-pressed')).toBe('true');
      expect(optionRow(host, 'Tag Y').getAttribute('aria-pressed')).toBe('false');

      optionRow(host, 'Tag X').click();
      expect(optionRow(host, 'Tag X').getAttribute('aria-pressed')).toBe('false');
      expect(host.textContent).toContain('Pick tags');

      optionRow(host, 'Tag Y').click();
      expect(optionRow(host, 'Tag Y').getAttribute('aria-pressed')).toBe('true');

      buttonNamed(host, 'Next')?.click();
      expect(host.textContent).toContain('Target option');
    } finally {
      dispose();
      host.remove();
    }
  });

  test('submits a single-step question after locking in the selected option', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const submitted: Array<{ formID: string; answers: Record<string, unknown> }> = [];
    const rejected: string[] = [];
    const question: CanvasQuestionRequest = {
      id: 'q-single',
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
      const submitBtn = host.querySelector<HTMLButtonElement>('button[type="submit"]');
      expect(submitBtn?.disabled).toBe(true);
      optionRow(host, 'Fast tests').click();
      expect(host.textContent).toContain('Choose verification level');
      expect(optionRow(host, 'Fast tests').getAttribute('aria-pressed')).toBe('true');
      expect(submitBtn?.disabled).toBe(false);
      submitBtn?.click();
      expect(submitted).toEqual([{ formID: 'q-single', answers: { mode: 'fast' } }]);

      buttonNamed(host, 'Dismiss')?.click();
      expect(rejected).toEqual(['q-single']);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders select fields with options and optional custom input', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const submitted: Array<{ formID: string; answers: Record<string, unknown> }> = [];
    const question: CanvasQuestionRequest = {
      id: 'q-select',
      title: 'Question',
      fields: [
        {
          key: 'renew',
          title: 'Question 1',
          description: 'How often do you currently have to renew the Google Drive login?',
          type: 'select',
          required: true,
          custom: true,
          options: [
            { value: 'weekly', label: 'Every week' },
            { value: 'monthly', label: 'Every month' },
          ],
        },
      ],
    };

    const dispose = render(
      () => (
        <InteractiveQuestionCard
          question={question}
          onSubmit={(formID, answers) => submitted.push({ formID, answers })}
          onReject={() => undefined}
        />
      ),
      host,
    );
    try {
      expect(optionRow(host, 'Every week')).toBeDefined();
      expect(optionRow(host, 'Every month')).toBeDefined();
      const input = host.querySelector<HTMLInputElement>('input[type="text"]');
      expect(input).not.toBeNull();

      optionRow(host, 'Every week').click();
      const submitBtn = host.querySelector<HTMLButtonElement>('button[type="submit"]');
      expect(submitBtn?.disabled).toBe(false);
      submitBtn?.click();
      expect(submitted).toEqual([{ formID: 'q-select', answers: { renew: 'weekly' } }]);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders text input fallback for text, textarea, and unknown or empty field types', () => {
    for (const rawType of ['text', 'textarea', '']) {
      const host = document.createElement('div');
      document.body.appendChild(host);
      const submitted: Array<{ formID: string; answers: Record<string, unknown> }> = [];
      const question: CanvasQuestionRequest = {
        id: `q-text-${rawType || 'empty'}`,
        title: 'Question',
        fields: [
          {
            key: 'detail',
            title: 'Question 1',
            type: rawType,
            required: true,
          },
        ],
      };

      const dispose = render(
        () => (
          <InteractiveQuestionCard
            question={question}
            onSubmit={(formID, answers) => submitted.push({ formID, answers })}
            onReject={() => undefined}
          />
        ),
        host,
      );
      try {
        const input = host.querySelector<HTMLInputElement>('input[type="text"]');
        expect(input).not.toBeNull();
        const submitBtn = host.querySelector<HTMLButtonElement>('button[type="submit"]');
        expect(submitBtn?.disabled).toBe(true);

        if (input !== null) {
          input.value = 'Every 7 days';
          input.dispatchEvent(new Event('input', { bubbles: true }));
        }
        expect(submitBtn?.disabled).toBe(false);
        submitBtn?.click();
        expect(submitted).toEqual([
          { formID: `q-text-${rawType || 'empty'}`, answers: { detail: 'Every 7 days' } },
        ]);
      } finally {
        dispose();
        host.remove();
      }
    }
  });

  test('renders radio and enum options that omit value and submits label', () => {
    for (const rawType of ['radio', 'enum']) {
      const host = document.createElement('div');
      document.body.appendChild(host);
      const submitted: Array<{ formID: string; answers: Record<string, unknown> }> = [];
      const question: CanvasQuestionRequest = {
        id: `q-${rawType}`,
        title: 'Pick one',
        fields: [
          {
            key: 'choice',
            title: 'Choice',
            type: rawType,
            required: true,
            options: [
              { value: '', label: 'Weekly' },
              { value: '', label: 'Never' },
            ],
          },
        ],
      };

      const dispose = render(
        () => (
          <InteractiveQuestionCard
            question={question}
            onSubmit={(formID, answers) => submitted.push({ formID, answers })}
            onReject={() => undefined}
          />
        ),
        host,
      );
      try {
        optionRow(host, 'Weekly').click();
        const submitBtn = host.querySelector<HTMLButtonElement>('button[type="submit"]');
        expect(submitBtn?.disabled).toBe(false);
        submitBtn?.click();
        expect(submitted).toEqual([{ formID: `q-${rawType}`, answers: { choice: 'Weekly' } }]);
      } finally {
        dispose();
        host.remove();
      }
    }
  });

  test('renders multiselect aliases with custom input and combines selected options with custom text', () => {
    for (const rawType of ['multiselect', 'multi_select', 'checkbox']) {
      const host = document.createElement('div');
      document.body.appendChild(host);
      const submitted: Array<{ formID: string; answers: Record<string, unknown> }> = [];
      const question: CanvasQuestionRequest = {
        id: `q-${rawType}`,
        title: 'Select all',
        fields: [
          {
            key: 'items',
            title: 'Items',
            type: rawType,
            required: true,
            custom: true,
            options: [
              { value: 'a', label: 'Alpha' },
              { value: 'b', label: 'Beta' },
            ],
          },
        ],
      };

      const dispose = render(
        () => (
          <InteractiveQuestionCard
            question={question}
            onSubmit={(formID, answers) => submitted.push({ formID, answers })}
            onReject={() => undefined}
          />
        ),
        host,
      );
      try {
        optionRow(host, 'Alpha').click();
        const input = host.querySelector<HTMLInputElement>('input[type="text"]');
        expect(input).not.toBeNull();
        if (input !== null) {
          input.value = 'Custom';
          input.dispatchEvent(new Event('input', { bubbles: true }));
        }
        const submitBtn = host.querySelector<HTMLButtonElement>('button[type="submit"]');
        expect(submitBtn?.disabled).toBe(false);
        submitBtn?.click();
        expect(submitted).toEqual([
          { formID: `q-${rawType}`, answers: { items: ['a', 'Custom'] } },
        ]);
      } finally {
        dispose();
        host.remove();
      }
    }
  });
});

describe('InteractivePermissionCard component', () => {
  test('renders edit diff preview and save scope chips', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const replied: Array<{ id: string; decision: string }> = [];
    const permission: CanvasPermissionRequest = {
      id: 'p-1',
      action: 'edit',
      message: 'Allow edit?',
      save: ['once'],
      edit: {
        path: 'src/app.ts',
        operation: 'edit',
        diff: '@@ -1 +1 @@\n-  run();\n+  setup();',
        adds: 1,
        dels: 1,
      },
    };
    const dispose = render(
      () => (
        <InteractivePermissionCard
          permission={permission}
          onReply={(id, decision) => replied.push({ id, decision })}
        />
      ),
      host,
    );
    try {
      expect(host.textContent).toContain('src/app.ts');
      expect(host.textContent).toContain('setup();');
      expect(host.textContent).toContain('Saves rule: once');
      const allow = Array.from(host.querySelectorAll('button')).find((b) =>
        b.textContent?.includes('Allow once'),
      );
      allow?.click();
      expect(replied).toEqual([{ id: 'p-1', decision: 'once' }]);
    } finally {
      dispose();
      host.remove();
    }
  });

  test('renders selectable command preview box', () => {
    const host = document.createElement('div');
    document.body.appendChild(host);
    const permission: CanvasPermissionRequest = {
      id: 'p-2',
      action: 'exec',
      command: 'bun test',
    };
    const dispose = render(
      () => <InteractivePermissionCard permission={permission} onReply={() => undefined} />,
      host,
    );
    try {
      expect(host.textContent).toContain('bun test');
      expect(host.querySelector('pre')?.className).toContain('select-text');
    } finally {
      dispose();
      host.remove();
    }
  });
});
