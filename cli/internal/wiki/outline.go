package wiki

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// MinOutlinePages is the fewest valid pages an AI outline may have before planOutlineWithRepair retries it.
const MinOutlinePages = 8

const (
	maxOutlinePages = 45
	maxOutlineDepth = 3
)

// outlineKinds are the valid outline page kinds. Read-only after init.
//
//nolint:gochecknoglobals // read-only kind table, intentionally package-level.
var outlineKinds = map[string]bool{
	"index": true, "getting-started": true, "architecture": true, "section": true,
	"subsystem": true, "development": true, "topic": true,
}

// plannedOutline is a validated AI outline plus the planner's repo summary.
type plannedOutline struct {
	specs       []PageSpec
	repoSummary string
	issues      []string
}

// outlineCandidate pairs a validated page spec with its planner-requested parent.
type outlineCandidate struct {
	rawParent string
	spec      PageSpec
}

// ValidateOutline turns a planner answer into page specs. known reports whether a repo-relative path is a usable
// source file (see knownOutlineFiles). It drops duplicate slugs and pages without
// known source files, drops unknown source files, flattens unknown, self-referencing or too-deep parents
// to top level, caps the outline at 45 pages and moves `index` first. Every repair is reported in issues.
func ValidateOutline(plan *OutlinePlan, known func(path string) bool) ([]PageSpec, []string) {
	if plan == nil {
		return nil, []string{"outline plan is empty"}
	}
	cands, issues := collectOutlineCandidates(plan, known)
	cands = orderOutlineCandidates(cands)
	cands, issues = capOutlinePages(cands, issues)
	parent := resolveOutlineParents(cands, &issues)

	specs := make([]PageSpec, 0, len(cands))
	for i, c := range cands {
		sp := c.spec
		sp.ParentSlug = parent[sp.Slug]
		sp.Order = i
		specs = append(specs, sp)
	}
	issues = dedupeOutlineTitles(specs, issues)
	return specs, issues
}

// collectOutlineCandidates validates slugs, titles, kinds, and source files,
// dropping pages without usable slugs or known source files.
func collectOutlineCandidates(plan *OutlinePlan, known func(path string) bool) ([]outlineCandidate, []string) {
	var (
		issues []string
		cands  []outlineCandidate
		seen   = map[string]bool{}
	)
	for i, p := range plan.Pages {
		slug := sanitizePlannedSlug(p.Slug)
		if slug == "" {
			issues = append(issues, fmt.Sprintf("page %d has no usable slug; dropped", i+1))
			continue
		}
		if seen[slug] {
			issues = append(issues, fmt.Sprintf("duplicate slug %q dropped", slug))
			continue
		}
		files, fileIssues := filterKnownSources(slug, p.SourceFiles, known)
		issues = append(issues, fileIssues...)
		if len(files) == 0 {
			issues = append(issues, fmt.Sprintf("page %q has no known source files; dropped", slug))
			continue
		}
		seen[slug] = true
		cands = append(cands, outlineCandidate{
			spec: PageSpec{
				Slug:           slug,
				Title:          outlineCandidateTitle(p.Title, slug),
				Kind:           outlineCandidateKind(p.Kind, slug),
				RelPath:        slug + ".md",
				Summary:        strings.TrimSpace(p.Summary),
				SourceFiles:    files,
				FocusQuestions: p.FocusQuestions,
			},
			rawParent: p.ParentSlug,
		})
	}
	return cands, issues
}

// filterKnownSources keeps a page's source files that are known paths, reporting dropped ones.
func filterKnownSources(slug string, sources []string, known func(path string) bool) ([]string, []string) {
	var files, issues []string
	for _, sf := range sources {
		clean := filepath.ToSlash(strings.TrimSpace(sf))
		if known(clean) {
			files = append(files, clean)
		} else {
			issues = append(issues, fmt.Sprintf("unknown source file %q on page %q dropped", sf, slug))
		}
	}
	return files, issues
}

// outlineCandidateTitle defaults a blank title to the slug.
func outlineCandidateTitle(title, slug string) string {
	if strings.TrimSpace(title) == "" {
		return slug
	}
	return strings.TrimSpace(title)
}

// outlineCandidateKind normalizes the kind, forcing index and defaulting unknown kinds to topic.
func outlineCandidateKind(kind, slug string) string {
	if slug == "index" {
		return "index"
	}
	if !outlineKinds[strings.TrimSpace(kind)] {
		return "topic"
	}
	return strings.TrimSpace(kind)
}

