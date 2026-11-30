// Promote wizard shapes (spec canvas-global-sidecar.md v3 FINAL section 7:
// FULL Epic -> Features -> Tasks only, NO single-thought fast path).
export interface CanvasPromoteTaskDraft {
  readonly title: string;
  readonly body: string;
  readonly thoughtId: string;
}

export interface CanvasPromoteFeatureDraft {
  readonly title: string;
  readonly body: string;
  readonly thoughtId: string;
  readonly tasks: readonly CanvasPromoteTaskDraft[];
}

export interface CanvasPromoteSpecInput {
  readonly epicTitle: string;
  readonly epicBody: string;
  readonly epicThoughtId: string;
  readonly disagreeAndCommit: string;
  readonly features: readonly CanvasPromoteFeatureDraft[];
}

export function emptyPromoteTaskDraft(): CanvasPromoteTaskDraft {
  return { title: '', body: '', thoughtId: '' };
}

export function emptyPromoteFeatureDraft(): CanvasPromoteFeatureDraft {
  return { title: '', body: '', thoughtId: '', tasks: [emptyPromoteTaskDraft()] };
}

export function promoteSpecToJSON(input: CanvasPromoteSpecInput): string {
  return JSON.stringify({
    epic_title: input.epicTitle,
    epic_body: input.epicBody,
    epic_thought_id: input.epicThoughtId,
    disagree_and_commit: input.disagreeAndCommit,
    features: input.features.map((f) => ({
      title: f.title,
      body: f.body,
      thought_id: f.thoughtId,
      tasks: f.tasks.map((t) => ({
        title: t.title,
        body: t.body,
        thought_id: t.thoughtId,
      })),
    })),
  });
}

/**
 * CLI command the handoff packet copies (mirrors `fabrik canvas promote run`
 * flags in cli/cmd/fabrik/canvas.go): --board --winner --epic [+ --epic-body
 * --epic-thought --features JSON --disagree]. The --features JSON blob is
 * identical to promoteSpecToJSON so the CLI replays the wizard verbatim.
 */
export function promoteRunCommand(
  boardId: string,
  winnerBranchId: string,
  input: CanvasPromoteSpecInput,
): string {
  const parts: string[] = [
    'fabrik',
    'canvas',
    'promote',
    'run',
    '--board',
    boardId,
    '--winner',
    winnerBranchId,
    '--epic',
    JSON.stringify(input.epicTitle),
  ];
  if (input.epicBody.trim() !== '') {
    parts.push('--epic-body', JSON.stringify(input.epicBody));
  }
  if (input.epicThoughtId.trim() !== '') {
    parts.push('--epic-thought', input.epicThoughtId);
  }
  parts.push('--features', JSON.stringify(promoteSpecToJSON(input)));
  if (input.disagreeAndCommit.trim() !== '') {
    parts.push('--disagree', JSON.stringify(input.disagreeAndCommit));
  }
  return parts.join(' ');
}
