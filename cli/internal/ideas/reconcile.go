package ideas

// StoredParagraph is what the store knows about one idea when a sheet is saved.
// Deleted paragraphs stay around so an exact undo can revive them.
type StoredParagraph struct {
	ID      string
	Body    string
	Deleted bool
}

// Reconcile maps the next sheet paragraphs to stored idea IDs, one result per
// next paragraph, "" for a paragraph that needs a new idea.
//
// Rules, in order:
//  1. Exact text matches keep their ID, live paragraphs before deleted ones,
//     each stored ID used once, moved paragraphs included.
//  2. Remaining paragraphs between the same matched neighbours pair in order
//     with remaining live stored paragraphs of that gap. A split keeps the
//     first part's ID, a merge the first paragraph's ID.
//  3. A paragraph moved and edited in one save keeps its ID when it still shares
//     most of its words with an unused live paragraph.
//  4. Everything else is new.
func Reconcile(stored []StoredParagraph, next []string) []string {
	out := make([]string, len(next))
	used := make([]bool, len(stored))

	matchExact(stored, next, out, used)
	fillGaps(stored, next, out, used)
	matchSimilar(stored, next, out, used)
	return out
}

// minSharedWords is the share of words two paragraphs must have in common to count as the same idea.
const minSharedWords = 0.6

func matchSimilar(stored []StoredParagraph, next, out []string, used []bool) {
	for i, body := range next {
		if out[i] != "" || body == "" {
			continue
		}
		best, bestScore := -1, minSharedWords
		for j, p := range stored {
			if used[j] || p.Deleted {
				continue
			}
			if score := sharedWords(p.Body, body); score >= bestScore {
				best, bestScore = j, score
			}
		}
		if best < 0 {
			continue
		}
		used[best] = true
		out[i] = stored[best].ID
	}
}

// sharedWords returns the Jaccard overlap of the content words of two texts.
func sharedWords(a, b string) float64 {
	inA := map[string]bool{}
	for _, word := range Tokenize(a) {
		inA[word] = true
	}
	shared, total := 0, len(inA)
	for _, word := range Tokenize(b) {
		if inA[word] {
			shared++
			continue
		}
		total++
	}
	if total == 0 {
		return 0
	}
	return float64(shared) / float64(total)
}

func matchExact(stored []StoredParagraph, next, out []string, used []bool) {
	for i, body := range next {
		if body == "" {
			continue
		}
		idx := findUnused(stored, used, body, false)
		if idx < 0 {
			idx = findUnused(stored, used, body, true)
		}
		if idx < 0 {
			continue
		}
		used[idx] = true
		out[i] = stored[idx].ID
	}
}

func findUnused(stored []StoredParagraph, used []bool, body string, deleted bool) int {
	for j, p := range stored {
		if used[j] || p.Deleted != deleted || p.Body != body {
			continue
		}
		return j
	}
	return -1
}

func fillGaps(stored []StoredParagraph, next, out []string, used []bool) {
	index := storedIndex(stored)
	for i := 0; i < len(next); {
		if out[i] != "" || next[i] == "" {
			i++
			continue
		}
		start := i
		for i < len(next) && out[i] == "" && next[i] != "" {
			i++
		}
		lo, hi := gapRange(next, out, index, start, i, len(stored))
		assignGap(stored, used, out, start, i, lo, hi)
	}
}

func storedIndex(stored []StoredParagraph) map[string]int {
	index := make(map[string]int, len(stored))
	for i, p := range stored {
		index[p.ID] = i
	}
	return index
}

func gapRange(next, out []string, index map[string]int, start, end, storedLen int) (int, int) {
	lo := 0
	for j := start - 1; j >= 0; j-- {
		idx, ok := index[out[j]]
		if out[j] != "" && ok {
			lo = idx + 1
			break
		}
	}
	hi := storedLen
	for j := end; j < len(next); j++ {
		idx, ok := index[out[j]]
		if out[j] != "" && ok {
			hi = idx
			break
		}
	}
	return lo, hi
}

func assignGap(stored []StoredParagraph, used []bool, out []string, start, end, lo, hi int) {
	cursor := lo
	for i := start; i < end; i++ {
		for cursor < hi && (used[cursor] || stored[cursor].Deleted) {
			cursor++
		}
		if cursor >= hi {
			return
		}
		used[cursor] = true
		out[i] = stored[cursor].ID
		cursor++
	}
}
