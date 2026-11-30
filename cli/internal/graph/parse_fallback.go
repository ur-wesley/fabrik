package graph

import (
	"regexp"
	"strings"
)

// fallbackExtract is the grammar-missing line scanner (spec 2.1): same
// output shape as tree-sitter extraction, coarser. Parse failures route here
// and record Warn — the build never fails on a single file.
var (
	reFuncLine   = regexp.MustCompile(`^\s*(?:func\b|fn\b|def\b|function\b|class\b|struct\b|enum\b|trait\b|interface\b|type\b)\s+([A-Za-z_][A-Za-z0-9_]*)`)
	reMethodLine = regexp.MustCompile(`\)\s*([A-Za-z_][A-Za-z0-9_]*)\s*\(`)
	reImportLine = regexp.MustCompile(`^\s*(?:import\b|use\b|from\b)`)
	reCallLine   = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_.:]*)\s*\(`)
)

func fallbackExtract(relPath string, lang string, source []byte) fileExtract {
	fe := fileExtract{OK: false, VarTypes: map[string]map[string]string{}, RetTypes: map[string]string{}}
	lines := strings.Split(string(source), "\n")
	for i, ln := range lines {
		line := i + 1
		if m := reFuncLine.FindStringSubmatch(ln); m != nil {
			kind := "func"
			up := strings.TrimSpace(ln)
			switch {
			case strings.HasPrefix(up, "class"):
				kind = "class"
			case strings.HasPrefix(up, "struct"):
				kind = "struct"
			case strings.HasPrefix(up, "enum"):
				kind = "enum"
			case strings.HasPrefix(up, "trait"):
				kind = "trait"
			case strings.HasPrefix(up, "interface"), strings.HasPrefix(up, "type"):
				kind = "type"
			}
			addSymbol(&fe, extractedSymbol{
				Name: m[1], Short: m[1], Kind: kind,
				Signature: oneLine(ln), Line: line, EndLine: line,
			})
			continue
		}
		if reImportLine.MatchString(ln) {
			t := strings.TrimSpace(ln)
			t = strings.Trim(t, `"' ;`)
			fe.Imports = append(fe.Imports, extractedImport{Raw: t, Path: t, Kind: "absolute"})
			continue
		}
		if m := reCallLine.FindStringSubmatch(ln); m != nil {
			nm := lastSeg(m[1])
			if nm != "" && !isKeyword(nm) {
				fe.Calls = append(fe.Calls, extractedCall{Name: nm, Qualified: m[1], Line: line})
			}
		}
	}
	finalizeExtract(&fe)
	fe.Warn = "grammar-missing " + lang + " " + relPath
	return fe
}

func isKeyword(s string) bool {
	switch s {
	case "if", "for", "while", "switch", "return", "func", "def", "class", "import", "from", "use":
		return true
	}
	return false
}
