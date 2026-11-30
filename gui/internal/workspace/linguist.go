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
var linguistByName = map[string]languageSpec{
	"Go":         {Name: "Go", Category: catProgramming, Color: "#00ADD8"},
	"TypeScript": {Name: "TypeScript", Category: catProgramming, Color: "#3178C6"},
	"JavaScript": {Name: "JavaScript", Category: catProgramming, Color: "#F1E05A"},
	"Rust":       {Name: "Rust", Category: catProgramming, Color: "#DEA584"},
	"Python":     {Name: "Python", Category: catProgramming, Color: "#3572A5"},
	"Ruby":       {Name: "Ruby", Category: catProgramming, Color: "#701516"},
	"Shell":      {Name: "Shell", Category: catProgramming, Color: "#89E051"},
	"PowerShell": {Name: "PowerShell", Category: catProgramming, Color: "#012456"},
	"C":          {Name: "C", Category: catProgramming, Color: "#555555"},
	"C++":        {Name: "C++", Category: catProgramming, Color: "#F34B7D"},
	"Java":       {Name: "Java", Category: catProgramming, Color: "#B07219"},
	"Kotlin":     {Name: "Kotlin", Category: catProgramming, Color: "#A97BFF"},
	"PHP":        {Name: "PHP", Category: catProgramming, Color: "#4F5D95"},
	"Swift":      {Name: "Swift", Category: catProgramming, Color: "#F05138"},
	"C#":         {Name: "C#", Category: catProgramming, Color: "#178600"},
	"Dockerfile": {Name: "Dockerfile", Category: catProgramming, Color: "#384D54"},
	"Makefile":   {Name: "Makefile", Category: catProgramming, Color: "#427819"},
	"Batchfile":  {Name: "Batchfile", Category: catProgramming, Color: "#C1F12E"},
	"HTML":       {Name: "HTML", Category: catMarkup, Color: "#E34C26"},
	"CSS":        {Name: "CSS", Category: catMarkup, Color: "#663399"},
	"SCSS":       {Name: "SCSS", Category: catMarkup, Color: "#C6538C"},
	"Svelte":     {Name: "Svelte", Category: catMarkup, Color: "#FF3E00"},
	"Vue":        {Name: "Vue", Category: catMarkup, Color: "#41B883"},
	"SQL":        {Name: "SQL", Category: catData, Color: "#E38C00"},
	"JSON":       {Name: "JSON", Category: catData, Color: "#292929"},
	"YAML":       {Name: "YAML", Category: catData, Color: "#CB171E"},
	"TOML":       {Name: "TOML", Category: catData, Color: "#9C4221"},
	"XML":        {Name: "XML", Category: catData, Color: "#0060AC"},
	"Markdown":   {Name: "Markdown", Category: catProse, Color: "#083FA1"},
	"Text":       {Name: "Text", Category: catProse, Color: "#8B949E"},
}

//nolint:gochecknoglobals // process-wide language tables; immutable after init, safe for concurrent reads.
var linguistByExt = map[string]string{
	".go":       "Go",
	".ts":       "TypeScript",
	".tsx":      "TypeScript",
	".mts":      "TypeScript",
	".cts":      "TypeScript",
	".js":       "JavaScript",
	".jsx":      "JavaScript",
	".mjs":      "JavaScript",
	".cjs":      "JavaScript",
	".rs":       "Rust",
	".py":       "Python",
	".rb":       "Ruby",
	".rake":     "Ruby",
	".sh":       "Shell",
	".bash":     "Shell",
	".zsh":      "Shell",
	".ps1":      "PowerShell",
	".psm1":     "PowerShell",
	".bat":      "Batchfile",
	".cmd":      "Batchfile",
	".c":        "C",
	".cpp":      "C++",
	".cc":       "C++",
	".cxx":      "C++",
	".hpp":      "C++",
	".hh":       "C++",
	".java":     "Java",
	".kt":       "Kotlin",
	".kts":      "Kotlin",
	".php":      "PHP",
	".swift":    "Swift",
	".cs":       "C#",
	".html":     "HTML",
	".htm":      "HTML",
	".css":      "CSS",
	".scss":     "SCSS",
	".svelte":   "Svelte",
	".vue":      "Vue",
	".sql":      "SQL",
	".json":     "JSON",
	".jsonl":    "JSON",
	".jsonc":    "JSON",
	".yaml":     "YAML",
	".yml":      "YAML",
	".toml":     "TOML",
	".xml":      "XML",
	".svg":      "XML",
	".md":       "Markdown",
	".mdx":      "Markdown",
	".markdown": "Markdown",
	".txt":      "Text",
}

