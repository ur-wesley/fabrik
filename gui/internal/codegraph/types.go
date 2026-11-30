package codegraph

// CompactNode is the shared --json node row for every v3 read tool.
type CompactNode struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Path string `json:"path"`
	Line int    `json:"line"`
	Sig  string `json:"sig,omitempty"`
}

// EdgeTuple is the shared --json edge row: [src, dst, kind].
type EdgeTuple [3]string

// TrimBudget is the token-budget envelope returned by graph read tools.
type TrimBudget struct {
	Asked   int  `json:"asked"`
	UsedEst int  `json:"used_est"`
	Trimmed bool `json:"trimmed"`
}

// GraphFullNode is the full symbol row used for context360's symbol field.
type GraphFullNode struct {
	ID        string  `json:"id"`
	Kind      string  `json:"kind"`
	Name      string  `json:"name"`
	Path      string  `json:"path"`
	Signature string  `json:"signature,omitempty"`
	Lang      string  `json:"lang"`
	Line      int     `json:"line"`
	Endline   int     `json:"endline,omitempty"`
	Doc       string  `json:"doc,omitempty"`
	Community int     `json:"community,omitempty"`
	Pagerank  float64 `json:"pagerank,omitempty"`
	Godnode   int     `json:"godnode,omitempty"`
}

// GraphStatus is the `fabrik graph status --json` result (v3).
type GraphStatus struct {
	Indexed       bool   `json:"indexed"`
	SchemaVersion int    `json:"schema_version,omitempty"`
	NeedsFresh    bool   `json:"needs_fresh,omitempty"`
	Files         int    `json:"files,omitempty"`
	Symbols       int    `json:"symbols,omitempty"`
	Edges         int    `json:"edges,omitempty"`
	FTSOk         bool   `json:"fts_ok,omitempty"`
	StaleFiles    int    `json:"stale_files,omitempty"`
	Stale         bool   `json:"stale,omitempty"`
	LastBuildAt   string `json:"last_build,omitempty"`
	Communities   int    `json:"communities,omitempty"`
	Processes     int    `json:"processes,omitempty"`
}

// LangStats carries per-language build counters.
type LangStats struct {
	Files           int `json:"files"`
	Symbols         int `json:"symbols"`
	Edges           int `json:"edges"`
	UnresolvedCalls int `json:"unresolved_calls"`
	AmbiguousEdges  int `json:"ambiguous_edges"`
}

// BuildResult is the `fabrik graph build --json` result (v3).
type BuildResult struct {
	Files           int                   `json:"files"`
	Parsed          int                   `json:"parsed"`
	Skipped         int                   `json:"skipped"`
	Nodes           int                   `json:"nodes"`
	Edges           int                   `json:"edges"`
	UnresolvedCalls int                   `json:"unresolved_calls"`
	AmbiguousEdges  int                   `json:"ambiguous_edges"`
	Langs           map[string]*LangStats `json:"langs,omitempty"`
	Warns           []string              `json:"warns,omitempty"`
	Fresh           bool                  `json:"fresh,omitempty"`
	Full            bool                  `json:"full,omitempty"`
	Jobs            int                   `json:"jobs,omitempty"`
}

// RepairResult is the `fabrik graph repair-fts --json` result.
type RepairResult struct {
	Symbols     int  `json:"symbols"`
	FTSRows     int  `json:"fts_rows"`
	TrigramRows int  `json:"trigram_rows"`
	Repaired    bool `json:"repaired"`
}

// BuildCheckResult is the parsed `fabrik graph build --check --json` payload.
type BuildCheckResult struct {
	Stale      []string `json:"stale"`
	StaleFiles int      `json:"stale_files"`
}
