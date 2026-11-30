package canvasthink

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

const (
	clusterColumnDX = 360.0
	clusterRowDY    = 220.0
	sortGridDX      = 280.0
	sortGridDY      = 220.0
)

// Cluster is a labeled group of thoughts (display-only, never stored).
type Cluster struct {
	Label      string   `json:"label"`
	ThoughtIDs []string `json:"thought_ids"`
}

// ClusterSuggestion is a provider-proposed grouping.
type ClusterSuggestion struct {
	Label      string   `json:"label"`
	ThoughtIDs []string `json:"thought_ids"`
}

//nolint:gochecknoglobals // static keyword stopword set for clustering.
var clusterStopwords = map[string]bool{
	"with": true, "from": true, "that": true, "this": true, "into": true,
	"your": true, "have": true, "more": true, "will": true, "what": true,
	"when": true, "then": true, "than": true, "them": true, "they": true,
	"about": true, "should": true, "could": true, "would": true, "there": true,
	"their": true, "which": true, "board": true, "thought": true,
}

func firstKeyword(title, body string) string {
	for _, w := range strings.FieldsFunc(strings.ToLower(title+" "+body),
		func(r rune) bool { return r < 'a' || r > 'z' }) {
		if len(w) >= 4 && !clusterStopwords[w] {
			return w
		}
	}
	return ""
}

func groupThoughts(thoughts []canvasstore.Thought) []Cluster {
	byKey := map[string]*Cluster{}
	var order []string
	for _, th := range thoughts {
		key := th.Kind
		label := th.Kind
		if kw := firstKeyword(th.Title, th.Body); kw != "" {
			key += "|" + kw
			label += ": " + kw
		}
		c, ok := byKey[key]
		if !ok {
			c = &Cluster{Label: label}
			byKey[key] = c
			order = append(order, key)
		}
		c.ThoughtIDs = append(c.ThoughtIDs, th.ID)
	}
	out := make([]Cluster, 0, len(byKey))
	for _, k := range order {
		out = append(out, *byKey[k])
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Label < out[j].Label })
	return out
}

func applyClusterLayout(ctx context.Context, clusters []Cluster) ([]canvasstore.Position, error) {
	patch := make([]canvasstore.Position, 0)
	for i, c := range clusters {
		for j, id := range c.ThoughtIDs {
			pos, err := canvasstore.SetPosition(ctx, id, float64(i)*clusterColumnDX, float64(j)*clusterRowDY)
			if err != nil {
				return nil, err
			}
			patch = append(patch, pos)
		}
	}
	return patch, nil
}

// ClusterThoughts groups a board's thoughts by kind/keyword and applies layout.
func ClusterThoughts(ctx context.Context, boardID string) ([]Cluster, []canvasstore.Position, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return nil, nil, fmt.Errorf("fabrik: board id is required")
	}
	thoughts, err := canvasstore.ListThoughts(ctx, boardID)
	if err != nil {
		return nil, nil, err
	}
	clusters := groupThoughts(thoughts)
	if len(clusters) == 0 {
		return []Cluster{}, []canvasstore.Position{}, nil
	}
	patch, err := applyClusterLayout(ctx, clusters)
	if err != nil {
		return nil, nil, err
	}
	return clusters, patch, nil
}

// SuggestClusters asks an ACP provider for cluster labels and merge hints WITHOUT writing anything.
func SuggestClusters(
	ctx context.Context,
	p canvasacp.ACPProvider,
	boardID, model, instruction string,
) ([]ClusterSuggestion, error) {
	if p == nil {
		return nil, fmt.Errorf("fabrik: ACP provider is required")
	}
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return nil, fmt.Errorf("fabrik: board id is required")
	}
	model = strings.TrimSpace(model)
	if model == "" {
		return nil, fmt.Errorf("fabrik: model is required")
	}
	thoughts, err := canvasstore.ListThoughts(ctx, boardID)
	if err != nil {
		return nil, err
	}
	if len(thoughts) == 0 {
		return []ClusterSuggestion{}, nil
	}
	local := groupThoughts(thoughts)
	known := map[string]bool{}
	for _, th := range thoughts {
		known[th.ID] = true
	}
	sess, err := p.StartSession(ctx, boardID, model, nil)
	if err != nil {
		return nil, err
	}
	msg := strings.TrimSpace(instruction)
	if msg == "" {
		msg = fmt.Sprintf("propose cluster labels for %d thoughts", len(thoughts))
	}
	ch, err := p.Send(ctx, sess, msg)
	if err != nil {
		return nil, err
	}
	events, err := collectEvents(ctx, ch)
	if err != nil {
		return nil, err
	}
	return applyClusterEventHints(local, known, events)
}

