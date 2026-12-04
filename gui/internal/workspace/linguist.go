package workspace

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ur-wesley/fabrik/cli/langcatalog"
)

type linguistCategory string

const (
	catProgramming linguistCategory = "programming"
	catMarkup      linguistCategory = "markup"
	catData        linguistCategory = "data"
	catProse       linguistCategory = "prose"
)

type languageSpec struct {
	Name     string
	Category linguistCategory
	Color    string
}

const (
	linguistOtherColor      = "#8B949E"
	linguistMaxPrimary      = 7
	linguistMinPercentShare = 0.5
	linguistHeaderPeekBytes = 512
)

//nolint:gochecknoglobals // process-wide language tables; immutable after init, safe for concurrent reads.
var linguistGeneratedExact = map[string]bool{
	"go.sum":             true,
	"package-lock.json":  true,
	"yarn.lock":          true,
	"pnpm-lock.yaml":     true,
	"bun.lock":           true,
	"bun.lockb":          true,
	"cargo.lock":         true,
	"gemfile.lock":       true,
	"poetry.lock":        true,
	"composer.lock":      true,
	"pubspec.lock":       true,
	"uv.lock":            true,
	"pdm.lock":           true,
	"pipfile.lock":       true,
	"mix.lock":           true,
	"podfile.lock":       true,
	"package.resolved":   true,
	"flake.lock":         true,
	"deno.lock":          true,
	"gradle.lockfile":    true,
	"packages.lock.json": true,
}

//nolint:gochecknoglobals // process-wide language tables; immutable after init, safe for concurrent reads.
var linguistDocDirs = map[string]bool{
	"docs":          true,
	"doc":           true,
	"documentation": true,
	"man":           true,
}

type gitAttrRule struct {
	pattern          string
	vendored         *bool
	generated        *bool
	documentation    *bool
	detectable       *bool
	overrideLanguage string
}

func loadGitAttributes(root string) []gitAttrRule {
	raw, err := os.ReadFile(filepath.Join(root, ".gitattributes")) //nolint:gosec // fixed name under repo root
	if err != nil {
		return nil
	}
	var rules []gitAttrRule
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) < 2 {
			continue
		}
		rule := gitAttrRule{pattern: strings.TrimPrefix(fields[0], "/")}
		relevant := false
		for _, attr := range fields[1:] {
			neg := strings.HasPrefix(attr, "-")
			body := strings.TrimPrefix(attr, "-")
			key, val, hasEq := strings.Cut(body, "=")
			key = strings.ToLower(key)
			if !strings.HasPrefix(key, "linguist-") {
				continue
			}
			relevant = true
			if key == "linguist-language" && hasEq && !neg {
				rule.overrideLanguage = strings.TrimSpace(val)
				continue
			}
			flag := !neg
			if hasEq {
				lowerVal := strings.ToLower(strings.TrimSpace(val))
				switch lowerVal {
				case "false", "0":
					flag = false
				case "true", "1":
					flag = true
				}
			}
			switch key {
			case "linguist-vendored":
				v := flag
				rule.vendored = &v
			case "linguist-generated":
				v := flag
				rule.generated = &v
			case "linguist-documentation":
				v := flag
				rule.documentation = &v
			case "linguist-detectable":
				v := flag
				rule.detectable = &v
			}
		}
		if relevant {
			rules = append(rules, rule)
		}
	}
	return rules
}

func matchGitAttrPattern(pattern, relSlash string) bool {
	p := strings.TrimPrefix(strings.ReplaceAll(pattern, "\\", "/"), "./")
	if p == "" {
		return false
	}
	if strings.HasSuffix(p, "/**") {
		prefix := strings.TrimSuffix(p, "/**")
		return relSlash == prefix || strings.HasPrefix(relSlash, prefix+"/")
	}
	if strings.HasSuffix(p, "/") {
		prefix := strings.TrimSuffix(p, "/")
		return relSlash == prefix || strings.HasPrefix(relSlash, prefix+"/")
	}
	if !strings.Contains(p, "/") {
		if ok, err := path.Match(p, path.Base(relSlash)); err == nil && ok {
			return true
		}
	}
	if ok, err := path.Match(p, relSlash); err == nil && ok {
		return true
	}
	return false
}

