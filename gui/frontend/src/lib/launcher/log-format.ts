export type AnsiLogTone =
  | 'default'
  | 'muted'
  | 'danger'
  | 'success'
  | 'warning'
  | 'accent'
  | 'purple'
  | 'info';

export interface AnsiLogSegment {
  readonly text: string;
  readonly tone: AnsiLogTone;
  readonly bold: boolean;
  readonly dim: boolean;
}

interface AnsiStyleState {
  tone: AnsiLogTone;
  bold: boolean;
  dim: boolean;
}

const ESC = 0x1b;
const BEL = 0x07;
const CSI_8BIT = 0x9b;
const OSC_8BIT = 0x9d;
const ST_8BIT = 0x9c;

function skipCsiBody(s: string, start: number): { end: number; finalByte: number } {
  for (let i = start; i < s.length; i += 1) {
    const code = s.charCodeAt(i);
    if (code >= 0x40 && code <= 0x7e) {
      return { end: i + 1, finalByte: code };
    }
  }
  return { end: s.length, finalByte: 0 };
}

function skipStTerminated(s: string, start: number, allowBel: boolean): number {
  for (let i = start; i < s.length; i += 1) {
    const code = s.charCodeAt(i);
    if (allowBel && code === BEL) {
      return i + 1;
    }
    if (code === ST_8BIT) {
      return i + 1;
    }
    if (code === ESC && i + 1 < s.length && s.charAt(i + 1) === '\\') {
      return i + 2;
    }
  }
  return s.length;
}

function applySgrCodes(codesRaw: string, state: AnsiStyleState): AnsiStyleState {
  if (codesRaw.trim() === '') {
    return { tone: 'default', bold: false, dim: false };
  }
  const codes = codesRaw.split(';').map((part) => Number.parseInt(part, 10));
  const next: AnsiStyleState = { ...state };
  for (let i = 0; i < codes.length; i += 1) {
    const code = codes[i];
    if (Number.isNaN(code)) {
      continue;
    }
    if (code === 0) {
      next.tone = 'default';
      next.bold = false;
      next.dim = false;
    } else if (code === 1) {
      next.bold = true;
    } else if (code === 2) {
      next.dim = true;
    } else if (code === 22) {
      next.bold = false;
      next.dim = false;
    } else if (code === 39) {
      next.tone = 'default';
    } else if (code === 30 || code === 90) {
      next.tone = 'muted';
    } else if (code === 31 || code === 91) {
      next.tone = 'danger';
    } else if (code === 32 || code === 92) {
      next.tone = 'success';
    } else if (code === 33 || code === 93) {
      next.tone = 'warning';
    } else if (code === 34 || code === 94) {
      next.tone = 'accent';
    } else if (code === 35 || code === 95) {
      next.tone = 'purple';
    } else if (code === 36 || code === 96) {
      next.tone = 'info';
    } else if (code === 37 || code === 97) {
      next.tone = 'default';
    } else if (code === 38 || code === 48) {
      const mode = codes[i + 1];
      if (mode === 5) {
        i += 2;
      } else if (mode === 2) {
        i += 4;
      }
    }
  }
  return next;
}

/**
 * Parses ANSI SGR color/weight codes into theme-token segments while removing control noise.
 */
export function parseAnsiSpans(raw: string): readonly AnsiLogSegment[] {
  if (raw === '') {
    return [];
  }
  const segments: AnsiLogSegment[] = [];
  let state: AnsiStyleState = { tone: 'default', bold: false, dim: false };
  let buf: string[] = [];

  const flushText = (): void => {
    if (buf.length === 0) {
      return;
    }
    segments.push({
      text: buf.join(''),
      tone: state.tone,
      bold: state.bold,
      dim: state.dim,
    });
    buf = [];
  };

  for (let i = 0; i < raw.length;) {
    const code = raw.charCodeAt(i);

    if (code === ESC) {
      if (i + 1 >= raw.length) {
        break;
      }
      const next = raw.charAt(i + 1);
      if (next === '[') {
        const { end, finalByte } = skipCsiBody(raw, i + 2);
        if (finalByte === 0x6d) {
          // 'm' -> SGR sequence
          flushText();
          state = applySgrCodes(raw.slice(i + 2, end - 1), state);
        }
        i = end;
        continue;
      }
      if (next === ']') {
        i = skipStTerminated(raw, i + 2, true);
        continue;
      }
      if (next === 'P' || next === '^' || next === '_' || next === 'X') {
        i = skipStTerminated(raw, i + 2, false);
        continue;
      }
      if ('()*+-./'.includes(next)) {
        i = Math.min(raw.length, i + 3);
        continue;
      }
      i += 2;
      continue;
    }

    if (code === CSI_8BIT) {
      const { end, finalByte } = skipCsiBody(raw, i + 1);
      if (finalByte === 0x6d) {
        flushText();
        state = applySgrCodes(raw.slice(i + 1, end - 1), state);
      }
      i = end;
      continue;
    }

    if (code === OSC_8BIT) {
      i = skipStTerminated(raw, i + 1, true);
      continue;
    }

    if (code === 0x08) {
      buf.pop();
      i += 1;
      continue;
    }

    if (code === 0x09) {
      buf.push('  ');
      i += 1;
      continue;
    }

    if (code < 0x20 || (code >= 0x7f && code <= 0x9f)) {
      i += 1;
      continue;
    }

    const cp = raw.codePointAt(i);
    if (cp === undefined) {
      break;
    }
    const ch = String.fromCodePoint(cp);
    buf.push(ch);
    i += ch.length;
  }

  flushText();
  return segments;
}

/**
 * Strips all ANSI/VT escape sequences and control characters for plain search/copy text.
 */
export function stripAnsiAndControl(raw: string): string {
  if (raw === '') {
    return '';
  }
  return parseAnsiSpans(raw)
    .map((seg) => seg.text)
    .join('')
    .trimEnd();
}

const TONE_CLASSES: Readonly<Record<AnsiLogTone, string>> = {
  default: '',
  muted: 'text-muted',
  danger: 'text-danger',
  success: 'text-success',
  warning: 'text-warning',
  accent: 'text-accent-text',
  purple: 'text-purple',
  info: 'text-info',
};

export function ansiSegmentClass(seg: AnsiLogSegment, isErrorLine = false): string {
  const parts: string[] = [];
  if (seg.tone !== 'default') {
    parts.push(TONE_CLASSES[seg.tone]);
  } else if (isErrorLine) {
    parts.push('text-danger');
  }
  if (seg.bold) {
    parts.push('font-semibold');
  }
  if (seg.dim) {
    parts.push('opacity-75');
  }
  return parts.join(' ');
}
