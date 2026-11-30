package canvasacp

import (
	"regexp"
	"strings"
)

// reasoningSuffixRE splits an ID such as "gpt-5.3-codex-low-fast" into the
// base, the level token and the optional "-fast" twin marker.
var reasoningSuffixRE = regexp.MustCompile(`(?i)^(.+?)-(minimal|low|medium|high|xhigh|max)(-fast)?$`)

var (
	zeroWidthRE = regexp.MustCompile(`[\x{200b}\x{200c}\x{200d}\x{2060}\x{feff}]`)
	fastTailRE  = regexp.MustCompile(`(?i)\s+fast$`)
	// Alternatives are ordered so "extra high" wins over "high" at the same position.
	levelTailRE = regexp.MustCompile(`(?i)\s*\(\s*(?:minimal|low|medium|extra high|x-?high|high|max)\s*\)$` +
		`|\s+(?:minimal|low|medium|extra high|x-?high|high|max)$`)
)

// cleanModelLabel removes zero-width characters and collapses whitespace.
func cleanModelLabel(s string) string {
	s = zeroWidthRE.ReplaceAllString(s, "")
	return strings.Join(strings.Fields(s), " ")
}

// familyLabelFrom strips a trailing level phrase from label, keeping a trailing
// "Fast". Falls back to the cleaned label when nothing would remain.
func familyLabelFrom(label string) string {
	s := cleanModelLabel(label)
	fast := ""
	if fastTailRE.MatchString(s) {
		s = strings.TrimSpace(fastTailRE.ReplaceAllString(s, ""))
		fast = " Fast"
	}
	base := strings.TrimSpace(levelTailRE.ReplaceAllString(s, ""))
	if base == "" {
		return cleanModelLabel(label)
	}
	return base + fast
}

// annotateReasoningVariants returns a copy of models with variant-mode reasoning
// metadata for every model whose ID carries a level token, or shares a family with
// one. Other models keep an empty ReasoningMode for the caller to decide. Labels are
// cleaned of zero-width characters and extra whitespace. Order is preserved.
func annotateReasoningVariants(models []ModelInfo) []ModelInfo {
	out := make([]ModelInfo, len(models))
	copy(out, models)

	type parsed struct {
		family   string
		level    string
		hasLevel bool
	}
	parts := make([]parsed, len(out))
	variantFamily := map[string]bool{}
	for i := range out {
		out[i].Label = cleanModelLabel(out[i].Label)
		id := strings.TrimSpace(out[i].ID)
		p := parsed{family: id}
		if sm := reasoningSuffixRE.FindStringSubmatch(id); sm != nil {
			p.hasLevel = true
			p.level = strings.ToLower(sm[2])
			p.family = sm[1] + strings.ToLower(sm[3])
			variantFamily[p.family] = true
		}
		parts[i] = p
	}

	// FamilyLabel: prefer the unsuffixed member's label, else strip the level
	// phrase from the first suffixed member.
	familyLabel := map[string]string{}
	for i, p := range parts {
		if !p.hasLevel && variantFamily[p.family] {
			familyLabel[p.family] = out[i].Label
		}
	}
	for i, p := range parts {
		if _, ok := familyLabel[p.family]; ok || !p.hasLevel {
			continue
		}
		familyLabel[p.family] = familyLabelFrom(out[i].Label)
	}

	for i, p := range parts {
		if !variantFamily[p.family] {
			continue
		}
		out[i].ReasoningMode = ReasoningModeVariant
		out[i].Family = p.family
		out[i].FamilyLabel = familyLabel[p.family]
		out[i].Reasoning = "default"
		if p.hasLevel {
			out[i].Reasoning = p.level
		}
	}
	return out
}

// finalizeCLIReasoning annotates variant families and marks every remaining model
// as ReasoningMode "none". Used for providers whose levels are baked into model IDs
// (cursor, antigravity).
func finalizeCLIReasoning(models []ModelInfo) []ModelInfo {
	out := annotateReasoningVariants(models)
	for i := range out {
		if out[i].ReasoningMode == "" {
			out[i].ReasoningMode = ReasoningModeNone
		}
	}
	return out
}
