import { expect, test } from 'bun:test';
import { z } from 'zod';
import { zodFormValidator } from './form-zod';

const miniSchema = z.object({
  title: z.string().trim().min(1, 'Title is required'),
});

test('zodFormValidator passes valid values', () => {
  const validate = zodFormValidator(miniSchema);
  expect(validate({ value: { title: 'ok' } })).toBeUndefined();
});

test('zodFormValidator returns first zod message', () => {
  const validate = zodFormValidator(miniSchema);
  expect(validate({ value: { title: '   ' } })).toBe('Title is required');
});
