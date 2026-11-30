package flowcatalog

import (
	"fmt"
	"regexp"
	"strings"
)

var validSlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// ValidateSlug verifies that slug is a safe, single-segment workflow identifier.
func ValidateSlug(slug string) error {
	trimmed := strings.TrimSpace(slug)
	if trimmed == "" {
		return fmt.Errorf("workflow slug is required")
	}
	if !validSlugRe.MatchString(trimmed) {
		return fmt.Errorf("invalid workflow slug %q (must match ^[a-z0-9][a-z0-9_-]*$)", slug)
	}
	return nil
}

// NodePorts defines the input and output port names for a workflow node kind.
type NodePorts struct {
	Inputs  []string `json:"inputs"`
	Outputs []string `json:"outputs"`
}

// PortsForKind returns valid input and output ports for a node kind.
func PortsForKind(kind string) NodePorts {
	var inputs []string
	if !strings.HasPrefix(strings.TrimSpace(kind), "trigger.") {
		inputs = []string{"in"}
	}
	switch strings.TrimSpace(kind) {
	case "control.quality_gate":
		return NodePorts{Inputs: inputs, Outputs: []string{"pass", "fail"}}
	case "control.human_cta":
		return NodePorts{Inputs: inputs, Outputs: []string{"approve", "review"}}
	case "control.condition":
		return NodePorts{Inputs: inputs, Outputs: []string{"true", "false"}}
	default:
		return NodePorts{Inputs: inputs, Outputs: []string{"out"}}
	}
}

// ValidationIssue describes an error or warning in a workflow blueprint.
type ValidationIssue struct {
	Severity string `json:"severity"` // "error" | "warning"
	Code     string `json:"code"`
	NodeID   string `json:"node_id,omitempty"`
	EdgeID   string `json:"edge_id,omitempty"`
	Message  string `json:"message"`
}

// ValidationReport summarizes blueprint validation checks.
type ValidationReport struct {
	Errors   []ValidationIssue `json:"errors"`
	Warnings []ValidationIssue `json:"warnings"`
	Valid    bool              `json:"valid"`
}

func (r *ValidationReport) addError(code, nodeID, edgeID, msg string) {
	r.Errors = append(r.Errors, ValidationIssue{
		Severity: "error",
		Code:     code,
		NodeID:   nodeID,
		EdgeID:   edgeID,
		Message:  msg,
	})
}

func (r *ValidationReport) addWarning(code, nodeID, edgeID, msg string) {
	r.Warnings = append(r.Warnings, ValidationIssue{
		Severity: "warning",
		Code:     code,
		NodeID:   nodeID,
		EdgeID:   edgeID,
		Message:  msg,
	})
}

// ValidateDefinition verifies workflow metadata, nodes, ports, config, and forward DAG acyclicity.
func ValidateDefinition(def PresetDefinition) ValidationReport {
	var rep ValidationReport

	if strings.TrimSpace(def.Slug) == "" {
		rep.addError("missing_slug", "", "", "Workflow slug is required")
	} else if err := ValidateSlug(def.Slug); err != nil {
		rep.addError("invalid_slug", "", "", err.Error())
	}
	if strings.TrimSpace(def.Title) == "" {
		rep.addError("missing_title", "", "", "Workflow title is required")
	}
	if len(def.Nodes) == 0 {
		rep.addError("empty_nodes", "", "", "Workflow must have at least one node")
		rep.Valid = false
		return rep
	}

	nodesByID := validateNodes(def.Nodes, &rep)
	validateEdges(def.Edges, nodesByID, &rep)
	validateForwardDAG(def.Nodes, def.Edges, nodesByID, &rep)

	rep.Valid = len(rep.Errors) == 0
	return rep
}

func validateNodes(nodes []PresetNode, rep *ValidationReport) map[string]PresetNode {
	byID := make(map[string]PresetNode, len(nodes))
	hasTrigger := false
	for _, n := range nodes {
		id := strings.TrimSpace(n.ID)
		if id == "" {
			rep.addError("empty_node_id", "", "", "Node is missing an id")
			continue
		}
		if _, dup := byID[id]; dup {
			rep.addError("duplicate_node_id", id, "", fmt.Sprintf("Duplicate node id %q", id))
			continue
		}
		byID[id] = n

		kind := strings.TrimSpace(n.Kind)
		if kind == "" {
			rep.addError("missing_node_kind", id, "", fmt.Sprintf("Node %q is missing kind", id))
			continue
		}
		if strings.HasPrefix(kind, "trigger.") {
			hasTrigger = true
		}
		if strings.HasPrefix(kind, "subagent.subagent.") {
			rep.addError("double_subagent_prefix", id, "", fmt.Sprintf("Node %q has invalid double-prefixed kind %q", id, kind))
		}
		validateNodeConfig(n, rep)
	}
	if !hasTrigger {
		rep.addWarning("no_trigger", "", "", "Workflow has no trigger.* node; add a Manual or Ready Issue trigger")
	}
	return byID
}

