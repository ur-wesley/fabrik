package wiki

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	_ "modernc.org/sqlite"

	"github.com/ur-wesley/fabrik/cli/internal/sqliteutil"
)

const wikiSearchSchema = `
PRAGMA journal_mode=WAL;
PRAGMA synchronous=NORMAL;

CREATE TABLE IF NOT EXISTS wiki_sections (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  slug TEXT NOT NULL,
  title TEXT NOT NULL,
  heading TEXT NOT NULL,
  anchor TEXT NOT NULL,
  kind TEXT NOT NULL,
  body TEXT NOT NULL,
  keywords TEXT NOT NULL DEFAULT ''
);

CREATE VIRTUAL TABLE IF NOT EXISTS fts_wiki_sections USING fts5(
  title, heading, keywords, body, section_id UNINDEXED,
  tokenize="porter unicode61"
);

CREATE TABLE IF NOT EXISTS wiki_trigrams (
  section_id INTEGER NOT NULL,
  trigram TEXT NOT NULL,
  PRIMARY KEY (section_id, trigram)
);
CREATE INDEX IF NOT EXISTS idx_wiki_trigrams_trigram ON wiki_trigrams(trigram);
`

type sectionChunk struct {
	Slug     string
	Title    string
	Heading  string
	Anchor   string
	Kind     string
	Body     string
	Keywords string
	ID       int64
}

// StaticSearchEntry is the JSON record emitted into site/search-index.json for zero-backend fuzzy search.
type StaticSearchEntry struct {
	Slug     string   `json:"slug"`
	Title    string   `json:"title"`
	Heading  string   `json:"heading"`
	Anchor   string   `json:"anchor"`
	Kind     string   `json:"kind"`
	Snippet  string   `json:"snippet"`
	Keywords string   `json:"keywords,omitempty"`
	Tokens   []string `json:"tokens"`
}

// WikiDBPath returns <outDir>/wiki.db.
func WikiDBPath(outDir string) string {
	return filepath.Join(outDir, "wiki.db")
}

// ExtractSectionChunks splits a wiki page into heading-scoped searchable chunks.
func ExtractSectionChunks(page PageRecord, markdown string, caps []Capability) []sectionChunk {
	body := StripFrontmatterAndBanner(markdown)
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")

	var chunks []sectionChunk
	curHeading := page.Title
	curAnchor := ""
	var curBuf strings.Builder
	inCode := false
	seenAnchors := map[string]int{}

	flush := func() {
		text := strings.TrimSpace(curBuf.String())
		if text == "" && curHeading == "" {
			return
		}
		if len(text) > 4000 {
			text = text[:4000]
		}
		chunks = append(chunks, sectionChunk{
			Slug:     page.Slug,
			Title:    page.Title,
			Heading:  curHeading,
			Anchor:   curAnchor,
			Kind:     page.Kind,
			Body:     text,
			Keywords: strings.Join(page.SourceFiles, " "),
		})
		curBuf.Reset()
	}

	for _, line := range lines {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			inCode = !inCode
			curBuf.WriteString(line + "\n")
			continue
		}
		if !inCode {
			if title, anchor, ok := sectionHeading(line, seenAnchors); ok {
				flush()
				curHeading = title
				curAnchor = anchor
				continue
			}
		}
		curBuf.WriteString(line + "\n")
	}
	flush()

	if page.Kind == "getting-started" {
		for _, c := range caps {
			chunks = append(chunks, sectionChunk{
				Slug:     page.Slug,
				Title:    page.Title,
				Heading:  c.Name,
				Anchor:   "capabilities-" + c.Category,
				Kind:     "capability",
				Body:     strings.TrimSpace(c.How + " — " + c.Description),
				Keywords: c.Category + " " + c.SourceRef,
			})
		}
	}
	return chunks
}

// sectionHeading parses a chunk heading line, deduplicating its anchor.
// It reports ok false when the line is not a heading.
func sectionHeading(line string, seenAnchors map[string]int) (title, anchor string, ok bool) {
	m := headingLineRe.FindStringSubmatch(line)
	if len(m) != 3 {
		return "", "", false
	}
	title = strings.TrimSpace(strings.TrimRight(m[2], "#"))
	anchor = anchorKeepRe.ReplaceAllString(strings.ToLower(title), "")
	anchor = strings.ReplaceAll(strings.TrimSpace(anchor), " ", "-")
	if anchor == "" {
		anchor = "section"
	}
	seenAnchors[anchor]++
	if seenAnchors[anchor] > 1 {
		anchor = fmt.Sprintf("%s-%d", anchor, seenAnchors[anchor])
	}
	return title, anchor, true
}

