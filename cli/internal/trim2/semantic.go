package trim2

import (
	"regexp"
	"strings"
)

// conceptCluster maps developer/SRE symptom vocabulary onto concrete code and
// runtime idioms so pure-Go scoring bridges zero-overlap vocabulary gaps
// (e.g. "hang" -> sync.Mutex / Lock / timeout, "off-by-one" -> <= / len / offset,
// "4xx retry raw" -> rawPin / Retry-After / 429, "cache economics" -> writeMult /
// readMult / rewritePen / perTurnBenefit) without a neural runtime.
type conceptCluster struct {
	queryTerms []string
	codeTerms  []string
}

//nolint:gochecknoglobals // read-only concept table, intentionally package-level.
var conceptClusters = []conceptCluster{
	{
		queryTerms: []string{
			"hang", "hangs", "hanging", "deadlock", "freeze", "frozen", "stuck", "forever", "block", "blocking",
		},
		codeTerms: []string{
			"mutex", "rwmutex", ".lock(", ".rlock(", ".unlock(", "waitgroup", "deadlock", "timeout", "chan ",
		},
	},
	{
		queryTerms: []string{"off-by-one", "bounds", "index", "range", "pagination", "paginate", "pages", "paging", "slice"},
		codeTerms:  []string{"<=", "len(", "cap(", "offset", "limit", "paginate", "slice", "start", "stop"},
	},
	{
		queryTerms: []string{"retry", "retries", "4xx", "429", "raw", "fallback", "pin", "pinned"},
		codeTerms:  []string{"rawpin", "retry-after", "429", "statuscode", "retry", "pinraw", "rawretry"},
	},
	{
		queryTerms: []string{
			"economics", "formula", "cost", "breakeven", "break-even", "pricing", "charge", "overcharge", "billing",
		},
		codeTerms: []string{
			"writemult", "readmult", "rewritepen", "perturnbenefit", "rewritedelta", "multiplier", "discount",
			"rate", "cost",
		},
	},
	{
		queryTerms: []string{
			"auth", "login", "authenticate", "permission", "forbidden", "unauthorized", "signature", "webhook",
		},
		codeTerms: []string{
			"jwt", "token", "bearer", "hmac", "verify", "credentials", "session", "oauth", "isadmin", "hasrole",
		},
	},
	{
		queryTerms: []string{"waste", "blob", "base64", "hex", "long", "path", "paths"},
		codeTerms:  []string{"iswasteline", "wastesubstrings", "b64run", "hexrun", "fkwaste"},
	},
	{
		queryTerms: []string{"crash", "crashed", "restart", "oom", "memory", "killed", "segfault"},
		codeTerms: []string{
			"oomkilled", "exitcode=137", "sigsegv", "panic:", "fatal:", "keyerror:", "runtimeerror:", "nil pointer",
		},
	},
	{
		queryTerms: []string{"tls", "ssl", "cert", "certificate", "https", "handshake"},
		codeTerms:  []string{"x509", "handshake", "tls", "cert", "cabundle", "rootca", "expired", "ssl_mode"},
	},
	{
		queryTerms: []string{"cache", "bust", "poison", "stale", "leak", "prefix"},
		codeTerms: []string{
			"prefixcache", "cachescope", "lookupreplacement", "rememberreplacement", "rawdecisionhandle", "ttl",
		},
	},
	{
		queryTerms: []string{"refund", "proration", "prorated", "credit", "cancel", "cancellation"},
		codeTerms:  []string{"refund", "credit_note", "prorat", "reversetransaction", "chargeback"},
	},
	{
		queryTerms: []string{
			"aria", "modal", "dialog", "a11y", "accessibility", "escape", "focus", "contrast", "dark-mode", "dark mode",
		},
		codeTerms: []string{"role=", "aria-", "keydown", "escape", "dark:text-", "dark:bg-", "tabindex", "onclose"},
	},
	{
		queryTerms: []string{"z-index", "overlap", "stacking", "sticky", "backdrop", "layer"},
		codeTerms:  []string{"z-index", "--z-", "position: sticky", "position: fixed", "backdrop"},
	},
	{
		queryTerms: []string{"rls", "row level", "row-level", "tenant", "with check", "policy"},
		codeTerms:  []string{"create policy", "with check", "current_setting", "row level security", "tenant_id"},
	},
	{
		queryTerms: []string{"readiness", "liveness", "probe", "unhealthy", "containerport", "connection refused"},
		codeTerms:  []string{"readinessprobe", "livenessprobe", "containerport", "httpget", "connection refused"},
	},
	{
		queryTerms: []string{"rate limit", "ratelimit", "sliding", "burst", "throttle", "429"},
		codeTerms:  []string{"ratelimit", "windowms", "timestamps", "burst", "429", "bucket"},
	},
}

