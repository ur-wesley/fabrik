package canvasacp

import (
	"fmt"
	"os"
	"strings"
)

// Output modes for the exec driver (ProviderInstanceConfig.Output).
const (
	OutputText  = "text"  // one reply chunk per stdout line (default)
	OutputJSONL = "jsonl" // one JSON object per line, parsed into events
)

// Prompt delivery modes for the exec driver (ProviderInstanceConfig.PromptMode).
const (
	PromptModeFile  = "file"  // write the prompt to a temp file and substitute {prompt_file} (default)
	PromptModeArg   = "arg"   // substitute {prompt} directly into the argv
	PromptModeStdin = "stdin" // pipe the prompt to the child's stdin
)

// Command template placeholders substituted per argv element. No shell is
// involved, so a placeholder expanding to spaces stays one argument.
const (
	placeholderPrompt     = "{prompt}"
	placeholderPromptFile = "{prompt_file}"
	placeholderModel      = "{model}"
	placeholderWorkDir    = "{workdir}"
	placeholderThinking   = "{thinking}"
)

// normalizeExecOutput canonicalizes an output mode; "" means OutputText.
func normalizeExecOutput(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", OutputText:
		return OutputText, nil
	case OutputJSONL:
		return OutputJSONL, nil
	default:
		return "", fmt.Errorf("fabrik: invalid exec output mode %q (want text|jsonl)", s)
	}
}

// normalizeExecPromptMode canonicalizes a prompt delivery mode; "" means
// PromptModeFile.
func normalizeExecPromptMode(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", PromptModeFile:
		return PromptModeFile, nil
	case PromptModeArg:
		return PromptModeArg, nil
	case PromptModeStdin:
		return PromptModeStdin, nil
	default:
		return "", fmt.Errorf("fabrik: invalid exec prompt mode %q (want file|arg|stdin)", s)
	}
}

// execTurnValues are the substitutions offered to a command template.
type execTurnValues struct {
	Prompt     string
	PromptFile string
	Model      string
	WorkDir    string
	Thinking   string
}

// substituteExecArgs expands the placeholders of every argv element. An element
// that expands an empty {model}, {thinking} or {prompt_file} is dropped
// together with a directly preceding flag element, so a template like
// ["--model", "{model}"] disappears when no model is selected.
func substituteExecArgs(argv []string, vals execTurnValues) []string {
	out := make([]string, 0, len(argv))
	for _, element := range argv {
		expanded, keep := expandExecElement(element, vals)
		if !keep {
			out = dropTrailingFlag(out)
			continue
		}
		out = append(out, expanded)
	}
	return out
}

// expandExecElement substitutes one argv element, reporting false when the
// element depends on an unset value and must be dropped.
func expandExecElement(element string, vals execTurnValues) (string, bool) {
	empties := []struct {
		placeholder string
		value       string
	}{
		{placeholderModel, strings.TrimSpace(vals.Model)},
		{placeholderThinking, strings.TrimSpace(vals.Thinking)},
		{placeholderPromptFile, strings.TrimSpace(vals.PromptFile)},
	}
	for _, e := range empties {
		if strings.Contains(element, e.placeholder) && e.value == "" {
			return "", false
		}
	}
	replacer := strings.NewReplacer(
		placeholderPromptFile, vals.PromptFile,
		placeholderPrompt, vals.Prompt,
		placeholderModel, vals.Model,
		placeholderWorkDir, vals.WorkDir,
		placeholderThinking, vals.Thinking,
	)
	return replacer.Replace(element), true
}

// dropTrailingFlag removes a trailing "-flag" element from out.
func dropTrailingFlag(out []string) []string {
	if len(out) == 0 {
		return out
	}
	if !strings.HasPrefix(out[len(out)-1], "-") {
		return out
	}
	return out[:len(out)-1]
}

// execTurnPlan is one resolved turn: the process to run, its stdin payload, and
// the temp prompt file to delete when the turn ends.
type execTurnPlan struct {
	PromptFile string
	Stdin      string
	Name       string
	Args       []string
}

// close removes the temp prompt file, if one was written.
func (p execTurnPlan) close() {
	if p.PromptFile == "" {
		return
	}
	//nolint:errcheck,gosec // best-effort cleanup of our own temp file.
	os.Remove(p.PromptFile)
}

// buildExecTurnPlan resolves the command template for one turn: it validates
// the modes, writes the prompt to a temp file when the mode needs one, and
// substitutes the placeholders.
func buildExecTurnPlan(cfg ProviderInstanceConfig, vals execTurnValues) (execTurnPlan, error) {
	if len(cfg.Command) == 0 {
		return execTurnPlan{}, fmt.Errorf("fabrik: exec driver requires a command template")
	}
	mode, err := normalizeExecPromptMode(cfg.PromptMode)
	if err != nil {
		return execTurnPlan{}, err
	}
	if _, err := normalizeExecOutput(cfg.Output); err != nil {
		return execTurnPlan{}, err
	}
	plan := execTurnPlan{}
	if mode == PromptModeFile {
		file, ferr := writeExecPromptFile(vals.Prompt)
		if ferr != nil {
			return execTurnPlan{}, ferr
		}
		plan.PromptFile = file
		vals.PromptFile = file
	} else if isExecStdinMode(mode) {
		plan.Stdin = vals.Prompt
	}
	if !templateCarriesPrompt(cfg.Command, mode) {
		plan.close()
		return execTurnPlan{}, fmt.Errorf(
			"fabrik: exec command template never delivers the prompt " +
				"(want {prompt}, {prompt_file}, or prompt_mode stdin)",
		)
	}
	argv := substituteExecArgs(cfg.Command, vals)
	if len(argv) == 0 || strings.TrimSpace(argv[0]) == "" {
		plan.close()
		return execTurnPlan{}, fmt.Errorf("fabrik: exec command template resolved to an empty argv")
	}
	plan.Name, plan.Args = argv[0], argv[1:]
	return plan, nil
}

// writeExecPromptFile writes prompt to a fresh temp file and returns its path.
func writeExecPromptFile(prompt string) (string, error) {
	file, err := os.CreateTemp("", "fabrik-exec-prompt-*.txt")
	if err != nil {
		return "", err
	}
	path := file.Name()
	if _, err := file.WriteString(prompt); err != nil {
		//nolint:errcheck,gosec // best-effort cleanup on the error path.
		file.Close()
		//nolint:errcheck,gosec // best-effort cleanup on the error path.
		os.Remove(path)
		return "", err
	}
	if err := file.Close(); err != nil {
		//nolint:errcheck,gosec // best-effort cleanup on the error path.
		os.Remove(path)
		return "", err
	}
	return path, nil
}

// isExecStdinMode reports whether mode pipes the prompt instead of placing it in
// the argv.
func isExecStdinMode(mode string) bool {
	return mode == PromptModeStdin
}

// templateCarriesPrompt reports whether the command template has a way to
// receive the prompt: a placeholder, or stdin in stdin mode.
func templateCarriesPrompt(command []string, mode string) bool {
	if isExecStdinMode(mode) {
		return true
	}
	for _, arg := range command {
		if strings.Contains(arg, placeholderPrompt) || strings.Contains(arg, placeholderPromptFile) {
			return true
		}
	}
	return false
}
