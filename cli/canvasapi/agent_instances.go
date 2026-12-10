// Named agent provider instances: the bridge between Canvas config
// ACP.Instances and the canvasacp adapters that drive them.
package canvasapi

import (
	"context"
	"fmt"
	"os/exec"
	"sort"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// Built-in agent instance ids shipped with Fabrik. A default is only a
// suggestion: a stored instance with the same id always wins.
const (
	AgentInstanceVibe    = "vibe"
	AgentInstanceVibeACP = "vibe-acp"
)

// DefaultVibeModel is the model the shipped vibe instance starts on.
const DefaultVibeModel = "deepseek-v4-1-flash-1017"

// vibeCommand is the headless Mistral Vibe launch template. Placeholders are
// substituted per turn by the exec driver.
//
//nolint:gochecknoglobals // deterministic launch template, read-only by design.
var vibeCommand = []string{
	"vibe", "--auto-approve", "--trust",
	"--model", "{model}", "--thinking", "{thinking}",
	"--output", "streaming", "--workdir", "{workdir}",
	"--prompt-file", "{prompt_file}",
}

// vibeReadOnlyArgs limits a headless vibe run to read-only tools: in headless
// mode --enabled-tools disables every tool not listed (no bash, edit, write).
//
//nolint:gochecknoglobals // deterministic launch template, read-only by design.
var vibeReadOnlyArgs = []string{
	"--enabled-tools", "read_file", "--enabled-tools", "grep",
	"--enabled-tools", "web_fetch", "--enabled-tools", "web_search",
	"--enabled-tools", "todo", "--enabled-tools", "skill",
}

// agentLookPath is exec.LookPath as a variable so tests can stub PATH
// resolution for the built-in instance defaults.
//
//nolint:gochecknoglobals // test seam for PATH resolution.
var agentLookPath = exec.LookPath

// defaultAgentInstances returns the agent instances Fabrik ships with. They are
// merged at read time and never persisted automatically, so a user can delete
// or override any of them. A default is enabled only when its binary is on PATH.
func defaultAgentInstances(lookPath func(string) (string, error)) map[string]canvasstore.ProviderInstanceConfig {
	if lookPath == nil {
		lookPath = agentLookPath
	}
	found := func(name string) bool {
		_, err := lookPath(name)
		return err == nil
	}
	return map[string]canvasstore.ProviderInstanceConfig{
		AgentInstanceVibe: {
			ID:           AgentInstanceVibe,
			Driver:       canvasacp.DriverExec,
			DisplayName:  "Mistral Vibe",
			Command:      append([]string(nil), vibeCommand...),
			Output:       canvasacp.OutputJSONL,
			PromptMode:   canvasacp.PromptModeFile,
			DefaultModel: DefaultVibeModel,
			AccessArgs: map[string][]string{
				canvasstore.AccessModeReadOnly: append([]string(nil), vibeReadOnlyArgs...),
			},
			Enabled: found("vibe"),
		},
		AgentInstanceVibeACP: {
			ID:          AgentInstanceVibeACP,
			Driver:      string(canvasacp.ProviderACP),
			DisplayName: "Mistral Vibe (ACP)",
			Command:     []string{"vibe-acp"},
			Enabled:     found("vibe-acp"),
		},
	}
}

// agentInstances is the effective instance map: stored instances win over the
// shipped defaults, which fill in whatever the user has not configured.
func agentInstances(cfg canvasstore.CanvasConfig) map[string]canvasstore.ProviderInstanceConfig {
	out := defaultAgentInstances(agentLookPath)
	for id, inst := range cfg.ACP.Instances {
		clean := strings.TrimSpace(id)
		if clean == "" {
			continue
		}
		inst.ID = clean
		out[clean] = inst
	}
	return out
}

// resolveAgentInstance resolves provider to an agent instance. It accepts a
// case-insensitive instance id, an id carrying an "acp:"/"exec:" driver prefix,
// and the instance's own ID field when the map key differs.
func resolveAgentInstance(
	cfg canvasstore.CanvasConfig,
	provider string,
) (string, canvasstore.ProviderInstanceConfig, bool) {
	clean := strings.ToLower(strings.TrimSpace(provider))
	if clean == "" {
		return "", canvasstore.ProviderInstanceConfig{}, false
	}
	instances := agentInstances(cfg)
	if id, inst, ok := lookupAgentInstance(instances, clean); ok {
		return id, inst, true
	}
	prefix, rest, found := strings.Cut(clean, ":")
	if !found || (prefix != string(canvasacp.ProviderACP) && prefix != canvasacp.DriverExec) {
		return "", canvasstore.ProviderInstanceConfig{}, false
	}
	if strings.Contains(rest, ":") {
		return "", canvasstore.ProviderInstanceConfig{}, false
	}
	return lookupAgentInstance(instances, strings.TrimSpace(rest))
}

// lookupAgentInstance matches id against the map keys and the stored ID fields,
// case-insensitively. Map keys win because they are what the user typed.
func lookupAgentInstance(
	instances map[string]canvasstore.ProviderInstanceConfig,
	id string,
) (string, canvasstore.ProviderInstanceConfig, bool) {
	for key, inst := range instances {
		if strings.ToLower(strings.TrimSpace(key)) == id {
			return key, inst, true
		}
	}
	for key, inst := range instances {
		if strings.ToLower(strings.TrimSpace(inst.ID)) == id {
			return key, inst, true
		}
	}
	return "", canvasstore.ProviderInstanceConfig{}, false
}

// agentInstanceIDs lists the effective instance ids, sorted for stable output.
func agentInstanceIDs(cfg canvasstore.CanvasConfig) []string {
	instances := agentInstances(cfg)
	out := make([]string, 0, len(instances))
	for id := range instances {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// AgentInstances returns the effective agent instances — stored ones plus the
// shipped defaults — ordered by id. Callers that persist config must write only
// cfg.ACP.Instances, never this merged view.
func AgentInstances(cfg canvasstore.CanvasConfig) []canvasstore.ProviderInstanceConfig {
	instances := agentInstances(cfg)
	out := make([]canvasstore.ProviderInstanceConfig, 0, len(instances))
	for _, id := range agentInstanceIDs(cfg) {
		out = append(out, instances[id])
	}
	return out
}

// AgentInstance resolves provider (case-insensitive id, or "acp:<id>" /
// "exec:<id>") to its effective instance.
func AgentInstance(
	cfg canvasstore.CanvasConfig,
	provider string,
) (canvasstore.ProviderInstanceConfig, bool) {
	_, inst, ok := resolveAgentInstance(cfg, provider)
	return inst, ok
}

// toACPInstance converts the persisted instance shape into the adapter shape.
func toACPInstance(id string, inst canvasstore.ProviderInstanceConfig) canvasacp.ProviderInstanceConfig {
	return canvasacp.ProviderInstanceConfig{
		ID:           id,
		Driver:       inst.Driver,
		DisplayName:  inst.DisplayName,
		AccentColor:  inst.AccentColor,
		BinaryPath:   inst.BinaryPath,
		Command:      append([]string(nil), inst.Command...),
		ExtraArgs:    append([]string(nil), inst.ExtraArgs...),
		Env:          copyEnvMap(inst.Env),
		Models:       append([]string(nil), inst.Models...),
		AccessArgs:   canvasacp.CopyAccessArgs(inst.AccessArgs),
		DefaultModel: inst.DefaultModel,
		Output:       inst.Output,
		PromptMode:   inst.PromptMode,
		TimeoutSec:   inst.TimeoutSec,
		Enabled:      inst.Enabled,
	}
}

// toACPInstances converts a whole persisted instance map into the adapter shape.
func toACPInstances(
	instances map[string]canvasstore.ProviderInstanceConfig,
) map[string]canvasacp.ProviderInstanceConfig {
	out := make(map[string]canvasacp.ProviderInstanceConfig, len(instances))
	for id, inst := range instances {
		clean := strings.TrimSpace(id)
		if clean == "" {
			continue
		}
		out[clean] = toACPInstance(clean, inst)
	}
	return out
}

// copyEnvMap returns a defensive copy so adapters never mutate stored config.
func copyEnvMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// instanceAdapterOptions builds the ACP adapter options for an instance. An
// explicit Command wins over BinaryPath: Command[0] is the binary and the rest
// are extra args, which is how a user pins the exact launch argv.
func instanceAdapterOptions(
	inst canvasstore.ProviderInstanceConfig,
	cfg canvasstore.CanvasConfig,
) canvasacp.AdapterOptions {
	binary := strings.TrimSpace(inst.BinaryPath)
	extra := append([]string(nil), inst.ExtraArgs...)
	if len(inst.Command) > 0 {
		if head := strings.TrimSpace(inst.Command[0]); head != "" {
			binary = head
		}
		extra = append(append([]string(nil), inst.Command[1:]...), extra...)
	}
	return canvasacp.AdapterOptions{
		Binary:         binary,
		ExtraArgs:      extra,
		Env:            injectRTKIntoEnvMap(cfg, copyEnvMap(inst.Env)),
		TimeoutSeconds: cfg.ACP.TimeoutSeconds,
	}
}

// instanceAdapter builds the canvasacp adapter for one agent instance. The
// driver picks the implementation: "exec" runs a headless CLI per turn, "acp"
// speaks ACP over stdio, and the built-in driver names reuse their adapters
// with the instance's binary/args/env.
func instanceAdapter(
	id string,
	inst canvasstore.ProviderInstanceConfig,
	cfg canvasstore.CanvasConfig,
) (canvasacp.ACPProvider, error) {
	driver, err := canvasacp.NormalizeInstanceDriver(inst.Driver)
	if err != nil {
		return nil, err
	}
	if driver == canvasacp.DriverExec {
		return canvasacp.NewExecAdapter(id, toACPInstance(id, inst)), nil
	}
	opts := instanceAdapterOptions(inst, cfg)
	switch driver {
	case canvasacp.ProviderCursor:
		return canvasacp.NewCursorAdapterWithOptions(nil, opts), nil
	case canvasacp.ProviderAntigravity:
		return canvasacp.NewAntigravityAdapterWithOptions(nil, opts), nil
	case canvasacp.ProviderClaude:
		return canvasacp.NewClaudeAdapterWithOptions(nil, opts), nil
	case canvasacp.ProviderOpenCode:
		return canvasacp.NewOpenCodeAdapterWithOptions(nil, opts), nil
	case canvasacp.ProviderACP:
		return canvasacp.NewStdioACPAdapter(opts), nil
	}
	// Any other driver name speaks ACP over stdio.
	return canvasacp.NewStdioACPAdapter(opts), nil
}

// fakeInstanceProvider builds the FABRIK_CANVAS_FAKE stand-in for an instance:
// it reports the instance id and serves the instance's models plus the model
// the turn asked for.
func fakeInstanceProvider(
	id string,
	inst canvasstore.ProviderInstanceConfig,
	model string,
) canvasacp.ACPProvider {
	models := instanceModelInfos(inst)
	if trimModel := strings.TrimSpace(model); trimModel != "" {
		known := false
		for _, m := range models {
			if m.ID == trimModel {
				known = true
				break
			}
		}
		if !known {
			models = append(models, canvasacp.ModelInfo{ID: trimModel, Label: trimModel})
		}
	}
	return canvasacp.NewFakeProvider(canvasacp.Provider(id), models...)
}

// instanceModelInfos returns the models an instance declares: its model list,
// else its default model, else nothing (the adapter decides).
func instanceModelInfos(inst canvasstore.ProviderInstanceConfig) []canvasacp.ModelInfo {
	ids := inst.Models
	if len(ids) == 0 {
		if def := strings.TrimSpace(inst.DefaultModel); def != "" {
			ids = []string{def}
		}
	}
	out := make([]canvasacp.ModelInfo, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, raw := range ids {
		clean := strings.TrimSpace(raw)
		if clean == "" {
			continue
		}
		key := strings.ToLower(clean)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, canvasacp.ModelInfo{ID: clean, Label: clean})
	}
	return out
}

// listAgentInstanceModels lists the models of one instance: the configured
// list, else its default model, else whatever the adapter reports.
func listAgentInstanceModels(
	ctx context.Context,
	id string,
	inst canvasstore.ProviderInstanceConfig,
	cfg canvasstore.CanvasConfig,
) ([]canvasacp.ModelInfo, error) {
	if !inst.Enabled {
		return nil, fmt.Errorf("fabrik: agent instance %q is disabled in Canvas config", id)
	}
	if models := instanceModelInfos(inst); len(models) > 0 {
		return models, nil
	}
	prov, err := instanceAdapter(id, inst, cfg)
	if err != nil {
		return nil, err
	}
	probeCtx, cancel := context.WithTimeout(ctx, modelListProbeTimeout)
	defer cancel()
	return prov.ListModels(probeCtx)
}
