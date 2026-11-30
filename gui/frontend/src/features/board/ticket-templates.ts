import {
  DEFAULT_AGENT_TASK_TEMPLATE,
  OPTIONAL_TICKET_SECTIONS,
  TICKET_TEMPLATES,
  type TicketListItem,
  type TicketSectionInputKind,
  type TicketSectionSpec,
  type TicketSectionState,
  type TicketStructuredDraft,
  type TicketTemplateDefinition,
  type TicketTemplateId,
} from './ticket-template-defs';
import { createSectionState, makeListItem } from './ticket-draft-mutations';

export {
  DEFAULT_AGENT_TASK_TEMPLATE,
  OPTIONAL_TICKET_SECTIONS,
  TICKET_TEMPLATES,
  type TicketListItem,
  type TicketSectionInputKind,
  type TicketSectionSpec,
  type TicketSectionState,
  type TicketStructuredDraft,
  type TicketTemplateDefinition,
  type TicketTemplateId,
};

export {
  addDraftOptionalSection,
  collectRepoLabels,
  createSectionState,
  insertDraftAcceptanceItem,
  insertDraftStep,
  makeListItem,
  nextItemId,
  removeDraftAcceptanceItem,
  removeDraftSection,
  removeDraftStep,
  stringArraysEqual,
  updateDraftAcceptanceItem,
  updateDraftSectionText,
  updateDraftStepText,
} from './ticket-draft-mutations';

export function getTicketTemplate(id: TicketTemplateId): TicketTemplateDefinition {
  return TICKET_TEMPLATES.find((t) => t.id === id) ?? DEFAULT_AGENT_TASK_TEMPLATE;
}

export function createDraftForTemplate(id: TicketTemplateId): TicketStructuredDraft {
  const tpl = getTicketTemplate(id);
  const acceptance =
    tpl.defaultAcceptance.length > 0
      ? tpl.defaultAcceptance.map((text) => makeListItem(text))
      : [makeListItem('')];
  return {
    templateId: tpl.id,
    sections: tpl.sections.map((spec) => createSectionState(spec)),
    acceptance,
  };
}

export function sectionHasContent(section: TicketSectionState): boolean {
  if (section.spec.inputKind === 'steps') {
    return section.steps.some((step) => step.text.trim() !== '');
  }
  return section.value.trim() !== '';
}

function formatSectionContent(section: TicketSectionState): string {
  if (section.spec.inputKind === 'steps') {
    const nonEmpty = section.steps.map((s) => s.text.trim()).filter((t) => t !== '');
    return nonEmpty.map((step, idx) => `${idx + 1}. ${step}`).join('\n');
  }
  return section.value.trim();
}

export function composeTicketBody(sections: readonly TicketSectionState[]): string {
  const blocks: string[] = [];
  for (const section of sections) {
    const content = formatSectionContent(section);
    if (content !== '') {
      blocks.push(`## ${section.spec.heading}\n\n${content}`);
    }
  }
  return blocks.join('\n\n');
}

export function composeAcceptanceMarkdown(items: readonly TicketListItem[]): string {
  return items
    .map((item) => item.text.trim())
    .filter((text) => text !== '')
    .map((text) => `- [ ] ${text}`)
    .join('\n');
}

function parseStepsFromText(raw: string): readonly TicketListItem[] {
  const lines = raw
    .split(/\r?\n/u)
    .map((line) => line.trim())
    .filter((line) => line !== '')
    .map((line) => line.replace(/^(?:\d+[.)]\s*|[-*]\s+(?:\[[ xX]\]\s*)?)/u, '').trim())
    .filter((line) => line !== '');
  return lines.length > 0 ? lines.map((line) => makeListItem(line)) : [makeListItem('')];
}

function findSpecForHeading(
  heading: string,
  templateSpecs: readonly TicketSectionSpec[],
): TicketSectionSpec | null {
  const normalized = heading.trim().toLowerCase();
  const allSpecs = [...templateSpecs, ...OPTIONAL_TICKET_SECTIONS];
  for (const spec of allSpecs) {
    if (
      spec.heading.toLowerCase() === normalized ||
      spec.label.toLowerCase() === normalized ||
      spec.key.toLowerCase() === normalized
    ) {
      return spec;
    }
  }
  return null;
}

function makeCustomSectionSpec(heading: string, index: number): TicketSectionSpec {
  const slug = heading
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9]+/gu, '-')
    .replace(/^-+|-+$/gu, '');
  return {
    key: slug !== '' ? `custom-${slug}` : `custom-${index}`,
    heading: heading.trim(),
    label: heading.trim(),
    placeholder: `Details for ${heading.trim()}…`,
    icon: 'i-mdi-text-box-outline',
    inputKind: 'text',
    rows: 2,
    removable: true,
  };
}

function applyContentToSpec(spec: TicketSectionSpec, content: string): TicketSectionState {
  if (spec.inputKind === 'steps') {
    return {
      spec,
      value: '',
      steps: parseStepsFromText(content),
    };
  }
  return {
    spec,
    value: content.trim(),
    steps: [],
  };
}

