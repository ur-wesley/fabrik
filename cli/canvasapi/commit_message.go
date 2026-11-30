package canvasapi

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// CommitMessageInput is the staged change set an AI commit message describes.
type CommitMessageInput struct {
	RepoPath       string
	Branch         string
	Stat           string
	Diff           string
	DiffTruncated  bool
	RecentSubjects []string
}

const maxCommitPromptSubjects = 10

// commitMessagePrompt builds the one-shot prompt for a commit message.
func commitMessagePrompt(in CommitMessageInput) string {
	var sb strings.Builder
	sb.WriteString("Write a git commit message for the staged changes below.\n\n")
	sb.WriteString("Rules:\n")
	sb.WriteString("- Match the style of the recent commit subjects. If they use Conventional Commits (type(scope): summary), use that too.\n")
	sb.WriteString("- Subject line: imperative mood, at most 72 characters, no trailing period.\n")
	sb.WriteString("- Small, obvious change: subject only. Otherwise add a blank line and a short body (lines wrapped at 72 characters) that says what changed and why; use \"- \" bullets for several distinct changes.\n")
	sb.WriteString("- Describe only what the diff shows. Do not invent issue numbers, tickets, or files.\n")
	sb.WriteString("- Do not use tools or read other files; everything you need is below.\n")
	sb.WriteString("- Reply with only the commit message: no preamble, no quotes, no code fences, no sign-off.\n")
	if b := strings.TrimSpace(in.Branch); b != "" {
		sb.WriteString("\nBranch: ")
		sb.WriteString(b)
		sb.WriteString("\n")
	}
	subjects := in.RecentSubjects
	if len(subjects) > maxCommitPromptSubjects {
		subjects = subjects[:maxCommitPromptSubjects]
	}
	if len(subjects) > 0 {
		sb.WriteString("\nRecent commit subjects (newest first):\n")
		for _, s := range subjects {
			if t := strings.TrimSpace(s); t != "" {
				sb.WriteString("- ")
				sb.WriteString(t)
				sb.WriteString("\n")
			}
		}
	}
	if strings.TrimSpace(in.Stat) != "" {
		sb.WriteString("\nChanged files (git diff --cached --stat):\n")
		sb.WriteString(strings.TrimRight(in.Stat, "\r\n"))
		sb.WriteString("\n")
	}
	sb.WriteString("\nStaged diff")
	if in.DiffTruncated {
		sb.WriteString(" (truncated; lock files omitted; use the file list above for the full scope)")
	}
	sb.WriteString(":\n")
	sb.WriteString(strings.TrimRight(in.Diff, "\n"))
	sb.WriteString("\n")
	return sb.String()
}

var (
	commitFenceRe    = regexp.MustCompile("(?s)^```[\\w-]*\\s*\\n(.*?)\\n?```$")
	commitPreambleRe = regexp.MustCompile(`(?i)^(here(?:'s| is)\b.*|sure[,!.].*|(?:suggested |proposed )?commit message\s*:?\s*)$`)
	commitLabelRe    = regexp.MustCompile(`(?i)^(?:commit message|message|subject)\s*:\s*`)
)

// sanitizeCommitMessage strips chatter that models wrap around a commit
// message (preambles, code fences, quotes) and normalizes whitespace.
func sanitizeCommitMessage(raw string) string {
	s := strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n"))
	// Drop leading chatter lines such as "Here is the commit message:".
	for {
		line, rest, found := strings.Cut(s, "\n")
		if !found || !commitPreambleRe.MatchString(strings.TrimSpace(line)) {
			break
		}
		s = strings.TrimSpace(rest)
	}
	if m := commitFenceRe.FindStringSubmatch(s); m != nil {
		s = strings.TrimSpace(m[1])
	}
	s = commitLabelRe.ReplaceAllString(s, "")
	for len(s) >= 2 {
		first, last := s[0], s[len(s)-1]
		if (first == '"' && last == '"') || (first == '\'' && last == '\'') || (first == '`' && last == '`') {
			s = strings.TrimSpace(s[1 : len(s)-1])
			continue
		}
		break
	}
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	blank := false
	for _, l := range lines {
		l = strings.TrimRight(l, " \t")
		if l == "" {
			if !blank && len(out) > 0 {
				out = append(out, "")
			}
			blank = true
			continue
		}
		blank = false
		out = append(out, l)
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	if len(out) == 0 {
		return ""
	}
	// Subject line never ends with a period.
	out[0] = strings.TrimRight(strings.TrimSpace(out[0]), ".")
	// Keep the conventional blank line between subject and body.
	if len(out) > 1 && out[1] != "" {
		out = append([]string{out[0], ""}, out[1:]...)
	}
	return strings.Join(out, "\n")
}

// resolveCommitMessageModel picks provider and model for commit messages:
// the provider's cheaper title model when one is configured, else the
// default model.
func resolveCommitMessageModel(ctx context.Context, provider, model string) (string, string) {
	p, m := resolveQueueProviderAndModel(ctx, provider, "")
	if strings.TrimSpace(model) != "" {
		return p, strings.TrimSpace(model)
	}
	if cfg, err := canvasstore.GetCanvasConfig(ctx); err == nil {
		if pc, ok := cfg.ACP.Providers[strings.ToLower(p)]; ok {
			if tm := strings.TrimSpace(pc.TitleModel); tm != "" && pc.IsModelEnabled(tm) {
				return p, tm
			}
		}
	}
	return p, m
}

// GenerateCommitMessage asks the configured ACP provider for a commit message
// describing in. Empty provider/model use the canvas defaults.
func GenerateCommitMessage(ctx context.Context, in CommitMessageInput, provider, model string) (string, error) {
	if ctx == nil {
		ctx = background()
	}
	if strings.TrimSpace(in.Diff) == "" && strings.TrimSpace(in.Stat) == "" {
		return "", errors.New("nothing staged: select the files to commit first")
	}
	p, m := resolveCommitMessageModel(ctx, provider, model)
	raw, err := runReadOnlyACPPrompt(ctx, p, m, "commit-message", "", in.RepoPath, commitMessagePrompt(in), nil)
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	msg := sanitizeCommitMessage(raw)
	if msg == "" {
		return "", errors.New("the AI provider returned an empty commit message")
	}
	return msg, nil
}
