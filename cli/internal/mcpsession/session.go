// Package mcpsession holds the per-session configuration of one MCP session.
//
// It is a leaf package on purpose: the MCP server (internal/mcpserver), the
// loopback daemon (internal/mcpdaemon), and the code that registers sessions
// on that daemon all speak this type, and none of them may depend on the
// others' heavy dependencies.
package mcpsession

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
)

// SessionConfig is the per-session configuration of one MCP session. It carries
// everything a handler would otherwise read from process globals (os.Getwd and
// the FABRIK_* environment), so a single process can serve several sessions —
// different repositories, different Canvas agent sessions — concurrently.
//
// The zero value means "fall back to the process environment": handlers only
// pin a value when one is set here.
type SessionConfig struct {
	Cwd                 string
	Tools               []string
	RawTools            string
	Trim2Mode           string
	MemoryDir           string
	CanvasDir           string
	IsMCPAgent          bool
	HostToken           string
	BoardID             string
	SessionID           string
	TurnID              string
	RepoPath            string
	ParentProvider      string
	ParentAgent         string
	AccessMode          string
	AllowedSubagents    []string
	HasAllowedSubagents bool
	SubagentModels      map[string]string
	FastModel           string
	SubagentDepth       int
	HasSubagentDepth    bool
}

// SessionConfigFromEnv builds a SessionConfig from os.Getwd and the FABRIK_*
// environment. It is what a standalone stdio server uses, so it keeps behaving
// exactly like the process-global reads the per-session config replaces.
func SessionConfigFromEnv() SessionConfig {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = ""
	}
	return SessionConfig{
		Cwd:                 cwd,
		RawTools:            strings.TrimSpace(os.Getenv("FABRIK_MCP_TOOLS")),
		Trim2Mode:           strings.TrimSpace(os.Getenv("FABRIK_TRIM2_MODE")),
		MemoryDir:           strings.TrimSpace(os.Getenv("FABRIK_MEMORY_DIR")),
		CanvasDir:           strings.TrimSpace(os.Getenv("FABRIK_CANVAS_DIR")),
		IsMCPAgent:          strings.TrimSpace(os.Getenv("FABRIK_MCP_AGENT")) == "1",
		HostToken:           strings.TrimSpace(os.Getenv("FABRIK_HOST_TOKEN")),
		BoardID:             strings.TrimSpace(os.Getenv("FABRIK_BOARD_ID")),
		SessionID:           strings.TrimSpace(os.Getenv("FABRIK_SESSION_ID")),
		TurnID:              strings.TrimSpace(os.Getenv("FABRIK_TURN_ID")),
		RepoPath:            strings.TrimSpace(os.Getenv("FABRIK_REPO_PATH")),
		ParentProvider:      strings.TrimSpace(os.Getenv("FABRIK_PARENT_PROVIDER")),
		ParentAgent:         strings.TrimSpace(os.Getenv("FABRIK_PARENT_AGENT")),
		AccessMode:          strings.TrimSpace(os.Getenv("FABRIK_ACCESS_MODE")),
		AllowedSubagents:    ParseSubagentList(os.Getenv("FABRIK_ALLOWED_SUBAGENTS")),
		HasAllowedSubagents: strings.TrimSpace(os.Getenv("FABRIK_ALLOWED_SUBAGENTS")) != "",
		SubagentModels:      ParseSubagentModels(os.Getenv("FABRIK_SUBAGENT_MODELS")),
		FastModel:           strings.TrimSpace(os.Getenv("FABRIK_FAST_SUBAGENT_MODEL")),
		SubagentDepth:       ParseSubagentDepth(os.Getenv("FABRIK_SUBAGENT_DEPTH")),
		HasSubagentDepth:    strings.TrimSpace(os.Getenv("FABRIK_SUBAGENT_DEPTH")) != "",
	}
}

// ParseSubagentList splits a comma-separated subagent allowlist.
func ParseSubagentList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		name := strings.ToLower(strings.TrimSpace(part))
		if name != "" {
			out = append(out, name)
		}
	}
	return out
}

// ParseSubagentModels parses a FABRIK_SUBAGENT_MODELS JSON object.
func ParseSubagentModels(raw string) map[string]string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var models map[string]string
	if err := json.Unmarshal([]byte(raw), &models); err != nil {
		return nil
	}
	return models
}

// ParseSubagentDepth parses FABRIK_SUBAGENT_DEPTH (default 0).
func ParseSubagentDepth(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 0 {
		return 0
	}
	return n
}
