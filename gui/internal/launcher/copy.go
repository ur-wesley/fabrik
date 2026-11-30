package launcher

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

// CopyConflictPolicy controls what happens when a destination path already exists.
type CopyConflictPolicy string

const (
	CopyConflictAsk       CopyConflictPolicy = "ask"
	CopyConflictRename    CopyConflictPolicy = "rename"
	CopyConflictSkip      CopyConflictPolicy = "skip"
	CopyConflictOverwrite CopyConflictPolicy = "overwrite"
)

// CopyToDirRequest describes copying one or more filesystem paths into a target directory.
type CopyToDirRequest struct {
	TargetDir string             `json:"target_dir"`
	RepoPath  string             `json:"repo_path"`
	Conflict  CopyConflictPolicy `json:"conflict"`
	Sources   []string           `json:"sources"`
}

// CopyEntryResult describes the per-source outcome of CopyToDirectory.
type CopyEntryResult struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Status      string `json:"status"`
	Error       string `json:"error,omitempty"`
}

// CopyToDirResult summarizes a CopyToDirectory operation.
type CopyToDirResult struct {
	TargetDir string            `json:"target_dir"`
	Conflicts []string          `json:"conflicts"`
	Entries   []CopyEntryResult `json:"entries"`
	Copied    int               `json:"copied"`
	Skipped   int               `json:"skipped"`
	Failed    int               `json:"failed"`
}

type preparedCopySource struct {
	raw     string
	absPath string
	info    os.FileInfo
	dstPath string
}

// CopyToDirectory copies files or directories from Sources into TargetDir.
func CopyToDirectory(req CopyToDirRequest) (CopyToDirResult, error) {
	targetDir := normalizeDirPath(req.TargetDir)
	if targetDir == "" {
		return CopyToDirResult{}, errors.New("target directory is empty")
	}
	targetInfo, err := os.Stat(targetDir)
	if err != nil {
		return CopyToDirResult{}, err
	}
	if !targetInfo.IsDir() {
		return CopyToDirResult{}, errors.New("target path is not a directory")
	}

	policy := normalizeConflictPolicy(req.Conflict)
	res := CopyToDirResult{
		TargetDir: targetDir,
		Conflicts: []string{},
		Entries:   []CopyEntryResult{},
	}
	if len(req.Sources) == 0 {
		return res, nil
	}

	prepared, earlyEntries := prepareCopySources(targetDir, req.RepoPath, req.Sources)
	for _, entry := range earlyEntries {
		recordEntry(&res, entry)
	}
	if len(prepared) == 0 {
		return res, nil
	}

	if policy == CopyConflictAsk {
		conflicts := detectCopyConflicts(prepared)
		if len(conflicts) > 0 {
			res.Conflicts = conflicts
			for _, item := range prepared {
				if _, existsErr := os.Lstat(item.dstPath); existsErr == nil {
					res.Entries = append(res.Entries, CopyEntryResult{
						Source:      item.absPath,
						Destination: item.dstPath,
						Status:      "conflict",
					})
				}
			}
			return res, nil
		}
	}

	for _, item := range prepared {
		entry := executeSingleCopy(item, policy)
		recordEntry(&res, entry)
	}
	return res, nil
}

func normalizeDirPath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	cleaned := repopath.CleanAbs(trimmed)
	if cleaned != "" {
		return cleaned
	}
	return filepath.Clean(repopath.ExpandHome(trimmed))
}

func normalizeConflictPolicy(raw CopyConflictPolicy) CopyConflictPolicy {
	switch CopyConflictPolicy(strings.ToLower(strings.TrimSpace(string(raw)))) {
	case CopyConflictAsk:
		return CopyConflictAsk
	case CopyConflictSkip:
		return CopyConflictSkip
	case CopyConflictOverwrite:
		return CopyConflictOverwrite
	case CopyConflictRename:
		return CopyConflictRename
	default:
		return CopyConflictRename
	}
}

func recordEntry(res *CopyToDirResult, entry CopyEntryResult) {
	res.Entries = append(res.Entries, entry)
	switch entry.Status {
	case "copied":
		res.Copied++
	case "skipped":
		res.Skipped++
	case "error":
		res.Failed++
	}
}

