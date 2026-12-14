package main

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ur-wesley/fabrik/cli/internal/clierr"
)

// editDistance returns the case-insensitive Levenshtein distance between a and b.
func editDistance(a, b string) int {
	ar := []rune(strings.ToLower(a))
	br := []rune(strings.ToLower(b))
	if len(ar) == 0 {
		return len(br)
	}
	if len(br) == 0 {
		return len(ar)
	}
	prev := make([]int, len(br)+1)
	curr := make([]int, len(br)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ar); i++ {
		curr[0] = i
		for j := 1; j <= len(br); j++ {
			cost := 1
			if ar[i-1] == br[j-1] {
				cost = 0
			}
			curr[j] = min(prev[j]+1, curr[j-1]+1, prev[j-1]+cost)
		}
		prev, curr = curr, prev
	}
	return prev[len(br)]
}

// closestSubcommand returns the closest runnable, non-hidden subcommand name
// (or alias) for arg and its edit distance. Ties resolve deterministically by
// command name.
func closestSubcommand(root *cobra.Command, arg string) (name string, dist int) {
	if root == nil {
		return "", 0
	}
	want := strings.ToLower(strings.TrimSpace(arg))
	if want == "" {
		return "", 0
	}
	bestName := ""
	bestDist := -1
	for _, c := range root.Commands() {
		if c.Hidden || c.Name() == "help" || c.IsAdditionalHelpTopicCommand() {
			continue
		}
		if !c.Runnable() && !c.HasAvailableSubCommands() {
			continue
		}
		candidates := make([]string, 0, 1+len(c.Aliases))
		candidates = append(candidates, c.Name())
		candidates = append(candidates, c.Aliases...)
		for _, cand := range candidates {
			d := editDistance(want, cand)
			if bestDist < 0 || d < bestDist || (d == bestDist && c.Name() < bestName) {
				bestDist = d
				bestName = c.Name()
			}
		}
	}
	if bestDist < 0 {
		return "", 0
	}
	return bestName, bestDist
}

// validateTypoGuard rejects a bare single-word prompt that looks like a
// mistyped subcommand. Multi-word prompts, prompts with whitespace, short
// tokens and anything after `--` or explicit chat flags pass through.
func validateTypoGuard(cmd *cobra.Command, args []string) error {
	if len(args) != 1 {
		return nil
	}
	arg := args[0]
	if len(arg) < 3 || strings.ContainsAny(arg, " \t\r\n") {
		return nil
	}
	best, dist := closestSubcommand(cmd.Root(), arg)
	if best == "" || dist > 2 {
		return nil
	}
	return clierr.Usage(fmt.Sprintf(
		"fabrik: unknown command %q — did you mean %q? (to send as a GUI chat prompt, use `fabrik chat %q` or `fabrik -- %s`)",
		arg, best, arg, arg))
}

func typoGuardBypassed(cmd *cobra.Command, opts *chatPromptOptions) bool {
	if cmd.ArgsLenAtDash() >= 0 {
		return true
	}
	return opts.hasExplicitChatFlag(cmd)
}

func rootUnknownCommandErr(cmd *cobra.Command, args []string) error {
	arg := ""
	if len(args) > 0 {
		arg = args[0]
	}
	suffix := ""
	if len(args) == 1 && !strings.ContainsAny(arg, " \t\r\n") && len(arg) >= 3 {
		if best, dist := closestSubcommand(cmd.Root(), arg); best != "" && dist <= 2 {
			suffix = fmt.Sprintf("\nDid you mean \"fabrik %s\"?", best)
		}
	}
	msg := fmt.Sprintf(
		"fabrik: unknown command %q for \"fabrik\"%s\n(Direct prompt mode requires the Fabrik Desktop GUI to be installed.)",
		arg, suffix)
	return clierr.Usage(msg)
}