// orderOutlineCandidates moves `index` first, keeping the planner's order otherwise.
func orderOutlineCandidates(cands []outlineCandidate) []outlineCandidate {
	sorted := make([]outlineCandidate, 0, len(cands))
	for _, c := range cands {
		if c.spec.Slug == "index" {
			sorted = append(sorted, c)
		}
	}
	for _, c := range cands {
		if c.spec.Slug != "index" {
			sorted = append(sorted, c)
		}
	}
	return sorted
}

// capOutlinePages caps the outline at maxOutlinePages, reporting dropped pages.
func capOutlinePages(cands []outlineCandidate, issues []string) ([]outlineCandidate, []string) {
	if len(cands) > maxOutlinePages {
		issues = append(issues, fmt.Sprintf("outline capped at %d pages; dropped %d",
			maxOutlinePages, len(cands)-maxOutlinePages))
		cands = cands[:maxOutlinePages]
	}
	return cands, issues
}

// resolveOutlineParents maps each slug to its validated parent ("" for top
// level), flattening unknown, self-referencing, and too-deep parents and
// reporting each repair in issues.
func resolveOutlineParents(cands []outlineCandidate, issues *[]string) map[string]string {
	accepted := make(map[string]bool, len(cands))
	for _, c := range cands {
		accepted[c.spec.Slug] = true
	}
	parent := make(map[string]string, len(cands))
	for _, c := range cands {
		slug := c.spec.Slug
		if slug == "index" {
			continue
		}
		pp := sanitizePlannedSlug(c.rawParent)
		switch {
		case pp == "":
		case pp == slug:
			*issues = append(*issues, fmt.Sprintf("page %q names itself as parent; flattened to top level", slug))
		case !accepted[pp]:
			*issues = append(*issues, fmt.Sprintf("parent %q of page %q is unknown; flattened to top level", pp, slug))
		default:
			parent[slug] = pp
		}
	}
	for _, c := range cands {
		if outlineTooDeep(c.spec.Slug, parent) {
			*issues = append(*issues, fmt.Sprintf("page %q exceeds depth %d; flattened to top level",
				c.spec.Slug, maxOutlineDepth))
			parent[c.spec.Slug] = ""
		}
	}
	return parent
}

// outlineTooDeep reports whether slug nests deeper than maxOutlineDepth.
func outlineTooDeep(slug string, parent map[string]string) bool {
	n := 1
	for cur := parent[slug]; cur != ""; cur = parent[cur] {
		n++
		if n > maxOutlineDepth {
			return true
		}
	}
	return false
}

// dedupeOutlineTitles makes every page title unique, case-insensitively. A later page whose title repeats an
// earlier one becomes "<Title> (<Parent title>)" when it has a parent, otherwise "<Title> (2)", "<Title> (3)"...
// Each rename is recorded in issues. specs is changed in place.
func dedupeOutlineTitles(specs []PageSpec, issues []string) []string {
	index := make(map[string]int, len(specs))
	for i, sp := range specs {
		index[sp.Slug] = i
	}
	used := make(map[string]bool, len(specs))
	// state: 0 pending, 1 in progress, 2 done. A parent is resolved before its children, so a child's
	// "(Parent title)" suffix uses the parent's final title.
	state := make([]int, len(specs))
	var resolve func(i int)
	resolve = func(i int) {
		if state[i] != 0 {
			return
		}
		state[i] = 1
		parent, hasParent := index[specs[i].ParentSlug]
		if hasParent && specs[i].ParentSlug != "" {
			resolve(parent)
		}
		state[i] = 2
		key := strings.ToLower(specs[i].Title)
		if !used[key] {
			used[key] = true
			return
		}
		base := specs[i].Title
		renamed := ""
		if hasParent && specs[i].ParentSlug != "" && specs[parent].Title != "" {
			if c := base + " (" + parentQualifier(specs[parent]) + ")"; !used[strings.ToLower(c)] {
				renamed = c
			}
		}
		for n := 2; renamed == ""; n++ {
			if c := fmt.Sprintf("%s (%d)", base, n); !used[strings.ToLower(c)] {
				renamed = c
			}
		}
		issues = append(issues, fmt.Sprintf("duplicate title %q on page %q renamed to %q", base, specs[i].Slug, renamed))
		specs[i].Title = renamed
		used[strings.ToLower(renamed)] = true
	}
	for i := range specs {
		resolve(i)
	}
	return issues
}