func peekFileHeader(fullPath string) []byte {
	f, err := os.Open(fullPath) //nolint:gosec // walk-discovered repo path
	if err != nil {
		return nil
	}
	defer func() {
		//nolint:errcheck // best-effort: header-peek close; the bytes are already read or nil.
		_ = f.Close()
	}()
	buf := make([]byte, linguistHeaderPeekBytes)
	n, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil
	}
	return buf[:n]
}

func isGeneratedContentHeader(header []byte) bool {
	if len(header) == 0 {
		return false
	}
	if bytes.IndexByte(header, 0) >= 0 {
		return true
	}
	lower := strings.ToLower(string(header))
	return strings.Contains(lower, "code generated") && strings.Contains(lower, "do not edit") ||
		strings.Contains(lower, "automatically generated") && strings.Contains(lower, "do not edit") ||
		strings.Contains(lower, "generated code") && strings.Contains(lower, "do not modify")
}

func isDefaultGeneratedPath(relSlash, nameLower string) bool {
	if linguistGeneratedExact[nameLower] {
		return true
	}
	if strings.HasSuffix(nameLower, ".min.js") ||
		strings.HasSuffix(nameLower, ".min.css") ||
		strings.HasSuffix(nameLower, ".map") ||
		strings.HasSuffix(nameLower, ".pb.go") ||
		strings.HasSuffix(nameLower, ".g.dart") ||
		strings.HasSuffix(nameLower, ".freezed.dart") ||
		strings.HasSuffix(nameLower, ".gr.dart") ||
		strings.HasSuffix(nameLower, ".mocks.dart") ||
		strings.Contains(nameLower, ".generated.") {
		return true
	}
	if strings.HasPrefix(relSlash, "gui/frontend/bindings/") || strings.HasPrefix(relSlash, "frontend/bindings/") {
		return true
	}
	return false
}

func isDefaultDocPath(relSlash, nameLower string) bool {
	firstSeg, _, _ := strings.Cut(relSlash, "/")
	if linguistDocDirs[strings.ToLower(firstSeg)] {
		return true
	}
	if strings.HasPrefix(nameLower, "readme") ||
		strings.HasPrefix(nameLower, "changelog") ||
		strings.HasPrefix(nameLower, "contributing") ||
		strings.HasPrefix(nameLower, "license") {
		return true
	}
	return false
}

func lookupLanguageSpec(name string) (languageSpec, bool) {
	if spec, ok := langcatalog.SpecForName(name); ok {
		return languageSpec{
			Name:     spec.Name,
			Category: linguistCategory(spec.Category),
			Color:    spec.Color,
		}, true
	}
	return languageSpec{Name: name, Category: catProgramming, Color: linguistOtherColor}, true
}

func colorForLanguage(name string) string {
	if spec, ok := langcatalog.SpecForName(name); ok {
		return spec.Color
	}
	return linguistOtherColor
}

type linguistClassification struct {
	Language                string
	EligibleForCode         bool
	EligibleForAll          bool
	ExcludedAsBuildOrVendor bool
}

type linguistPreclass struct {
	name               string
	nameLower          string
	ext                string
	langOverride       string
	excludedByPath     bool
	documentation      bool
	hasDetectableOver  bool
	detectableOverride bool
	needHeader         bool
}

