import { describe, expect, it } from 'bun:test';
import {
  WIKI_ARTICLE_CLASS,
  WIKI_SOURCES_CLASS,
  markSourceParagraphs,
  observeWikiArticleStyle,
} from './wiki-article-style';

function root(html: string): HTMLElement {
  const el = document.createElement('div');
  el.innerHTML = html;
  return el;
}

describe('wiki article style', () => {
  it('exposes the scoped article class', () => {
    expect(WIKI_ARTICLE_CLASS).toBe('wiki-article');
  });

  it('marks only paragraphs that start with Sources:', () => {
    const el = root(
      '<p>Body text. Sources: inline</p><p> Sources: a.go#L1</p><p><em>Sources:</em> b</p>',
    );
    markSourceParagraphs(el);
    const marked = Array.from(el.querySelectorAll('p')).map((p) =>
      p.classList.contains(WIKI_SOURCES_CLASS),
    );
    expect(marked).toEqual([false, true, true]);
  });

  it('treats a bold Sources: label like a plain one', () => {
    const el = root('<p><strong>Sources:</strong> a.go#L1</p>');
    markSourceParagraphs(el);
    expect(el.querySelector('p')?.classList.contains(WIKI_SOURCES_CLASS)).toBe(true);
  });

  it('skips paragraphs nested in list items and quotes', () => {
    const el = root(
      '<ul><li><p>Sources: in a list</p></li></ul><blockquote><p>Sources: quoted</p></blockquote><div><p>Sources: top</p></div>',
    );
    markSourceParagraphs(el);
    const marked = Array.from(el.querySelectorAll('p')).map((p) =>
      p.classList.contains(WIKI_SOURCES_CLASS),
    );
    expect(marked).toEqual([false, false, true]);
  });

  it('marks paragraphs that appear after the observer starts', async () => {
    const el = root('');
    const dispose = observeWikiArticleStyle(el);
    el.innerHTML = '<p>Sources: x.go</p>';
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(el.querySelector('p')?.classList.contains(WIKI_SOURCES_CLASS)).toBe(true);
    dispose();
  });
});
