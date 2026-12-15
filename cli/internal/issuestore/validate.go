package issuestore

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	maxBodyRunes       = 64000
	maxAcceptanceRunes = 32000
	maxCommentRunes    = 32000
)

var (
	issueIDRe = regexp.MustCompile(`^f-[0-9a-f]{8,32}$`)
	labelRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
)

//nolint:gochecknoglobals // allow-list tables are intentionally package-level and read-only after init.
var validIssueKinds = map[string]bool{
	"task": true, "bug": true, "feature": true, "epic": true, "chore": true,
}

// ValidStatuses lists every supported ticket workflow status.
//
//nolint:gochecknoglobals // allow-list table is intentionally package-level and read-only after init.
var ValidStatuses = map[string]bool{
	"backlog":       true,
	"open":          true,
	"active":        true,
	"in_review":     true,
	"needs_testing": true,
	"blocked":       true,
	"done":          true,
	"cancelled":     true,
}

// IsValidStatus reports whether status is a supported workflow state.
func IsValidStatus(status string) bool {
	return ValidStatuses[status]
}

// IsTerminalStatus reports whether status represents completed or cancelled work.
func IsTerminalStatus(status string) bool {
	return status == "done" || status == "cancelled"
}

// IsValidKind reports whether kind is a supported issue kind.
func IsValidKind(kind string) bool {
	return validIssueKinds[kind]
}

// TierOfKind maps each kind to its primary tier: "human" (product/triage) or "agent" (execution).
func TierOfKind(kind string) string {
	switch kind {
	case "epic", "feature", "bug":
		return "human"
	default:
		return "agent"
	}
}

func validateTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return "", Validationf("title is required")
	}
	if utf8.RuneCountInString(title) > 200 {
		return "", Validationf("title is too long")
	}
	return title, nil
}

func validatePriority(p int) error {
	if p < 0 || p > 4 {
		return Validationf("priority must be 0..4")
	}
	return nil
}

func validateKind(kind string) error {
	if !validIssueKinds[kind] {
		return Validationf("kind must be task, bug, feature, epic, or chore")
	}
	return nil
}

func validateStatus(status string) error {
	if !ValidStatuses[status] {
		return Validationf("status must be backlog, open, active, in_review, " +
			"needs_testing, blocked, done, or cancelled")
	}
	return nil
}

func validateBody(body string) error {
	if utf8.RuneCountInString(body) > maxBodyRunes {
		return Validationf("body is too long")
	}
	return nil
}

func validateAcceptance(acceptance string) error {
	if utf8.RuneCountInString(acceptance) > maxAcceptanceRunes {
		return Validationf("acceptance is too long")
	}
	return nil
}

func validateCommentBody(body string) error {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return Validationf("comment body is required")
	}
	if utf8.RuneCountInString(trimmed) > maxCommentRunes {
		return Validationf("comment body is too long")
	}
	return nil
}

// NormalizeLabels trims, lowercases, validates, and deduplicates labels.
func NormalizeLabels(labels []string) ([]string, error) {
	if len(labels) == 0 {
		return nil, nil
	}
	seen := make(map[string]bool, len(labels))
	var out []string
	for _, raw := range labels {
		l := strings.ToLower(strings.TrimSpace(raw))
		if l == "" {
			continue
		}
		if utf8.RuneCountInString(l) > 32 || !labelRe.MatchString(l) {
			return nil, Validationf("invalid label %q (use a-z, 0-9, ., _, - up to 32 chars)", raw)
		}
		if seen[l] {
			continue
		}
		seen[l] = true
		out = append(out, l)
		if len(out) > 16 {
			return nil, Validationf("at most 16 labels allowed")
		}
	}
	return out, nil
}

func normalizeCreateInput(in *CreateInput) error {
	title, err := validateTitle(in.Title)
	if err != nil {
		return err
	}
	in.Title = title
	if in.Priority == nil {
		p := 2
		in.Priority = &p
	}
	if perr := validatePriority(*in.Priority); perr != nil {
		return perr
	}
	if in.Kind == "" {
		in.Kind = "task"
	}
	if kerr := validateKind(in.Kind); kerr != nil {
		return kerr
	}
	in.Status = strings.TrimSpace(in.Status)
	if in.Status == "" {
		in.Status = "open"
	}
	if serr := validateStatus(in.Status); serr != nil {
		return serr
	}
	if berr := validateBody(in.Body); berr != nil {
		return berr
	}
	if aerr := validateAcceptance(in.Acceptance); aerr != nil {
		return aerr
	}
	in.ParentID = strings.TrimSpace(in.ParentID)
	labels, err := NormalizeLabels(in.Labels)
	if err != nil {
		return err
	}
	in.Labels = labels
	in.Reporter = strings.TrimSpace(in.Reporter)
	if utf8.RuneCountInString(in.Reporter) > 128 {
		return Validationf("reporter is too long")
	}
	in.Assignee = strings.TrimSpace(in.Assignee)
	if in.Assignee != "" {
		if aerr := validateAssignee(in.Assignee); aerr != nil {
			return aerr
		}
	}
	in.AssigneeType = normalizeAssigneeType(in.AssigneeType)
	if in.Assignee != "" && in.AssigneeType == "" {
		in.AssigneeType = "human"
	}
	if in.Stage < 0 {
		in.Stage = 0
	}
	return nil
}

func validateIssueID(id string) error {
	if !issueIDRe.MatchString(id) {
		return Validationf("invalid issue id %q", id)
	}
	return nil
}

func validateAssignee(by string) error {
	if utf8.RuneCountInString(by) > 128 {
		return Validationf("assignee is too long")
	}
	return nil
}

func validateCloseReason(reason string) error {
	if reason == "" {
		return nil
	}
	if utf8.RuneCountInString(reason) > 4000 {
		return Validationf("reason is too long")
	}
	return nil
}

func validateNoteBody(body string) error {
	body = strings.TrimSpace(body)
	if body == "" {
		return Validationf("note is empty")
	}
	if utf8.RuneCountInString(body) > 8000 {
		tooLong := &ErrNoteTooLong{}
		return &ErrValidation{Msg: tooLong.Error(), Err: tooLong}
	}
	return nil
}

func validateDepKind(kind string) error {
	if kind == "" {
		return nil
	}
	if kind != "blocks" && kind != "relates" {
		return Validationf("kind must be blocks or relates")
	}
	return nil
}

//nolint:gochecknoglobals // allow-list table is intentionally package-level and read-only after init.
var validDeliveryModes = map[string]bool{
	"queue_after":      true,
	"steer_active":     true,
	"steer":            true,
	"stop_and_restart": true,
	"no_trigger":       true,
	"won_t_start":      true,
	"wont_start":       true,
}

func validateDeliveryMode(mode string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "" {
		return "", nil
	}
	if !validDeliveryModes[m] {
		return "", Validationf("delivery_mode must be queue_after, steer_active, steer, " +
			"stop_and_restart, no_trigger, won_t_start, or wont_start")
	}
	return m, nil
}