// echoDecoyRe detects access-log / audit-log lines that embed untrusted user
// search queries inside URL query strings or quoted query fields — the exact
// surface attackers use for keyword-stuffing against lexical scorers.
var echoDecoyRe = regexp.MustCompile(`(?i)(?:[?&](?:q|query|search|term|prompt)=` +
	`|\b(?:query|search|prompt)\s*=\s*["'][^"']{12,})`)

// mayEchoQuery reports whether line can match echoDecoyRe: both alternatives
// require an '=' after a query-ish key.
func mayEchoQuery(line string) bool {
	return strings.IndexByte(line, '=') >= 0
}

// echoURLKeys and echoQuotedKeys are the query-ish keys of echoDecoyRe's two
// alternatives, ASCII-lowercased.
//
//nolint:gochecknoglobals // read-only key table, intentionally package-level.
var (
	echoURLKeys    = []string{"q", "query", "search", "term", "prompt"}
	echoQuotedKeys = []string{"query", "search", "prompt"}
)

// matchesEchoDecoy reports whether line matches echoDecoyRe. ASCII lines take a
// hand-rolled scanner that reproduces the expression exactly; lines with
// non-ASCII bytes fall back to the compiled expression, because Unicode simple
// folding can make a non-ASCII rune (such as 'ſ') match an ASCII key letter.
func matchesEchoDecoy(line string) bool {
	if !isASCII(line) {
		return echoDecoyRe.MatchString(line)
	}
	return isEchoDecoyASCII(line)
}

// isEchoDecoyASCII is matchesEchoDecoy reduced to ASCII input: either a URL-style
// "?q=" / "&query=" key, or a word-boundary "query = '<12+ chars>'" field.
func isEchoDecoyASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '?', '&':
			if echoURLKeyAt(s, i+1) {
				return true
			}
		case '=':
			if echoQuotedValueAt(s, i) {
				return true
			}
		}
	}
	return false
}

// echoURLKeyAt reports whether a query-ish key followed by '=' starts at i.
func echoURLKeyAt(s string, i int) bool {
	for _, k := range echoURLKeys {
		if hasPrefixFoldASCII(s, i, k) && i+len(k) < len(s) && s[i+len(k)] == '=' {
			return true
		}
	}
	return false
}

// echoQuotedValueAt reports whether the '=' at eq closes a word-boundary
// query/search/prompt key and opens a quoted value of 12 or more runes.
func echoQuotedValueAt(s string, eq int) bool {
	end := eq
	for end > 0 && isRegexSpaceByte(s[end-1]) {
		end--
	}
	for _, k := range echoQuotedKeys {
		start := end - len(k)
		if start < 0 || !hasPrefixFoldASCII(s, start, k) {
			continue
		}
		if start > 0 && isAlphaNumOrUnder(s[start-1]) {
			return false // \b needs a non-word byte (or the start) before the key
		}
		v := eq + 1
		for v < len(s) && isRegexSpaceByte(s[v]) {
			v++
		}
		if v >= len(s) || (s[v] != '"' && s[v] != '\'') {
			return false
		}
		runes := 0
		for _, r := range s[v+1:] {
			if r == '"' || r == '\'' {
				break
			}
			runes++
			if runes >= 12 {
				return true
			}
		}
		return false
	}
	return false
}

// hasPrefixFoldASCII reports whether s[i:] starts with the ASCII-lowercase key.
func hasPrefixFoldASCII(s string, i int, key string) bool {
	if len(s)-i < len(key) {
		return false
	}
	for k := 0; k < len(key); k++ {
		if lowerASCII(s[i+k]) != key[k] {
			return false
		}
	}
	return true
}

// isRegexSpaceByte matches Go regexp's \s class for ASCII bytes.
func isRegexSpaceByte(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\f', '\r':
		return true
	}
	return false
}

