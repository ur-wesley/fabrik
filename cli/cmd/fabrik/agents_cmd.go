// Command agents manages named agent provider instances: the Canvas config
// ACP.Instances entries that tell Fabrik which CLI drives a turn and how to
// launch it ("exec" runs a headless CLI per turn, "acp" speaks ACP over stdio).
package main

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// agentsLookPath resolves an instance binary on PATH; tests stub it.
//
//nolint:gochecknoglobals // test seam for PATH resolution.
var agentsLookPath = exec.LookPath

func newAgentsCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "agents",
		Short: "Named agent provider instances (exec/acp drivers)",
		Long: `Named agent provider instances stored in the global Canvas config (ACP.Instances).

Next: fabrik agents list`,
	}
	root.PersistentFlags().Bool("json", false, "machine-readable JSON output")
	root.AddCommand(newAgentsListCmd(), newAgentsAddCmd(), newAgentsRemoveCmd(), newAgentsCheckCmd())
	return root
}

// agentsWantsJSON reports whether --json was passed on cmd or any parent.
func agentsWantsJSON(cmd *cobra.Command) bool {
	return getBoolFlag(cmd, "json") || getBoolFlag(cmd.Root(), "json")
}

// agentInstanceBinary returns the executable an instance launches.
func agentInstanceBinary(inst canvasstore.ProviderInstanceConfig) string {
	if len(inst.Command) > 0 {
		if head := strings.TrimSpace(inst.Command[0]); head != "" {
			return head
		}
	}
	return strings.TrimSpace(inst.BinaryPath)
}

// agentInstanceHealth resolves the instance binary on PATH, returning the
// resolved path and whether it was found.
func agentInstanceHealth(inst canvasstore.ProviderInstanceConfig) (string, bool) {
	bin := agentInstanceBinary(inst)
	if bin == "" {
		return "", false
	}
	resolved, err := agentsLookPath(bin)
	if err != nil {
		return bin, false
	}
	return resolved, true
}

// agentInstanceDriver normalizes the instance driver for display.
func agentInstanceDriver(inst canvasstore.ProviderInstanceConfig) string {
	driver := strings.ToLower(strings.TrimSpace(inst.Driver))
	if driver == "" {
		return string(canvasacp.ProviderACP)
	}
	return driver
}

func newAgentsListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List agent instances with driver, model, and binary health",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := canvasstore.GetCanvasConfig(cmd.Context())
			if err != nil {
				return err
			}
			instances := canvasapi.AgentInstances(cfg)
			if agentsWantsJSON(cmd) {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(instances)
			}
			writeOutLn(cmd, "Next: fabrik agents check <id> — verify a binary before using it")
			if len(instances) == 0 {
				writeOutLn(cmd, "No agent instances. Next: fabrik agents add <id> --driver exec --cmd <binary>")
				return nil
			}
			writeOut(cmd, "%-16s %-6s %-8s %-28s %s\n", "ID", "DRIVER", "ENABLED", "DEFAULT MODEL", "BINARY")
			for _, inst := range instances {
				bin, found := agentInstanceHealth(inst)
				health := bin + " (missing)"
				if found {
					health = bin
				}
				enabled := "no"
				if inst.Enabled {
					enabled = "yes"
				}
				model := strings.TrimSpace(inst.DefaultModel)
				if model == "" {
					model = "-"
				}
				writeOut(cmd, "%-16s %-6s %-8s %-28s %s\n",
					inst.ID, agentInstanceDriver(inst), enabled, model, health)
			}
			return nil
		},
	}
}

func newAgentsAddCmd() *cobra.Command {
	var (
		driver     string
		cmdBinary  string
		args       []string
		model      string
		output     string
		promptMode string
		envPairs   []string
	)
	cmd := &cobra.Command{
		Use:   "add <id>",
		Short: "Add or update an agent instance",
		Long: `Add or update an agent instance in the global Canvas config.

Next: fabrik agents add myapp --driver exec --cmd myapp --model m1`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args2 []string) error {
			id := strings.TrimSpace(args2[0])
			if id == "" {
				return fmt.Errorf("fabrik: agent instance id is required")
			}
			env, err := parseAgentEnv(envPairs)
			if err != nil {
				return err
			}
			inst := canvasstore.ProviderInstanceConfig{
				ID:           id,
				Driver:       driver,
				BinaryPath:   strings.TrimSpace(cmdBinary),
				Command:      append([]string{strings.TrimSpace(cmdBinary)}, args...),
				DefaultModel: strings.TrimSpace(model),
				Output:       strings.TrimSpace(output),
				PromptMode:   strings.TrimSpace(promptMode),
				Env:          env,
				Enabled:      true,
			}
			if verr := validateAgentInstance(inst); verr != nil {
				return verr
			}
			cfg, err := canvasstore.GetCanvasConfig(cmd.Context())
			if err != nil {
				return err
			}
			verb := "added"
			if cfg.ACP.Instances != nil {
				if _, exists := cfg.ACP.Instances[id]; exists {
					verb = "updated"
				}
			}
			if cfg.ACP.Instances == nil {
				cfg.ACP.Instances = map[string]canvasstore.ProviderInstanceConfig{}
			}
			cfg.ACP.Instances[id] = inst
			if _, serr := canvasstore.SaveCanvasConfig(
				cmd.Context(), canvasstore.SaveCanvasConfigInput{Config: cfg},
			); serr != nil {
				return serr
			}
			if agentsWantsJSON(cmd) {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(inst)
			}
			writeOut(cmd, "%s agent instance %s (%s -> %s)\n",
				verb, id, agentInstanceDriver(inst), agentInstanceBinary(inst))
			writeOutLn(cmd, "Next: fabrik agents check "+id)
			return nil
		},
	}
	cmd.Flags().StringVar(&driver, "driver", "exec", "driver: acp|exec|opencode|cursor|antigravity|claude")
	cmd.Flags().StringVar(&cmdBinary, "cmd", "", "argv0 of the agent CLI")
	cmd.Flags().StringArrayVar(&args, "arg", nil, "extra argv element (repeatable)")
	cmd.Flags().StringVar(&model, "model", "", "default model")
	cmd.Flags().StringVar(&output, "output", "", "exec output mode: jsonl|text")
	cmd.Flags().StringVar(&promptMode, "prompt-mode", "", "exec prompt delivery: file|arg|stdin")
	cmd.Flags().StringArrayVar(&envPairs, "env", nil, "extra environment variable K=V (repeatable)")
	mustMarkRequired(cmd, "cmd")
	return cmd
}

