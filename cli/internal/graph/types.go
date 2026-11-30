package graph

// Node is one graph node: file:<relpath> for files, sym:<rel>:<Qualified>
// for symbols (spec 1.2).
type Node struct {
	ID        string  `json:"id"`
	Kind      string  `json:"kind"`
	Name      string  `json:"name"`
	Path      string  `json:"path"`
	Signature string  `json:"signature,omitempty"`
	Lang      string  `json:"lang"`
	Doc       string  `json:"doc,omitempty"`
	Line      int     `json:"line"`
	Endline   int     `json:"endline,omitempty"`
	Community int     `json:"community,omitempty"`
	Pagerank  float64 `json:"pagerank,omitempty"`
	Godnode   int     `json:"godnode,omitempty"`
}

// Edge is one directed graph edge (spec 1.3).
type Edge struct {
	Src        string  `json:"src"`
	Dst        string  `json:"dst"`
	Kind       string  `json:"kind"`
	Confidence string  `json:"confidence,omitempty"`
	Weight     float64 `json:"weight,omitempty"`
	Candidates int     `json:"candidates,omitempty"`
	Line       int     `json:"line,omitempty"`
}

// CompactNode is the shared --json node row for every section-4 read tool
// (spec appendix A): {id,kind,path,line,sig}. Sig truncates to 200 chars.
type CompactNode struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Path string `json:"path"`
	Sig  string `json:"sig,omitempty"`
	Line int    `json:"line"`
}

// EdgeTuple is the shared --json edge row: [src, dst, kind].
type EdgeTuple [3]string

// ReadOpts carries the token/node budget envelope every read tool takes
// (spec 3.6): --budget tokens (default 4000, max 16000) + --nodes max node
// rows (default 40, max 200). Snip gates snippet inclusion.
type ReadOpts struct {
	Budget int
	Nodes  int
	Snip   bool
}

type StatusResult struct {
	LastBuildAt   string `json:"last_build,omitempty"`
	SchemaVersion int    `json:"schema_version,omitempty"`
	Files         int    `json:"files,omitempty"`
	Symbols       int    `json:"symbols,omitempty"`
	Edges         int    `json:"edges,omitempty"`
	StaleFiles    int    `json:"stale_files,omitempty"`
	Communities   int    `json:"communities,omitempty"`
	Processes     int    `json:"processes,omitempty"`
	Indexed       bool   `json:"indexed"`
	NeedsFresh    bool   `json:"needs_fresh,omitempty"`
	FTSOk         bool   `json:"fts_ok,omitempty"`
	Stale         bool   `json:"stale,omitempty"`
}

// SmartGroup is one process/community answer block: the matched symbols,
// their community, the process they participate in, and why each node was
// pulled in (seed | called-by-seed | calls-seed | ref).
type SmartGroup struct {
	Process   *SmartProcess  `json:"process"`
	Community SmartCommunity `json:"community"`
	Nodes     []SmartNode    `json:"nodes"`
}

type SmartProcess struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
}

type SmartCommunity struct {
	Label string `json:"label"`
	ID    int    `json:"id"`
}

type SmartNode struct {
	ID        string  `json:"id"`
	Kind      string  `json:"kind"`
	Path      string  `json:"path"`
	Sig       string  `json:"sig,omitempty"`
	Why       string  `json:"why"`
	Line      int     `json:"line"`
	PR        float64 `json:"pr"`
	Community int     `json:"community,omitempty"`
}

type SmartExtra struct {
	Snippets  map[string]string `json:"snippets,omitempty"`
	Groups    []SmartGroup      `json:"groups"`
	StaleWarn bool              `json:"stale_warn,omitempty"`
}

type SmartResult struct {
	Q      string        `json:"q"`
	Nodes  []CompactNode `json:"nodes"`
	Edges  []EdgeTuple   `json:"edges"`
	Extra  SmartExtra    `json:"extra"`
	Budget TrimBudget    `json:"budget"`
}

