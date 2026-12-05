package flowtrigger

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// CronSpec represents either a 5-field cron schedule or a fixed @every interval.
type CronSpec struct {
	Every  time.Duration
	Minute [60]bool
	Hour   [24]bool
	Dom    [32]bool
	Month  [13]bool
	Dow    [7]bool
	DomAny bool
	DowAny bool
}

func monthNameValues() map[string]int {
	return map[string]int{
		"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6,
		"jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12,
	}
}

func dowNameValues() map[string]int {
	return map[string]int{
		"sun": 0, "mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6,
	}
}

// ParseCron parses a 5-field cron expression or @hourly/@daily/@weekly/@every <dur>.
func ParseCron(expr string) (CronSpec, error) {
	raw := strings.TrimSpace(expr)
	if raw == "" {
		return CronSpec{}, fmt.Errorf("cron expression is required")
	}
	lower := strings.ToLower(raw)
	switch lower {
	case "@hourly":
		raw = "0 * * * *"
	case "@daily", "@midnight":
		raw = "0 0 * * *"
	case "@weekly":
		raw = "0 0 * * 0"
	case "@monthly":
		raw = "0 0 1 * *"
	}
	if strings.HasPrefix(lower, "@every ") {
		durStr := strings.TrimSpace(raw[len("@every "):])
		d, err := time.ParseDuration(durStr)
		if err != nil || d < time.Second {
			return CronSpec{}, fmt.Errorf("invalid @every duration %q (min 1s)", durStr)
		}
		return CronSpec{Every: d}, nil
	}

	fields := strings.Fields(raw)
	if len(fields) != 5 {
		return CronSpec{}, fmt.Errorf("cron expression %q must have 5 fields (min hour dom month dow)", expr)
	}
	var spec CronSpec
	if err := fillCronField(fields[0], 0, 59, nil, spec.Minute[:]); err != nil {
		return CronSpec{}, fmt.Errorf("minute field: %w", err)
	}
	if err := fillCronField(fields[1], 0, 23, nil, spec.Hour[:]); err != nil {
		return CronSpec{}, fmt.Errorf("hour field: %w", err)
	}
	spec.DomAny = fields[2] == "*"
	if err := fillCronField(fields[2], 1, 31, nil, spec.Dom[:]); err != nil {
		return CronSpec{}, fmt.Errorf("day-of-month field: %w", err)
	}
	if err := fillCronField(fields[3], 1, 12, monthNameValues(), spec.Month[:]); err != nil {
		return CronSpec{}, fmt.Errorf("month field: %w", err)
	}
	spec.DowAny = fields[4] == "*"
	if err := fillDowField(fields[4], spec.Dow[:]); err != nil {
		return CronSpec{}, fmt.Errorf("day-of-week field: %w", err)
	}
	return spec, nil
}

func fillDowField(expr string, dst []bool) error {
	var tmp [8]bool
	if err := fillCronField(expr, 0, 7, dowNameValues(), tmp[:]); err != nil {
		return err
	}
	for i := 0; i < 7; i++ {
		dst[i] = tmp[i]
	}
	if tmp[7] {
		dst[0] = true
	}
	return nil
}

func fillCronField(expr string, minVal, maxVal int, names map[string]int, dst []bool) error {
	for _, part := range strings.Split(expr, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return fmt.Errorf("empty cron list item")
		}
		step, rangePart, err := parseCronStep(part)
		if err != nil {
			return err
		}
		lo, hi, err := cronRange(rangePart, minVal, maxVal, names, step)
		if err != nil {
			return err
		}
		for v := lo; v <= hi; v += step {
			dst[v] = true
		}
	}
	return nil
}

// parseCronStep splits an optional "/step" suffix from a list item.
func parseCronStep(part string) (int, string, error) {
	if !strings.Contains(part, "/") {
		return 1, part, nil
	}
	pieces := strings.SplitN(part, "/", 2)
	s, err := strconv.Atoi(strings.TrimSpace(pieces[1]))
	if err != nil || s <= 0 {
		return 0, "", fmt.Errorf("invalid step %q", pieces[1])
	}
	return s, pieces[0], nil
}

