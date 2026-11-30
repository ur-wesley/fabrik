import type {
  FilePreview,
  RepoBinaryContent,
  RepoFileContent,
} from '../../../../bindings/github.com/ur-wesley/fabrik/gui/models';

const MOCK_PNG_1X1_BASE64 =
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==';
const MOCK_MINIMAL_PDF_BASE64 = btoa('%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n');

const IMAGE_EXT_RE = /\.(?:png|jpe?g|gif|webp|ico|avif|bmp)$/iu;

export function buildMockFilePreview(path: string): FilePreview {
  const lower = path.toLowerCase();
  if (IMAGE_EXT_RE.test(lower)) {
    return {
      path,
      abs_path: path,
      exists: true,
      is_dir: false,
      size_bytes: 68,
      language: 'Image',
      mime_type: 'image/png',
      preview_kind: 'image',
      start_line: 0,
      end_line: 0,
      total_lines: 0,
      snippet: 'Image file',
      preview_base64: MOCK_PNG_1X1_BASE64,
      binary: true,
      truncated: false,
    };
  }
  if (lower.endsWith('.pdf')) {
    return {
      path,
      abs_path: path,
      exists: true,
      is_dir: false,
      size_bytes: 49,
      language: 'PDF',
      mime_type: 'application/pdf',
      preview_kind: 'pdf',
      start_line: 0,
      end_line: 0,
      total_lines: 0,
      snippet: 'PDF document',
      binary: true,
      truncated: false,
    };
  }
  return {
    path,
    abs_path: path,
    exists: false,
    is_dir: false,
    size_bytes: 0,
    language: 'TypeScript',
    mime_type: 'text/plain',
    preview_kind: 'code',
    start_line: 1,
    end_line: 1,
    total_lines: 1,
    snippet: 'mock preview',
    binary: false,
    truncated: false,
  };
}

