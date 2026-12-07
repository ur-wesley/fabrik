import { createEffect, createMemo, createSignal } from 'solid-js';
import { createForm } from '@tanstack/solid-form';
import type { ComboboxFieldOption } from '../../components/ui/combobox';
import { useAppContext } from '../../context/app-context';
import { api, EMPTY_ASSIGNEE, type AgentWorkload, type AssigneeSelection } from '../../lib/api';
import type { TeamAgent, TeamSquad } from '../../lib/api/team-api';
import type { CreateIssueInput, Issue } from '../../types/issue';
import { createIssueSchema, type CreateIssueForm } from '../../schemas/forms';
import { zodFormValidator } from '../../lib/form-zod';
import type { TicketEditorTab } from './ticket-editor-tabs';
import {
  collectRepoLabels,
  composeAcceptanceMarkdown,
  composeTicketBody,
  createDraftForTemplate,
  getTicketTemplate,
  insertDraftAcceptanceItem,
  insertDraftStep,
  makeListItem,
  parseAcceptanceMarkdown,
  parseMarkdownToSections,
  switchTemplatePreservingDraft,
  type TicketStructuredDraft,
  type TicketTemplateDefinition,
} from './ticket-templates';

const EMPTY_ISSUE: CreateIssueForm = {
  title: '',
  body: '',
  acceptance: '',
  kind: 'task',
  status: 'open',
  priority: 2,
  parent_id: '',
  labelsText: '',
};

export interface CreateIssueControllerOptions {
  readonly open: () => boolean;
  readonly onOpenChange: (open: boolean) => void;
  readonly onSubmit: (input: CreateIssueInput) => Promise<void>;
  readonly issues: () => readonly Issue[];
}