export function parseMarkdownToSections(
  markdown: string,
  templateId: TicketTemplateId,
): readonly TicketSectionState[] {
  const tpl = getTicketTemplate(templateId);
  const baseSections = tpl.sections.map((spec) => createSectionState(spec));
  if (markdown.trim() === '') {
    return baseSections;
  }

  const lines = markdown.split(/\r?\n/u);
  const leadLines: string[] = [];
  const blocks: { heading: string; content: string }[] = [];
  let currentHeading: string | null = null;
  let currentLines: string[] = [];

  for (const line of lines) {
    const match = line.match(/^##\s+(.+)$/u);
    if (match !== null) {
      if (currentHeading !== null) {
        blocks.push({ heading: currentHeading, content: currentLines.join('\n').trim() });
      }
      currentHeading = (match[1] ?? '').trim();
      currentLines = [];
    } else if (currentHeading === null) {
      leadLines.push(line);
    } else {
      currentLines.push(line);
    }
  }
  if (currentHeading !== null) {
    blocks.push({ heading: currentHeading, content: currentLines.join('\n').trim() });
  }

  const result = [...baseSections];
  const leadText = leadLines.join('\n').trim();
  if (leadText !== '') {
    const firstTextIndex = result.findIndex((s) => s.spec.inputKind === 'text');
    if (firstTextIndex >= 0 && blocks.length === 0) {
      const target = result[firstTextIndex];
      if (target !== undefined) {
        result[firstTextIndex] = applyContentToSpec(target.spec, leadText);
      }
    } else {
      const notesSpec =
        OPTIONAL_TICKET_SECTIONS.find((s) => s.key === 'notes') ??
        makeCustomSectionSpec('Notes', 0);
      result.unshift(applyContentToSpec(notesSpec, leadText));
    }
  }

  blocks.forEach((block, index) => {
    const matched = findSpecForHeading(block.heading, tpl.sections);
    if (matched !== null) {
      const existingIdx = result.findIndex((s) => s.spec.key === matched.key);
      const nextState = applyContentToSpec(matched, block.content);
      if (existingIdx >= 0) {
        result[existingIdx] = nextState;
      } else {
        result.push(nextState);
      }
      return;
    }
    const customSpec = makeCustomSectionSpec(block.heading, index + 1);
    const existingCustomIdx = result.findIndex((s) => s.spec.key === customSpec.key);
    const nextState = applyContentToSpec(customSpec, block.content);
    if (existingCustomIdx >= 0) {
      result[existingCustomIdx] = nextState;
    } else {
      result.push(nextState);
    }
  });

  return result;
}

export function parseAcceptanceMarkdown(raw: string): readonly TicketListItem[] {
  const items = raw
    .split(/\r?\n/u)
    .map((line) => line.trim())
    .filter((line) => line !== '')
    .map((line) => line.replace(/^(?:[-*]\s+(?:\[[ xX]\]\s*)?|\d+[.)]\s*)/u, '').trim())
    .filter((line) => line !== '');
  return items.length > 0 ? items.map((item) => makeListItem(item)) : [makeListItem('')];
}

export function isUntouchedDefaultAcceptance(
  items: readonly TicketListItem[],
  templateId: TicketTemplateId,
): boolean {
  const normalizedCurrent = items.map((i) => i.text.trim()).filter((t) => t !== '');
  if (normalizedCurrent.length === 0) {
    return true;
  }
  const tpl = getTicketTemplate(templateId);
  const normalizedDefaults = tpl.defaultAcceptance.map((d) => d.trim()).filter((d) => d !== '');
  if (normalizedCurrent.length !== normalizedDefaults.length) {
    return false;
  }
  return normalizedCurrent.every((val, idx) => val === normalizedDefaults[idx]);
}

function adaptSectionContent(
  source: TicketSectionState,
  targetSpec: TicketSectionSpec,
): TicketSectionState {
  if (source.spec.inputKind === targetSpec.inputKind) {
    return {
      spec: targetSpec,
      value: source.value,
      steps: source.steps,
    };
  }
  if (targetSpec.inputKind === 'steps') {
    return {
      spec: targetSpec,
      value: '',
      steps: parseStepsFromText(source.value),
    };
  }
  return {
    spec: targetSpec,
    value: formatSectionContent(source),
    steps: [],
  };
}

function resolveNextAcceptance(
  draft: TicketStructuredDraft,
  nextTemplate: TicketTemplateDefinition,
): readonly TicketListItem[] {
  if (!isUntouchedDefaultAcceptance(draft.acceptance, draft.templateId)) {
    return draft.acceptance;
  }
  if (nextTemplate.defaultAcceptance.length > 0) {
    return nextTemplate.defaultAcceptance.map((text) => makeListItem(text));
  }
  return [makeListItem('')];
}

export function switchTemplatePreservingDraft(
  draft: TicketStructuredDraft,
  nextTemplateId: TicketTemplateId,
): TicketStructuredDraft {
  const nextTemplate = getTicketTemplate(nextTemplateId);
  const prevByKey = new Map<string, TicketSectionState>();
  for (const sec of draft.sections) {
    if (sectionHasContent(sec)) {
      prevByKey.set(sec.spec.key, sec);
    }
  }

  const nextSections: TicketSectionState[] = nextTemplate.sections.map((spec) => {
    const prev = prevByKey.get(spec.key);
    if (prev !== undefined) {
      prevByKey.delete(spec.key);
      return adaptSectionContent(prev, spec);
    }
    return createSectionState(spec);
  });

  for (const leftover of prevByKey.values()) {
    nextSections.push({
      ...leftover,
      spec: { ...leftover.spec, removable: true },
    });
  }

  return {
    templateId: nextTemplate.id,
    sections: nextSections,
    acceptance: resolveNextAcceptance(draft, nextTemplate),
  };
}
