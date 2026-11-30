import type { StreamWorkStep } from './stream-coalescer';
import { classifyWorkStep } from './work-summary';

export interface ToolStepPathRef {
  readonly path: string;
  readonly isDir: boolean;
}

const DIR_KEYS = new Set(['dir', 'directory', 'target_directory', 'folder']);
const FILE_KEYS = new Set(['filePath', 'file_path', 'path', 'target_file', 'TargetFile']);
const DIR_TOOL_RE = /^(?:list|ls|list_dir|find_by_name|tree)\b/iu;

function looksLikePathToken(raw: string): boolean {
  const s = raw.trim().replace(/^['"`]|['"`]$/gu, '');
  if (s === '' || s.startsWith('-') || /^(?:https?|fabrik|mailto|data):/iu.test(s)) {
    return false;
  }
  if (/[\r\n\t*?[\]{}]/u.test(s)) {
    return false;
  }
  if (
    /^[A-Za-z]:[\\/]/u.test(s) ||
    s.startsWith('\\\\') ||
    s.startsWith('./') ||
    s.startsWith('../')
  ) {
    return true;
  }
  if (s.includes('/') || s.includes('\\')) {
    return !/\s/u.test(s);
  }
  return !/\s/u.test(s) && /\.[A-Za-z0-9]{1,10}(?::\d+(?::\d+)?)?$/u.test(s);
}

function tryJsonPath(body: string): ToolStepPathRef | null {
  const trimmed = body.trim();
  if (!trimmed.startsWith('{') || !trimmed.endsWith('}')) {
    return null;
  }
  try {
    const parsed: unknown = JSON.parse(trimmed);
    if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) {
      return null;
    }
    const entries = new Map<string, unknown>(Object.entries(parsed));
    for (const key of DIR_KEYS) {
      const val = entries.get(key);
      if (typeof val === 'string' && looksLikePathToken(val)) {
        return { path: val.trim(), isDir: true };
      }
    }
    for (const key of FILE_KEYS) {
      const val = entries.get(key);
      if (typeof val === 'string' && looksLikePathToken(val)) {
        const clean = val.trim();
        return { path: clean, isDir: clean.endsWith('/') || clean.endsWith('\\') };
      }
    }
  } catch {
    return null;
  }
  return null;
}

/**
 * Extracts a draggable repo or disk file/directory reference from a tool stream step,
 * returning null for commands, web fetches, and queries without a clear path.
 */
export function extractToolStepPath(step: StreamWorkStep): ToolStepPathRef | null {
  if (step.stepKind !== 'tool') {
    return null;
  }
  const action = classifyWorkStep(step);
  if (action === 'command' || action === 'search') {
    return null;
  }

  const fromBody = tryJsonPath(step.body);
  if (fromBody !== null) {
    return fromBody;
  }

  const toolLabel = `${step.tool ?? ''} ${step.label}`.trim();
  const isDirTool = DIR_TOOL_RE.test(toolLabel);
  const candidate = step.inputSummary.trim().replace(/^['"`]|['"`]$/gu, '');
  if (candidate !== '' && looksLikePathToken(candidate)) {
    return {
      path: candidate,
      isDir: isDirTool || candidate.endsWith('/') || candidate.endsWith('\\'),
    };
  }
  return null;
}