export function buildMockRepoFileContent(rawRef: string): RepoFileContent {
  const [path, lineStr] = rawRef.split(':');
  const cleanPath = path ?? rawRef;
  const focusLine = Number.parseInt(lineStr ?? '0', 10) || 0;
  const lower = cleanPath.toLowerCase();

  if (IMAGE_EXT_RE.test(lower)) {
    return {
      path: cleanPath,
      abs_path: cleanPath,
      exists: true,
      is_dir: false,
      size_bytes: 68,
      language: 'Image',
      mime_type: 'image/png',
      preview_kind: 'image',
      focus_line: 0,
      focus_col: 0,
      line_count: 0,
      content: '',
      binary: true,
      truncated: false,
    };
  }
  if (lower.endsWith('.pdf')) {
    return {
      path: cleanPath,
      abs_path: cleanPath,
      exists: true,
      is_dir: false,
      size_bytes: 49,
      language: 'PDF',
      mime_type: 'application/pdf',
      preview_kind: 'pdf',
      focus_line: 0,
      focus_col: 0,
      line_count: 0,
      content: '',
      binary: true,
      truncated: false,
    };
  }
  if (lower.endsWith('.csv') || lower.endsWith('.tsv')) {
    const delim = lower.endsWith('.tsv') ? '\t' : ',';
    const content = [
      ['id', 'name', 'status', 'count'].join(delim),
      ['1', 'Alpha', 'active', '42'].join(delim),
      ['2', 'Beta', 'paused', '17'].join(delim),
    ].join('\n');
    return {
      path: cleanPath,
      abs_path: cleanPath,
      exists: true,
      is_dir: false,
      size_bytes: content.length,
      language: lower.endsWith('.tsv') ? 'TSV' : 'CSV',
      mime_type: lower.endsWith('.tsv') ? 'text/tab-separated-values' : 'text/csv',
      preview_kind: lower.endsWith('.tsv') ? 'tsv' : 'csv',
      focus_line: focusLine,
      focus_col: 0,
      line_count: 3,
      content,
      binary: false,
      truncated: false,
    };
  }
  if (lower.endsWith('.jsonl') || lower.endsWith('.ndjson')) {
    const content = [
      '{"id":"f-1","title":"First item","priority":1}',
      '{"id":"f-2","title":"Second item","priority":2}',
    ].join('\n');
    return {
      path: cleanPath,
      abs_path: cleanPath,
      exists: true,
      is_dir: false,
      size_bytes: content.length,
      language: 'JSONL',
      mime_type: 'application/x-ndjson',
      preview_kind: 'jsonl',
      focus_line: focusLine,
      focus_col: 0,
      line_count: 2,
      content,
      binary: false,
      truncated: false,
    };
  }
  if (lower.endsWith('.json') || lower.endsWith('.jsonc')) {
    const content = JSON.stringify(
      { name: 'fabrik', version: '2.1.0', features: ['board', 'memory', 'preview'] },
      null,
      2,
    );
    return {
      path: cleanPath,
      abs_path: cleanPath,
      exists: true,
      is_dir: false,
      size_bytes: content.length,
      language: 'JSON',
      mime_type: 'application/json',
      preview_kind: 'json',
      focus_line: focusLine,
      focus_col: 0,
      line_count: content.split('\n').length,
      content,
      binary: false,
      truncated: false,
    };
  }
  if (lower.endsWith('.svg')) {
    const content =
      '<svg xmlns="http://www.w3.org/2000/svg" width="64" height="64" viewBox="0 0 64 64"><circle cx="32" cy="32" r="24" fill="#3b82f6"/></svg>';
    return {
      path: cleanPath,
      abs_path: cleanPath,
      exists: true,
      is_dir: false,
      size_bytes: content.length,
      language: 'SVG',
      mime_type: 'image/svg+xml',
      preview_kind: 'svg',
      focus_line: focusLine,
      focus_col: 0,
      line_count: 1,
      content,
      binary: false,
      truncated: false,
    };
  }
  if (/\.(?:md|mdx|markdown)$/iu.test(cleanPath)) {
    const mdContent = [
      `# ${cleanPath.replace(/\.md$/iu, '')}`,
      '',
      'Agent workbench GUI & CLI — issue board, machine memory, code graph, workflows, and project orchestration.',
      '',
      '## Highlights',
      '- **Issues & Delivery**: SQLite-backed backlog with dependency tracking',
      '- **Code Graph**: Fast symbol indexing and impact lookup',
      '- **Canvas & Flows**: Thinking boards and multi-step orchestration',
      '',
      '```bash',
      'cd gui && task dev',
      '```',
    ].join('\n');
    return {
      path: cleanPath,
      abs_path: cleanPath,
      exists: true,
      is_dir: false,
      size_bytes: mdContent.length,
      language: 'Markdown',
      mime_type: 'text/markdown',
      preview_kind: 'markdown',
      focus_line: focusLine,
      focus_col: 0,
      line_count: mdContent.split('\n').length,
      content: mdContent,
      binary: false,
      truncated: false,
    };
  }
  return {
    path: cleanPath,
    abs_path: cleanPath,
    exists: true,
    is_dir: false,
    size_bytes: 32,
    language: 'TypeScript',
    mime_type: 'text/plain',
    preview_kind: 'code',
    focus_line: focusLine,
    focus_col: 0,
    line_count: 2,
    content: `// mock read-only view for ${cleanPath}\nexport const mock = true;\n`,
    binary: false,
    truncated: false,
  };
}

export function buildMockRepoBinaryContent(rawRef: string): RepoBinaryContent {
  const cleanPath = rawRef.split(':')[0] ?? rawRef;
  if (cleanPath.toLowerCase().endsWith('.pdf')) {
    return {
      path: cleanPath,
      abs_path: cleanPath,
      exists: true,
      is_dir: false,
      size_bytes: 49,
      mime_type: 'application/pdf',
      preview_kind: 'pdf',
      data_base64: MOCK_MINIMAL_PDF_BASE64,
      too_large: false,
    };
  }
  return {
    path: cleanPath,
    abs_path: cleanPath,
    exists: true,
    is_dir: false,
    size_bytes: 68,
    mime_type: 'image/png',
    preview_kind: 'image',
    data_base64: MOCK_PNG_1X1_BASE64,
    too_large: false,
  };
}
