package chatgit

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// buildStaged records the staged changes (HEAD -> index).
func (ins *inspection) buildStaged(patch []byte) error {
	files, err := parsePatch(patch)
	if err != nil {
		return err
	}
	for _, file := range files {
		path := file.newPath
		if path == "" {
			return failure(KindInspect, "git reported a staged change without a path")
		}
		ins.staged[path] = true
		change := Change{
			ID:        stagedID(path),
			Source:    SourceStaged,
			Kind:      file.kind,
			Path:      path,
			Additions: hunkAdditions(file.hunks),
			Deletions: hunkDeletions(file.hunks),
			Binary:    file.binary,
		}
		if file.kind == KindRenamed {
			change.OldPath = file.oldPath
		}
		if !file.binary {
			change.Hunks = exportHunks(file.hunks)
		}
		ins.add(&changeDetail{change: change, body: digest(file.raw), all: file.hunks})
	}
	return nil
}

// buildUnstaged records the unstaged changes (index -> working tree).
func (ins *inspection) buildUnstaged(ctx context.Context, root string, patch []byte) error {
	files, err := parsePatch(patch)
	if err != nil {
		return err
	}
	for _, file := range files {
		path := file.newPath
		if file.kind == KindDeleted {
			path = file.oldPath
		}
		if path == "" {
			return failure(KindInspect, "git reported an unstaged change without a path")
		}
		if err := ins.addUnstaged(ctx, root, file, path); err != nil {
			return err
		}
	}
	return nil
}

// addUnstaged records one unstaged file section, either as hunk-level changes
// or as one whole-path change.
func (ins *inspection) addUnstaged(ctx context.Context, root string, file patchFile, path string) error {
	whole := Change{
		Source:    SourceUnstaged,
		Kind:      file.kind,
		Path:      path,
		Additions: hunkAdditions(file.hunks),
		Deletions: hunkDeletions(file.hunks),
		Binary:    file.binary,
	}
	if file.kind == KindRenamed {
		whole.OldPath = file.oldPath
	}
	split := file.kind == KindModified && !file.binary && !file.submodule &&
		!file.modeChanged && len(file.hunks) > 0
	if split && ins.staged[path] && hunksOverlap(ins.details[stagedID(path)].all, file.hunks) {
		whole.ID = unstagedID(path)
		whole.Unsplittable = true
		whole.Note = fmt.Sprintf(
			"%s has staged edits inside its unstaged hunks; commit %s first, then inspect again to split the rest",
			path, stagedID(path))
		return ins.addWholeUnstaged(ctx, root, file, whole)
	}
	if split {
		return ins.addHunks(whole, file)
	}
	whole.ID = unstagedID(path)
	if ins.staged[path] {
		whole.Unsplittable = true
		whole.Note = fmt.Sprintf(
			"%s must be committed as one unit because its staged edits cannot be kept apart; commit %s first",
			path, stagedID(path))
	}
	return ins.addWholeUnstaged(ctx, root, file, whole)
}

// addWholeUnstaged records a whole-path unstaged change.
func (ins *inspection) addWholeUnstaged(ctx context.Context, root string, file patchFile, change Change) error {
	if !file.binary {
		change.Hunks = exportHunks(file.hunks)
	}
	body := digest(file.raw)
	if file.binary || change.Unsplittable {
		oid, err := worktreeBlobOID(ctx, root, change.Path)
		if err != nil {
			return err
		}
		body = digest(body, oid)
		ins.extras = append(ins.extras, "unstaged\x00"+change.Path+"\x00"+oid)
	}
	ins.add(&changeDetail{change: change, body: body})
	return nil
}

// addHunks records one change per unstaged hunk.
func (ins *inspection) addHunks(whole Change, file patchFile) error {
	seen := make(map[string]int, len(file.hunks))
	for index, hunk := range file.hunks {
		body := hunkDigest(hunk)
		seen[body]++
		exported := exportHunk(index+1, hunk)
		change := whole
		change.ID = hunkID(whole.Path, body, seen[body])
		change.Additions = exported.Additions
		change.Deletions = exported.Deletions
		change.Hunk = &exported
		complete := hunk
		ins.add(&changeDetail{change: change, body: body, hunk: &complete, all: file.hunks, index: index})
	}
	return nil
}

