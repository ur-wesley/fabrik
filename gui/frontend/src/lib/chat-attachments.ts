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
/**
 * Raw bytes across every attached file. Base64 inflates by ~4/3, so 20 MiB raw stays under the
 * 32 MiB frame limit of a remote WebSocket.
 */
export const MAX_TOTAL_ATTACHMENT_BYTES = 20 * 1024 * 1024;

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

function rawBytes(size: number): number {
  return Number.isFinite(size) && size > 0 ? size : 0;
}

/** Raw payload of every attached file, before base64 expansion. */
export function totalAttachmentBytes(items: readonly ChatAttachment[]): number {
  let total = 0;
  for (const item of items) {
    total += rawBytes(item.size);
  }
  return total;
}

/**
 * Throws when adding one more file (raw size) would push the attachments past
 * MAX_TOTAL_ATTACHMENT_BYTES, using the same message shape as readFileAsAttachment.
 */
export function assertAttachmentBudget(
  existing: readonly ChatAttachment[],
  addition: { readonly name: string; readonly size: number },
): void {
  const next = totalAttachmentBytes(existing) + rawBytes(addition.size);
  if (next > MAX_TOTAL_ATTACHMENT_BYTES) {
    throw new Error(`${addition.name} exceeds the 20 MB total attachment limit`);
  }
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