//nolint:gochecknoglobals // process-wide language tables; immutable after init, safe for concurrent reads.
var linguistExactFilename = map[string]string{
	"dockerfile":  "Dockerfile",
	"makefile":    "Makefile",
	"gnumakefile": "Makefile",
	"rakefile":    "Ruby",
	"gemfile":     "Ruby",
	"justfile":    "Makefile",
	".bashrc":     "Shell",
	".zshrc":      "Shell",
}

//nolint:gochecknoglobals // process-wide language tables; immutable after init, safe for concurrent reads.
var linguistGeneratedExact = map[string]bool{
	"go.sum":            true,
	"package-lock.json": true,
	"yarn.lock":         true,
	"pnpm-lock.yaml":    true,
	"bun.lock":          true,
	"bun.lockb":         true,
	"cargo.lock":        true,
	"gemfile.lock":      true,
	"poetry.lock":       true,
	"composer.lock":     true,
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
		strings.Contains(lower, "automatically generated") && strings.Contains(lower, "do not edit")
}

func isDefaultGeneratedPath(relSlash, nameLower string) bool {
	if linguistGeneratedExact[nameLower] {
		return true
	}
	if strings.HasSuffix(nameLower, ".min.js") ||
		strings.HasSuffix(nameLower, ".min.css") ||
		strings.HasSuffix(nameLower, ".map") ||
		strings.HasSuffix(nameLower, ".pb.go") ||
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

func detectShebangLanguage(header []byte) string {
	firstLine, _, _ := strings.Cut(string(header), "\n")
	if !strings.HasPrefix(firstLine, "#!") {
		return ""
	}
	lower := strings.ToLower(firstLine)
	switch {
	case strings.Contains(lower, "python"):
		return "Python"
	case strings.Contains(lower, "node") || strings.Contains(lower, "bun") || strings.Contains(lower, "deno"):
		return "JavaScript"
	case strings.Contains(lower, "ruby"):
		return "Ruby"
	case strings.Contains(lower, "pwsh") || strings.Contains(lower, "powershell"):
		return "PowerShell"
	case strings.Contains(lower, "sh") || strings.Contains(lower, "bash") || strings.Contains(lower, "zsh"):
		return "Shell"
	}
	return ""
}

func lookupLanguageSpec(name string) (languageSpec, bool) {
	if spec, ok := linguistByName[name]; ok {
		return spec, true
	}
	for k, spec := range linguistByName {
		if strings.EqualFold(k, name) {
			return spec, true
		}
	}
	return languageSpec{Name: name, Category: catProgramming, Color: linguistOtherColor}, true
}

func colorForLanguage(name string) string {
	if spec, ok := linguistByName[name]; ok {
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
		needHeader:    ext == "" || ext == ".h" || ext == ".go" || ext == ".ts" || ext == ".js",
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
	if exact, ok := linguistExactFilename[pre.nameLower]; ok {
		return exact
	}
	if pre.ext == ".h" {
		s := string(header)
		if strings.Contains(s, "namespace ") || strings.Contains(s, "template<") ||
			strings.Contains(s, "class ") || strings.Contains(s, "std::") {
			return "C++"
		}
		return "C"
	}
	if mapped, ok := linguistByExt[pre.ext]; ok {
		return mapped
	}
	if pre.ext == "" && len(header) > 0 {
		return detectShebangLanguage(header)
	}
	return ""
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
