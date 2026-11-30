(function () {
  const root = document.documentElement;
  const savedTheme = localStorage.getItem('fabrik.wiki.theme') || 'dark';
  root.setAttribute('data-theme', savedTheme);

  const themeBtn = document.getElementById('theme-toggle');
  if (themeBtn) {
    themeBtn.addEventListener('click', () => {
      const next = root.getAttribute('data-theme') === 'light' ? 'dark' : 'light';
      root.setAttribute('data-theme', next);
      localStorage.setItem('fabrik.wiki.theme', next);
    });
  }

  const menuBtn = document.getElementById('menu-toggle');
  const sidebar = document.getElementById('sidebar');
  if (menuBtn && sidebar) {
    menuBtn.addEventListener('click', () => sidebar.classList.toggle('open'));
  }

  document.querySelectorAll('[data-copy]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const pre = btn.closest('.code-block')?.querySelector('code');
      if (!pre) return;
      navigator.clipboard?.writeText(pre.textContent || '').then(() => {
        btn.textContent = 'Copied';
        setTimeout(() => (btn.textContent = 'Copy'), 1200);
      });
    });
  });

  // Fuzzy search modal (Cmd/Ctrl+K)
  const relRoot = document.body.dataset.relRoot || '';
  const modal = document.getElementById('search-modal');
  const input = document.getElementById('search-input');
  const resultsEl = document.getElementById('search-results');
  const trigger = document.getElementById('search-trigger');
  let staticIndex = Array.isArray(window.__WIKI_SEARCH_INDEX__) ? window.__WIKI_SEARCH_INDEX__ : null;
  let selectedIdx = 0;
  let currentHits = [];

  async function ensureIndex() {
    if (staticIndex) return staticIndex;
    try {
      const res = await fetch(relRoot + 'search-index.json');
      if (res.ok) staticIndex = await res.json();
    } catch (_) {}
    return staticIndex || [];
  }

  function tokenize(s) {
    return (s || '').toLowerCase().split(/[^a-z0-9_-]+/).filter((t) => t.length >= 2);
  }
  function trigrams(word) {
    if (word.length < 3) return [word];
    const out = [];
    for (let i = 0; i <= word.length - 3; i++) out.push(word.slice(i, i + 3));
    return out;
  }
  function editDist(a, b) {
    if (Math.abs(a.length - b.length) > 3) return 99;
    const dp = Array.from({ length: b.length + 1 }, (_, j) => j);
    for (let i = 1; i <= a.length; i++) {
      let prev = dp[0];
      dp[0] = i;
      for (let j = 1; j <= b.length; j++) {
        const tmp = dp[j];
        dp[j] = a[i - 1] === b[j - 1] ? prev : 1 + Math.min(prev, dp[j], dp[j - 1]);
        prev = tmp;
      }
    }
    return dp[b.length];
  }

  function clientFuzzySearch(query, entries) {
    const qTokens = tokenize(query);
    if (!qTokens.length) return [];
    const qLower = query.trim().toLowerCase();
    const scored = [];
    for (const item of entries) {
      const titleL = (item.title || '').toLowerCase();
      const headL = (item.heading || '').toLowerCase();
      const snipL = (item.snippet || '').toLowerCase();
      const kwL = (item.keywords || '').toLowerCase();
      let score = 0;
      let matchKind = '';
      if (headL === qLower || titleL === qLower || headL.includes(qLower)) {
        score += 80;
        matchKind = 'exact';
      }
      for (const qt of qTokens) {
        if (headL.includes(qt)) { score += 20; matchKind = matchKind || 'fts'; }
        if (titleL.includes(qt)) { score += 14; matchKind = matchKind || 'fts'; }
        if (kwL.includes(qt)) { score += 10; matchKind = matchKind || 'fts'; }
        if (snipL.includes(qt)) { score += 5; matchKind = matchKind || 'fts'; }
      }
      if (score === 0) {
        const qTris = new Set(qTokens.flatMap(trigrams));
        let bestSim = 0;
        for (const tok of item.tokens || []) {
          for (const qt of qTokens) {
            const d = editDist(qt, tok);
            const maxL = Math.max(qt.length, tok.length);
            if (maxL > 0) bestSim = Math.max(bestSim, 1 - d / maxL);
          }
          for (const tri of trigrams(tok)) {
            if (qTris.has(tri)) bestSim = Math.max(bestSim, 0.55);
          }
        }
        if (bestSim >= 0.55) {
          score = bestSim * 12;
          matchKind = 'fuzzy';
        }
      }
      if (score > 0) {
        scored.push({
          slug: item.slug,
          title: item.title,
          heading: item.heading,
          anchor: item.anchor,
          kind: item.kind,
          snippet: item.snippet,
          match_kind: matchKind || 'fuzzy',
          score,
        });
      }
    }
    scored.sort((a, b) => b.score - a.score);
    return scored.slice(0, 20);
  }

  async function runSearch(q) {
    const trimmed = q.trim();
    if (!trimmed) {
      currentHits = [];
      renderHits();
      return;
    }
    // Prefer server FTS5+trigram when served via `fabrik wiki serve`
    try {
      const resp = await fetch('/api/search?q=' + encodeURIComponent(trimmed) + '&limit=15');
      if (resp.ok) {
        const data = await resp.json();
        if (Array.isArray(data.hits)) {
          currentHits = data.hits;
          selectedIdx = 0;
          renderHits();
          return;
        }
      }
    } catch (_) {}
    const idx = await ensureIndex();
    currentHits = clientFuzzySearch(trimmed, idx);
    selectedIdx = 0;
    renderHits();
  }

  function safeSlug(slug) {
    const s = String(slug || '').trim();
    if (!s || s.startsWith('/') || s.includes('..') || s.includes('\\') || /[:<>"'\s]/.test(s)) {
      return '';
    }
    return s;
  }

  function safeAnchor(anchor) {
    const a = String(anchor || '').trim();
    if (!a || /["'<>]/.test(a)) {
      return '';
    }
    return '#' + a;
  }

  function hitHref(h) {
    const slug = safeSlug(h && h.slug);
    if (!slug) return '#';
    return relRoot + slug + '.html' + safeAnchor(h && h.anchor);
  }

  function renderHits() {
    if (!resultsEl) return;
    if (!currentHits.length) {
      resultsEl.innerHTML = '<div style="padding:1rem;color:var(--muted);font-size:0.86rem">Type to search pages, headings, symbols, and capabilities (fuzzy typos supported).</div>';
      return;
    }
    resultsEl.innerHTML = currentHits
      .map((h, idx) => {
        const sel = idx === selectedIdx ? ' selected' : '';
        return `<a class="hit${sel}" href="${escapeHtml(hitHref(h))}">
          <div class="hit-title"><span>${escapeHtml(h.title)} &rsaquo; ${escapeHtml(h.heading)}</span><span class="hit-badge">${escapeHtml(h.match_kind || 'fts')}</span></div>
          <div class="hit-snip">${escapeHtml(h.snippet || '')}</div>
        </a>`;
      })
      .join('');
  }

  function escapeHtml(s) {
    return String(s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  }

  function openSearch() {
    if (!modal) return;
    modal.classList.add('open');
    if (input) {
      input.focus();
      input.select();
    }
    renderHits();
  }
  function closeSearch() {
    if (modal) modal.classList.remove('open');
  }

  if (trigger) trigger.addEventListener('click', openSearch);
  if (modal) {
    modal.addEventListener('click', (e) => { if (e.target === modal) closeSearch(); });
  }
  if (input) {
    let timer = 0;
    input.addEventListener('input', () => {
      clearTimeout(timer);
      timer = setTimeout(() => runSearch(input.value), 80);
    });
    input.addEventListener('keydown', (e) => {
      if (e.key === 'ArrowDown' && currentHits.length) {
        e.preventDefault();
        selectedIdx = (selectedIdx + 1) % currentHits.length;
        renderHits();
      } else if (e.key === 'ArrowUp' && currentHits.length) {
        e.preventDefault();
        selectedIdx = (selectedIdx - 1 + currentHits.length) % currentHits.length;
        renderHits();
      } else if (e.key === 'Enter' && currentHits[selectedIdx]) {
        window.location.href = hitHref(currentHits[selectedIdx]);
      } else if (e.key === 'Escape') {
        closeSearch();
      }
    });
  }

  document.addEventListener('keydown', (e) => {
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
      e.preventDefault();
      openSearch();
    } else if (e.key === 'Escape') {
      closeSearch();
    }
  });

  // Optional Ask Wiki drawer (active on `fabrik wiki serve`)
  const askModal = document.getElementById('ask-modal');
  const askBtn = document.getElementById('ask-trigger');
  const askInput = document.getElementById('ask-input');
  const askSubmit = document.getElementById('ask-submit');
  const askOut = document.getElementById('ask-output');
  if (askBtn && askModal) {
    askBtn.addEventListener('click', () => {
      askModal.classList.add('open');
      if (askInput) askInput.focus();
    });
    askModal.addEventListener('click', (e) => { if (e.target === askModal) askModal.classList.remove('open'); });
  }
  if (askSubmit && askInput && askOut) {
    const submitAsk = async () => {
      const q = askInput.value.trim();
      if (!q) return;
      askOut.textContent = 'Thinking...';
      try {
        const resp = await fetch('/api/ask', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ question: q }),
        });
        if (!resp.ok) {
          askOut.textContent = 'Ask Wiki requires running via `fabrik wiki serve`.';
          return;
        }
        const data = await resp.json();
        askOut.textContent = data.answer || 'No answer returned.';
      } catch (_) {
        askOut.textContent = 'Ask Wiki requires running via `fabrik wiki serve`.';
      }
    };
    askSubmit.addEventListener('click', submitAsk);
    askInput.addEventListener('keydown', (e) => { if (e.key === 'Enter') submitAsk(); });
  }
})();