// IndexWiki rebuilds <outDir>/wiki.db with FTS5 and 3-gram trigram fuzzy tables.
func IndexWiki(
	ctx context.Context, outDir string, pages []PageRecord, pageContents map[string]string, caps []Capability,
) (int, error) {
	if err := os.MkdirAll(outDir, 0o750); err != nil {
		return 0, err
	}
	dbPath := WikiDBPath(outDir)
	for _, p := range []string{dbPath, dbPath + "-wal", dbPath + "-shm"} {
		removeQuiet(p)
	}
	db, err := sql.Open("sqlite", sqliteutil.DSN(dbPath))
	if err != nil {
		return 0, err
	}
	defer closeQuiet(db)

	if _, err = db.ExecContext(ctx, wikiSearchSchema); err != nil {
		return 0, err
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer rollbackQuiet(tx)

	insSec, err := tx.PrepareContext(ctx, `INSERT INTO wiki_sections
		(slug, title, heading, anchor, kind, body, keywords) VALUES (?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return 0, err
	}
	defer closeQuiet(insSec)

	insFTS, err := tx.PrepareContext(ctx, `INSERT INTO fts_wiki_sections
		(title, heading, keywords, body, section_id) VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		return 0, err
	}
	defer closeQuiet(insFTS)

	insTri, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO wiki_trigrams (section_id, trigram) VALUES (?, ?)`)
	if err != nil {
		return 0, err
	}
	defer closeQuiet(insTri)

	total := 0
	for _, page := range pages {
		md := pageContents[page.Slug]
		chunks := ExtractSectionChunks(page, md, caps)
		for _, ch := range chunks {
			res, err := insSec.ExecContext(ctx, ch.Slug, ch.Title, ch.Heading, ch.Anchor, ch.Kind, ch.Body, ch.Keywords)
			if err != nil {
				return 0, err
			}
			secID, err := res.LastInsertId()
			if err != nil {
				return 0, err
			}
			if _, err := insFTS.ExecContext(ctx, ch.Title, ch.Heading, ch.Keywords, ch.Body, secID); err != nil {
				return 0, err
			}
			for _, tri := range extractTrigrams(ch.Title + " " + ch.Heading + " " + ch.Keywords + " " + ch.Body) {
				if _, err := insTri.ExecContext(ctx, secID, tri); err != nil {
					return 0, err
				}
			}
			total++
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return total, nil
}

// BuildStaticSearchEntries constructs lightweight JSON records for static client-side fuzzy search.
func BuildStaticSearchEntries(
	pages []PageRecord, pageContents map[string]string, caps []Capability,
) []StaticSearchEntry {
	var out []StaticSearchEntry
	for _, page := range pages {
		chunks := ExtractSectionChunks(page, pageContents[page.Slug], caps)
		for _, ch := range chunks {
			snip := strings.Join(strings.Fields(ch.Body), " ")
			if len(snip) > 220 {
				snip = snip[:217] + "..."
			}
			toks := uniqueTokens(ch.Title + " " + ch.Heading + " " + ch.Keywords + " " + snip)
			if len(toks) > 40 {
				toks = toks[:40]
			}
			out = append(out, StaticSearchEntry{
				Slug:     ch.Slug,
				Title:    ch.Title,
				Heading:  ch.Heading,
				Anchor:   ch.Anchor,
				Kind:     ch.Kind,
				Snippet:  snip,
				Keywords: ch.Keywords,
				Tokens:   toks,
			})
		}
	}
	return out
}

// Search runs hybrid exact -> FTS5 BM25 -> 3-gram + edit-distance fuzzy search over wiki.db.
func Search(ctx context.Context, repoPath, outOverride, query string, limit int) (SearchResult, error) {
	root, err := ResolveRepo(repoPath) //nolint:contextcheck
	if err != nil {
		return SearchResult{}, err
	}
	outDir := ResolveOutDir(root, outOverride)
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	status, serr := CheckStatus(ctx, nil, root, outOverride)
	if serr != nil {
		// Search proceeds without staleness metadata; hits still resolve.
		status = StatusResult{}
	}
	res := SearchResult{
		Query:      query,
		Hits:       []SearchHit{},
		Stale:      status.Stale,
		Provenance: status.Generated,
	}

	dbPath := WikiDBPath(outDir)
	if _, err = os.Stat(dbPath); os.IsNotExist(err) {
		return res, fmt.Errorf("wiki search index not found (%s); run: fabrik wiki build", dbPath)
	}
	db, err := sql.Open("sqlite", sqliteutil.DSN(dbPath))
	if err != nil {
		return res, err
	}
	defer closeQuiet(db)

	tokens := searchTokens(query)
	if len(tokens) == 0 {
		return res, nil
	}

	seen := map[int64]bool{}
	var hits []SearchHit

	// 1. Exact title/heading match
	exactHits, err := searchExactSections(ctx, db, query, tokens, limit)
	if err != nil {
		return res, err
	}
	for id, h := range exactHits {
		seen[id] = true
		hits = append(hits, h)
	}

	// 2. FTS5 BM25 (AND first, OR fallback)
	if len(hits) < limit {
		ftsHits, err := searchFTSSections(ctx, db, tokens, seen, limit)
		if err != nil {
			return res, err
		}
		for _, fh := range ftsHits {
			seen[fh.id] = true
			hits = append(hits, fh.hit)
		}
	}

	// 3. Trigram + edit-distance fuzzy fallback when exact + FTS yield few hits
	if len(hits) < 5 {
		fuzzyHits, err := searchFuzzySections(ctx, db, tokens, seen, limit-len(hits))
		if err != nil {
			return res, err
		}
		for _, fh := range fuzzyHits {
			seen[fh.id] = true
			hits = append(hits, fh.hit)
		}
	}

	if len(hits) > limit {
		hits = hits[:limit]
	}
	res.Hits = hits
	res.Total = len(hits)
	return res, nil
}

type scoredSectionHit struct {
	hit SearchHit
	id  int64
}

func searchExactSections(
	ctx context.Context, db *sql.DB, rawQuery string, tokens []string, limit int,
) (map[int64]SearchHit, error) {
	qLower := strings.ToLower(strings.TrimSpace(rawQuery))
	rows, err := db.QueryContext(ctx, `SELECT id, slug, title, heading, anchor, kind, body FROM wiki_sections`)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	out := map[int64]SearchHit{}
	for rows.Next() {
		var id int64
		var slug, title, heading, anchor, kind, body string
		if err := rows.Scan(&id, &slug, &title, &heading, &anchor, &kind, &body); err != nil {
			return nil, err
		}
		tl := strings.ToLower(title)
		hl := strings.ToLower(heading)
		if tl == qLower || hl == qLower || strings.Contains(hl, qLower) {
			out[id] = SearchHit{
				Slug:      slug,
				Title:     title,
				Heading:   heading,
				Anchor:    anchor,
				Kind:      kind,
				Snippet:   makeSnippet(body, tokens),
				Score:     100,
				Fuzzy:     false,
				MatchKind: "exact",
			}
			if len(out) >= limit {
				break
			}
		}
	}
	return out, rows.Err()
}

func searchFTSSections(
	ctx context.Context, db *sql.DB, tokens []string, seen map[int64]bool, limit int,
) ([]scoredSectionHit, error) {
	quoted := make([]string, 0, len(tokens))
	for _, t := range tokens {
		quoted = append(quoted, `"`+strings.ReplaceAll(t, `"`, `""`)+`"*`)
	}
	res, err := runFTSQuery(ctx, db, strings.Join(quoted, " "), tokens, seen, limit)
	if err != nil {
		return nil, err
	}
	if len(res) == 0 && len(quoted) > 1 {
		res, err = runFTSQuery(ctx, db, strings.Join(quoted, " OR "), tokens, seen, limit)
		if err != nil {
			return nil, err
		}
	}
	return res, nil
}

