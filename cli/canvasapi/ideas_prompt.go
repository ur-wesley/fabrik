package canvasapi

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/ideas"
)

// ideaFailureReason turns any prompt failure into a short fixed reason. Raw
// provider text is never stored because it can echo the prompt.
func ideaFailureReason(err error) string {
	switch {
	case errors.Is(err, errIdeaAITimeout), errors.Is(err, context.DeadlineExceeded):
		return ideaReasonTimedOut
	case errors.Is(err, errIdeaAIUnavailable):
		return ideaReasonUnavailable
	default:
		return ideaReasonProviderFailed
	}
}

// ideaPromptInput builds everything one AI call sees. Suggested links that
// touch a batch idea are left out: ApplyIdeaEnrichments replaces the open
// suggestions of every batch idea, and ParseAnswer would drop a new suggestion
// for any pair already listed in Links, whatever its state.
func ideaPromptInput(batch, all []ideas.Idea, links []ideas.Link) ideas.PromptInput {
	batchIDs := make(map[string]bool, len(batch))
	for _, idea := range batch {
		batchIDs[idea.ID] = true
	}
	kept := make([]ideas.Link, 0, len(links))
	for _, link := range links {
		if link.State == ideas.LinkSuggested && (batchIDs[link.AID] || batchIDs[link.BID]) {
			continue
		}
		kept = append(kept, link)
	}
	return ideas.PromptInput{
		Batch:   batch,
		Context: ideas.SelectContext(batch, all, links),
		Links:   kept,
		Tags:    ideaKnownTags(all),
	}
}

// ideaKnownTags returns the visible tag names of all live non-private ideas, most
// used first, because the prompt only takes the first ideas.MaxTagContext.
func ideaKnownTags(all []ideas.Idea) []string {
	raw := make(map[string][]ideas.Tag, len(all))
	for _, idea := range all {
		raw[idea.ID] = idea.Tags
	}
	visible := ideas.VisibleTags(raw)
	uses := map[string]int{}
	out := make([]string, 0)
	for _, tags := range visible {
		for _, tag := range tags {
			name := ideas.NormalizeTag(tag.Name)
			if name == "" {
				continue
			}
			if uses[name] == 0 {
				out = append(out, name)
			}
			uses[name]++
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if uses[out[i]] != uses[out[j]] {
			return uses[out[i]] > uses[out[j]]
		}
		return out[i] < out[j]
	})
	return out
}

// ideaSplitBatch separates ideas with enough words for the AI from those too
// short for it.
func ideaSplitBatch(pending []ideas.Idea) (eligible, ineligible []ideas.Idea) {
	for _, idea := range pending {
		if ideas.EligibleForAI(idea) {
			eligible = append(eligible, idea)
			continue
		}
		ineligible = append(ineligible, idea)
	}
	return eligible, ineligible
}

// ideaBatchLimit cuts eligible ideas to one AI call's batch size.
func ideaBatchLimit(eligible []ideas.Idea) []ideas.Idea {
	if len(eligible) <= ideas.MaxBatch {
		return eligible
	}
	return eligible[:ideas.MaxBatch]
}

// ideaIneligibleEnrichment marks a too-short idea done without changing its
// label, question, concepts or active AI tags.
func ideaIneligibleEnrichment(idea ideas.Idea) ideas.Enrichment {
	tags := make([]string, 0, len(idea.Tags))
	for _, tag := range idea.Tags {
		if tag.Source == ideas.TagAI {
			tags = append(tags, tag.Name)
		}
	}
	concepts := append([]string(nil), idea.Concepts...)
	if concepts == nil {
		concepts = []string{}
	}
	return ideas.Enrichment{
		IdeaID:   idea.ID,
		Revision: idea.Revision,
		Concepts: concepts,
		Tags:     tags,
	}
}

// freshIdeaBatch re-reads the pending ideas from the database right before a
// prompt is built, keeping only batch ideas that are still live, non-private,
// pending, due and at the same revision.
func freshIdeaBatch(ctx context.Context, now time.Time, batch []ideas.Idea) ([]ideas.Idea, error) {
	due, err := canvasstore.PendingIdeas(ctx, now, 0)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]ideas.Idea, len(due))
	for _, idea := range due {
		byID[idea.ID] = idea
	}
	out := make([]ideas.Idea, 0, len(batch))
	for _, idea := range batch {
		fresh, ok := byID[idea.ID]
		if !ok || fresh.Revision != idea.Revision || fresh.Private {
			continue
		}
		out = append(out, fresh)
	}
	return out, nil
}

// ideaHasTags reports whether every matched tag is already active on the idea.
func ideaHasTags(tags []ideas.Tag, matched []string) bool {
	have := make(map[string]bool, len(tags))
	for _, tag := range tags {
		have[ideas.NormalizeTag(tag.Name)] = true
	}
	for _, name := range matched {
		if !have[name] {
			return false
		}
	}
	return true
}

// localTagsAdded reports whether any touched idea gained a tag.
func localTagsAdded(before, after []ideas.Idea, touched map[string]bool) bool {
	counts := make(map[string]int, len(before))
	for _, idea := range before {
		if touched[idea.ID] {
			counts[idea.ID] = len(idea.Tags)
		}
	}
	for _, idea := range after {
		if touched[idea.ID] && len(idea.Tags) > counts[idea.ID] {
			return true
		}
	}
	return false
}
