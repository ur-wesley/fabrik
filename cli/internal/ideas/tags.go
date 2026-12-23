package ideas

import (
	"strings"
	"unicode"
)

// NormalizeTag trims a tag, drops leading '#', collapses whitespace and
// lower-cases it with Unicode rules.
func NormalizeTag(raw string) string {
	s := strings.TrimSpace(raw)
	for strings.HasPrefix(s, "#") {
		s = strings.TrimSpace(strings.TrimPrefix(s, "#"))
	}
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// VisibleTags filters the tags of every idea: user tags always stay, an AI tag
// only shows when at least two distinct ideas carry the same name.
func VisibleTags(all map[string][]Tag) map[string][]Tag {
	counts := aiTagIdeaCounts(all)
	out := make(map[string][]Tag, len(all))
	for ideaID, tags := range all {
		visible := make([]Tag, 0, len(tags))
		seen := map[string]bool{}
		for _, tag := range tags {
			name := NormalizeTag(tag.Name)
			if name == "" || seen[name] {
				continue
			}
			if tag.Source == TagAI && counts[name] < 2 {
				continue
			}
			seen[name] = true
			visible = append(visible, Tag{Name: name, Source: tag.Source})
		}
		out[ideaID] = visible
	}
	return out
}

func aiTagIdeaCounts(all map[string][]Tag) map[string]int {
	counts := map[string]int{}
	for _, tags := range all {
		onIdea := map[string]bool{}
		for _, tag := range tags {
			name := NormalizeTag(tag.Name)
			if name != "" {
				onIdea[name] = true
			}
		}
		for name := range onIdea {
			counts[name]++
		}
	}
	return counts
}

// MatchKnownTags returns the visible known tags whose whole word or phrase
// appears in the body, in the order given, capped at MaxTagsPerIdea.
func MatchKnownTags(body string, known []string) []string {
	words := foldWords(body)
	out := make([]string, 0, MaxTagsPerIdea)
	seen := map[string]bool{}
	for _, raw := range known {
		if len(out) >= MaxTagsPerIdea {
			break
		}
		tag := NormalizeTag(raw)
		if tag == "" || seen[tag] {
			continue
		}
		tagWords := foldWords(tag)
		if len(tagWords) == 0 || !containsPhrase(words, tagWords) {
			continue
		}
		seen[tag] = true
		out = append(out, tag)
	}
	return out
}

func containsPhrase(words, phrase []string) bool {
	if len(phrase) > len(words) {
		return false
	}
	for start := 0; start+len(phrase) <= len(words); start++ {
		if equalSlice(words[start:start+len(phrase)], phrase) {
			return true
		}
	}
	return false
}

func equalSlice(a, b []string) bool {
	for i := range b {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Tokenize splits text into folded lower-case letter/digit tokens, drops small
// German and English stopwords and removes duplicates.
func Tokenize(text string) []string {
	words := foldWords(text)
	out := make([]string, 0, len(words))
	seen := map[string]bool{}
	for _, word := range words {
		if stopwords[word] || seen[word] {
			continue
		}
		seen[word] = true
		out = append(out, word)
	}
	return out
}

// foldWords lower-cases text, decomposes common Latin accents to ASCII and
// keeps runs of letters/digits as words.
func foldWords(text string) []string {
	var words []string
	var current strings.Builder
	for _, r := range text {
		for _, folded := range foldRune(r) {
			if unicode.IsLetter(folded) || unicode.IsDigit(folded) {
				current.WriteRune(folded)
				continue
			}
			if current.Len() > 0 {
				words = append(words, current.String())
				current.Reset()
			}
		}
	}
	if current.Len() > 0 {
		words = append(words, current.String())
	}
	return words
}

func foldRune(r rune) []rune {
	if unicode.Is(unicode.Mn, r) {
		return nil
	}
	lower := unicode.ToLower(r)
	if expanded, ok := expansions[lower]; ok {
		return []rune(expanded)
	}
	if base, ok := accents[lower]; ok {
		return []rune{base}
	}
	return []rune{lower}
}

// expansions holds one-to-many lower-case folds for letters without a single
// base rune.
var expansions = map[rune]string{ //nolint:gochecknoglobals // read-only table.
	'ß': "ss",
	'æ': "ae",
	'œ': "oe",
	'ø': "o",
}

// accents holds Latin-1 and common Latin Extended letters mapped to their base.
var accents = map[rune]rune{ //nolint:gochecknoglobals // read-only table.
	'à': 'a', 'á': 'a', 'â': 'a', 'ã': 'a', 'ä': 'a', 'å': 'a',
	'è': 'e', 'é': 'e', 'ê': 'e', 'ë': 'e',
	'ì': 'i', 'í': 'i', 'î': 'i', 'ï': 'i',
	'ò': 'o', 'ó': 'o', 'ô': 'o', 'õ': 'o', 'ö': 'o',
	'ù': 'u', 'ú': 'u', 'û': 'u', 'ü': 'u',
	'ñ': 'n', 'ç': 'c', 'ý': 'y', 'ÿ': 'y',
}

// stopwords is a deliberately small list to keep content words. Entries are folded like foldWords output.
var stopwords = map[string]bool{ //nolint:gochecknoglobals // read-only table.
	"der": true, "die": true, "das": true, "den": true, "dem": true, "des": true,
	"ein": true, "eine": true, "einen": true, "einem": true, "einer": true, "eines": true,
	"und": true, "oder": true, "aber": true, "nicht": true, "kein": true, "keine": true,
	"ist": true, "sind": true, "war": true, "waren": true, "wird": true, "werden": true,
	"mit": true, "von": true, "zu": true, "zur": true, "zum": true, "im": true,
	"in": true, "am": true, "an": true, "auf": true, "aus": true, "bei": true,
	"fur": true, "vor": true, "nach": true, "wie": true, "was": true, "wer": true,
	"wo": true, "ich": true, "du": true, "er": true, "sie": true, "es": true,
	"wir": true, "ihr": true, "man": true, "auch": true, "nur": true, "noch": true,
	"schon": true, "sehr": true, "dass": true, "als": true, "so": true, "wenn": true,
	"dann": true, "doch": true, "denn": true, "weil": true, "sich": true, "mich": true,
	"dir": true, "mir": true, "uns": true, "euch": true, "ihm": true, "ihn": true,
	"the": true, "and": true, "or": true, "but": true, "not": true, "no": true,
	"is": true, "are": true, "were": true, "be": true, "been": true,
	"with": true, "from": true, "to": true, "of": true, "on": true,
	"at": true, "for": true, "by": true, "as": true, "that": true, "this": true,
	"these": true, "those": true, "it": true, "its": true, "you": true, "your": true,
	"we": true, "they": true, "he": true, "she": true, "them": true, "do": true,
	"does": true, "did": true, "have": true, "has": true, "had": true, "will": true,
	"would": true, "can": true, "could": true, "should": true, "a": true,
}