func applyClusterEventHints(
	local []Cluster,
	known map[string]bool,
	events []canvasacp.PatchEvent,
) ([]ClusterSuggestion, error) {
	out := make([]ClusterSuggestion, len(local))
	for i, c := range local {
		out[i] = ClusterSuggestion{Label: c.Label, ThoughtIDs: append([]string(nil), c.ThoughtIDs...)}
	}
	labelIdx := 0
	merge := map[string]string{}
	for _, ev := range events {
		switch ev.Op {
		case canvasacp.PatchOpCreate:
			if err := ev.Validate(); err != nil {
				return nil, err
			}
			var s splitSuggestion
			if err := json.Unmarshal(ev.Payload, &s); err != nil {
				return nil, fmt.Errorf("fabrik: invalid cluster label payload: %w", err)
			}
			if strings.TrimSpace(s.Title) != "" && labelIdx < len(out) {
				out[labelIdx].Label = strings.TrimSpace(s.Title)
				labelIdx++
			}
		case canvasacp.PatchOpLink:
			if err := ev.Validate(); err != nil {
				return nil, err
			}
			var l linkSuggestion
			if err := json.Unmarshal(ev.Payload, &l); err != nil {
				continue
			}
			from, to := strings.TrimSpace(l.From), strings.TrimSpace(l.To)
			if known[from] && known[to] && from != to {
				merge[to] = from
			}
		case canvasacp.PatchOpSplit, canvasacp.PatchOpMerge, canvasacp.PatchOpMove,
			canvasacp.PatchOpUpdate, canvasacp.PatchOpDelete,
			canvasacp.PatchOpBranch, canvasacp.PatchOpCluster, canvasacp.PatchOpSort:
			// Not cluster hints; ignore.
		}
	}
	if len(merge) > 0 {
		out = mergeClusters(out, merge)
	}
	return out, nil
}

type linkSuggestion struct {
	From string `json:"from"`
	To   string `json:"to"`
	Kind string `json:"kind"`
}

func mergeClusters(in []ClusterSuggestion, merge map[string]string) []ClusterSuggestion {
	owner := map[string]int{}
	for i, c := range in {
		for _, id := range c.ThoughtIDs {
			owner[id] = i
		}
	}
	keep := make([]bool, len(in))
	for i := range keep {
		keep[i] = true
	}
	for to, from := range merge {
		fi, ok1 := owner[from]
		ti, ok2 := owner[to]
		if !ok1 || !ok2 || fi == ti {
			continue
		}
		in[fi].ThoughtIDs = append(in[fi].ThoughtIDs, to)
		rest := in[ti].ThoughtIDs[:0:0]
		for _, id := range in[ti].ThoughtIDs {
			if id != to {
				rest = append(rest, id)
			}
		}
		in[ti].ThoughtIDs = rest
		if len(rest) == 0 {
			keep[ti] = false
		}
		for _, id := range in[fi].ThoughtIDs {
			owner[id] = fi
		}
	}
	out := make([]ClusterSuggestion, 0, len(in))
	for i, c := range in {
		if keep[i] && len(c.ThoughtIDs) > 0 {
			out = append(out, c)
		}
	}
	return out
}

// ClusterThoughtsWithProvider applies provider-suggested clusters locally.
func ClusterThoughtsWithProvider(
	ctx context.Context,
	boardID string,
	p canvasacp.ACPProvider,
	model, instruction string,
) ([]ClusterSuggestion, []canvasstore.Position, error) {
	suggestions, err := SuggestClusters(ctx, p, boardID, model, instruction)
	if err != nil {
		return nil, nil, err
	}
	boardID = strings.TrimSpace(boardID)
	thoughts, err := canvasstore.ListThoughts(ctx, boardID)
	if err != nil {
		return nil, nil, err
	}
	known := map[string]bool{}
	for _, th := range thoughts {
		known[th.ID] = true
	}
	clusters := make([]Cluster, 0, len(suggestions))
	for _, s := range suggestions {
		c := Cluster{Label: s.Label}
		for _, id := range s.ThoughtIDs {
			if !known[id] {
				return nil, nil, fmt.Errorf("fabrik: suggested thought %s is not on board %s", id, boardID)
			}
			c.ThoughtIDs = append(c.ThoughtIDs, id)
		}
		if len(c.ThoughtIDs) > 0 {
			clusters = append(clusters, c)
		}
	}
	patch, err := applyClusterLayout(ctx, clusters)
	if err != nil {
		return nil, nil, err
	}
	return suggestions, patch, nil
}
