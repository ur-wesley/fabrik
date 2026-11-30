import { z } from 'zod';
import type { IssuePriority } from '../types/issue';

const issueKindSchema = z.enum(['task', 'bug', 'feature', 'epic', 'chore']);
const issueStatusSchema = z.enum([
  'backlog',
  'open',
  'active',
  'in_review',
  'needs_testing',
  'blocked',
  'done',
  'cancelled',
]);
const memoryKindSchema = z.enum(['decision', 'bugfix', 'pattern', 'discovery', 'handoff']);
export const thoughtKindSchema = z.enum([
  'root',
  'thread',
  'discuss',
  'task',
  'build',
  'spec',
  'verify',
  'context',
  'constraint',
  'note',
  'idea',
  'decision',
  'feature',
  'todo-draft',
]);

export const createIssueSchema = z.object({
  title: z.string().trim().min(1, 'Title is required').max(200),
  kind: issueKindSchema,
  status: issueStatusSchema,
  priority: z
    .number()
    .int()
    .min(0)
    .max(4)
    .refine(
      (v): v is IssuePriority => v === 0 || v === 1 || v === 2 || v === 3 || v === 4,
      'Invalid priority',
    ),
  body: z.string(),
  acceptance: z.string(),
  parent_id: z.string().trim(),
  labelsText: z.string(),
});

export const createMemorySchema = z.object({
  title: z.string().trim().min(1, 'Title is required'),
  kind: memoryKindSchema,
  topic_key: z.string().optional(),
  symbol_id: z.string().optional(),
  body: z.string().trim().min(1, 'Body is required'),
});

export const thoughtEditorSchema = z.object({
  title: z.string().trim().min(1).max(200),
  kind: thoughtKindSchema,
  body: z.string(),
});

export const rollupOutcomeSchema = z.object({
  summary: z.string().trim().min(1, 'Outcome summary is required'),
  saveToMemory: z.boolean(),
});

export const newRootSchema = z
  .object({
    title: z.string().trim().max(200),
    kind: thoughtKindSchema,
    body: z.string(),
  })
  .refine((value) => value.title.trim().length > 0 || value.body.trim().length > 0, {
    message: 'Title or description is required',
    path: ['title'],
  });

export const splitDraftSchema = z.object({
  kind: z.enum(['task', 'todo-draft']),
  title: z.string().trim().min(1, 'Task title is required'),
  body: z.string(),
});

export type CreateIssueForm = z.infer<typeof createIssueSchema>;
export type CreateMemoryForm = z.infer<typeof createMemorySchema>;
export type ThoughtEditorForm = z.infer<typeof thoughtEditorSchema>;
export type RollupOutcomeForm = z.infer<typeof rollupOutcomeSchema>;
export type NewRootForm = z.infer<typeof newRootSchema>;
export type SplitDraftForm = z.infer<typeof splitDraftSchema>;