// parentQualifier names the parent in a renamed title. A section is named by its short folder name, so
// "Overview" under the "Desktop App (GUI)" section becomes "Overview (GUI)" rather than repeating the long title.
func parentQualifier(sp PageSpec) string {
	if sp.Kind == "section" && sp.Dir != "" && sp.Dir != "." {
		return humanizeTitle(path.Base(sp.Dir))
	}
	return sp.Title
}

// ErrOutlineParse marks an outline answer that is not valid JSON. Only this failure (and too few valid pages)
// earns the repair retry; transport or provider errors are not retried.
var ErrOutlineParse = errors.New("outline JSON could not be parsed")

// planOutlineWithRepair asks the synthesizer for an outline and validates it. An unparseable answer (ErrOutlineParse),
// or one with fewer than MinOutlinePages valid pages, gets exactly one retry whose RepairHint names the problems.
// Any other error is returned at once without retrying. A returned error
// means the caller should fall back to DefaultOutline.
func planOutlineWithRepair(
	ctx context.Context, synth Synthesizer, req OutlinePlanRequest, known func(path string) bool,
) (plannedOutline, error) {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		plan, err := synth.PlanOutline(ctx, req)
		if err != nil {
			if ctx.Err() != nil {
				return plannedOutline{}, ctx.Err()
			}
			if !errors.Is(err, ErrOutlineParse) {
				return plannedOutline{}, err
			}
			lastErr = err
			req.RepairHint = err.Error()
			continue
		}
		specs, issues := ValidateOutline(plan, known)
		if len(specs) >= MinOutlinePages {
			out := plannedOutline{specs: specs, issues: issues}
			if plan != nil {
				out.repoSummary = plan.RepoSummary
			}
			if req.Facts != nil && (len(specs) == 0 || specs[0].Slug != "index") {
				if defaults := DefaultOutline(req.Facts); len(defaults) > 0 && defaults[0].Slug == "index" {
					out.specs = append([]PageSpec{defaults[0]}, out.specs...)
				}
			}
			for i := range out.specs {
				out.specs[i].Order = i
			}
			return out, nil
		}
		problems := append(append([]string(nil), issues...), fmt.Sprintf("only %d valid pages", len(specs)))
		lastErr = errors.New(strings.Join(problems, "; "))
		req.RepairHint = strings.Join(problems, "; ") + fmt.Sprintf("; Need at least %d valid pages", MinOutlinePages)
	}
	return plannedOutline{}, lastErr
}

// knownOutlineFiles returns the predicate deciding which repo-relative files a planned page may cite. Indexed graph
// files and key files are accepted as they are. Any other path is accepted when it is repo-relative, has no ".."
// segment, is not a non-product path (vendored, generated or fixture output) and exists on disk as a regular file,
// so README.md, package.json, mise.toml and .fabrik/config.yaml survive even though the code graph never indexed them.
func knownOutlineFiles(facts *RepoFacts) func(path string) bool {
	if facts == nil {
		return func(string) bool { return false }
	}
	indexed := make(map[string]bool, len(facts.Graph.Files)+len(facts.KeyFiles))
	for _, f := range facts.Graph.Files {
		indexed[filepath.ToSlash(f.Path)] = true
	}
	for _, kf := range facts.KeyFiles {
		indexed[filepath.ToSlash(kf)] = true
	}
	root := facts.RepoRoot
	return func(p string) bool {
		p = strings.ReplaceAll(filepath.ToSlash(strings.TrimSpace(p)), "\\", "/")
		if p == "" {
			return false
		}
		if indexed[p] {
			return true
		}
		if root == "" || hasEscape(p) || strings.HasSuffix(p, "/") || isNonProductPath(p) {
			return false
		}
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(p)))
		return err == nil && info.Mode().IsRegular()
	}
}

// sanitizePlannedSlug lowercases each path segment, drops empty ones and keeps at most three segments.
func sanitizePlannedSlug(raw string) string {
	parts := strings.Split(filepath.ToSlash(strings.TrimSuffix(strings.TrimSpace(raw), ".md")), "/")
	var clean []string
	for _, p := range parts {
		if s := slugify(p); s != "" {
			clean = append(clean, s)
		}
	}
	if len(clean) > maxOutlineDepth {
		clean = clean[:maxOutlineDepth]
	}
	return strings.Join(clean, "/")
}