// applySemanticAndDecoyAdjustments refines Stage-2 line probabilities in pure
// Go (<0.5 ms) with three targeted signals:
//  1. Static code-concept affinity bridging zero-overlap vocabulary gaps.
//  2. Adversarial keyword-stuffing echo dampener for repetitive query-echo logs.
//  3. Rare WARN/anomaly protection in repetitive INFO/access logs.
func applySemanticAndDecoyAdjustments(lines []string, scores []float64, blank []bool, query, shape string) []float64 {
	n := len(lines)
	if n == 0 {
		return scores
	}
	out := make([]float64, n)
	copy(out, scores)

	qLower := strings.ToLower(query)

	// 1. Identify active concept clusters matching the query.
	var activeCodeTerms []string
	seenTerm := map[string]bool{}
	for _, cl := range conceptClusters {
		matched := false
		for _, qt := range cl.queryTerms {
			if strings.Contains(qLower, qt) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		for _, ct := range cl.codeTerms {
			if !seenTerm[ct] {
				seenTerm[ct] = true
				activeCodeTerms = append(activeCodeTerms, ct)
			}
		}
	}

	// Count templates to distinguish repetitive echo/INFO floods from rare anomalies.
	tmplCnt := make(map[string]int, n)
	tmplOf := make([]string, n)
	if shape == ShapeLog || shape == ShapeProse {
		var tc tmplCache
		for i, ln := range lines {
			if blank[i] {
				continue
			}
			body, _ := stripLineNumberInfo(strings.TrimSuffix(ln, "\r"))
			tk := tc.template(strings.TrimSpace(body))
			tmplOf[i] = tk
			tmplCnt[tk]++
		}
	}

	// 2. Apply concept boosts (on code/diff/log) and echo-decoy dampening (on logs).
	var lows []string
	var isEchoDecoy []bool
	echoDecoyCount := 0
	if shape == ShapeLog {
		lows, isEchoDecoy, echoDecoyCount = dampenEchoDecoys(lines, blank, tmplOf, tmplCnt)
	}

	for i, ln := range lines {
		if blank[i] {
			continue
		}
		low := strings.ToLower(strings.TrimSuffix(ln, "\r"))
		if lows != nil {
			low = lows[i]
		}

		// Dampen repetitive keyword-stuffed echo lines so they never crowd out real errors/warnings.
		if echoDecoyCount >= 3 && isEchoDecoy[i] {
			out[i] *= 0.12
			continue
		}

		// Boost rare WARN/anomaly lines inside repetitive INFO logs (especially when decoys exist).
		boostRareWarn(out, i, low, shape, tmplCnt[tmplOf[i]], n, echoDecoyCount)

		// Static code-concept affinity boost (bounded so it assists without swamping exact hits).
		applyConceptBoost(out, i, low, shape, activeCodeTerms)
	}

	return out
}

// dampenEchoDecoys flags repetitive log lines that echo the query inside URL or
// quoted fields, alongside the lowercased line table those lines need. A decoy
// only counts when its template repeats at least three times and the line is not
// a genuine error or warning.
func dampenEchoDecoys(
	lines []string, blank []bool, tmplOf []string, tmplCnt map[string]int,
) (lows []string, isEchoDecoy []bool, count int) {
	lows = make([]string, len(lines))
	isEchoDecoy = make([]bool, len(lines))
	for i, ln := range lines {
		if blank[i] {
			continue
		}
		low := strings.ToLower(strings.TrimSuffix(ln, "\r"))
		lows[i] = low
		if mayEchoQuery(ln) && matchesEchoDecoy(ln) && tmplCnt[tmplOf[i]] >= 3 &&
			!isCriticalErrLine(ln) &&
			!strings.Contains(low, " warn") && !strings.Contains(low, "level=warn") &&
			!strings.Contains(low, "[warn]") {
			isEchoDecoy[i] = true
			count++
		}
	}
	return lows, isEchoDecoy, count
}

// boostRareWarn lifts rare WARN/anomaly lines inside repetitive logs so they
// are never crowded out by template floods.
func boostRareWarn(out []float64, i int, low, shape string, tmplCount, n, echoDecoyCount int) {
	if shape != ShapeLog || tmplCount > 2 || n < 30 {
		return
	}
	isWarn := strings.Contains(low, " warn ") || strings.Contains(low, "level=warn") ||
		strings.Contains(low, "[warn]") || strings.Contains(low, `"level":"warn"`)
	if !isWarn {
		return
	}
	floor := 0.35
	if echoDecoyCount >= 3 {
		floor = 0.65
	}
	if out[i] < floor {
		out[i] = floor
	}
}

// applyConceptBoost adds a bounded affinity boost when the line mentions an
// active query-cluster code term.
func applyConceptBoost(out []float64, i int, low, shape string, activeCodeTerms []string) {
	if len(activeCodeTerms) == 0 || (shape != ShapeCode && shape != ShapeDiff && shape != ShapeLog) {
		return
	}
	hits := 0
	for _, ct := range activeCodeTerms {
		if strings.Contains(low, ct) {
			hits++
		}
	}
	if hits == 0 {
		return
	}
	boost := min(0.32, 0.14+0.09*float64(hits-1))
	if shape == ShapeCode || shape == ShapeDiff {
		out[i] = min(0.95, out[i]+boost)
	} else {
		out[i] = min(0.95, out[i]+0.5*boost)
	}
}
