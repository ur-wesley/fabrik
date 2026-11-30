package codegraph

// SmartProcess is one process block inside a smart answer group.
type SmartProcess struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
}

// SmartCommunity is the community block inside a smart answer group.
type SmartCommunity struct {
	ID    int    `json:"id"`
	Label string `json:"label"`
}

// SmartNode is one matched symbol inside a smart answer group.
type SmartNode struct {
	ID        string  `json:"id"`
	Kind      string  `json:"kind"`
	Path      string  `json:"path"`
	Line      int     `json:"line"`
	Sig       string  `json:"sig,omitempty"`
	Why       string  `json:"why"`
	PR        float64 `json:"pr"`
	Community int     `json:"community,omitempty"`
}

// SmartGroup is one process/community answer block of `graph smart`.
type SmartGroup struct {
	Process   *SmartProcess  `json:"process"`
	Community SmartCommunity `json:"community"`
	Nodes     []SmartNode    `json:"nodes"`
}

// SmartExtra carries the grouped answer of `graph smart`.
type SmartExtra struct {
	Groups    []SmartGroup      `json:"groups"`
	Snippets  map[string]string `json:"snippets,omitempty"`
	StaleWarn bool              `json:"stale_warn,omitempty"`
}

// SmartResult is the `fabrik graph smart --json` result.
type SmartResult struct {
	Q      string        `json:"q"`
	Nodes  []CompactNode `json:"nodes"`
	Edges  []EdgeTuple   `json:"edges"`
	Extra  SmartExtra    `json:"extra"`
	Budget TrimBudget    `json:"budget"`
}

// C360Community carries the context360 symbol's community top members.
type C360Community struct {
	ID      int           `json:"id"`
	Label   string        `json:"label"`
	Size    int           `json:"size"`
	Members []CompactNode `json:"members"`
}

// C360Process is one process the context360 symbol participates in.
type C360Process struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
}

// C360Route is one route bound to the context360 symbol.
type C360Route struct {
	Method    string `json:"method"`
	Pattern   string `json:"pattern"`
	Framework string `json:"framework"`
}

// C360Extra is the symbol bundle of `graph context360`.
type C360Extra struct {
	File      []CompactNode     `json:"file"`
	Callers   []CompactNode     `json:"callers"`
	Callees   []CompactNode     `json:"callees"`
	Imports   []string          `json:"imports"`
	Community *C360Community    `json:"community,omitempty"`
	Processes []C360Process     `json:"processes"`
	Routes    []C360Route       `json:"routes"`
	Snippets  map[string]string `json:"snippets,omitempty"`
	StaleWarn bool              `json:"stale_warn,omitempty"`
}

// C360Result is the `fabrik graph context360 --json` result.
type C360Result struct {
	Symbol GraphFullNode `json:"symbol"`
	Nodes  []CompactNode `json:"nodes"`
	Edges  []EdgeTuple   `json:"edges"`
	Extra  C360Extra     `json:"extra"`
	Budget TrimBudget    `json:"budget"`
}

// ImpactNode is one depth-grouped blast-radius row of `graph impact`.
type ImpactNode struct {
	ID   string  `json:"id"`
	Kind string  `json:"kind"`
	Path string  `json:"path"`
	Line int     `json:"line"`
	Sig  string  `json:"sig,omitempty"`
	Amb  int     `json:"amb,omitempty"`
	PR   float64 `json:"pr,omitempty"`
}

// ImpactDepth is one depth bucket of `graph impact`.
type ImpactDepth struct {
	Depth int          `json:"depth"`
	Count int          `json:"count"`
	Nodes []ImpactNode `json:"nodes"`
}

// ImpactExtra carries the depth-grouped blast radius of `graph impact`.
type ImpactExtra struct {
	Depths    []ImpactDepth `json:"depths"`
	ViaHub    []ImpactNode  `json:"via_hub"`
	StaleWarn bool          `json:"stale_warn,omitempty"`
}