// cronRange resolves the inclusive bounds for one cron list item.
func cronRange(rangePart string, minVal, maxVal int, names map[string]int, step int) (int, int, error) {
	switch {
	case rangePart == "*":
		return minVal, maxVal, nil
	case strings.Contains(rangePart, "-"):
		return cronRangeBounds(rangePart, minVal, maxVal, names)
	default:
		v, err := parseCronVal(rangePart, minVal, maxVal, names)
		if err != nil {
			return 0, 0, err
		}
		if step > 1 {
			return v, maxVal, nil
		}
		return v, v, nil
	}
}

func cronRangeBounds(rangePart string, minVal, maxVal int, names map[string]int) (int, int, error) {
	bounds := strings.SplitN(rangePart, "-", 2)
	lo, err := parseCronVal(bounds[0], minVal, maxVal, names)
	if err != nil {
		return 0, 0, err
	}
	hi, err := parseCronVal(bounds[1], minVal, maxVal, names)
	if err != nil {
		return 0, 0, err
	}
	if lo > hi {
		return 0, 0, fmt.Errorf("range %d-%d out of order", lo, hi)
	}
	return lo, hi, nil
}

func parseCronVal(tok string, minVal, maxVal int, names map[string]int) (int, error) {
	clean := strings.ToLower(strings.TrimSpace(tok))
	if names != nil {
		if v, ok := names[clean]; ok {
			return v, nil
		}
	}
	v, err := strconv.Atoi(clean)
	if err != nil || v < minVal || v > maxVal {
		return 0, fmt.Errorf("value %q out of range [%d..%d]", tok, minVal, maxVal)
	}
	return v, nil
}

// Next returns the next scheduled instant strictly after `after`.
func (s CronSpec) Next(after time.Time) time.Time {
	if s.Every > 0 {
		return after.Add(s.Every).Truncate(time.Second)
	}
	t := after.Truncate(time.Minute).Add(time.Minute)
	limit := after.Add(4 * 365 * 24 * time.Hour)
	for t.Before(limit) {
		if !s.Month[int(t.Month())] {
			t = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, t.Location())
			continue
		}
		domMatch := s.Dom[t.Day()]
		dowMatch := s.Dow[int(t.Weekday())]
		dayOK := false
		switch {
		case s.DomAny && s.DowAny:
			dayOK = true
		case s.DomAny:
			dayOK = dowMatch
		case s.DowAny:
			dayOK = domMatch
		default:
			dayOK = domMatch || dowMatch
		}
		if !dayOK {
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, t.Location())
			continue
		}
		if !s.Hour[t.Hour()] {
			t = t.Add(time.Hour)
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), 0, 0, 0, t.Location())
			continue
		}
		if !s.Minute[t.Minute()] {
			t = t.Add(time.Minute)
			continue
		}
		return t
	}
	return time.Time{}
}

// PreviewCron returns the next `count` RFC3339 fire times for expr in tz (default Local).
func PreviewCron(expr, tz string, count int) ([]string, error) {
	if count <= 0 {
		count = 3
	}
	if count > 10 {
		count = 10
	}
	spec, err := ParseCron(expr)
	if err != nil {
		return nil, err
	}
	loc := time.Local
	if strings.TrimSpace(tz) != "" && !strings.EqualFold(strings.TrimSpace(tz), "local") {
		loaded, lerr := time.LoadLocation(strings.TrimSpace(tz))
		if lerr != nil {
			return nil, fmt.Errorf("invalid timezone %q: %w", tz, lerr)
		}
		loc = loaded
	}
	cur := time.Now().In(loc)
	out := make([]string, 0, count)
	for i := 0; i < count; i++ {
		nxt := spec.Next(cur)
		if nxt.IsZero() {
			break
		}
		out = append(out, nxt.Format(time.RFC3339))
		cur = nxt
	}
	return out, nil
}