// parseAgentEnv turns repeated K=V flags into an env map.
func parseAgentEnv(pairs []string) (map[string]string, error) {
	if len(pairs) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(pairs))
	for _, pair := range pairs {
		key, value, ok := strings.Cut(pair, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			return nil, fmt.Errorf("fabrik: --env wants K=V, got %q", pair)
		}
		out[key] = value
	}
	return out, nil
}

// validateAgentInstance runs the adapter-level validation on the stored shape.
func validateAgentInstance(inst canvasstore.ProviderInstanceConfig) error {
	if strings.TrimSpace(inst.Command[0]) == "" {
		return fmt.Errorf("fabrik: agent instance %q requires --cmd", inst.ID)
	}
	return canvasacp.ProviderInstanceConfig{
		ID:         inst.ID,
		Driver:     inst.Driver,
		Command:    inst.Command,
		Output:     inst.Output,
		PromptMode: inst.PromptMode,
		Enabled:    inst.Enabled,
	}.Validate()
}

func newAgentsRemoveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "remove <id>",
		Short: "Remove an agent instance from the Canvas config",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := strings.TrimSpace(args[0])
			cfg, err := canvasstore.GetCanvasConfig(cmd.Context())
			if err != nil {
				return err
			}
			if _, ok := cfg.ACP.Instances[id]; !ok {
				return fmt.Errorf("fabrik: no stored agent instance %q (stored: %s)",
					id, strings.Join(storedAgentInstanceIDs(cfg), ", "))
			}
			delete(cfg.ACP.Instances, id)
			if _, serr := canvasstore.SaveCanvasConfig(
				cmd.Context(), canvasstore.SaveCanvasConfigInput{Config: cfg},
			); serr != nil {
				return serr
			}
			writeOutLn(cmd, "removed agent instance "+id)
			writeOutLn(cmd, "Next: fabrik agents list")
			return nil
		},
	}
}

// storedAgentInstanceIDs lists the ids the user has actually persisted.
func storedAgentInstanceIDs(cfg canvasstore.CanvasConfig) []string {
	out := make([]string, 0, len(cfg.ACP.Instances))
	for id := range cfg.ACP.Instances {
		out = append(out, id)
	}
	return out
}

func newAgentsCheckCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "check <id>",
		Short: "Check that an agent instance's binary is usable",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := canvasstore.GetCanvasConfig(cmd.Context())
			if err != nil {
				return err
			}
			inst, ok := canvasapi.AgentInstance(cfg, args[0])
			if !ok {
				return fmt.Errorf("fabrik: unknown agent instance %q (known: %s)",
					args[0], strings.Join(canvasapiAgentInstanceIDs(cfg), ", "))
			}
			driver := agentInstanceDriver(inst)
			bin, found := agentInstanceHealth(inst)
			if agentsWantsJSON(cmd) {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]any{
					"id": inst.ID, "driver": driver, "enabled": inst.Enabled,
					"binary": bin, "found": found, "default_model": inst.DefaultModel,
				})
			}
			writeOut(cmd, "agent instance %s (%s)\n", inst.ID, driver)
			status := "missing from PATH"
			if found {
				status = "found"
			}
			writeOut(cmd, "  binary: %s (%s)\n", bin, status)
			if model := strings.TrimSpace(inst.DefaultModel); model != "" {
				writeOut(cmd, "  default model: %s\n", model)
			}
			if !inst.Enabled {
				writeOutLn(cmd, "  enabled: no — enable it in the Canvas config to use it")
			}
			if driver == string(canvasacp.ProviderACP) {
				// A full ACP initialize handshake needs the chat runtime; the
				// binary probe above is what `check` can verify standalone.
				writeOutLn(cmd, "  handshake: skipped")
			}
			if !found {
				return fmt.Errorf("fabrik: agent instance %q binary %q is not on PATH", inst.ID, bin)
			}
			writeOutLn(cmd, "Next: fabrik agents list")
			return nil
		},
	}
}

// canvasapiAgentInstanceIDs lists every effective instance id for messages.
func canvasapiAgentInstanceIDs(cfg canvasstore.CanvasConfig) []string {
	instances := canvasapi.AgentInstances(cfg)
	out := make([]string, 0, len(instances))
	for _, inst := range instances {
		out = append(out, inst.ID)
	}
	return out
}
