import type { ZodType } from 'zod';

export function zodFormValidator<T>(schema: ZodType<T>) {
  return ({ value }: { value: unknown }) => {
    const parsed = schema.safeParse(value);
    if (parsed.success) {
      return undefined;
    }
    return parsed.error.issues[0]?.message ?? 'Invalid form';
  };
}

export function zodFieldValidator<T>(schema: ZodType<T>) {
  return ({ value }: { value: unknown }) => {
    const parsed = schema.safeParse(value);
    if (parsed.success) {
      return undefined;
    }
    return parsed.error.issues[0]?.message ?? 'Invalid';
  };
}
