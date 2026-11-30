package wiki

import (
	"context"
	"fmt"
	"strings"
)

const (
	// editMinPreserved is the share of old non-blank lines an edited page must keep verbatim.
	editMinPreserved = 0.5
	// editLargeChangeLines is the total changed-line count at which a rewrite is plausible, so
	// the preservation check is skipped.
	editLargeChangeLines = 200
)

// preservedLineRatio returns the share of oldMD's non-blank lines that appear verbatim in newMD.
func preservedLineRatio(oldMD, newMD string) float64 {
	seen := map[string]bool{}
	for _, l := range strings.Split(strings.ReplaceAll(newMD, "\r\n", "\n"), "\n") {
		seen[strings.TrimRight(l, " \t")] = true
	}
	total, kept := 0, 0
	for _, l := range strings.Split(strings.ReplaceAll(oldMD, "\r\n", "\n"), "\n") {
		l = strings.TrimRight(l, " \t")
		if strings.TrimSpace(l) == "" {
			continue
		}
		total++
		if seen[l] {
			kept++
		}
	}
	if total == 0 {
		return 1
	}
	return float64(kept) / float64(total)
}

func editChangeLines(changes []FileChange) int {
	n := 0
	for _, c := range changes {
		n += c.ChangedLines
	}
	return n
}

// editAttempt is one checked edit answer: the repaired body plus its hard and readability issues.
type editAttempt struct {
	fixed       string
	hard        []string
	readability []string
}

func (a editAttempt) feedback() string {
	return strings.Join(append(append([]string{}, a.hard...), a.readability...), "; ")
}

// editGatedPage asks the synthesizer to edit req.CurrentBody, then applies the quality gate plus a
// preservation check (skipped for large changes). An edit with hard or readability issues is retried once
// with feedback. Readability issues alone never reject the edit: the attempt with fewer of them is kept.
// A non-empty reason means "keep the previous body".
func editGatedPage(
	ctx context.Context, synth Synthesizer, req PageSynthesisRequest, root string, onRetry func(string),
) (string, string) {
	check := func(raw string) (editAttempt, string) {
		body := ExtractPageMarkdown(raw, req.Page.Title)
		if strings.TrimSpace(body) == "" {
			return editAttempt{}, "empty response"
		}
		fixed, chk := CheckPage(body, root)
		a := editAttempt{fixed: fixed, readability: chk.Readability}
		if !chk.Acceptable() {
			a.hard = append(a.hard, chk.Issues...)
		}
		if editChangeLines(req.Changes) <= editLargeChangeLines {
			if r := preservedLineRatio(req.CurrentBody, fixed); r < editMinPreserved {
				a.hard = append(a.hard, fmt.Sprintf(
					"the edit rewrote the page (only %.0f%% of existing lines kept); "+
						"keep unchanged sections verbatim and change only what the diffs affect", r*100))
			}
		}
		return a, ""
	}
	raw, err := synth.SynthesizePage(ctx, req)
	if err != nil {
		return "", err.Error()
	}
	first, empty := check(raw)
	if empty != "" {
		return "", empty
	}
	if len(first.hard) == 0 && len(first.readability) == 0 {
		return first.fixed, ""
	}
	feedback := first.feedback()
	if onRetry != nil {
		onRetry(feedback)
	}
	req.RetryFeedback = feedback
	raw, err = synth.SynthesizePage(ctx, req)
	if err != nil {
		if len(first.hard) == 0 {
			return first.fixed, ""
		}
		return "", fmt.Sprintf("retry failed: %v (first attempt: %s)", err, feedback)
	}
	second, empty := check(raw)
	if empty != "" {
		if len(first.hard) == 0 {
			return first.fixed, ""
		}
		return "", "rejected after retry: " + empty
	}
	switch {
	case len(second.hard) == 0 && len(first.hard) == 0:
		if len(second.readability) < len(first.readability) {
			return second.fixed, ""
		}
		return first.fixed, ""
	case len(second.hard) == 0:
		return second.fixed, ""
	case len(first.hard) == 0:
		return first.fixed, ""
	}
	return "", "rejected after retry: " + strings.Join(second.hard, "; ")
}
