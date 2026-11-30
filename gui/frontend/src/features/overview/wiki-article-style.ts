// Scoped layout hooks for the wiki article. RichMarkdown renders its HTML asynchronously and in
// blocks, so paragraph tagging runs as a DOM pass that follows later renders.
export const WIKI_ARTICLE_CLASS = 'wiki-article';
export const WIKI_SOURCES_CLASS = 'wiki-sources';

const SOURCES_PREFIX = /^\s*Sources:/u;

// Only top-level article paragraphs are tagged; paragraphs inside list items and quotes keep body styling.
export function markSourceParagraphs(root: ParentNode): void {
  for (const p of root.querySelectorAll('p')) {
    if (p.closest('li, blockquote') === null && SOURCES_PREFIX.test(p.textContent ?? '')) {
      p.classList.add(WIKI_SOURCES_CLASS);
    }
  }
}

// Marks existing and future `Sources:` paragraphs under root; returns the disposer.
export function observeWikiArticleStyle(root: HTMLElement | undefined): () => void {
  if (root === undefined) {
    return () => {};
  }
  markSourceParagraphs(root);
  const observer = new MutationObserver(() => markSourceParagraphs(root));
  observer.observe(root, { childList: true, subtree: true, characterData: true });
  return () => observer.disconnect();
}