// ImpactResult is the `fabrik graph impact --json` result.
type ImpactResult struct {
	Symbol string        `json:"symbol"`
	Total  int           `json:"total"`
	Nodes  []CompactNode `json:"nodes"`
	Edges  []EdgeTuple   `json:"edges"`
	Extra  ImpactExtra   `json:"extra"`
	Budget TrimBudget    `json:"budget"`
}

// TraceHop records the edge kind + confidence of one directed path step.
type TraceHop struct {
	Kind string `json:"kind"`
	Conf string `json:"conf"`
}

// TraceStep is one node step of a `graph trace` chain.
type TraceStep struct {
	Node CompactNode `json:"node"`
	Via  *TraceHop   `json:"via,omitempty"`
}

// TraceNearest is the fallback of `graph trace` when no path exists.
type TraceNearest struct {
	Node     CompactNode `json:"node"`
	Distance int         `json:"distance"`
}

// TraceExtra carries the path chains of `graph trace`.
type TraceExtra struct {
	Found     bool          `json:"found"`
	Chain     []TraceStep   `json:"chain,omitempty"`
	Alt       []TraceStep   `json:"alt,omitempty"`
	Nearest   *TraceNearest `json:"nearest,omitempty"`
	StaleWarn bool          `json:"stale_warn,omitempty"`
}

// TraceResult is the `fabrik graph trace --json` result.
type TraceResult struct {
	Nodes  []CompactNode `json:"nodes"`
	Edges  []EdgeTuple   `json:"edges"`
	Extra  TraceExtra    `json:"extra"`
	Budget TrimBudget    `json:"budget"`
}

// DetectProcess is one process touched by `graph detect-changes`.
type DetectProcess struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
}

// DetectCommunity is one community touched by `graph detect-changes`.
type DetectCommunity struct {
	ID    int    `json:"id"`
	Label string `json:"label"`
}

// DetectExtra maps a git diff onto symbols + processes + communities.
type DetectExtra struct {
	Files       []string          `json:"files"`
	Symbols     []CompactNode     `json:"symbols"`
	Processes   []DetectProcess   `json:"processes"`
	Communities []DetectCommunity `json:"communities"`
	StaleWarn   bool              `json:"stale_warn,omitempty"`
}

// DetectChangesResult is the `fabrik graph detect-changes --json` result.
type DetectChangesResult struct {
	Ref    string        `json:"ref"`
	Nodes  []CompactNode `json:"nodes"`
	Edges  []EdgeTuple   `json:"edges"`
	Extra  DetectExtra   `json:"extra"`
	Budget TrimBudget    `json:"budget"`
}

// RenameOccurrence is one dry-run hit of `graph rename`.
type RenameOccurrence struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Conf string `json:"conf"`
	Amb  int    `json:"amb,omitempty"`
}

// RenameExtra is the dry-run rename plan of `graph rename`.
type RenameExtra struct {
	Symbol       string             `json:"symbol"`
	FilesTouched int                `json:"files_touched"`
	Occurrences  []RenameOccurrence `json:"occurrences"`
	Refused      string             `json:"refused,omitempty"`
	Callers      []CompactNode      `json:"callers,omitempty"`
	StaleWarn    bool               `json:"stale_warn,omitempty"`
}

// RenameResult is the `fabrik graph rename --json` result.
type RenameResult struct {
	Nodes  []CompactNode `json:"nodes"`
	Edges  []EdgeTuple   `json:"edges"`
	Extra  RenameExtra   `json:"extra"`
	Budget TrimBudget    `json:"budget"`
}

// RouteRow is one route of `graph route-map`.
type RouteRow struct {
	Method    string `json:"method"`
	Pattern   string `json:"pattern"`
	Handler   string `json:"handler"`
	Framework string `json:"framework"`
	Process   string `json:"process,omitempty"`
}

