import { type JSX, Show, splitProps } from 'solid-js';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '../../components/ui/tabs';
import { FormField } from '../../components/ui/form-field';
import { Textarea } from '../../components/ui/textarea';
import { createTabHotkeys, isDeepestTabScope, slotToIndex, stepIndex } from '../../lib/tab-hotkeys';
import { cn } from '../../lib/utils';
import { MarkdownText } from './detail-markdown';
import { TicketAcceptanceList } from './ticket-acceptance-list';
import { TicketSectionEditor } from './ticket-section-editor';
import type { TicketListItem, TicketSectionSpec, TicketSectionState } from './ticket-templates';

export type TicketEditorTab = 'guided' | 'markdown' | 'preview';

const TICKET_EDITOR_TABS: readonly TicketEditorTab[] = ['guided', 'markdown', 'preview'];

export function parseEditorTab(raw: string): TicketEditorTab {
  if (raw === 'markdown' || raw === 'preview') {
    return raw;
  }
  return 'guided';
}

export interface TicketEditorTabsProps {
  readonly tab: TicketEditorTab;
  readonly onTabChange: (tab: TicketEditorTab) => void;
  readonly sections: readonly TicketSectionState[];
  readonly acceptance: readonly TicketListItem[];
  readonly rawBody: string;
  readonly rawAcceptance: string;
  readonly previewBody: string;
  readonly previewAcceptance: string;
  readonly onRawBodyChange: (value: string) => void;
  readonly onRawAcceptanceChange: (value: string) => void;
  readonly onChangeSectionText: (key: string, value: string) => void;
  readonly onChangeStepText: (sectionKey: string, itemId: string, text: string) => void;
  readonly onAddStep: (sectionKey: string, afterItemId?: string) => string;
  readonly onRemoveStep: (sectionKey: string, itemId: string) => void;
  readonly onAddOptionalSection: (spec: TicketSectionSpec) => void;
  readonly onRemoveSection: (key: string) => void;
  readonly onChangeAcceptanceItem: (id: string, text: string) => void;
  readonly onAddAcceptanceItem: (text?: string, afterId?: string) => string;
  readonly onRemoveAcceptanceItem: (id: string) => void;
}

export function TicketEditorTabs(props: TicketEditorTabsProps): JSX.Element {
  const [local] = splitProps(props, [
    'tab',
    'onTabChange',
    'sections',
    'acceptance',
    'rawBody',
    'rawAcceptance',
    'previewBody',
    'previewAcceptance',
    'onRawBodyChange',
    'onRawAcceptanceChange',
    'onChangeSectionText',
    'onChangeStepText',
    'onAddStep',
    'onRemoveStep',
    'onAddOptionalSection',
    'onRemoveSection',
    'onChangeAcceptanceItem',
    'onAddAcceptanceItem',
    'onRemoveAcceptanceItem',
  ]);

  createTabHotkeys({
    mode: 'browser',
    isEnabled: (e) => isDeepestTabScope('ticket-editor', e?.target, { allowInDialog: true }),
    onStepTab: (delta) => {
      const idx = TICKET_EDITOR_TABS.indexOf(local.tab);
      const nextIdx = stepIndex(idx, TICKET_EDITOR_TABS.length, delta);
      const target = nextIdx >= 0 ? TICKET_EDITOR_TABS[nextIdx] : undefined;
      if (target !== undefined) {
        local.onTabChange(target);
      }
    },
    onSelectSlot: (slot) => {
      const idx = slotToIndex(slot, TICKET_EDITOR_TABS.length);
      const target = idx >= 0 ? TICKET_EDITOR_TABS[idx] : undefined;
      if (target !== undefined) {
        local.onTabChange(target);
      }
    },
  });

  return (
    <div data-tab-scope="ticket-editor" tabIndex={-1} class="outline-none">
      <Tabs value={local.tab} onChange={(val) => local.onTabChange(parseEditorTab(val))}>
        <div class="flex flex-wrap items-center justify-between gap-2 border-t border-line pt-3">
          <span class="text-body-strong text-pop-fg">Details & Acceptance</span>
          <TabsList variant="pill">
            <TabsTrigger value="guided">Guided</TabsTrigger>
            <TabsTrigger value="markdown">Markdown</TabsTrigger>
            <TabsTrigger value="preview">Preview</TabsTrigger>
          </TabsList>
        </div>

        <TabsContent value="guided" class="mt-3 space-y-4">
          <TicketSectionEditor
            sections={local.sections}
            onChangeSectionText={local.onChangeSectionText}
            onChangeStepText={local.onChangeStepText}
            onAddStep={local.onAddStep}
            onRemoveStep={local.onRemoveStep}
            onAddOptionalSection={local.onAddOptionalSection}
            onRemoveSection={local.onRemoveSection}
          />
          <TicketAcceptanceList
            items={local.acceptance}
            onChangeItem={local.onChangeAcceptanceItem}
            onAddItem={local.onAddAcceptanceItem}
            onRemoveItem={local.onRemoveAcceptanceItem}
          />
        </TabsContent>

        <TabsContent value="markdown" class="mt-3 space-y-3">
          <FormField
            label="Description (Markdown)"
            for="create-issue-desc"
            labelClass="text-pop-fg"
          >
            <Textarea
              id="create-issue-desc"
              rows={7}
              placeholder="Write Markdown sections (`## Context`, `## Changes`, …)"
              value={local.rawBody}
              onInput={(e) => local.onRawBodyChange(e.currentTarget.value)}
              class="text-code"
            />
          </FormField>
          <FormField
            label="Acceptance Criteria (Markdown)"
            for="create-issue-acceptance-raw"
            labelClass="text-pop-fg"
          >
            <Textarea
              id="create-issue-acceptance-raw"
              rows={3}
              placeholder="- [ ] Verifiable done condition"
              value={local.rawAcceptance}
              onInput={(e) => local.onRawAcceptanceChange(e.currentTarget.value)}
              class="min-h-0 text-code"
            />
          </FormField>
        </TabsContent>

        <TabsContent value="preview" class="mt-3">
          <div class="space-y-4 rounded-card border border-line bg-panel/40 p-3">
            <Show
              when={local.previewBody !== '' || local.previewAcceptance !== ''}
              fallback={
                <p class="text-meta italic text-muted">
                  Nothing written yet — fill in the guided sections or Markdown to preview.
                </p>
              }
            >
              <Show when={local.previewBody !== ''}>
                <div>
                  <p class="mb-1.5 text-label">Description</p>
                  <MarkdownText text={local.previewBody} />
                </div>
              </Show>
              <Show when={local.previewAcceptance !== ''}>
                <div class={cn(local.previewBody !== '' && 'border-t border-line/60 pt-3')}>
                  <p class="mb-1.5 text-label">Acceptance Criteria</p>
                  <MarkdownText text={local.previewAcceptance} />
                </div>
              </Show>
            </Show>
          </div>
        </TabsContent>
      </Tabs>
    </div>
  );
}
