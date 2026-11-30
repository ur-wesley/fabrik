package gitdiff

import "time"

const (
	diffTimeout      = 10 * time.Second
	commitTimeout    = 2 * time.Minute
	networkTimeout   = 2 * time.Minute
	maxDiffBytes     = 2 * 1024 * 1024
	maxFilePairBytes = 512 * 1024
	maxUntracked     = 50
)

// FileStat summarizes one changed file in a diff snapshot.
type FileStat struct {
	Path      string `json:"path"`
	OldPath   string `json:"old_path,omitempty"`
	Status    string `json:"status"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Staged    bool   `json:"staged"`
	Binary    bool   `json:"binary"`
}

// Snapshot carries the full unified diff plus per-file stats.
type Snapshot struct {
	Scope     string     `json:"scope"`
	BaseRef   string     `json:"base_ref,omitempty"`
	RawDiff   string     `json:"raw_diff"`
	Files     []FileStat `json:"files"`
	TotalAdds int        `json:"total_adds"`
	TotalDels int        `json:"total_dels"`
	Truncated bool       `json:"truncated"`
}

// FilePair carries old and new full file contents for context expansion.
type FilePair struct {
	Path       string `json:"path"`
	OldContent string `json:"old_content"`
	NewContent string `json:"new_content"`
	Binary     bool   `json:"binary"`
	TooLarge   bool   `json:"too_large"`
}

// Service inspects diffs and performs staging/patch operations on git repos.
type Service struct{}

// NewService constructs a gitdiff Service.
func NewService() *Service {
	return &Service{}
}
