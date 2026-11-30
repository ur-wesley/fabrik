import { toHeadingSlug } from '../../components/markdown/rich-markdown';

function escapeCssId(value: string): string {
  if (typeof globalThis.CSS?.escape === 'function') {
    return globalThis.CSS.escape(value);
  }
  return value.replaceAll(/([^a-zA-Z0-9_-])/gu, '\\$1');
}

export function findWikiAnchorTarget(
  container: HTMLElement | undefined,
  anchor: string,
): HTMLElement | null {
  if (container === undefined || anchor === '') {
    return null;
  }
  const direct = container.querySelector<HTMLElement>(`#${escapeCssId(anchor)}`);
  if (direct !== null) {
    return direct;
  }
  const normalizedTarget = toHeadingSlug(anchor);
  for (const el of container.querySelectorAll<HTMLElement>('h1, h2, h3, h4')) {
    const slug = toHeadingSlug(el.textContent ?? '');
    if (slug === anchor || slug === normalizedTarget) {
      return el;
    }
  }
  return null;
}

export function scrollWikiAnchor(
  container: HTMLElement | undefined,
  anchor: string,
  onMatched: (matchedAnchor: string) => void,
): void {
  const apply = (el: HTMLElement): void => {
    onMatched(el.id !== '' ? el.id : anchor);
    el.scrollIntoView({ behavior: 'smooth', block: 'start' });
  };
  const target = findWikiAnchorTarget(container, anchor);
  if (target !== null) {
    apply(target);
    return;
  }
  window.requestAnimationFrame(() => {
    const retry = findWikiAnchorTarget(container, anchor);
    if (retry !== null) {
      apply(retry);
    }
  });
}

export function extractHashAnchorFromClick(event: MouseEvent): string | null {
  if (!(event.target instanceof Element)) {
    return null;
  }
  const anchorLink = event.target.closest('a[href^="#"]');
  if (!(anchorLink instanceof HTMLAnchorElement)) {
    return null;
  }
  const href = anchorLink.getAttribute('href') ?? '';
  if (href.length <= 1) {
    return null;
  }
  event.preventDefault();
  return href.slice(1);
}

function resolveScrollRoot(container: HTMLElement): HTMLElement | null {
  if (typeof getComputedStyle !== 'function') {
    return null;
  }
  const overflowY = getComputedStyle(container).overflowY;
  return overflowY === 'auto' || overflowY === 'scroll' ? container : null;
}

export function observeWikiHeadings(
  container: HTMLElement | undefined,
  onActive: (id: string) => void,
): () => void {
  if (container === undefined || typeof IntersectionObserver === 'undefined') {
    return () => undefined;
  }
  let observer: IntersectionObserver | undefined;
  const timer = window.setTimeout(() => {
    const headings = [...container.querySelectorAll<HTMLElement>('h1, h2, h3, h4')].filter(
      (el) => el.id !== '',
    );
    if (headings.length === 0) {
      return;
    }
    observer = new IntersectionObserver(
      (entries) => {
        const visible = entries.find((entry) => entry.isIntersecting);
        if (visible?.target instanceof HTMLElement && visible.target.id !== '') {
          onActive(visible.target.id);
        }
      },
      { root: resolveScrollRoot(container), rootMargin: '-10% 0px -75% 0px', threshold: 0 },
    );
    for (const h of headings) {
      observer.observe(h);
    }
  }, 80);
  return () => {
    window.clearTimeout(timer);
    observer?.disconnect();
  };
}

export function formatRelativeIsoTime(iso: string | undefined): string {
  const clean = (iso ?? '').trim();
  if (clean === '') {
    return '';
  }
  const ms = Date.parse(clean);
  if (Number.isNaN(ms)) {
    return clean;
  }
  const diffSec = Math.max(0, Math.round((Date.now() - ms) / 1000));
  if (diffSec < 60) {
    return 'just now';
  }
  const mins = Math.round(diffSec / 60);
  if (mins < 60) {
    return `${mins}m ago`;
  }
  const hrs = Math.round(mins / 60);
  if (hrs < 48) {
    return `${hrs}h ago`;
  }
  return `${Math.round(hrs / 24)}d ago`;
}
