package wiki

// OutlineFromManifest rebuilds the page outline from a previous manifest so an update build keeps slugs,
// paths and hierarchy stable. Source files that no longer exist are dropped; a page left with no files is
// still returned and its slug is listed in missing.
func OutlineFromManifest(m Manifest, exists func(rel string) bool) (specs []PageSpec, missing []string) {
	specs = make([]PageSpec, 0, len(m.Pages))
	for i, p := range m.Pages {
		sp := PageSpec{
			Slug:           p.Slug,
			ParentSlug:     p.ParentSlug,
			Title:          p.Title,
			Dir:            p.Dir,
			Kind:           p.Kind,
			RelPath:        p.Path,
			Order:          i,
			Summary:        p.Summary,
			Communities:    append([]int(nil), p.Communities...),
			Processes:      append([]string(nil), p.Processes...),
			FocusQuestions: append([]string(nil), p.FocusQuestions...),
		}
		for _, f := range p.SourceFiles {
			if exists == nil || exists(f) {
				sp.SourceFiles = append(sp.SourceFiles, f)
			}
		}
		if len(p.SourceFiles) > 0 && len(sp.SourceFiles) == 0 {
			missing = append(missing, p.Slug)
		}
		specs = append(specs, sp)
	}
	return specs, missing
}

// UncoveredSubsystems returns subsystems with at least minFiles files where no file is cited by any page.
func UncoveredSubsystems(facts *RepoFacts, specs []PageSpec, minFiles int) []Subsystem {
	if facts == nil {
		return nil
	}
	cited := make(map[string]bool)
	for _, sp := range specs {
		for _, f := range sp.SourceFiles {
			cited[f] = true
		}
	}
	var out []Subsystem
	for _, s := range facts.Subsystems {
		if len(s.Files) < minFiles {
			continue
		}
		covered := false
		for _, f := range s.Files {
			if cited[f] {
				covered = true
				break
			}
		}
		if !covered {
			out = append(out, s)
		}
	}
	return out
}

// MergeExtension inserts added pages into specs without touching existing slugs. Pages whose slug is taken
// are dropped; a child goes after its parent's last descendant and top-level pages go before `development`.
// Order is recomputed.
func MergeExtension(specs []PageSpec, added []PageSpec) []PageSpec {
	out := append([]PageSpec(nil), specs...)
	taken := make(map[string]bool, len(out))
	for _, s := range out {
		taken[s.Slug] = true
	}
	for _, a := range added {
		if a.Slug == "" || taken[a.Slug] {
			continue
		}
		taken[a.Slug] = true
		at := insertIndex(out, a.ParentSlug)
		out = append(out, PageSpec{})
		copy(out[at+1:], out[at:])
		out[at] = a
	}
	for i := range out {
		out[i].Order = i
	}
	return out
}

func insertIndex(specs []PageSpec, parent string) int {
	if parent != "" {
		pi := -1
		for i, s := range specs {
			if s.Slug == parent {
				pi = i
				break
			}
		}
		if pi >= 0 {
			end := pi
			for i := pi + 1; i < len(specs); i++ {
				if isDescendant(specs, i, parent) {
					end = i
				}
			}
			return end + 1
		}
	}
	for i, s := range specs {
		if s.Slug == "development" {
			return i
		}
	}
	return len(specs)
}

func isDescendant(specs []PageSpec, i int, ancestor string) bool {
	byslug := make(map[string]string, len(specs))
	for _, s := range specs {
		byslug[s.Slug] = s.ParentSlug
	}
	p := specs[i].ParentSlug
	for depth := 0; p != "" && depth < 16; depth++ {
		if p == ancestor {
			return true
		}
		p = byslug[p]
	}
	return false
}
