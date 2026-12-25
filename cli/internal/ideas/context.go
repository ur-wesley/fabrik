package ideas

import (
	"math"
	"sort"
	"strings"
)

// EligibleForAI reports whether an idea has enough substance to be sent to the
// AI: at least MinWordsForAI words and not private.
func EligibleForAI(idea Idea) bool {
	if idea.Private {
		return false
	}
	return len(strings.Fields(idea.Body)) >= MinWordsForAI
}

// SelectContext picks the ideas shown to the AI next to the batch. With at most
// MaxContext candidates all are returned (minus batch and private ideas).
// Otherwise it takes MaxContextSimilar most similar, MaxContextRecent most
// recent and MaxContextLinked most connected ideas without duplicates.
func SelectContext(batch, all []Idea, links []Link) []Idea {
	batchIDs := make(map[string]bool, len(batch))
	for _, idea := range batch {
		batchIDs[idea.ID] = true
	}
	candidates := make([]Idea, 0, len(all))
	for _, idea := range all {
		if idea.Private || batchIDs[idea.ID] {
			continue
		}
		candidates = append(candidates, idea)
	}
	if len(candidates) <= MaxContext {
		return candidates
	}

	scores := similarityScores(batch, candidates)
	similar := sortByScore(candidates, scores)
	recent := sortByRecent(candidates)
	linked := sortByDegree(candidates, linkDegrees(candidates, batchIDs, links))

	selected := make([]Idea, 0, MaxContext)
	seen := make(map[string]bool, MaxContext)
	selected = appendUnique(selected, seen, similar, MaxContextSimilar)
	selected = appendUnique(selected, seen, recent, MaxContextRecent)
	selected = appendUnique(selected, seen, linked, MaxContextLinked)
	if len(selected) < MaxContext {
		selected = appendUnique(selected, seen, similar, MaxContext-len(selected))
	}
	if len(selected) < MaxContext {
		selected = appendUnique(selected, seen, recent, MaxContext-len(selected))
	}
	if len(selected) < MaxContext {
		selected = appendUnique(selected, seen, linked, MaxContext-len(selected))
	}
	return selected
}

func appendUnique(dst []Idea, seen map[string]bool, src []Idea, limit int) []Idea {
	added := 0
	for _, idea := range src {
		if added >= limit || len(dst) >= MaxContext {
			return dst
		}
		if seen[idea.ID] {
			continue
		}
		seen[idea.ID] = true
		dst = append(dst, idea)
		added++
	}
	return dst
}

type termWeights map[string]float64

func ideaTerms(idea Idea) termWeights {
	terms := termWeights{}
	for _, token := range Tokenize(idea.Body) {
		terms[token] += 1
	}
	for _, concept := range idea.Concepts {
		for _, token := range Tokenize(concept) {
			terms[token] += 2
		}
	}
	return terms
}

func similarityScores(batch, candidates []Idea) map[string]float64 {
	batchTerms := termWeights{}
	for _, idea := range batch {
		for term, weight := range ideaTerms(idea) {
			batchTerms[term] += weight
		}
	}
	candidateTerms := make([]termWeights, len(candidates))
	df := map[string]int{}
	for i, idea := range candidates {
		candidateTerms[i] = ideaTerms(idea)
		for term := range candidateTerms[i] {
			if batchTerms[term] > 0 {
				df[term]++
			}
		}
	}
	idf := map[string]float64{}
	for term, count := range df {
		idf[term] = 1 + math.Log(float64(len(candidates)+1)/float64(count+1))
	}
	scores := make(map[string]float64, len(candidates))
	for i, idea := range candidates {
		score := 0.0
		for term, weight := range candidateTerms[i] {
			if batchTerms[term] == 0 {
				continue
			}
			score += idf[term] * weight * batchTerms[term]
		}
		scores[idea.ID] = score
	}
	return scores
}

func sortByScore(candidates []Idea, scores map[string]float64) []Idea {
	out := append([]Idea(nil), candidates...)
	sort.Slice(out, func(i, j int) bool {
		if scores[out[i].ID] != scores[out[j].ID] {
			return scores[out[i].ID] > scores[out[j].ID]
		}
		return newerFirst(out[i], out[j])
	})
	return out
}

func sortByRecent(candidates []Idea) []Idea {
	out := append([]Idea(nil), candidates...)
	sort.Slice(out, func(i, j int) bool {
		return newerFirst(out[i], out[j])
	})
	return out
}

func newerFirst(a, b Idea) bool {
	aTime := activityTime(a)
	bTime := activityTime(b)
	if aTime != bTime {
		return aTime > bTime
	}
	return a.ID < b.ID
}

func activityTime(idea Idea) string {
	if idea.UpdatedAt != "" {
		return idea.UpdatedAt
	}
	return idea.CreatedAt
}

func linkDegrees(candidates []Idea, batchIDs map[string]bool, links []Link) map[string]int {
	candidateIDs := make(map[string]bool, len(candidates))
	for _, idea := range candidates {
		candidateIDs[idea.ID] = true
	}
	degrees := map[string]int{}
	for _, link := range links {
		if link.State == LinkRejected {
			continue
		}
		countLinkEnd(degrees, candidateIDs, batchIDs, link.AID, link.BID)
		countLinkEnd(degrees, candidateIDs, batchIDs, link.BID, link.AID)
	}
	return degrees
}

func countLinkEnd(degrees map[string]int, candidateIDs, batchIDs map[string]bool, endpoint, other string) {
	if !candidateIDs[endpoint] {
		return
	}
	if !candidateIDs[other] && !batchIDs[other] {
		return
	}
	degrees[endpoint]++
}

func sortByDegree(candidates []Idea, degrees map[string]int) []Idea {
	out := append([]Idea(nil), candidates...)
	sort.Slice(out, func(i, j int) bool {
		if degrees[out[i].ID] != degrees[out[j].ID] {
			return degrees[out[i].ID] > degrees[out[j].ID]
		}
		return newerFirst(out[i], out[j])
	})
	return out
}
