package memory

import "encoding/json"

// Observation represents a memory observation item.
type Observation struct {
	ID        string `json:"id"`
	SessionID string `json:"session_id,omitempty"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Kind      string `json:"kind"`
	TopicKey  string `json:"topic_key,omitempty"`
	SymbolID  string `json:"symbol_id,omitempty"`
	Project   string `json:"project,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

// MemSession is the open session block inside `fabrik mem context --json`.
type MemSession struct {
	ID           string `json:"id"`
	Actor        string `json:"actor,omitempty"`
	Goal         string `json:"goal,omitempty"`
	Discoveries  string `json:"discoveries,omitempty"`
	Accomplished string `json:"accomplished,omitempty"`
	NextSteps    string `json:"next_steps,omitempty"`
	Files        string `json:"files,omitempty"`
	StartedAt    string `json:"started_at,omitempty"`
	EndedAt      string `json:"ended_at,omitempty"`
}

// MemContextStats carries totals inside `fabrik mem context --json`.
type MemContextStats struct {
	ObservationCount int      `json:"observation_count"`
	SessionCount     int      `json:"session_count"`
	Projects         []string `json:"projects"`
}

// MemKindCount is a kind label with observation totals for list chips.
type MemKindCount struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

// MemListPage is the `fabrik mem list --json` payload.
type MemListPage struct {
	Observations []Observation  `json:"observations"`
	Total        int            `json:"total"`
	SessionCount int            `json:"session_count"`
	Kinds        []MemKindCount `json:"kinds"`
}

// MemContext represents project memory context.
type MemContext struct {
	Project      string           `json:"project,omitempty"`
	Session      *MemSession      `json:"session,omitempty"`
	Observations []Observation    `json:"observations"`
	Stats        *MemContextStats `json:"stats,omitempty"`
	Recent       []Observation    `json:"recent"`
	Decisions    []Observation    `json:"decisions"`
	Patterns     []Observation    `json:"patterns"`
	TotalCount   int              `json:"total_count"`
}

// UnmarshalJSON accepts both the real CLI shape and the legacy mock shape.
func (m *MemContext) UnmarshalJSON(data []byte) error {
	type raw MemContext
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(data, &probe); err != nil {
		return err
	}
	if _, ok := probe["observations"]; !ok {
		var legacy raw
		if err := json.Unmarshal(data, &legacy); err != nil {
			return err
		}
		*m = MemContext(legacy)
		if m.Observations == nil {
			m.Observations = append(append([]Observation{}, m.Recent...), append(append([]Observation{}, m.Decisions...), m.Patterns...)...)
		}
		return nil
	}
	var wire struct {
		Session      *MemSession      `json:"session"`
		Observations []Observation    `json:"observations"`
		Stats        *MemContextStats `json:"stats"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	m.Session = wire.Session
	m.Observations = wire.Observations
	if m.Observations == nil {
		m.Observations = []Observation{}
	}
	m.Stats = wire.Stats
	m.Recent = wire.Observations
	m.Decisions = []Observation{}
	m.Patterns = []Observation{}
	for _, o := range wire.Observations {
		switch o.Kind {
		case "decision":
			m.Decisions = append(m.Decisions, o)
		case "pattern":
			m.Patterns = append(m.Patterns, o)
		}
	}
	if wire.Stats != nil {
		m.TotalCount = wire.Stats.ObservationCount
	} else {
		m.TotalCount = len(wire.Observations)
	}
	return nil
}

// MemTimeline is the `fabrik mem timeline --json` result.
type MemTimeline struct {
	ID          string        `json:"id"`
	Before      []Observation `json:"before"`
	After       []Observation `json:"after"`
	Observation *Observation  `json:"observation,omitempty"`
}

// MemStats is the `fabrik mem stats --json` result.
type MemStats struct {
	ObservationCount int      `json:"observation_count"`
	SessionCount     int      `json:"session_count"`
	Projects         []string `json:"projects"`
}

// MemCheck is the `fabrik mem check --json` result.
type MemCheck struct {
	Memory       string   `json:"memory"`
	MemoryPath   string   `json:"memory_path"`
	SchemaMemory int      `json:"schema_memory"`
	Observations int      `json:"observations"`
	Sessions     int      `json:"sessions"`
	Projects     []string `json:"projects"`
}

// MemDiagnostics bundles check + stats.
type MemDiagnostics struct {
	Check *MemCheck `json:"check,omitempty"`
	Stats *MemStats `json:"stats,omitempty"`
}
