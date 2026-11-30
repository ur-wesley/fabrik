import { z } from 'zod';
import { STORAGE_CHAT_CONTEXT_TAB_KEY } from '../../../core/constants';
import type { PersistenceConfig } from '../../../lib/decision-machine';

export type ContextTab = 'context' | 'plan' | 'builds' | 'outline' | 'files' | 'diff';

export const ContextTabSchema = z.enum(['context', 'plan', 'builds', 'outline', 'files', 'diff']);

export const CONTEXT_TAB_PERSISTENCE: PersistenceConfig<'ready', ContextTab> = {
  storageKey: STORAGE_CHAT_CONTEXT_TAB_KEY,
  version: 1,
  statusSchema: z.literal('ready'),
  contextSchema: ContextTabSchema,
};

export const CONTEXT_TABS: readonly { readonly id: ContextTab; readonly label: string }[] = [
  { id: 'context', label: 'Context' },
  { id: 'plan', label: 'Plan' },
  { id: 'builds', label: 'Builds' },
  { id: 'outline', label: 'Outline' },
  { id: 'files', label: 'Files' },
  { id: 'diff', label: 'Diff' },
] as const;