func prepareCopySources(targetDir, repoPath string, sources []string) ([]preparedCopySource, []CopyEntryResult) {
	prepared := make([]preparedCopySource, 0, len(sources))
	var early []CopyEntryResult
	seenSrc := make(map[string]struct{}, len(sources))

	for _, raw := range sources {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		absSrc, srcInfo, err := resolveCopySource(trimmed, repoPath)
		if err != nil {
			early = append(early, CopyEntryResult{
				Source: trimmed,
				Status: "error",
				Error:  err.Error(),
			})
			continue
		}
		normKey := strings.ToLower(absSrc)
		if _, dup := seenSrc[normKey]; dup {
			continue
		}
		seenSrc[normKey] = struct{}{}

		if srcInfo.IsDir() && isSameOrDescendantPath(absSrc, targetDir) {
			early = append(early, CopyEntryResult{
				Source: absSrc,
				Status: "error",
				Error:  "cannot copy a directory into itself or a subdirectory",
			})
			continue
		}

		dstPath := filepath.Join(targetDir, filepath.Base(absSrc))
		if dstInfo, statErr := os.Lstat(dstPath); statErr == nil && os.SameFile(srcInfo, dstInfo) {
			early = append(early, CopyEntryResult{
				Source:      absSrc,
				Destination: dstPath,
				Status:      "skipped",
				Error:       "already in target directory",
			})
			continue
		}

		prepared = append(prepared, preparedCopySource{
			raw:     trimmed,
			absPath: absSrc,
			info:    srcInfo,
			dstPath: dstPath,
		})
	}
	return prepared, early
}

func resolveCopySource(raw, repoPath string) (string, os.FileInfo, error) {
	candidate := strings.TrimSpace(strings.TrimPrefix(raw, "@"))
	if candidate == "" {
		return "", nil, errors.New("empty source path")
	}
	if abs, info, ok := statSourceCandidate(candidate, repoPath); ok {
		return abs, info, nil
	}
	filePart, line, col := repopath.SplitFileRef(candidate)
	if (line > 0 || col > 0) && filePart != "" {
		if abs, info, ok := statSourceCandidate(filePart, repoPath); ok {
			return abs, info, nil
		}
	}
	return "", nil, fmt.Errorf("source not found: %s", candidate)
}

func statSourceCandidate(candidate, repoPath string) (string, os.FileInfo, bool) {
	expanded := repopath.ExpandHome(candidate)
	if expanded == "" {
		return "", nil, false
	}
	var abs string
	if filepath.IsAbs(expanded) {
		abs = repopath.CleanAbs(expanded)
	} else if strings.TrimSpace(repoPath) != "" {
		resolved, err := repopath.Resolve(repoPath, expanded)
		if err == nil {
			abs = resolved
		}
	} else {
		abs = repopath.CleanAbs(expanded)
	}
	if abs == "" {
		return "", nil, false
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", nil, false
	}
	return abs, info, true
}

func detectCopyConflicts(items []preparedCopySource) []string {
	var conflicts []string
	seen := make(map[string]struct{})
	batchTargets := make(map[string]struct{}, len(items))
	for _, item := range items {
		name := filepath.Base(item.dstPath)
		norm := strings.ToLower(item.dstPath)
		_, dupInBatch := batchTargets[norm]
		batchTargets[norm] = struct{}{}
		if _, err := os.Lstat(item.dstPath); err == nil || dupInBatch {
			if _, ok := seen[strings.ToLower(name)]; !ok {
				seen[strings.ToLower(name)] = struct{}{}
				conflicts = append(conflicts, name)
			}
		}
	}
	return conflicts
}

func executeSingleCopy(item preparedCopySource, policy CopyConflictPolicy) CopyEntryResult {
	dst := item.dstPath
	if existingInfo, err := os.Lstat(dst); err == nil {
		res, nextDst, done := resolveCopyConflict(item, policy, dst, existingInfo)
		if done {
			return res
		}
		dst = nextDst
	}

	var copyErr error
	if item.info.IsDir() {
		copyErr = copyDirectoryRecursive(item.absPath, dst)
	} else {
		copyErr = copyRegularFile(item.absPath, dst, item.info.Mode().Perm())
	}
	if copyErr != nil {
		return CopyEntryResult{
			Source:      item.absPath,
			Destination: dst,
			Status:      "error",
			Error:       copyErr.Error(),
		}
	}
	return CopyEntryResult{
		Source:      item.absPath,
		Destination: dst,
		Status:      "copied",
	}
}

