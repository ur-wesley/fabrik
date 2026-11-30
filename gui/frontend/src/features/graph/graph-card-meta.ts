import type { CanvasThought } from '../../types/canvas';

const KIND_ICONS: Readonly<Record<string, string>> = {
  root: 'i-mdi-source-commit-start',
  thread: 'i-mdi-message-text-outline',
  discuss: 'i-mdi-call-split',
  task: 'i-mdi-clipboard-check-outline',
  build: 'i-mdi-hammer-wrench',
  spec: 'i-mdi-file-document-edit-outline',
  verify: 'i-mdi-check-decagram-outline',
  context: 'i-mdi-folder-pound-outline',
  constraint: 'i-mdi-shield-lock-outline',
  note: 'i-mdi-note-text-outline',
  idea: 'i-mdi-lightbulb-outline',
  decision: 'i-mdi-scale-balance',
  feature: 'i-mdi-star-four-points',
  'todo-draft': 'i-mdi-clipboard-text-outline',
};

export function kindIcon(kind: string): string {
  return KIND_ICONS[kind] ?? 'i-mdi-note-text-outline';
}

export function providerOf(thought: CanvasThought): string | null {
  const raw = thought.meta_json.trim();
  if (raw === '' || raw === '{}' || raw === 'null') {
    return null;
  }
  try {
    const parsed: unknown = JSON.parse(raw);
    if (typeof parsed !== 'object' || parsed === null) {
      return null;
    }
    for (const key of ['provider', 'acp_provider', 'agent_provider']) {
      const value: unknown = Reflect.get(parsed, key);
      if (typeof value === 'string' && value.trim() !== '') {
        return value.trim().toLowerCase();
      }
    }
    return null;
  } catch {
    return null;
  }
}

export function thoughtTitle(thought: CanvasThought): string {
  return thought.title !== '' ? thought.title : thought.id;
}

export function hasIssue(thought: CanvasThought): boolean {
  const id = thought.issue_id ?? null;
  return id !== null && id !== '';
}
