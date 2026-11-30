package wiki

// Hunk is one `@@ -OldStart,OldLines +NewStart,NewLines @@` range of a unified diff.
type Hunk struct {
	OldStart, OldLines, NewStart, NewLines int
}

// FileChange describes how one cited source file changed since the last build.
type FileChange struct {
	Path         string
	Diff         string // unified diff text (possibly truncated); empty when Binary or no snapshot was available
	Hunks        []Hunk
	Added        bool
	Deleted      bool
	Binary       bool
	Substantial  bool // too large to send as a diff; the writer must re-read the file
	ChangedLines int
}

// UpdateTier is how an update-mode build refreshes one page.
type UpdateTier string

const (
	TierReuse    UpdateTier = "reuse"    // sources and page unchanged
	TierReanchor UpdateTier = "reanchor" // shift citation line numbers, no AI
	TierEdit     UpdateTier = "edit"     // AI edits the current page from diffs
	TierWrite    UpdateTier = "write"    // full synthesis
)
