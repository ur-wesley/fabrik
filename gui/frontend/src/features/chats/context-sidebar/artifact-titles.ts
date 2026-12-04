import { normalizeArtifactPath } from '../../../lib/artifact-kinds';
import type { CanvasArtifactEvent } from '../../../types/canvas';

function humanizeArtifactName(base: string): string {
  const clean = base.trim();
  const withoutExt = clean.includes('.') ? clean.slice(0, clean.lastIndexOf('.')) : clean;
  const spaced = withoutExt.replace(/[_.-]+/gu, ' ').trim();
  const words = spaced.split(/\s+/u).filter((w) => w !== '');
  if (words.length === 0) {
    return clean;
  }
  return words.map((w) => w.slice(0, 1).toUpperCase() + w.slice(1)).join(' ');
}

export function titleFromPath(path: string): string {
  const norm = normalizeArtifactPath(path);
  const idx = norm.lastIndexOf('/');
  const base = idx >= 0 ? norm.slice(idx + 1) : norm;
  const clean = base.trim();
  if (clean === '') {
    return path.trim();
  }
  return humanizeArtifactName(clean);
}

export function liveTitleFor(meta: CanvasArtifactEvent): string {
  const explicit = (meta.title ?? '').trim();
  if (explicit !== '') {
    return explicit;
  }
  return titleFromPath(meta.path);
}

export function liveSubtitleFor(meta: CanvasArtifactEvent): string {
  const summary = (meta.summary ?? '').trim();
  if (summary !== '') {
    return summary;
  }
  return meta.path.trim();
}

export function diagramTitleFor(code: string): string {
  const lines = code.split(/\r?\n/u);
  for (const raw of lines) {
    const line = raw.trim();
    if (line === '' || line.startsWith('%%')) {
      continue;
    }
    const compact = line.toLowerCase().replace(/[\s_-]+/gu, '');
    if (compact.startsWith('sequencediagram')) {
      return 'Sequence diagram';
    }
    if (compact.startsWith('erdiagram')) {
      return 'ER diagram';
    }
    if (compact.startsWith('statediagram')) {
      return 'State diagram';
    }
    if (compact.startsWith('classdiagram')) {
      return 'Class diagram';
    }
    if (compact.startsWith('flowchart') || compact.startsWith('graph')) {
      return 'Flowchart';
    }
    if (compact.startsWith('gantt')) {
      return 'Gantt chart';
    }
    if (compact.startsWith('pie')) {
      return 'Pie chart';
    }
    if (compact.startsWith('journey')) {
      return 'User journey';
    }
    if (compact.startsWith('gitgraph')) {
      return 'Git graph';
    }
    if (compact.startsWith('mindmap')) {
      return 'Mind map';
    }
    return 'Mermaid diagram';
  }
  return 'Mermaid diagram';
}

function stripHtmlTags(raw: string): string {
  return raw
    .replace(/<[^>]*>/gu, ' ')
    .replace(/\s+/gu, ' ')
    .trim();
}

export function widgetTitleFor(html: string): string {
  const titleMatch = html.match(/<title[^>]*>([^<]*)<\/title>/iu);
  const titleText = (titleMatch?.[1] ?? '').trim();
  if (titleText !== '') {
    return titleText;
  }
  const h1Match = html.match(/<h1[^>]*>([\s\S]*?)<\/h1>/iu);
  const h1Text = stripHtmlTags(h1Match?.[1] ?? '');
  if (h1Text !== '') {
    return h1Text;
  }
  const h2Match = html.match(/<h2[^>]*>([\s\S]*?)<\/h2>/iu);
  const h2Text = stripHtmlTags(h2Match?.[1] ?? '');
  if (h2Text !== '') {
    return h2Text;
  }
  return 'Interactive widget';
}
