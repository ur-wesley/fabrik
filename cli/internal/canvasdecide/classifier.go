// Package canvasdecide implements the D01 Type-1/Type-2 classifier for the
// global thinking-canvas sidecar (spec canvas-global-sidecar.md, section 4).
//
// Classification is local-only: it reads the linked repo's
// <repo>/.fabrik/graph.db when present and never touches issues. Virtual
// projects (empty repoPath) always use the heuristic path.
package canvasdecide

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// Reversibility values stored on canvas_decisions.
const (
	Type1 = "type1"
	Type2 = "type2"
)

// Classification is the detailed D01 result. Reasons are human-readable and
// deterministic; Signals carries the machine-readable breakdown for
// signals_json storage by later D02/commit steps.
type Classification struct {
	Reversibility string         `json:"reversibility"`
	Confidence    int            `json:"confidence"`
	Reasons       []string       `json:"reasons"`
	Signals       map[string]any `json:"signals"`
}

// ClassifyThought classifies a thought as type1 (one-way door) or type2
// (two-way door) and returns reversibility, confidence (0..100), and reasons.
func ClassifyThought(thought canvasstore.Thought, repoPath string) (string, int, []string) {
	c := ClassifyDetailed(thought, repoPath)
	return c.Reversibility, c.Confidence, c.Reasons
}

// ClassifyDetailed runs the same classification and additionally reports signals.
func ClassifyDetailed(thought canvasstore.Thought, repoPath string) Classification {
	return ClassifyWithConfig(thought, repoPath, canvasstore.DefaultCanvasConfig().Classifier)
}

// ClassifyWithConfig runs D01 using configurable thresholds and keyword lists.
func ClassifyWithConfig(thought canvasstore.Thought, repoPath string, cfg canvasstore.LocalClassifierConfig) Classification {
	paths, symbols := parseFileRefs(thought.FileRefsJSON)
	lower := strings.ToLower(strings.TrimSpace(thought.Title + "\n" + thought.Body))
	t1hits := matchedKeywords(lower, cfg.Type1Keywords)
	t2hits := matchedKeywords(lower, cfg.Type2Keywords)
	migrationPaths := migrationRefsWithPatterns(paths, cfg.MigrationPathPatterns)
	virtual := strings.TrimSpace(repoPath) == ""

	signals := map[string]any{
		"virtual":              virtual,
		"grounded":             false,
		"touches_god_node":     false,
		"god_ids":              []string{},
		"communities_crossed":  0,
		"impacted_symbols":     0,
		"touches_public_route": false,
		"route_handlers":       []string{},
		"touches_migration":    len(migrationPaths) > 0,
		"migration_paths":      migrationPaths,
		"heuristic_type1":      t1hits,
		"heuristic_type2":      t2hits,
	}

	heuristicType1 := len(t1hits) > 0 || len(migrationPaths) > 0
	if virtual {
		return classifyHeuristicResult(heuristicType1, heuristicConfidence(true, false), 65,
			virtualReasons(heuristicType1, t1hits, migrationPaths, t2hits), signals)
	}

	dbPath := filepath.Join(strings.TrimSpace(repoPath), ".fabrik", "graph.db")
	if _, err := os.Stat(dbPath); err != nil {
		return classifyHeuristicResult(heuristicType1, 70, 60,
			ungroundedReasons(heuristicType1, dbPath, t1hits, migrationPaths), signals)
	}

	sig, ok := groundedSignals(strings.TrimSpace(repoPath), paths, symbols)
	if !ok {
		reasons := append([]string{"graph.db unreadable; heuristic only"}, heuristicReasons(heuristicType1, t1hits, migrationPaths)...)
		return classifyHeuristicResult(heuristicType1, 70, 60, reasons, signals)
	}

	return classifyFromGraphSignals(sig, cfg, t1hits, t2hits, migrationPaths, signals)
}

func classifyHeuristicResult(isType1 bool, t1Conf, t2Conf int, reasons []string, signals map[string]any) Classification {
	if isType1 {
		return Classification{Reversibility: Type1, Confidence: t1Conf, Reasons: reasons, Signals: signals}
	}
	return Classification{Reversibility: Type2, Confidence: t2Conf, Reasons: reasons, Signals: signals}
}

func classifyFromGraphSignals(
	sig groundedSig,
	cfg canvasstore.LocalClassifierConfig,
	t1hits, t2hits, migrationPaths []string,
	signals map[string]any,
) Classification {
	signals["grounded"] = true
	signals["touches_god_node"] = sig.touchesGod
	signals["god_ids"] = sig.godIDs
	signals["communities_crossed"] = sig.communities
	signals["impacted_symbols"] = sig.impacted
	signals["touches_public_route"] = sig.touchesRoute
	signals["route_handlers"] = sig.routeIDs

	commTh := cfg.GraphCommunitiesThreshold
	if commTh <= 0 {
		commTh = 3
	}
	impTh := cfg.GraphImpactedThreshold
	if impTh <= 0 {
		impTh = 25
	}

	var triggers []string
	if sig.touchesGod {
		triggers = append(triggers, "god-node touched: "+strings.Join(sig.godIDs, ", "))
	}
	if sig.communities >= commTh {
		triggers = append(triggers, "crosses "+strconv.Itoa(sig.communities)+" communities (impact depth-3)")
	}
	if sig.touchesRoute {
		triggers = append(triggers, "touches public route handler: "+strings.Join(sig.routeIDs, ", "))
	}
	if len(migrationPaths) > 0 {
		triggers = append(triggers, "schema/migration file touched: "+strings.Join(migrationPaths, ", "))
	}
	if sig.impacted >= impTh {
		triggers = append(triggers, "large blast radius: "+strconv.Itoa(sig.impacted)+" impacted symbols (depth-3)")
	}

	if len(triggers) > 0 {
		conf := min(95, 85+3*(len(triggers)-1))
		reasons := append([]string{}, triggers...)
		if len(t1hits) > 0 {
			reasons = append(reasons, "heuristic type-1 keywords: "+strings.Join(t1hits, ", "))
		}
		return Classification{Reversibility: Type1, Confidence: conf, Reasons: reasons, Signals: signals}
	}

	if len(t1hits) > 0 {
		reasons := []string{"graph depth-3 shows no god-node/route/multi-community signals"}
		reasons = append(reasons, heuristicReasons(true, t1hits, migrationPaths)...)
		return Classification{Reversibility: Type1, Confidence: 75, Reasons: reasons, Signals: signals}
	}

	reasons := []string{
		"graph depth-3: no god-node/route/migration touches; " +
			strconv.Itoa(sig.communities) + " communities, " + strconv.Itoa(sig.impacted) + " impacted symbols",
	}
	if len(t2hits) > 0 {
		reasons = append(reasons, "heuristic type-2 wording: "+strings.Join(t2hits, ", "))
	} else {
		reasons = append(reasons, "no irreversible signals")
	}
	return Classification{Reversibility: Type2, Confidence: 75, Reasons: reasons, Signals: signals}
}

var type1Keywords = []string{
	"schema", "migrat", "auth", "public api", "api-break",
	"api break", "breaking change", "breaking", "security", ".sql",
}

var type2Keywords = []string{
	"layout", "refactor", "css", "button", "color", "colour",
	"copy", "typo", "frontend", "style", "theme", "ui",
}