func runFTSQuery(
	ctx context.Context, db *sql.DB, matchExpr string, tokens []string, seen map[int64]bool, limit int,
) ([]scoredSectionHit, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT s.id, s.slug, s.title, s.heading, s.anchor, s.kind, s.body,
		       bm25(fts_wiki_sections, 4.0, 4.0, 3.0, 1.0) AS rank
		FROM fts_wiki_sections
		JOIN wiki_sections s ON s.id = fts_wiki_sections.section_id
		WHERE fts_wiki_sections MATCH ?
		ORDER BY rank ASC, s.id ASC
		LIMIT ?`, matchExpr, limit*2)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []scoredSectionHit
	for rows.Next() {
		var id int64
		var slug, title, heading, anchor, kind, body string
		var rank float64
		if err := rows.Scan(&id, &slug, &title, &heading, &anchor, &kind, &body, &rank); err != nil {
			return nil, err
		}
		if seen[id] {
			continue
		}
		out = append(out, scoredSectionHit{
			id: id,
			hit: SearchHit{
				Slug:      slug,
				Title:     title,
				Heading:   heading,
				Anchor:    anchor,
				Kind:      kind,
				Snippet:   makeSnippet(body, tokens),
				Score:     -rank,
				Fuzzy:     false,
				MatchKind: "fts",
			},
		})
		if len(out) >= limit {
			break
		}
	}
	return out, rows.Err()
}

func searchFuzzySections(
	ctx context.Context, db *sql.DB, tokens []string, seen map[int64]bool, limit int,
) ([]scoredSectionHit, error) {
	if limit <= 0 {
		return nil, nil
	}
	var qTris []string
	triSet := map[string]bool{}
	for _, tok := range tokens {
		for _, tri := range wordTrigrams(tok) {
			if !triSet[tri] {
				triSet[tri] = true
				qTris = append(qTris, tri)
			}
		}
	}
	if len(qTris) == 0 {
		return nil, nil
	}
	ph := strings.Repeat("?,", len(qTris))
	ph = strings.TrimSuffix(ph, ",")
	args := make([]any, 0, len(qTris))
	for _, t := range qTris {
		args = append(args, t)
	}

	//nolint:gosec // G202: ph is a run of "?" placeholders sized by the token count; values stay bound args.
	rows, err := db.QueryContext(ctx, `
		SELECT s.id, s.slug, s.title, s.heading, s.anchor, s.kind, s.body, COUNT(*) AS hits
		FROM wiki_trigrams wt
		JOIN wiki_sections s ON s.id = wt.section_id
		WHERE wt.trigram IN (`+ph+`)
		GROUP BY s.id
		ORDER BY hits DESC, s.id ASC
		LIMIT 60`, args...)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)

	var cands []scoredSectionHit
	for rows.Next() {
		var id int64
		var slug, title, heading, anchor, kind, body string
		var triHits int
		if err := rows.Scan(&id, &slug, &title, &heading, &anchor, &kind, &body, &triHits); err != nil {
			return nil, err
		}
		if seen[id] {
			continue
		}
		overlap := float64(triHits) / float64(len(qTris))
		levScore := bestTokenSimilarity(tokens, title+" "+heading+" "+body)
		score := overlap*0.6 + levScore*0.4
		if overlap < 0.25 && levScore < 0.65 {
			continue
		}
		cands = append(cands, scoredSectionHit{
			id: id,
			hit: SearchHit{
				Slug:      slug,
				Title:     title,
				Heading:   heading,
				Anchor:    anchor,
				Kind:      kind,
				Snippet:   makeSnippet(body, tokens),
				Score:     score,
				Fuzzy:     true,
				MatchKind: "fuzzy",
			},
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].hit.Score != cands[j].hit.Score {
			return cands[i].hit.Score > cands[j].hit.Score
		}
		return cands[i].id < cands[j].id
	})
	if len(cands) > limit {
		cands = cands[:limit]
	}
	return cands, nil
}

func makeSnippet(body string, tokens []string) string {
	flat := strings.Join(strings.Fields(body), " ")
	if len(flat) <= 220 {
		return flat
	}
	lower := strings.ToLower(flat)
	idx := -1
	for _, t := range tokens {
		if pos := strings.Index(lower, t); pos >= 0 {
			idx = pos
			break
		}
	}
	if idx < 0 {
		return flat[:217] + "..."
	}
	start := idx - 60
	if start < 0 {
		start = 0
	}
	end := start + 220
	if end > len(flat) {
		end = len(flat)
	}
	snip := flat[start:end]
	if start > 0 {
		snip = "..." + snip
	}
	if end < len(flat) {
		snip += "..."
	}
	return snip
}

func searchTokens(s string) []string {
	var out []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() >= 2 {
			out = append(out, strings.ToLower(cur.String()))
		}
		cur.Reset()
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' {
			cur.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return out
}

func uniqueTokens(s string) []string {
	seen := map[string]bool{}
	var out []string
	for _, t := range searchTokens(s) {
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

func wordTrigrams(word string) []string {
	r := []rune(strings.ToLower(word))
	if len(r) < 3 {
		return []string{string(r)}
	}
	var out []string
	for i := 0; i <= len(r)-3; i++ {
		out = append(out, string(r[i:i+3]))
	}
	return out
}

func extractTrigrams(text string) []string {
	seen := map[string]bool{}
	var out []string
	for _, tok := range searchTokens(text) {
		for _, tri := range wordTrigrams(tok) {
			if !seen[tri] {
				seen[tri] = true
				out = append(out, tri)
			}
		}
	}
	return out
}

func bestTokenSimilarity(queryTokens []string, haystack string) float64 {
	words := uniqueTokens(haystack)
	if len(words) > 250 {
		words = words[:250]
	}
	best := 0.0
	for _, qt := range queryTokens {
		for _, w := range words {
			d := levenshtein(qt, w)
			maxLen := len(qt)
			if len(w) > maxLen {
				maxLen = len(w)
			}
			if maxLen == 0 {
				continue
			}
			sim := 1.0 - float64(d)/float64(maxLen)
			if sim > best {
				best = sim
			}
		}
	}
	return best
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	if len(ra) == 0 {
		return len(rb)
	}
	if len(rb) == 0 {
		return len(ra)
	}
	prev := make([]int, len(rb)+1)
	curr := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		curr[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			del := prev[j] + 1
			ins := curr[j-1] + 1
			sub := prev[j-1] + cost
			m := del
			if ins < m {
				m = ins
			}
			if sub < m {
				m = sub
			}
			curr[j] = m
		}
		prev, curr = curr, prev
	}
	return prev[len(rb)]
}
