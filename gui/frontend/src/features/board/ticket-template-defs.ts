import type { IssueKind, IssueStatus } from '../../types/issue';

export type TicketTemplateId = 'bug' | 'feature' | 'task' | 'epic' | 'chore';

export type TicketSectionInputKind = 'text' | 'steps';

export interface TicketListItem {
  readonly id: string;
  readonly text: string;
}

export interface TicketSectionSpec {
  readonly key: string;
  readonly heading: string;
  readonly label: string;
  readonly placeholder: string;
  readonly icon: string;
  readonly inputKind: TicketSectionInputKind;
  readonly rows?: number;
  readonly removable?: boolean;
}

export interface TicketSectionState {
  readonly spec: TicketSectionSpec;
  readonly value: string;
  readonly steps: readonly TicketListItem[];
}

export interface TicketTemplateDefinition {
  readonly id: TicketTemplateId;
  readonly label: string;
  readonly shortDescription: string;
  readonly icon: string;
  readonly kind: IssueKind;
  readonly status: IssueStatus;
  readonly sections: readonly TicketSectionSpec[];
  readonly defaultAcceptance: readonly string[];
}

export interface TicketStructuredDraft {
  readonly templateId: TicketTemplateId;
  readonly sections: readonly TicketSectionState[];
  readonly acceptance: readonly TicketListItem[];
}

export const DEFAULT_AGENT_TASK_TEMPLATE: TicketTemplateDefinition = {
  id: 'task',
  label: 'Agent Task',
  shortDescription: 'Actionable context, changes & verification',
  icon: 'i-mdi-robot-outline',
  kind: 'task',
  status: 'open',
  sections: [
    {
      key: 'context',
      heading: 'Context',
      label: 'Context',
      placeholder: 'Relevant files, background, or linked issue context…',
      icon: 'i-mdi-information-outline',
      inputKind: 'text',
      rows: 2,
    },
    {
      key: 'changes',
      heading: 'Changes',
      label: 'Changes Required',
      placeholder: 'Concrete implementation changes to make…',
      icon: 'i-mdi-file-edit-outline',
      inputKind: 'text',
      rows: 3,
    },
    {
      key: 'verification',
      heading: 'Verification',
      label: 'Verification',
      placeholder: 'Tests, commands, or checks to run…',
      icon: 'i-mdi-flask-outline',
      inputKind: 'text',
      rows: 2,
      removable: true,
    },
  ],
  defaultAcceptance: ['Tests & lint pass'],
};