export function useCreateIssueController(opts: CreateIssueControllerOptions) {
  const [state] = useAppContext();
  const [submitError, setSubmitError] = createSignal<string | null>(null);
  const [draft, setDraft] = createSignal<TicketStructuredDraft>(createDraftForTemplate('task'));
  const [labels, setLabels] = createSignal<readonly string[]>([]);
  const [editorTab, setEditorTab] = createSignal<TicketEditorTab>('guided');
  const [rawBody, setRawBody] = createSignal('');
  const [rawAcceptance, setRawAcceptance] = createSignal('');
  const [assignee, setAssignee] = createSignal<AssigneeSelection>(EMPTY_ASSIGNEE);
  const [dirAgents, setDirAgents] = createSignal<readonly TeamAgent[]>([]);
  const [dirSquads, setDirSquads] = createSignal<readonly TeamSquad[]>([]);
  const [dirWorkloads, setDirWorkloads] = createSignal<readonly AgentWorkload[]>([]);

  const loadDirectory = async (): Promise<void> => {
    const [aRes, sRes, wRes] = await Promise.all([
      api.listAgents(false),
      api.listSquads(false),
      api.listAgentWorkloads(),
    ]);
    if (aRes.isOk()) setDirAgents(aRes.value);
    if (sRes.isOk()) setDirSquads(sRes.value);
    if (wRes.isOk()) setDirWorkloads(wRes.value);
  };

  const activeTemplate = createMemo(() => getTicketTemplate(draft().templateId));

  const parentOptions = createMemo((): readonly ComboboxFieldOption[] =>
    opts.issues().map((issue) => ({
      value: issue.id,
      label: `${issue.id} · ${issue.title}`,
    })),
  );

  const labelSuggestions = createMemo(() => collectRepoLabels(opts.issues()));

  const resetAll = (): void => {
    setDraft(createDraftForTemplate('task'));
    setLabels([]);
    setEditorTab('guided');
    setRawBody('');
    setRawAcceptance('');
    setAssignee(EMPTY_ASSIGNEE);
    setSubmitError(null);
  };

  const form = createForm(() => ({
    defaultValues: EMPTY_ISSUE,
    validators: {
      onSubmit: zodFormValidator(createIssueSchema),
    },
    onSubmit: async ({ value }) => {
      const repo = state.currentRepo;
      if (repo === null || repo === '') {
        setSubmitError('No repository selected — pick a Fabrik repo first.');
        return;
      }
      setSubmitError(null);
      try {
        const currentDraft = draft();
        const finalBody =
          editorTab() === 'markdown' ? rawBody().trim() : composeTicketBody(currentDraft.sections);
        const finalAcceptance =
          editorTab() === 'markdown'
            ? rawAcceptance().trim()
            : composeAcceptanceMarkdown(currentDraft.acceptance);
        const currentLabels = labels();
        const parentId = value.parent_id.trim();
        await opts.onSubmit({
          title: value.title.trim(),
          body: finalBody,
          acceptance: finalAcceptance,
          kind: value.kind,
          status: value.status,
          priority: value.priority,
          parent_id: parentId === '' ? undefined : parentId,
          labels: currentLabels.length > 0 ? [...currentLabels] : undefined,
          assignee_type: assignee().type === '' ? undefined : assignee().type,
          assignee_id: assignee().id === '' ? undefined : assignee().id,
        });
        form.reset();
        resetAll();
        opts.onOpenChange(false);
      } catch (err) {
        setSubmitError(err instanceof Error ? err.message : 'Create failed');
      }
    },
  }));

  createEffect(() => {
    if (opts.open()) {
      void loadDirectory();
      return;
    }
    form.reset();
    resetAll();
  });

  const syncMarkdownIntoDraft = (): TicketStructuredDraft => {
    const current = draft();
    const synced: TicketStructuredDraft = {
      templateId: current.templateId,
      sections: parseMarkdownToSections(rawBody(), current.templateId),
      acceptance: parseAcceptanceMarkdown(rawAcceptance()),
    };
    setDraft(synced);
    return synced;
  };

  const handleTabChange = (nextTab: TicketEditorTab): void => {
    const prevTab = editorTab();
    if (prevTab === nextTab) {
      return;
    }
    if (prevTab === 'markdown') {
      syncMarkdownIntoDraft();
    } else if (nextTab === 'markdown') {
      const current = draft();
      setRawBody(composeTicketBody(current.sections));
      setRawAcceptance(composeAcceptanceMarkdown(current.acceptance));
    }
    setEditorTab(nextTab);
  };

  const applyTemplate = (tpl: TicketTemplateDefinition): void => {
    const baseDraft = editorTab() === 'markdown' ? syncMarkdownIntoDraft() : draft();
    const switched = switchTemplatePreservingDraft(baseDraft, tpl.id);
    setDraft(switched);
    form.setFieldValue('kind', tpl.kind);
    form.setFieldValue('status', tpl.status);
    if (editorTab() === 'markdown') {
      setRawBody(composeTicketBody(switched.sections));
      setRawAcceptance(composeAcceptanceMarkdown(switched.acceptance));
    }
  };

  const addStep = (sectionKey: string, afterItemId?: string): string => {
    const nextItem = makeListItem('');
    setDraft((prev) => insertDraftStep(prev, sectionKey, nextItem, afterItemId));
    return nextItem.id;
  };

  const addAcceptanceItem = (text = '', afterId?: string): string => {
    let createdId = '';
    setDraft((prev) => {
      const res = insertDraftAcceptanceItem(prev, text, afterId);
      createdId = res.createdId;
      return res.draft;
    });
    return createdId;
  };

  const previewBody = createMemo(() =>
    editorTab() === 'markdown' ? rawBody().trim() : composeTicketBody(draft().sections),
  );

  const previewAcceptance = createMemo(() =>
    editorTab() === 'markdown'
      ? rawAcceptance().trim()
      : composeAcceptanceMarkdown(draft().acceptance),
  );

  const hasRepo = (): boolean => state.currentRepo !== null && state.currentRepo !== '';

  return {
    currentRepo: () => state.currentRepo,
    hasRepo,
    submitError,
    setSubmitError,
    draft,
    setDraft,
    labels,
    setLabels,
    editorTab,
    rawBody,
    setRawBody,
    rawAcceptance,
    setRawAcceptance,
    assignee,
    setAssignee,
    dirAgents,
    dirSquads,
    dirWorkloads,
    activeTemplate,
    parentOptions,
    labelSuggestions,
    form,
    handleTabChange,
    applyTemplate,
    addStep,
    addAcceptanceItem,
    previewBody,
    previewAcceptance,
  };
}
