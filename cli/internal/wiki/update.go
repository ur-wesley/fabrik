package wiki

import (
	"crypto/sha256"
	"encoding/hex"
)

// reanchorMaxChangedLines is the most changed lines (across all of a page's files) a page can absorb
// through deterministic re-anchoring before an AI edit is needed.
const reanchorMaxChangedLines = 30

// PageUpdateInput is everything ClassifyPageUpdate needs to pick a tier for one page.
type PageUpdateInput struct {
	Fresh            bool // --fresh: always a full rewrite
	AIBuild          bool // this build uses an AI synthesizer
	PrevIsAI         bool // the previous page body came from an AI generator
	HasPrevBody      bool // a previous page body exists on disk
	HandEdited       bool // the file on disk differs from the body the last build wrote
	SnapshotsMissing bool // a needed source snapshot is absent, so the diffs are incomplete
	Changes          []FileChange
	PrevBody         string // current page content, used to find cited line ranges
}

// ClassifyPageUpdate picks how an update-mode build refreshes a page.
func ClassifyPageUpdate(in PageUpdateInput) UpdateTier {
	if in.Fresh || !in.HasPrevBody {
		return TierWrite
	}
	if in.AIBuild && !in.PrevIsAI && !in.HandEdited {
		return TierWrite
	}
	if len(in.Changes) == 0 {
		return TierReuse
	}
	if !in.AIBuild {
		// A deterministic build never replaces a previous body; it can only shift citations.
		return TierReanchor
	}
	if in.SnapshotsMissing {
		return TierEdit
	}
	total := 0
	for _, c := range in.Changes {
		if c.Added || c.Deleted || c.Substantial || c.Binary || len(c.Hunks) == 0 {
			return TierEdit
		}
		total += c.ChangedLines
	}
	if total > reanchorMaxChangedLines {
		return TierEdit
	}
	cited := CitedRanges(in.PrevBody)
	for _, c := range in.Changes {
		if hunksOverlapCited(c.Hunks, cited[c.Path]) {
			return TierEdit
		}
	}
	return TierReanchor
}

// hunksOverlapCited reports whether any hunk's old range intersects a cited range. A pure insertion
// counts as the single old line at its start.
func hunksOverlapCited(hunks []Hunk, ranges [][2]int) bool {
	for _, h := range hunks {
		lo, hi := h.OldStart, h.OldStart+max(h.OldLines, 1)-1
		for _, r := range ranges {
			if lo <= r[1] && r[0] <= hi {
				return true
			}
		}
	}
	return false
}

// BodyHash is the sha256 hex digest of a written page body.
func BodyHash(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}