export const TICKET_TEMPLATES: readonly TicketTemplateDefinition[] = [
  {
    id: 'bug',
    label: 'Bug Report',
    shortDescription: 'Repro steps, expected vs actual behavior',
    icon: 'i-mdi-bug-outline',
    kind: 'bug',
    status: 'backlog',
    sections: [
      {
        key: 'summary',
        heading: 'Summary',
        label: 'What happened?',
        placeholder: 'Brief summary of the bug and where it occurs…',
        icon: 'i-mdi-text-short',
        inputKind: 'text',
        rows: 2,
      },
      {
        key: 'steps',
        heading: 'Steps to Reproduce',
        label: 'Steps to Reproduce',
        placeholder: 'Describe this step…',
        icon: 'i-mdi-format-list-numbered',
        inputKind: 'steps',
      },
      {
        key: 'expected',
        heading: 'Expected',
        label: 'Expected Behavior',
        placeholder: 'What should happen instead?',
        icon: 'i-mdi-check-circle-outline',
        inputKind: 'text',
        rows: 2,
      },
      {
        key: 'actual',
        heading: 'Actual',
        label: 'Actual Behavior',
        placeholder: 'What actually happened (errors, screenshots, symptoms)?',
        icon: 'i-mdi-alert-circle-outline',
        inputKind: 'text',
        rows: 2,
      },
    ],
    defaultAcceptance: ['Reproducer test fails before fix and passes after'],
  },
  {
    id: 'feature',
    label: 'Feature Spec',
    shortDescription: 'Problem, proposed solution & scope',
    icon: 'i-mdi-lightbulb-outline',
    kind: 'feature',
    status: 'backlog',
    sections: [
      {
        key: 'problem',
        heading: 'Problem',
        label: 'Problem / Goal',
        placeholder: 'What user pain or capability gap does this solve?',
        icon: 'i-mdi-target',
        inputKind: 'text',
        rows: 3,
      },
      {
        key: 'solution',
        heading: 'Proposed Solution',
        label: 'Proposed Solution',
        placeholder: 'Outline the UX, behavior, or architecture…',
        icon: 'i-mdi-compass-outline',
        inputKind: 'text',
        rows: 3,
      },
      {
        key: 'scope',
        heading: 'Out of Scope',
        label: 'Out of Scope',
        placeholder: 'Explicitly excluded work or follow-ups…',
        icon: 'i-mdi-cancel',
        inputKind: 'text',
        rows: 2,
        removable: true,
      },
    ],
    defaultAcceptance: [''],
  },
  DEFAULT_AGENT_TASK_TEMPLATE,
  {
    id: 'epic',
    label: 'Epic',
    shortDescription: 'Multi-ticket objective and milestones',
    icon: 'i-mdi-flag-outline',
    kind: 'epic',
    status: 'backlog',
    sections: [
      {
        key: 'vision',
        heading: 'Objective',
        label: 'Objective / Vision',
        placeholder: 'High-level outcome and success framing for this epic…',
        icon: 'i-mdi-flag-variant-outline',
        inputKind: 'text',
        rows: 3,
      },
      {
        key: 'milestones',
        heading: 'Milestones',
        label: 'Key Milestones',
        placeholder: 'Milestone or deliverable…',
        icon: 'i-mdi-timeline-check-outline',
        inputKind: 'steps',
      },
    ],
    defaultAcceptance: ['All child tickets completed and verified'],
  },
  {
    id: 'chore',
    label: 'Chore',
    shortDescription: 'Maintenance, cleanup or dependency work',
    icon: 'i-mdi-wrench-outline',
    kind: 'chore',
    status: 'open',
    sections: [
      {
        key: 'context',
        heading: 'Context',
        label: 'Reason / Context',
        placeholder: 'Why this maintenance or cleanup is needed…',
        icon: 'i-mdi-information-outline',
        inputKind: 'text',
        rows: 2,
      },
      {
        key: 'changes',
        heading: 'Changes',
        label: 'Tasks',
        placeholder: 'Dependencies, refactors, or tooling updates…',
        icon: 'i-mdi-playlist-check',
        inputKind: 'text',
        rows: 3,
      },
    ],
    defaultAcceptance: ['Tests & lint pass with no regressions'],
  },
];

export const OPTIONAL_TICKET_SECTIONS: readonly TicketSectionSpec[] = [
  {
    key: 'environment',
    heading: 'Environment',
    label: 'Environment',
    placeholder: 'OS, version, browser, model, or branch…',
    icon: 'i-mdi-laptop',
    inputKind: 'text',
    rows: 2,
    removable: true,
  },
  {
    key: 'constraints',
    heading: 'Constraints',
    label: 'Constraints & Edge Cases',
    placeholder: 'Performance limits, compatibility, or edge cases to guard…',
    icon: 'i-mdi-shield-alert-outline',
    inputKind: 'text',
    rows: 2,
    removable: true,
  },
  {
    key: 'references',
    heading: 'References',
    label: 'References & Links',
    placeholder: 'Related files, PRs, specs, or URLs…',
    icon: 'i-mdi-link-variant',
    inputKind: 'text',
    rows: 2,
    removable: true,
  },
  {
    key: 'notes',
    heading: 'Notes',
    label: 'Additional Notes',
    placeholder: 'Extra notes or open questions…',
    icon: 'i-mdi-note-text-outline',
    inputKind: 'text',
    rows: 2,
    removable: true,
  },
];
