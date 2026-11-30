import type { Issue } from '../../types/issue';
import type {
  TicketListItem,
  TicketSectionSpec,
  TicketSectionState,
  TicketStructuredDraft,
} from './ticket-template-defs';

let itemCounter = 0;

export function nextItemId(prefix = 'item'): string {
  itemCounter += 1;
  return `${prefix}-${itemCounter}`;
}

export function makeListItem(text: string): TicketListItem {
  return { id: nextItemId(), text };
}

export function createSectionState(spec: TicketSectionSpec): TicketSectionState {
  return {
    spec,
    value: '',
    steps: spec.inputKind === 'steps' ? [makeListItem('')] : [],
  };
}

export function updateDraftSectionText(
  draft: TicketStructuredDraft,
  key: string,
  value: string,
): TicketStructuredDraft {
  return {
    ...draft,
    sections: draft.sections.map((sec) => (sec.spec.key === key ? { ...sec, value } : sec)),
  };
}

export function updateDraftStepText(
  draft: TicketStructuredDraft,
  sectionKey: string,
  itemId: string,
  text: string,
): TicketStructuredDraft {
  return {
    ...draft,
    sections: draft.sections.map((sec) =>
      sec.spec.key === sectionKey
        ? {
            ...sec,
            steps: sec.steps.map((step) => (step.id === itemId ? { ...step, text } : step)),
          }
        : sec,
    ),
  };
}

export function insertDraftStep(
  draft: TicketStructuredDraft,
  sectionKey: string,
  nextItem: TicketListItem,
  afterItemId?: string,
): TicketStructuredDraft {
  return {
    ...draft,
    sections: draft.sections.map((sec) => {
      if (sec.spec.key !== sectionKey) {
        return sec;
      }
      if (afterItemId === undefined) {
        return { ...sec, steps: [...sec.steps, nextItem] };
      }
      const idx = sec.steps.findIndex((s) => s.id === afterItemId);
      if (idx < 0) {
        return { ...sec, steps: [...sec.steps, nextItem] };
      }
      const copy = [...sec.steps];
      copy.splice(idx + 1, 0, nextItem);
      return { ...sec, steps: copy };
    }),
  };
}

export function removeDraftStep(
  draft: TicketStructuredDraft,
  sectionKey: string,
  itemId: string,
): TicketStructuredDraft {
  return {
    ...draft,
    sections: draft.sections.map((sec) => {
      if (sec.spec.key !== sectionKey) {
        return sec;
      }
      const filtered = sec.steps.filter((s) => s.id !== itemId);
      return {
        ...sec,
        steps: filtered.length > 0 ? filtered : [makeListItem('')],
      };
    }),
  };
}

export function addDraftOptionalSection(
  draft: TicketStructuredDraft,
  spec: TicketSectionSpec,
): TicketStructuredDraft {
  if (draft.sections.some((s) => s.spec.key === spec.key)) {
    return draft;
  }
  return {
    ...draft,
    sections: [...draft.sections, createSectionState(spec)],
  };
}

export function removeDraftSection(
  draft: TicketStructuredDraft,
  key: string,
): TicketStructuredDraft {
  return {
    ...draft,
    sections: draft.sections.filter((s) => s.spec.key !== key),
  };
}

export function updateDraftAcceptanceItem(
  draft: TicketStructuredDraft,
  id: string,
  text: string,
): TicketStructuredDraft {
  return {
    ...draft,
    acceptance: draft.acceptance.map((item) => (item.id === id ? { ...item, text } : item)),
  };
}

export function insertDraftAcceptanceItem(
  draft: TicketStructuredDraft,
  text: string,
  afterId?: string,
): { readonly draft: TicketStructuredDraft; readonly createdId: string } {
  const trimmed = text.trim();
  const first = draft.acceptance[0];
  if (
    afterId === undefined &&
    trimmed !== '' &&
    draft.acceptance.length === 1 &&
    first !== undefined &&
    first.text.trim() === ''
  ) {
    return {
      draft: { ...draft, acceptance: [{ ...first, text }] },
      createdId: first.id,
    };
  }
  const nextItem = makeListItem(text);
  if (afterId === undefined) {
    return {
      draft: { ...draft, acceptance: [...draft.acceptance, nextItem] },
      createdId: nextItem.id,
    };
  }
  const idx = draft.acceptance.findIndex((i) => i.id === afterId);
  if (idx < 0) {
    return {
      draft: { ...draft, acceptance: [...draft.acceptance, nextItem] },
      createdId: nextItem.id,
    };
  }
  const copy = [...draft.acceptance];
  copy.splice(idx + 1, 0, nextItem);
  return {
    draft: { ...draft, acceptance: copy },
    createdId: nextItem.id,
  };
}

export function removeDraftAcceptanceItem(
  draft: TicketStructuredDraft,
  id: string,
): TicketStructuredDraft {
  const filtered = draft.acceptance.filter((i) => i.id !== id);
  return {
    ...draft,
    acceptance: filtered.length > 0 ? filtered : [makeListItem('')],
  };
}

export function stringArraysEqual(a: readonly string[], b: readonly string[]): boolean {
  return a.length === b.length && a.every((val, idx) => val === b[idx]);
}

export function collectRepoLabels(issues: readonly Issue[]): readonly string[] {
  const set = new Set<string>();
  for (const issue of issues) {
    for (const label of issue.labels ?? []) {
      const clean = label.trim().toLowerCase();
      if (clean !== '') {
        set.add(clean);
      }
    }
  }
  return [...set].toSorted();
}
