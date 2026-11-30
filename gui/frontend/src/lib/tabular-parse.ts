export type TabularDelimiter = ',' | ';' | '\t' | '|';

export interface ParsedTabularData {
  readonly headers: readonly string[];
  readonly rows: readonly (readonly string[])[];
  readonly detectedDelimiter: TabularDelimiter;
  readonly columnCount: number;
  readonly droppedTrailingPartial: boolean;
}

export interface ParseTabularOptions {
  readonly path?: string;
  readonly delimiter?: TabularDelimiter | 'auto';
  readonly hasHeader?: boolean;
  readonly truncated?: boolean;
}

const CANDIDATE_DELIMITERS: readonly TabularDelimiter[] = [',', ';', '\t', '|'];

function stripUtf8Bom(text: string): string {
  return text.startsWith('\uFEFF') ? text.slice(1) : text;
}

function splitSampleLines(text: string, maxLines = 20): string[] {
  const lines: string[] = [];
  let start = 0;
  let inQuotes = false;
  for (let i = 0; i < text.length; i += 1) {
    const ch = text[i];
    if (ch === '"') {
      if (inQuotes && text[i + 1] === '"') {
        i += 1;
      } else {
        inQuotes = !inQuotes;
      }
    } else if (!inQuotes && (ch === '\n' || ch === '\r')) {
      const line = text.slice(start, i);
      if (line.trim() !== '') {
        lines.push(line);
        if (lines.length >= maxLines) {
          break;
        }
      }
      if (ch === '\r' && text[i + 1] === '\n') {
        i += 1;
      }
      start = i + 1;
    }
  }
  if (lines.length < maxLines && start < text.length) {
    const tail = text.slice(start);
    if (tail.trim() !== '') {
      lines.push(tail);
    }
  }
  return lines;
}

function countDelimiterOutsideQuotes(line: string, delimiter: TabularDelimiter): number {
  let count = 0;
  let inQuotes = false;
  for (let i = 0; i < line.length; i += 1) {
    const ch = line[i];
    if (ch === '"') {
      if (inQuotes && line[i + 1] === '"') {
        i += 1;
      } else {
        inQuotes = !inQuotes;
      }
    } else if (!inQuotes && ch === delimiter) {
      count += 1;
    }
  }
  return count;
}

export function detectTabularDelimiter(text: string, path?: string): TabularDelimiter {
  if (path !== undefined && /\.tsv$/iu.test(path.trim())) {
    return '\t';
  }
  const sample = splitSampleLines(stripUtf8Bom(text), 20);
  if (sample.length === 0) {
    return ',';
  }

  let bestDelimiter: TabularDelimiter = ',';
  let bestScore = -1;

  for (const delim of CANDIDATE_DELIMITERS) {
    const counts = sample.map((line) => countDelimiterOutsideQuotes(line, delim));
    const maxCount = Math.max(...counts);
    if (maxCount === 0) {
      continue;
    }
    const nonZeroLines = counts.filter((c) => c > 0).length;
    const first = counts[0] ?? 0;
    const consistent = counts.filter((c) => c === first && c > 0).length;
    const score = consistent * 10 + nonZeroLines * 3 + Math.min(maxCount, 12);
    if (score > bestScore) {
      bestScore = score;
      bestDelimiter = delim;
    }
  }

  return bestDelimiter;
}

function parseDelimitedMatrix(text: string, delimiter: TabularDelimiter): string[][] {
  const rows: string[][] = [];
  let row: string[] = [];
  let field = '';
  let inQuotes = false;
  let atFieldStart = true;

  for (let i = 0; i < text.length; i += 1) {
    const ch = text[i] ?? '';
    if (inQuotes) {
      if (ch === '"') {
        if (text[i + 1] === '"') {
          field += '"';
          i += 1;
        } else {
          inQuotes = false;
        }
      } else {
        field += ch;
      }
      continue;
    }

    if (atFieldStart && ch === '"') {
      inQuotes = true;
      atFieldStart = false;
      continue;
    }

    if (ch === delimiter) {
      row.push(field);
      field = '';
      atFieldStart = true;
      continue;
    }

    if (ch === '\r' || ch === '\n') {
      row.push(field);
      rows.push(row);
      row = [];
      field = '';
      atFieldStart = true;
      if (ch === '\r' && text[i + 1] === '\n') {
        i += 1;
      }
      continue;
    }

    field += ch;
    atFieldStart = false;
  }

  if (field !== '' || row.length > 0) {
    row.push(field);
    rows.push(row);
  }

  return rows.filter((r) => !(r.length === 1 && (r[0] ?? '') === ''));
}

export function parseTabularData(
  rawText: string,
  options: ParseTabularOptions = {},
): ParsedTabularData {
  const text = stripUtf8Bom(rawText);
  const detectedDelimiter =
    options.delimiter !== undefined && options.delimiter !== 'auto'
      ? options.delimiter
      : detectTabularDelimiter(text, options.path);

  if (text.trim() === '') {
    return {
      headers: [],
      rows: [],
      detectedDelimiter,
      columnCount: 0,
      droppedTrailingPartial: false,
    };
  }

  const matrix = parseDelimitedMatrix(text, detectedDelimiter);
  let droppedTrailingPartial = false;
  if (
    options.truncated === true &&
    matrix.length > 1 &&
    !text.endsWith('\n') &&
    !text.endsWith('\r')
  ) {
    matrix.pop();
    droppedTrailingPartial = true;
  }

  if (matrix.length === 0) {
    return {
      headers: [],
      rows: [],
      detectedDelimiter,
      columnCount: 0,
      droppedTrailingPartial,
    };
  }

  const columnCount = matrix.reduce((max, r) => Math.max(max, r.length), 0);
  const hasHeader = options.hasHeader ?? true;

  const normalizeRow = (cells: readonly string[]): string[] =>
    Array.from({ length: columnCount }, (_, idx) => cells[idx] ?? '');

  if (hasHeader) {
    const rawHeader = matrix[0] ?? [];
    const headers = Array.from({ length: columnCount }, (_, idx) => {
      const label = (rawHeader[idx] ?? '').trim();
      return label !== '' ? label : `Col ${idx + 1}`;
    });
    const rows = matrix.slice(1).map(normalizeRow);
    return {
      headers,
      rows,
      detectedDelimiter,
      columnCount,
      droppedTrailingPartial,
    };
  }

  const headers = Array.from({ length: columnCount }, (_, idx) => `Col ${idx + 1}`);
  const rows = matrix.map(normalizeRow);
  return {
    headers,
    rows,
    detectedDelimiter,
    columnCount,
    droppedTrailingPartial,
  };
}
