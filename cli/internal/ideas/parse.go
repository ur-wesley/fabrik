package ideas

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode"
)

var (
	errInvalidAnswer = errors.New("ideas: invalid AI answer JSON")
	errNoKnownIdea   = errors.New("ideas: AI answer names no known idea")
)

// aliasPattern finds prompt aliases that slipped into text meant for the user.
var aliasPattern = regexp.MustCompile(`\b[nc][0-9]+\b`)

type answerDoc struct {
	Results []answerResult `json:"results"`
}

type answerResult struct {
	ID       string       `json:"id"`
	Label    string       `json:"label"`
	Concepts []string     `json:"concepts"`
	Tags     []string     `json:"tags"`
	Links    []answerLink `json:"links"`
	Question string       `json:"question"`
}

type answerLink struct {
	ID       string   `json:"id"`
	Relation Relation `json:"relation"`
	Reason   string   `json:"reason"`
}

// ParseAnswer validates one AI answer for the given prompt input. It accepts a
// bare or fenced JSON object. Malformed JSON or an answer without any known
// batch idea is an error; invalid links, duplicates and overflow are dropped.
func ParseAnswer(raw string, in PromptInput) ([]Enrichment, error) {
	object, err := extractJSONObject(raw)
	if err != nil {
		return nil, err
	}
	var doc answerDoc
	if unmarshalErr := json.Unmarshal([]byte(object), &doc); unmarshalErr != nil {
		return nil, errInvalidAnswer
	}

	aliases := buildAliases(in)
	replaceAliases(doc.Results, aliases)
	existing := existingPairs(in.Links)
	seenPairs := make(map[string]bool, len(existing))
	answered := map[string]bool{}
	out := make([]Enrichment, 0, len(doc.Results))
	for _, result := range doc.Results {
		idea, known := knownBatchIdea(aliases, result.ID)
		if !known || answered[idea.ID] {
			continue
		}
		answered[idea.ID] = true
		out = append(out, buildEnrichment(idea, result, aliases, existing, seenPairs))
	}
	if len(out) == 0 {
		return nil, errNoKnownIdea
	}
	return out, nil
}

// replaceAliases swaps aliases in reasons and questions for the quoted name of
// the idea they stand for.
func replaceAliases(results []answerResult, aliases promptAliases) {
	names := make(map[string]string, len(aliases.byAlias))
	for alias, idea := range aliases.byAlias {
		names[alias] = idea.Label
		if idea.Label == "" {
			names[alias] = limitWords(idea.Body, MaxLabelWords)
		}
	}
	for _, result := range results {
		if label := limitWords(result.Label, MaxLabelWords); label != "" {
			names[result.ID] = label
		}
	}
	readable := func(text string) string {
		return aliasPattern.ReplaceAllStringFunc(text, func(alias string) string {
			if _, known := aliases.byAlias[alias]; !known {
				return alias
			}
			return "\"" + names[alias] + "\""
		})
	}
	for i := range results {
		results[i].Question = readable(results[i].Question)
		for j := range results[i].Links {
			results[i].Links[j].Reason = readable(results[i].Links[j].Reason)
		}
	}
}

func knownBatchIdea(aliases promptAliases, alias string) (Idea, bool) {
	idea, ok := aliases.byAlias[alias]
	if !ok || aliases.batchByID[idea.ID] != alias {
		return Idea{}, false
	}
	return idea, true
}

func buildEnrichment(idea Idea, result answerResult, aliases promptAliases, existing, seenPairs map[string]bool) Enrichment {
	e := Enrichment{
		IdeaID:   idea.ID,
		Revision: idea.Revision,
		Label:    limitWords(result.Label, MaxLabelWords),
		Question: limitRunes(normalizeParagraph(result.Question), MaxQuestionRunes),
		Concepts: cleanConcepts(result.Concepts),
		Tags:     cleanTags(result.Tags),
	}
	for _, link := range result.Links {
		if len(e.Links) >= MaxOpenLinksPerIdea {
			break
		}
		suggestion, ok := buildLinkSuggestion(idea.ID, link, aliases, existing, seenPairs)
		if !ok {
			continue
		}
		e.Links = append(e.Links, suggestion)
	}
	return e
}

func buildLinkSuggestion(ideaID string, link answerLink, aliases promptAliases, existing, seenPairs map[string]bool) (LinkSuggestion, bool) {
	target, ok := aliases.byAlias[link.ID]
	if !ok || target.ID == ideaID || !validRelation(link.Relation) {
		return LinkSuggestion{}, false
	}
	reason := limitRunes(normalizeParagraph(link.Reason), MaxReasonRunes)
	if reason == "" {
		return LinkSuggestion{}, false
	}
	key := pairKey(ideaID, target.ID)
	if existing[key] || seenPairs[key] {
		return LinkSuggestion{}, false
	}
	seenPairs[key] = true
	return LinkSuggestion{TargetID: target.ID, Relation: link.Relation, Reason: reason}, true
}

func validRelation(relation Relation) bool {
	switch relation {
	case RelationBuildsOn, RelationSameProblem, RelationContradicts:
		return true
	default:
		return false
	}
}

func cleanConcepts(raw []string) []string {
	out := make([]string, 0, MaxConcepts)
	seen := map[string]bool{}
	for _, concept := range raw {
		if len(out) >= MaxConcepts {
			break
		}
		clean := normalizeParagraph(concept)
		key := strings.ToLower(clean)
		if clean == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, clean)
	}
	return out
}

func cleanTags(raw []string) []string {
	out := make([]string, 0, MaxTagsPerIdea)
	seen := map[string]bool{}
	for _, rawTag := range raw {
		if len(out) >= MaxTagsPerIdea {
			break
		}
		tag := NormalizeTag(rawTag)
		if tag == "" || seen[tag] {
			continue
		}
		seen[tag] = true
		out = append(out, tag)
	}
	return out
}

func limitWords(raw string, max int) string {
	fields := strings.Fields(raw)
	if len(fields) <= max {
		return strings.Join(fields, " ")
	}
	return strings.Join(fields[:max], " ")
}

func normalizeParagraph(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func limitRunes(text string, max int) string {
	runes := []rune(text)
	if len(runes) <= max {
		return text
	}
	cut := runes[:max]
	for i := len(cut) - 1; i >= 0; i-- {
		if unicode.IsSpace(cut[i]) {
			return strings.TrimSpace(string(cut[:i]))
		}
	}
	return string(cut)
}

func existingPairs(links []Link) map[string]bool {
	out := make(map[string]bool, len(links))
	for _, link := range links {
		out[pairKey(link.AID, link.BID)] = true
	}
	return out
}

func pairKey(a, b string) string {
	if a > b {
		a, b = b, a
	}
	return a + "\x00" + b
}

func extractJSONObject(raw string) (string, error) {
	text := strings.TrimSpace(raw)
	if strings.HasPrefix(text, "```") {
		nl := strings.IndexByte(text, '\n')
		if nl < 0 {
			return "", errInvalidAnswer
		}
		text = text[nl+1:]
		if end := strings.LastIndex(text, "```"); end >= 0 {
			text = text[:end]
		}
		text = strings.TrimSpace(text)
	}
	start := strings.IndexByte(text, '{')
	end := strings.LastIndexByte(text, '}')
	if start < 0 || end < start {
		return "", errInvalidAnswer
	}
	return text[start : end+1], nil
}
