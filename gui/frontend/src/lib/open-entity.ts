import { api } from './api';
import { isT3ChatActive } from './t3-chat/settings';
import { openT3Thread } from './t3-chat/store';
import type { AppEntityRef } from './entity-links';
import { entityKindLabel, screenForEntityKind } from './entity-links';
import type { CanvasDeepLink, CanvasNavPatch } from '../types/canvas';
import type { NavEntityTarget } from './nav-history';
import { emptyNavTarget } from './nav-history';
import type { Screen } from '../types/workspace';

export interface EntityNavigationPlan {
  readonly screen: Screen;
  readonly canvasPatch: CanvasNavPatch;
  readonly target: NavEntityTarget;
  readonly label: string;
}

export function planEntityNavigation(
  ref: AppEntityRef,
  canvas: CanvasDeepLink,
): EntityNavigationPlan {
  const screen = screenForEntityKind(ref.kind);
  const baseTarget = emptyNavTarget();
  let canvasPatch: CanvasNavPatch = {};
  let target: NavEntityTarget = { ...baseTarget };

  switch (ref.kind) {
    case 'issue':
      target = { ...baseTarget, issueId: ref.id };
      break;
    case 'observation':
      target = { ...baseTarget, observationId: ref.id };
      break;
    case 'thought':
      target = { ...baseTarget, thoughtId: ref.id };
      canvasPatch = {
        sub: 'viewport',
        boardId: canvas.boardId,
        thoughtId: ref.id,
      };
      break;
    case 'branch':
      target = { ...baseTarget, branchId: ref.id };
      canvasPatch = { sub: 'viewport', boardId: canvas.boardId, branchId: ref.id };
      break;
    case 'chat':
      target = { ...baseTarget, sessionId: ref.id };
      canvasPatch = { sub: 'chat', boardId: canvas.boardId, sessionId: ref.id };
      break;
    case 'queue':
      target = { ...baseTarget, jobId: ref.id };
      break;
    case 'outcome':
      target = { ...baseTarget, outcomeId: ref.id };
      break;
    case 'symbol':
      target = { ...baseTarget, symbolId: ref.id };
      break;
    case 'board':
      canvasPatch = { sub: 'viewport', boardId: ref.id };
      break;
    case 'project':
      canvasPatch = { sub: 'projects', projectId: ref.id };
      break;
    case 'drop':
      canvasPatch = { sub: 'viewport', boardId: canvas.boardId };
      break;
    default:
      break;
  }

  return {
    screen,
    canvasPatch,
    target,
    label: `${entityKindLabel(ref.kind)} ${ref.id}`,
  };
}

export async function resolveThoughtBoard(thoughtId: string): Promise<string | null> {
  const res = await api.canvasGetThought(thoughtId);
  if (!res.isOk()) {
    return null;
  }
  return res.value.board_id ?? null;
}

/** A fabrik:// chat link: open the thread in the T3 frame when that surface is active. */
export function openChatEntityInT3(entityId: string): boolean {
  if (!isT3ChatActive()) {
    return false;
  }
  return openT3Thread(entityId);
}