// resolveCopyConflict decides what to do when dst already exists. It returns
// done=true with the final result when no copy should proceed, or done=false
// with the destination the copy should proceed to.
func resolveCopyConflict(
	item preparedCopySource,
	policy CopyConflictPolicy,
	dst string,
	existing os.FileInfo,
) (CopyEntryResult, string, bool) {
	skipped := func(reason string) (CopyEntryResult, string, bool) {
		return CopyEntryResult{
			Source:      item.absPath,
			Destination: dst,
			Status:      "skipped",
			Error:       reason,
		}, dst, true
	}
	failed := func(msg string) (CopyEntryResult, string, bool) {
		return CopyEntryResult{
			Source:      item.absPath,
			Destination: dst,
			Status:      "error",
			Error:       msg,
		}, dst, true
	}
	if os.SameFile(item.info, existing) {
		return skipped("already in target directory")
	}
	switch policy {
	case CopyConflictSkip:
		return skipped("destination already exists")
	case CopyConflictOverwrite:
		if isSameOrDescendantPath(dst, item.absPath) {
			return failed("cannot overwrite ancestor directory")
		}
		if rmErr := os.RemoveAll(dst); rmErr != nil {
			return failed(rmErr.Error())
		}
		return CopyEntryResult{}, dst, false
	case CopyConflictAsk, CopyConflictRename:
		uniqueDst, genErr := uniqueRenamedPath(dst, item.info.IsDir())
		if genErr != nil {
			return failed(genErr.Error())
		}
		return CopyEntryResult{}, uniqueDst, false
	default:
		uniqueDst, genErr := uniqueRenamedPath(dst, item.info.IsDir())
		if genErr != nil {
			return failed(genErr.Error())
		}
		return CopyEntryResult{}, uniqueDst, false
	}
}

func uniqueRenamedPath(dst string, isDir bool) (string, error) {
	dir := filepath.Dir(dst)
	base := filepath.Base(dst)
	ext := ""
	stem := base
	if !isDir {
		ext = filepath.Ext(base)
		stem = strings.TrimSuffix(base, ext)
	}
	for i := 1; i <= 9999; i++ {
		candidate := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		if _, err := os.Lstat(candidate); os.IsNotExist(err) {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("too many existing copies for %s", base)
}

func copyRegularFile(src, dst string, perm os.FileMode) error {
	if perm == 0 {
		perm = 0o644
	}
	in, err := os.Open(src) //nolint:gosec // src validated via resolveCopySource (repo-relative or absolute file)
	if err != nil {
		return err
	}
	defer closeQuiet(in)

	if mkdirErr := os.MkdirAll(filepath.Dir(dst), 0o750); mkdirErr != nil {
		return mkdirErr
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm) //nolint:gosec // validated target dir
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		closeQuiet(out)
		return err
	}
	return out.Close()
}

func copyDirectoryRecursive(src, dst string) error {
	srcInfo, err := os.Stat(src)
	if err != nil {
		return err
	}
	perm := srcInfo.Mode().Perm()
	if mkdirErr := os.MkdirAll(dst, perm|0o700); mkdirErr != nil {
		return mkdirErr
	}

	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		srcChild := filepath.Join(src, entry.Name())
		dstChild := filepath.Join(dst, entry.Name())
		if entry.IsDir() {
			if err := copyDirectoryRecursive(srcChild, dstChild); err != nil {
				return err
			}
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if err := copyRegularFile(srcChild, dstChild, info.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}

func isSameOrDescendantPath(ancestor, candidate string) bool {
	anc := evalOrClean(ancestor)
	cand := evalOrClean(candidate)
	rel, err := filepath.Rel(anc, cand)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func evalOrClean(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return filepath.Clean(resolved)
	}
	return repopath.CleanAbs(path)
}
