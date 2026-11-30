package graph

import "sort"

// Token-budget trim (spec 3.6): every read tool takes --budget (tokens,
// default 4000, max 16000) + --nodes (max node rows, default 40, max
// 200). Token estimate is bytes/4 (documented heuristic, no tokenizer
// dep). Output carries budget:{asked,used_est,trimmed}.
const (
	DefaultTokenBudget = 4000
	MaxTokenBudget     = 16000
	DefaultNodeCap     = 40
	MaxNodeCap         = 200
)

// TrimBudget is the token-budget envelope every read tool returns.
type TrimBudget struct {
	Asked    int  `json:"asked"`
	UsedEst  int  `json:"used_est"`
	Trimmed  bool `json:"trimmed"`
}

// TrimNode is one candidate row for budget trimming.
type TrimNode struct {
	ID    string
	Bytes int
	Fuzzy bool
	Score float64
	Depth int
}

// TrimNodes drops candidates to fit the token budget and node cap.
// Trim order: fuzzy seeds first, then lowest (BM25 rank + pagerank)
// blended score, then farthest BFS depth (spec 3.6). Nodes bigger than
// the whole budget are dropped. Kept nodes hold priority order.
func TrimNodes(nodes []TrimNode, budgetTokens, maxNodes int) ([]TrimNode, TrimBudget) {
	budgetTokens, maxNodes = NormReadOpts(budgetTokens, maxNodes)
	order := append([]TrimNode(nil), nodes...)
	sort.SliceStable(order, func(i, j int) bool {
		if order[i].Fuzzy != order[j].Fuzzy {
			return !order[i].Fuzzy
		}
		if order[i].Score != order[j].Score {
			return order[i].Score > order[j].Score
		}
		if order[i].Depth != order[j].Depth {
			return order[i].Depth < order[j].Depth
		}
		return order[i].ID < order[j].ID
	})
	var kept []TrimNode
	used := 0
	for _, n := range order {
		if len(kept) >= maxNodes {
			break
		}
		cost := n.Bytes / 4
		if used+cost > budgetTokens {
			continue
		}
		kept = append(kept, n)
		used += cost
	}
	if kept == nil {
		kept = []TrimNode{}
	}
	return kept, TrimBudget{Asked: budgetTokens, UsedEst: used, Trimmed: len(kept) < len(nodes)}
}