// C360Community carries the symbol's community with its top-5 members by
// pagerank.
type C360Community struct {
	Label   string        `json:"label"`
	Members []CompactNode `json:"members"`
	ID      int           `json:"id"`
	Size    int           `json:"size"`
}

type C360Process struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
}

type C360Route struct {
	Method    string `json:"method"`
	Pattern   string `json:"pattern"`
	Framework string `json:"framework"`
}

type C360Extra struct {
	Community *C360Community    `json:"community,omitempty"`
	Snippets  map[string]string `json:"snippets,omitempty"`
	File      []CompactNode     `json:"file"`
	Callers   []CompactNode     `json:"callers"`
	Callees   []CompactNode     `json:"callees"`
	Imports   []string          `json:"imports"`
	Processes []C360Process     `json:"processes"`
	Routes    []C360Route       `json:"routes"`
	StaleWarn bool              `json:"stale_warn,omitempty"`
}

type C360Result struct {
	Extra  C360Extra     `json:"extra"`
	Nodes  []CompactNode `json:"nodes"`
	Edges  []EdgeTuple   `json:"edges"`
	Symbol Node          `json:"symbol"`
	Budget TrimBudget    `json:"budget"`
}

// ImpactNode is one blast-radius row; Amb=1 marks nodes reached only over
// ambiguous edges.
type ImpactNode struct {
	ID   string  `json:"id"`
	Kind string  `json:"kind"`
	Path string  `json:"path"`
	Sig  string  `json:"sig,omitempty"`
	Line int     `json:"line"`
	Amb  int     `json:"amb,omitempty"`
	PR   float64 `json:"pr,omitempty"`
}

type ImpactDepth struct {
	Nodes []ImpactNode `json:"nodes"`
	Depth int          `json:"depth"`
	Count int          `json:"count"`
}

type ImpactExtra struct {
	Depths    []ImpactDepth `json:"depths"`
	ViaHub    []ImpactNode  `json:"via_hub"`
	StaleWarn bool          `json:"stale_warn,omitempty"`
}

type ImpactResult struct {
	Symbol string        `json:"symbol"`
	Nodes  []CompactNode `json:"nodes"`
	Edges  []EdgeTuple   `json:"edges"`
	Extra  ImpactExtra   `json:"extra"`
	Budget TrimBudget    `json:"budget"`
	Total  int           `json:"total"`
}

// TraceHop records the edge kind + confidence of one directed path step.
type TraceHop struct {
	Kind string `json:"kind"`
	Conf string `json:"conf"`
}

type TraceStep struct {
	Via  *TraceHop   `json:"via,omitempty"`
	Node CompactNode `json:"node"`
}

type TraceNearest struct {
	Node     CompactNode `json:"node"`
	Distance int         `json:"distance"`
}

type TraceExtra struct {
	Nearest   *TraceNearest `json:"nearest,omitempty"`
	Chain     []TraceStep   `json:"chain,omitempty"`
	Alt       []TraceStep   `json:"alt,omitempty"`
	Found     bool          `json:"found"`
	StaleWarn bool          `json:"stale_warn,omitempty"`
}

type TraceResult struct {
	Nodes  []CompactNode `json:"nodes"`
	Edges  []EdgeTuple   `json:"edges"`
	Extra  TraceExtra    `json:"extra"`
	Budget TrimBudget    `json:"budget"`
}

type DetectProcess struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
}

type DetectCommunity struct {
	Label string `json:"label"`
	ID    int    `json:"id"`
}

type DetectExtra struct {
	Files       []string          `json:"files"`
	Symbols     []CompactNode     `json:"symbols"`
	Processes   []DetectProcess   `json:"processes"`
	Communities []DetectCommunity `json:"communities"`
	StaleWarn   bool              `json:"stale_warn,omitempty"`
}

type DetectChangesResult struct {
	Ref    string        `json:"ref"`
	Nodes  []CompactNode `json:"nodes"`
	Edges  []EdgeTuple   `json:"edges"`
	Extra  DetectExtra   `json:"extra"`
	Budget TrimBudget    `json:"budget"`
}