func validateNodeConfig(n PresetNode, rep *ValidationReport) {
	kind := strings.TrimSpace(n.Kind)
	switch kind {
	case "connector.app_cli":
		if strings.TrimSpace(cfgString(n.Config, "command")) == "" {
			rep.addError("missing_command", n.ID, "", fmt.Sprintf("Node %q (%s) requires config.command", n.ID, kind))
		}
	case "connector.mcp_tool":
		if strings.TrimSpace(cfgString(n.Config, "server")) == "" || strings.TrimSpace(cfgString(n.Config, "tool")) == "" {
			rep.addError("missing_mcp_target", n.ID, "",
				fmt.Sprintf("Node %q (%s) requires config.server and config.tool", n.ID, kind))
		}
	case "connector.http_request":
		if strings.TrimSpace(cfgString(n.Config, "url")) == "" {
			rep.addError("missing_url", n.ID, "", fmt.Sprintf("Node %q (%s) requires config.url", n.ID, kind))
		}
	case "connector.cross_repo":
		if strings.TrimSpace(cfgString(n.Config, "repo_path")) == "" {
			rep.addError("missing_repo_path", n.ID, "", fmt.Sprintf("Node %q (%s) requires config.repo_path", n.ID, kind))
		}
	case "sandbox.unkernel":
		if strings.TrimSpace(cfgString(n.Config, "command")) == "" {
			rep.addError("missing_sandbox_command", n.ID, "", fmt.Sprintf("Node %q (%s) requires config.command", n.ID, kind))
		}
	}
}

func validateEdges(edges []PresetEdge, byID map[string]PresetNode, rep *ValidationReport) {
	seen := make(map[string]bool, len(edges))
	for _, e := range edges {
		eid := strings.TrimSpace(e.ID)
		if eid != "" {
			if seen[eid] {
				rep.addError("duplicate_edge_id", "", eid, fmt.Sprintf("Duplicate edge id %q", eid))
			}
			seen[eid] = true
		}
		if strings.TrimSpace(e.From) == "" || strings.TrimSpace(e.To) == "" {
			rep.addError("incomplete_edge", "", eid, "Edge must specify both from and to node ids")
			continue
		}
		if e.From == e.To {
			rep.addError("self_loop_edge", e.From, eid, fmt.Sprintf("Edge %q cannot connect node %q to itself", eid, e.From))
			continue
		}
		fromNode, okFrom := byID[e.From]
		if !okFrom {
			rep.addError("dangling_edge_from", e.From, eid,
				fmt.Sprintf("Edge %q references missing source node %q", eid, e.From))
		}
		toNode, okTo := byID[e.To]
		if !okTo {
			rep.addError("dangling_edge_to", e.To, eid, fmt.Sprintf("Edge %q references missing target node %q", eid, e.To))
		}
		if okFrom {
			fromPort := strings.TrimSpace(e.FromPort)
			if fromPort == "" {
				fromPort = "out"
			}
			if !containsString(PortsForKind(fromNode.Kind).Outputs, fromPort) {
				rep.addError("invalid_from_port", e.From, eid,
					fmt.Sprintf("Edge %q uses unknown output port %q on %s", eid, fromPort, fromNode.Kind))
			}
		}
		if okTo {
			toPort := strings.TrimSpace(e.ToPort)
			if toPort == "" {
				toPort = "in"
			}
			if !containsString(PortsForKind(toNode.Kind).Inputs, toPort) {
				rep.addError("invalid_to_port", e.To, eid,
					fmt.Sprintf("Edge %q targets unsupported input port %q on %s", eid, toPort, toNode.Kind))
			}
		}
	}
}

func validateForwardDAG(nodes []PresetNode, edges []PresetEdge, byID map[string]PresetNode, rep *ValidationReport) {
	indeg := make(map[string]int, len(byID))
	adj := make(map[string][]string, len(byID))
	inCount := make(map[string]int, len(byID))
	outCount := make(map[string]int, len(byID))
	for id := range byID {
		indeg[id] = 0
	}
	for _, e := range edges {
		if _, ok := byID[e.From]; !ok {
			continue
		}
		if _, ok := byID[e.To]; !ok {
			continue
		}
		inCount[e.To]++
		outCount[e.From]++
		if e.FromPort == "fail" || e.FromPort == "review" {
			continue
		}
		adj[e.From] = append(adj[e.From], e.To)
		indeg[e.To]++
	}
	var q []string
	for id, d := range indeg {
		if d == 0 {
			q = append(q, id)
		}
	}
	visited := 0
	for len(q) > 0 {
		cur := q[0]
		q = q[1:]
		visited++
		for _, nxt := range adj[cur] {
			indeg[nxt]--
			if indeg[nxt] == 0 {
				q = append(q, nxt)
			}
		}
	}
	if visited != len(byID) {
		rep.addError("cycle", "", "", "Workflow forward graph contains a cycle outside fail/review retry branches")
	}
	if len(nodes) > 1 {
		for _, n := range nodes {
			if _, ok := byID[n.ID]; !ok {
				continue
			}
			if inCount[n.ID] == 0 && outCount[n.ID] == 0 {
				rep.addWarning("disconnected_node", n.ID, "", fmt.Sprintf("Node %q is disconnected from the flow", n.ID))
			}
		}
	}
}

func cfgString(cfg map[string]any, key string) string {
	if cfg == nil {
		return ""
	}
	s, ok := cfg[key].(string)
	if !ok {
		return ""
	}
	return s
}

func containsString(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}