func preclassifyFileLinguist(relSlash, name string, attrRules []gitAttrRule) linguistPreclass {
	nameLower := strings.ToLower(name)
	ext := strings.ToLower(filepath.Ext(name))
	if strings.HasPrefix(nameLower, ".") && strings.Count(nameLower, ".") == 1 {
		ext = ""
	}

	vendored := false
	generated := isDefaultGeneratedPath(relSlash, nameLower)
	documentation := isDefaultDocPath(relSlash, nameLower)
	var detectableOverride *bool
	langOverride := ""

	for _, r := range attrRules {
		if !matchGitAttrPattern(r.pattern, relSlash) {
			continue
		}
		if r.vendored != nil {
			vendored = *r.vendored
		}
		if r.generated != nil {
			generated = *r.generated
		}
		if r.documentation != nil {
			documentation = *r.documentation
		}
		if r.detectable != nil {
			v := *r.detectable
			detectableOverride = &v
		}
		if r.overrideLanguage != "" {
			langOverride = r.overrideLanguage
		}
	}

	if vendored || generated {
		return linguistPreclass{
			name:           name,
			nameLower:      nameLower,
			ext:            ext,
			excludedByPath: true,
		}
	}

	pre := linguistPreclass{
		name:          name,
		nameLower:     nameLower,
		ext:           ext,
		documentation: documentation,
		langOverride:  langOverride,
		needHeader:    ext == "" || ext == ".h" || ext == ".go" || ext == ".ts" || ext == ".js" || ext == ".dart" || ext == ".m",
	}
	if detectableOverride != nil {
		pre.hasDetectableOver = true
		pre.detectableOverride = *detectableOverride
	}
	return pre
}

func finalizeFileLinguist(pre linguistPreclass, header []byte) linguistClassification {
	if pre.excludedByPath {
		return linguistClassification{ExcludedAsBuildOrVendor: true}
	}
	if pre.needHeader && isGeneratedContentHeader(header) {
		return linguistClassification{ExcludedAsBuildOrVendor: true}
	}

	langName := resolveFinalLangName(pre, header)

	if langName == "" {
		return linguistClassification{
			Language:       languageForFile(pre.name),
			EligibleForAll: pre.ext != "",
		}
	}

	spec, _ := lookupLanguageSpec(langName)
	eligibleCode := !pre.documentation && (spec.Category == catProgramming || spec.Category == catMarkup)
	if pre.hasDetectableOver {
		eligibleCode = pre.detectableOverride
	}

	return linguistClassification{
		Language:        spec.Name,
		EligibleForCode: eligibleCode,
		EligibleForAll:  true,
	}
}

// resolveFinalLangName picks the language name for header-bearing content.
func resolveFinalLangName(pre linguistPreclass, header []byte) string {
	if pre.langOverride != "" {
		return pre.langOverride
	}
	return langcatalog.ResolveLanguageName(pre.name, string(header))
}

func buildLinguistStats(files map[string]int, bytesByLang map[string]int64) ([]ProjectLanguageStat, int64) {
	var totalBytes int64
	for _, b := range bytesByLang {
		totalBytes += b
	}
	if len(bytesByLang) == 0 || totalBytes <= 0 {
		return []ProjectLanguageStat{}, 0
	}

	stats := make([]ProjectLanguageStat, 0, len(bytesByLang))
	for lang, b := range bytesByLang {
		if b <= 0 {
			continue
		}
		pct := float64(b) * 100.0 / float64(totalBytes)
		stats = append(stats, ProjectLanguageStat{
			Language: lang,
			Color:    colorForLanguage(lang),
			Files:    files[lang],
			Bytes:    b,
			Percent:  pct,
		})
	}

	sort.Slice(stats, func(i, j int) bool {
		if stats[i].Bytes != stats[j].Bytes {
			return stats[i].Bytes > stats[j].Bytes
		}
		if stats[i].Files != stats[j].Files {
			return stats[i].Files > stats[j].Files
		}
		return stats[i].Language < stats[j].Language
	})

	var primary []ProjectLanguageStat
	otherFiles := 0
	var otherBytes int64
	for i, item := range stats {
		if i < linguistMaxPrimary && (item.Percent >= linguistMinPercentShare || len(stats) <= linguistMaxPrimary) {
			primary = append(primary, item)
		} else {
			otherFiles += item.Files
			otherBytes += item.Bytes
		}
	}
	if otherBytes > 0 {
		primary = append(primary, ProjectLanguageStat{
			Language: "Other",
			Color:    linguistOtherColor,
			Files:    otherFiles,
			Bytes:    otherBytes,
			Percent:  float64(otherBytes) * 100.0 / float64(totalBytes),
		})
	}
	if primary == nil {
		primary = []ProjectLanguageStat{}
	}
	return primary, totalBytes
}