// RenameOccurrence is one dry-run hit: definition, edge site, route
// binding, or raw text match. Amb=1 marks ambiguous-edge hits.
type RenameOccurrence struct {
	Path string `json:"path"`
	Conf string `json:"conf"`
	Line int    `json:"line"`
	Amb  int    `json:"amb,omitempty"`
}

type RenameExtra struct {
	Symbol       string             `json:"symbol"`
	Refused      string             `json:"refused,omitempty"`
	Occurrences  []RenameOccurrence `json:"occurrences"`
	Callers      []CompactNode      `json:"callers,omitempty"`
	FilesTouched int                `json:"files_touched"`
	StaleWarn    bool               `json:"stale_warn,omitempty"`
}

type RenameResult struct {
	Nodes  []CompactNode `json:"nodes"`
	Edges  []EdgeTuple   `json:"edges"`
	Extra  RenameExtra   `json:"extra"`
	Budget TrimBudget    `json:"budget"`
}

type RouteRow struct {
	Method    string `json:"method"`
	Pattern   string `json:"pattern"`
	Handler   string `json:"handler"`
	Framework string `json:"framework"`
	Process   string `json:"process,omitempty"`
}

type RouteExtra struct {
	Hint      string     `json:"hint,omitempty"`
	Routes    []RouteRow `json:"routes"`
	StaleWarn bool       `json:"stale_warn,omitempty"`
}

type RouteMapResult struct {
	Nodes  []CompactNode `json:"nodes"`
	Edges  []EdgeTuple   `json:"edges"`
	Extra  RouteExtra    `json:"extra"`
	Budget TrimBudget    `json:"budget"`
}

type CypherExtra struct {
	Query     string           `json:"query"`
	Rows      []map[string]any `json:"rows"`
	Limit     int              `json:"limit"`
	StaleWarn bool             `json:"stale_warn,omitempty"`
}

type CypherResult struct {
	Nodes  []CompactNode `json:"nodes"`
	Edges  []EdgeTuple   `json:"edges"`
	Extra  CypherExtra   `json:"extra"`
	Budget TrimBudget    `json:"budget"`
}

type GodEntry struct {
	ID        string  `json:"id"`
	Reason    string  `json:"reason"`
	PR        float64 `json:"pr"`
	In        int     `json:"in"`
	Out       int     `json:"out"`
	Community int     `json:"community,omitempty"`
}

type GodsExtra struct {
	Gods      []GodEntry `json:"gods"`
	StaleWarn bool       `json:"stale_warn,omitempty"`
}

type GodsResult struct {
	Nodes  []CompactNode `json:"nodes"`
	Edges  []EdgeTuple   `json:"edges"`
	Extra  GodsExtra     `json:"extra"`
	Budget TrimBudget    `json:"budget"`
}

// BuildResult carries per-build counters (spec 2.4) plus incremental
// freshness fields (spec section 5): Full pins a capped full rebuild
// (closure > 30% of files) and Jobs records the resolved worker count.
type BuildResult struct {
	Langs           map[string]*LangStats `json:"langs,omitempty"`
	Warns           []string              `json:"warns,omitempty"`
	Files           int                   `json:"files"`
	Parsed          int                   `json:"parsed"`
	Skipped         int                   `json:"skipped"`
	Nodes           int                   `json:"nodes"`
	Edges           int                   `json:"edges"`
	UnresolvedCalls int                   `json:"unresolved_calls"`
	AmbiguousEdges  int                   `json:"ambiguous_edges"`
	Jobs            int                   `json:"jobs,omitempty"`
	Fresh           bool                  `json:"fresh,omitempty"`
	Full            bool                  `json:"full,omitempty"`
}

// LangStats carries per-language build counters (spec 2.4).
type LangStats struct {
	Files           int `json:"files"`
	Symbols         int `json:"symbols"`
	Edges           int `json:"edges"`
	UnresolvedCalls int `json:"unresolved_calls"`
	AmbiguousEdges  int `json:"ambiguous_edges"`
}