// buildUntracked records untracked files.
func (ins *inspection) buildUntracked(ctx context.Context, root string, paths []string) error {
	for _, path := range paths {
		oid, err := worktreeBlobOID(ctx, root, path)
		if err != nil {
			return err
		}
		if oid == "absent" {
			return failure(KindStaleSnapshot, "%s disappeared while the checkout was inspected", path)
		}
		additions, binary := fileSummary(filepath.Join(root, filepath.FromSlash(path)))
		change := Change{
			ID:        untrackedID(path),
			Source:    SourceUntracked,
			Kind:      KindAdded,
			Path:      path,
			Additions: additions,
			Binary:    binary,
		}
		ins.add(&changeDetail{change: change, body: digest("untracked", path, oid)})
		ins.extras = append(ins.extras, "untracked\x00"+path+"\x00"+oid)
	}
	return nil
}

// addConflict records an unmerged path.
func (ins *inspection) addConflict(path string) {
	ins.add(&changeDetail{change: Change{
		ID:           conflictID(path),
		Source:       SourceConflict,
		Kind:         KindUnmerged,
		Path:         path,
		Unsplittable: true,
		Note:         "the index holds unmerged stages for this path; resolve the merge before committing",
	}})
}

// fileSummary counts lines and detects binary content in a bounded read.
func fileSummary(path string) (int, bool) {
	//nolint:gosec // the path is a worktree file Git reported as untracked.
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	if len(data) > maxHashFileBytes {
		data = data[:maxHashFileBytes]
	}
	if len(data) == 0 {
		return 0, false
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return 0, true
	}
	lines := bytes.Count(data, []byte{'\n'})
	if data[len(data)-1] != '\n' {
		lines++
	}
	return lines, false
}

// hunkAdditions and hunkDeletions total a set of hunks.
func hunkAdditions(hunks []patchHunk) int {
	total := 0
	for _, hunk := range hunks {
		for _, line := range hunk.lines {
			if line.op == '+' {
				total++
			}
		}
	}
	return total
}

// hunkDeletions totals the removed lines of a set of hunks.
func hunkDeletions(hunks []patchHunk) int {
	total := 0
	for _, hunk := range hunks {
		for _, line := range hunk.lines {
			if line.op == '-' {
				total++
			}
		}
	}
	return total
}

// exportHunks converts parsed hunks into their public view.
func exportHunks(hunks []patchHunk) []Hunk {
	if len(hunks) == 0 {
		return nil
	}
	exported := make([]Hunk, 0, len(hunks))
	for index, hunk := range hunks {
		exported = append(exported, exportHunk(index+1, hunk))
	}
	return exported
}

// exportHunk converts one parsed hunk into its public view.
func exportHunk(index int, hunk patchHunk) Hunk {
	return Hunk{
		Index:     index,
		OldStart:  hunk.oldStart,
		OldLines:  hunk.oldLines,
		NewStart:  hunk.newStart,
		NewLines:  hunk.newLines,
		Context:   clip(hunk.context, maxPreviewLineBytes),
		Additions: hunkAdditions([]patchHunk{hunk}),
		Deletions: hunkDeletions([]patchHunk{hunk}),
		Preview:   hunkPreview(hunk),
	}
}

// hunkPreview quotes the bounded beginning of a hunk body.
func hunkPreview(hunk patchHunk) string {
	var buf strings.Builder
	lines := 0
	for _, line := range hunk.lines {
		if lines >= maxPreviewLines || buf.Len() >= maxPreviewBytes {
			break
		}
		buf.WriteByte(line.op)
		buf.WriteString(clip(line.text, maxPreviewLineBytes))
		buf.WriteByte('\n')
		lines++
	}
	return buf.String()
}

// clip shortens text to max bytes without splitting a rune.
func clip(text string, max int) string {
	if len(text) <= max {
		return text
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + "..."
}

// hunksOverlap reports whether a staged hunk's index range intersects an
// unstaged hunk's index range: the two edits would rewrite each other.
func hunksOverlap(staged, unstaged []patchHunk) bool {
	for _, left := range staged {
		if left.newLines == 0 {
			continue
		}
		for _, right := range unstaged {
			if right.oldLines == 0 {
				continue
			}
			if left.newStart < right.oldStart+right.oldLines && right.oldStart < left.newStart+left.newLines {
				return true
			}
		}
	}
	return false
}