// RouteExtra carries the route rows of `graph route-map`.
type RouteExtra struct {
	Routes    []RouteRow `json:"routes"`
	Hint      string     `json:"hint,omitempty"`
	StaleWarn bool       `json:"stale_warn,omitempty"`
}

// RouteMapResult is the `fabrik graph route-map --json` result.
type RouteMapResult struct {
	Nodes  []CompactNode `json:"nodes"`
	Edges  []EdgeTuple   `json:"edges"`
	Extra  RouteExtra    `json:"extra"`
	Budget TrimBudget    `json:"budget"`
}

// CypherExtra carries the query, rows, and limit of `graph cypher`.
type CypherExtra struct {
	Query     string           `json:"query"`
	Rows      []map[string]any `json:"rows"`
	Limit     int              `json:"limit"`
	StaleWarn bool             `json:"stale_warn,omitempty"`
}

// CypherResult is the `fabrik graph cypher --json` result.
type CypherResult struct {
	Nodes  []CompactNode `json:"nodes"`
	Edges  []EdgeTuple   `json:"edges"`
	Extra  CypherExtra   `json:"extra"`
	Budget TrimBudget    `json:"budget"`
}

// GodEntry is one flagged hub of `graph god-nodes`.
type GodEntry struct {
	ID        string  `json:"id"`
	PR        float64 `json:"pr"`
	In        int     `json:"in"`
	Out       int     `json:"out"`
	Community int     `json:"community,omitempty"`
	Reason    string  `json:"reason"`
}

// GodsExtra carries the flagged hubs of `graph god-nodes`.
type GodsExtra struct {
	Gods      []GodEntry `json:"gods"`
	StaleWarn bool       `json:"stale_warn,omitempty"`
}

// GodsResult is the `fabrik graph god-nodes --json` result.
type GodsResult struct {
	Nodes  []CompactNode `json:"nodes"`
	Edges  []EdgeTuple   `json:"edges"`
	Extra  GodsExtra     `json:"extra"`
	Budget TrimBudget    `json:"budget"`
}

// SnapshotNode is a node in the whole-repo snapshot.
type SnapshotNode struct {
	ID   string  `json:"id"`
	Name string  `json:"name,omitempty"`
	Kind string  `json:"kind"`
	Path string  `json:"path,omitempty"`
	Line int     `json:"line,omitempty"`
	Lang string  `json:"lang,omitempty"`
	Comm int     `json:"comm,omitempty"`
	PR   float64 `json:"pr,omitempty"`
	God  int     `json:"god,omitempty"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

// SnapshotEdge is an edge in the whole-repo snapshot.
type SnapshotEdge struct {
	Src  string `json:"src"`
	Dst  string `json:"dst"`
	Kind string `json:"kind"`
	Conf string `json:"conf,omitempty"`
}

// SnapshotCommunity is a community cluster in the whole-repo snapshot.
type SnapshotCommunity struct {
	ID    int     `json:"id"`
	Label string  `json:"label"`
	Size  int     `json:"size"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}

// SnapshotProcess is a process flow in the whole-repo snapshot.
type SnapshotProcess struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Entry string `json:"entry"`
	Label string `json:"label"`
}

// SnapshotStats summarizes whole-repo snapshot counts.
type SnapshotStats struct {
	Nodes         int `json:"nodes"`
	Edges         int `json:"edges"`
	Communities   int `json:"communities"`
	Processes     int `json:"processes"`
	FilteredEdges int `json:"filtered_edges,omitempty"`
}

// SnapshotResult is the `fabrik graph snapshot --json` payload.
type SnapshotResult struct {
	Nodes       []SnapshotNode      `json:"nodes"`
	Edges       []SnapshotEdge      `json:"edges"`
	Communities []SnapshotCommunity `json:"communities"`
	Processes   []SnapshotProcess   `json:"processes"`
	Stats       SnapshotStats       `json:"stats"`
	ElapsedMs   int                 `json:"elapsed_ms"`
}
