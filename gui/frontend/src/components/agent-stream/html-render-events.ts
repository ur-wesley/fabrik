/**
 * Inline pages published by the `chat_render_html` tool. The backend emits one `html_render`
 * event per stored render, live and in the persisted activity feed, so the GUI never parses
 * tool output to find a page: a reference comes from an event and from nothing else.
 */
export interface HtmlRenderRef {
  readonly id: string;
  readonly title: string;
  readonly height: number;
}

/** Mirrors the backend clamp so a stored page never lands in a frame that cannot show it. */
export const HTML_RENDER_MIN_HEIGHT_PX = 80;
export const HTML_RENDER_MAX_HEIGHT_PX = 2000;

const ID_PATTERN = /^hr_[0-9a-f]{12}$/u;
const MAX_TITLE_LENGTH = 200;
/** A step body that starts like markup is a document, not a title; it is never shown. */
const MARKUP_PREFIX_PATTERN = /^</u;

/** The `html_render` payload of a patch event, before validation. */
export interface RawHtmlRenderRef {
  readonly id?: unknown;
  readonly title?: unknown;
  readonly height?: unknown;
}

/** A patch event that can carry one published page. */
export interface HtmlRenderEventLike {
  readonly kind: string;
  readonly html_render?: RawHtmlRenderRef | null;
}

/** A turn part that can carry one published page. */
export interface HtmlRenderPartLike {
  readonly kind: string;
  readonly htmlRender?: HtmlRenderRef;
}

/** A tool step that can carry the page its tool published. */
export interface HtmlRenderStepProbe {
  readonly htmlRender?: HtmlRenderRef;
  readonly label?: string;
  readonly inputSummary?: string;
  readonly body?: string;
  readonly outputBody?: string;
}

function trimmed(value: string | undefined): string {
  return value === undefined ? '' : value.trim();
}

/** A validated reference, or null when any part of it is missing or out of range. */
export function htmlRenderRefFrom(raw: RawHtmlRenderRef | null | undefined): HtmlRenderRef | null {
  if (raw === null || raw === undefined) {
    return null;
  }
  const id = typeof raw.id === 'string' ? raw.id.trim() : '';
  const title = typeof raw.title === 'string' ? raw.title.trim() : '';
  if (!ID_PATTERN.test(id) || title === '' || title.length > MAX_TITLE_LENGTH) {
    return null;
  }
  const height = raw.height;
  if (typeof height !== 'number' || !Number.isFinite(height)) {
    return null;
  }
  if (height < HTML_RENDER_MIN_HEIGHT_PX || height > HTML_RENDER_MAX_HEIGHT_PX) {
    return null;
  }
  return { id, title, height: Math.round(height) };
}

/** Every page the given events published, in arrival order and without repeats. */
export function htmlRenderRefsFromEvents(
  events: readonly HtmlRenderEventLike[],
): readonly HtmlRenderRef[] {
  const refs: HtmlRenderRef[] = [];
  const seen = new Set<string>();
  for (const event of events) {
    if (event.kind !== 'html_render') {
      continue;
    }
    const ref = htmlRenderRefFrom(event.html_render);
    if (ref !== null && !seen.has(ref.id)) {
      seen.add(ref.id);
      refs.push(ref);
    }
  }
  return refs;
}

/**
 * Every page a turn published, in production order and without repeats. Refs come only from
 * `html_render` parts: a tool step's body is provider-formatted free text and is never read.
 */
export function htmlRenderRefsFromParts(
  parts: readonly HtmlRenderPartLike[],
): readonly HtmlRenderRef[] {
  const refs: HtmlRenderRef[] = [];
  const seen = new Set<string>();
  for (const part of parts) {
    if (part.kind !== 'html_render') {
      continue;
    }
    const ref = htmlRenderRefFrom(part.htmlRender);
    if (ref !== null && !seen.has(ref.id)) {
      seen.add(ref.id);
      refs.push(ref);
    }
  }
  return refs;
}

/**
 * True for the tool that publishes a page. Providers prefix it differently:
 * `chat_render_html`, `fabrik_chat_render_html` and `mcp__fabrik__chat_render_html`.
 * Mirrors Go `isRenderHTMLTool` (cli/canvasapi).
 */
export function isHtmlRenderTool(name: string | undefined): boolean {
  return trimmed(name).toLowerCase().endsWith('chat_render_html');
}

/**
 * The name a render step shows in its one-line note: the title of the page the step published,
 * else the title summary the provider put in the step, else the step label. A raw document is
 * never a candidate.
 */
export function htmlRenderTitleForStep(step: HtmlRenderStepProbe): string {
  const fromEvent = trimmed(step.htmlRender?.title);
  if (fromEvent !== '') {
    return fromEvent;
  }
  for (const candidate of [step.inputSummary, step.body, step.outputBody]) {
    const text = trimmed(candidate);
    if (text !== '' && !MARKUP_PREFIX_PATTERN.test(text)) {
      return text;
    }
  }
  const label = trimmed(step.label);
  return label !== '' ? label : 'HTML render';
}

/**
 * The body a render step may keep: its title summary, or nothing when it carries a document.
 * Labels, previews and live status all read that body, so a stored HTML input never leaks in.
 */
export function htmlRenderSafeBody(body: string | undefined): string {
  const text = trimmed(body);
  return MARKUP_PREFIX_PATTERN.test(text) ? '' : text;
}
