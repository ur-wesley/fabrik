import { isPlainRecord, isUnknownArray, recordNumber, recordString } from './record-utils';

export type ChatAttachmentKind = 'image' | 'file' | 'pasted';

export interface ChatAttachment {
  readonly id: string;
  readonly name: string;
  readonly mime_type: string;
  readonly size: number;
  readonly kind: ChatAttachmentKind;
  readonly path?: string;
  readonly data_base64?: string;
  readonly text_content?: string;
}

export const LARGE_PASTE_CHARS = 4000;
export const LARGE_PASTE_LINES = 80;
export const MAX_ATTACHMENT_BYTES = 10 * 1024 * 1024;

export function isLargePaste(text: string): boolean {
  if (text.length > LARGE_PASTE_CHARS) {
    return true;
  }
  let lines = 1;
  for (let i = 0; i < text.length; i += 1) {
    if (text[i] === '\n') {
      lines += 1;
      if (lines > LARGE_PASTE_LINES) {
        return true;
      }
    }
  }
  return false;
}

export function buildPastedAttachment(text: string, index: number): ChatAttachment {
  const bytes = new TextEncoder().encode(text).byteLength;
  return {
    id: `paste-${Date.now()}-${index}`,
    name: index <= 1 ? 'pasted-text.txt' : `pasted-text-${index}.txt`,
    mime_type: 'text/plain',
    size: bytes,
    kind: 'pasted',
    text_content: text,
  };
}

export function formatAttachmentBytes(bytes: number): string {
  if (bytes < 1024) {
    return `${bytes} B`;
  }
  if (bytes < 1024 * 1024) {
    return `${(bytes / 1024).toFixed(1)} KB`;
  }
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

export function attachmentPreviewUrl(att: ChatAttachment): string | null {
  if (att.kind !== 'image' || !att.data_base64) {
    return null;
  }
  const mime = att.mime_type.trim() !== '' ? att.mime_type : 'image/png';
  return `data:${mime};base64,${att.data_base64}`;
}

export function parseAttachmentsJSON(raw: string | null | undefined): readonly ChatAttachment[] {
  if (raw === null || raw === undefined || raw.trim() === '') {
    return [];
  }
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!isUnknownArray(parsed)) {
      return [];
    }
    const out: ChatAttachment[] = [];
    for (const item of parsed) {
      if (isPlainRecord(item)) {
        const name = recordString(item, 'name');
        if (name !== '') {
          const kindVal = item['kind'];
          const pathVal = item['path'];
          const b64Val = item['data_base64'];
          const textVal = item['text_content'];
          out.push({
            id: recordString(item, 'id', `att-${out.length}`),
            name,
            mime_type: recordString(item, 'mime_type', 'application/octet-stream'),
            size: recordNumber(item, 'size', 0),
            kind: kindVal === 'image' || kindVal === 'pasted' ? kindVal : 'file',
            path: typeof pathVal === 'string' ? pathVal : undefined,
            data_base64: typeof b64Val === 'string' ? b64Val : undefined,
            text_content: typeof textVal === 'string' ? textVal : undefined,
          });
        }
      }
    }
    return out;
  } catch {
    return [];
  }
}

function arrayBufferToBase64(buffer: ArrayBuffer): string {
  const bytes = new Uint8Array(buffer);
  const chunk = 0x8000;
  let binary = '';
  for (let i = 0; i < bytes.length; i += chunk) {
    const slice = bytes.subarray(i, i + chunk);
    binary += String.fromCharCode(...slice);
  }
  return btoa(binary);
}

function isLikelyTextFile(file: File): boolean {
  if (file.type.startsWith('text/')) {
    return true;
  }
  if (file.type === 'application/json' || file.type === 'application/xml') {
    return true;
  }
  return /\.(txt|md|markdown|json|ya?ml|toml|ts|tsx|js|jsx|go|py|rs|css|html|sql|sh|csv|log)$/iu.test(
    file.name,
  );
}

export async function readFileAsAttachment(file: File): Promise<ChatAttachment> {
  if (file.size > MAX_ATTACHMENT_BYTES) {
    throw new Error(`${file.name} exceeds 10 MB limit`);
  }
  const mime = file.type || 'application/octet-stream';
  if (mime.startsWith('image/')) {
    const buf = await file.arrayBuffer();
    return {
      id: `file-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
      name: file.name || 'image.png',
      mime_type: mime,
      size: file.size,
      kind: 'image',
      data_base64: arrayBufferToBase64(buf),
    };
  }
  if (isLikelyTextFile(file)) {
    const text = await file.text();
    return {
      id: `file-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
      name: file.name || 'file.txt',
      mime_type: mime === 'application/octet-stream' ? 'text/plain' : mime,
      size: file.size,
      kind: 'file',
      text_content: text,
    };
  }
  const buf = await file.arrayBuffer();
  return {
    id: `file-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
    name: file.name || 'attachment.bin',
    mime_type: mime,
    size: file.size,
    kind: 'file',
    data_base64: arrayBufferToBase64(buf),
  };
}
