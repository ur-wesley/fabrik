// Package ideas holds the pure rules of the Ideas map: matching sheet paragraphs
// to stored ideas, choosing AI context, and parsing AI answers. It does no I/O.
package ideas

import "time"

// Limits and timings of the Ideas feature. They are starting values, kept in one place for tuning.
const (
	LocalTagQuiet = 3 * time.Second // pause before known tags are matched locally
	AIQuiet       = 5 * time.Second // pause before finished ideas go to the AI

	MaxBatch          = 10  // ideas per AI call
	MaxContext        = 80  // other ideas sent as context
	MaxContextSimilar = 40  // of MaxContext: most similar
	MaxContextRecent  = 20  // of MaxContext: most recently updated
	MaxContextLinked  = 20  // of MaxContext: most connected
	MaxExcerptRunes   = 120 // body excerpt per context idea
	MaxTagContext     = 60  // existing tags sent to the AI

	MinWordsForAI       = 3
	MaxAttempts         = 3
	MaxTagsPerIdea      = 3
	MaxConcepts         = 6
	MaxLabelWords       = 5
	MaxOpenLinksPerIdea = 2 // open suggestions, counted on both ends
	MaxReasonRunes      = 160
	MaxQuestionRunes    = 200

	PurgeAfter = 30 * 24 * time.Hour
)

// AIStatus is the background-processing state of an idea's current revision.
type AIStatus string

// AI processing states.
const (
	AIPending AIStatus = "pending"
	AIDone    AIStatus = "done"
	AIFailed  AIStatus = "failed"
)

// TagSource says who assigned a tag.
type TagSource string

// Tag sources.
const (
	TagUser TagSource = "user"
	TagAI   TagSource = "ai"
)

// LinkState is the lifecycle state of a connection. Rejected pairs are never suggested again.
type LinkState string

// Link states.
const (
	LinkOwn       LinkState = "own"
	LinkSuggested LinkState = "suggested"
	LinkRejected  LinkState = "rejected"
)

// Relation says why two ideas belong together.
type Relation string

// Relations the AI may name. A user-drawn link has an empty relation.
const (
	RelationBuildsOn    Relation = "builds_on"
	RelationSameProblem Relation = "same_problem"
	RelationContradicts Relation = "contradicts"
)

// Tag is one label on an idea. Name is trimmed and lower-case.
type Tag struct {
	Name   string    `json:"name"`
	Source TagSource `json:"source"`
}

// Idea is one paragraph of a sheet and one node of the map.
type Idea struct {
	ID           string   `json:"id"`
	SheetID      string   `json:"sheet_id"`
	Body         string   `json:"body"`
	Label        string   `json:"label"`
	Question     string   `json:"question"`
	PromotedKind string   `json:"promoted_kind"`
	PromotedRef  string   `json:"promoted_ref"`
	AIStatus     AIStatus `json:"ai_status"`
	// AIProvider and AIModel answered last for this idea; empty before that.
	AIProvider string   `json:"ai_provider"`
	AIModel    string   `json:"ai_model"`
	VisitedAt  string   `json:"visited_at"`
	CreatedAt  string   `json:"created_at"`
	UpdatedAt  string   `json:"updated_at"`
	X          *float64 `json:"x"`
	Y          *float64 `json:"y"`
	Tags       []Tag    `json:"tags"`
	Concepts   []string `json:"-"`
	Position   int      `json:"position"`
	Revision   int      `json:"revision"`
	Private    bool     `json:"private"`
	Pinned     bool     `json:"pinned"`
}

// Link is an undirected connection with AID < BID.
type Link struct {
	AID      string    `json:"a_id"`
	BID      string    `json:"b_id"`
	State    LinkState `json:"state"`
	Relation Relation  `json:"relation"`
	Reason   string    `json:"reason"`
}

// Snapshot is everything the map shows: live ideas and their non-rejected links.
type Snapshot struct {
	Ideas []Idea `json:"ideas"`
	Links []Link `json:"links"`
}

// Paragraph is one block of sheet text as written by the user.
type Paragraph struct {
	Body    string `json:"body"`
	Private bool   `json:"private"`
}

// SaveSheetInput saves a whole sheet. An empty SheetID creates one; BaseRevision guards against stale writes.
type SaveSheetInput struct {
	SheetID      string      `json:"sheet_id"`
	Paragraphs   []Paragraph `json:"paragraphs"`
	BaseRevision int         `json:"base_revision"`
}

// Sheet is one writing session: its live ideas in reading order.
type Sheet struct {
	ID       string `json:"id"`
	Ideas    []Idea `json:"ideas"`
	Revision int    `json:"revision"`
}

// Position places an idea on the map. Pinned marks a manual move that Rearrange must keep.
type Position struct {
	ID     string  `json:"id"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Pinned bool    `json:"pinned"`
}

// Settings are the user's choices for background AI. Nothing is sent before NoticeSeen.
type Settings struct {
	Provider   string `json:"provider"`
	Model      string `json:"model"`
	DailyLimit int    `json:"daily_limit"`
	AIEnabled  bool   `json:"ai_enabled"`
	NoticeSeen bool   `json:"notice_seen"`
	// AutoNudges offers questions and directions as soon as an idea is selected.
	AutoNudges bool `json:"auto_nudges"`
}

// Enrichment is one validated AI answer for one idea revision.
type Enrichment struct {
	IdeaID   string
	Provider string
	Model    string
	Label    string
	Question string
	Concepts []string
	Tags     []string
	Links    []LinkSuggestion
	Revision int
}

// LinkSuggestion is a validated connection proposed by the AI.
type LinkSuggestion struct {
	TargetID string
	Relation Relation
	Reason   string
}
