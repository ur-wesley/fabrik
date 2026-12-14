package trim2

import (
	"math/rand"
	"strings"
	"testing"
)

// TestForestEvalBatchMatchesRaw locks the cache-tiled batch evaluator to the
// per-row tree walk: every score must be bit-identical, for the raw stage-1 sum
// and for the stage-2 probability.
func TestForestEvalBatchMatchesRaw(t *testing.T) {
	m, err := model()
	if err != nil {
		t.Fatal(err)
	}
	for _, ctx := range []string{logContext(), benchContext(2000), benchContext(20000) + logContext()} {
		lines, rows, aux := LineFeaturesWithAux(ctx, logQuery)
		want := make([]float64, len(lines))
		for i := range lines {
			if !aux.Blank[i] {
				want[i] = m.raw(rows[i])
			}
		}
		got := make([]float64, len(lines))
		m.evalBatch(rows, aux.Blank, got, false)
		for i := range lines {
			if got[i] != want[i] {
				t.Fatalf("raw row %d: got %v want %v", i, got[i], want[i])
			}
		}

		rows2 := BuildStage2RowsWithAux(lines, rows, want, aux)
		wantP := make([]float64, len(lines))
		for i := range lines {
			if !aux.Blank[i] {
				wantP[i] = m.stage2.probability(rows2[i])
			}
		}
		gotP := make([]float64, len(lines))
		m.stage2.evalBatch(rows2, aux.Blank, gotP, true)
		for i := range lines {
			if gotP[i] != wantP[i] {
				t.Fatalf("sigmoid row %d: got %v want %v", i, gotP[i], wantP[i])
			}
		}
	}
}

// TestEchoDecoyScannerEquivalence holds the hand-rolled ASCII echo-decoy scanner
// to the compiled expression it replaced: the scanner is only used for ASCII
// lines, so the non-ASCII fallback is left to echoDecoyRe.
func TestEchoDecoyScannerEquivalence(t *testing.T) {
	fixed := []string{
		"?q=hello", "&query=abc", "?QUERY=x", "?search=1", "?prompt=z", "?term=t",
		"query='abcdefghijkl'", "search = \"abcdefghijkl\"", "prompt=\"123456789012\"",
		"query='short'", "xquery='abcdefghijkl'", "_query='abcdefghijkl'",
		"query='abcdefghij'", "query='abcdefghijk'", "query=\"abcdefghijklmno",
		"foo=bar query='abcdefghijkl'", "queries='abcdefghijkl'", "queryx='abcdefghijkl'",
		"query\t='abcdefghijkl'", "?q=", "&q=", "?q=x", "qq=abcdefghijkl",
		"QUERY='abcdefghijkl'", "Query = 'abcdefghijkl'", "", "=", "?&=", "query=",
	}
	for _, s := range fixed {
		if got, want := matchesEchoDecoy(s), echoDecoyRe.MatchString(s); got != want {
			t.Fatalf("%q: scanner %v, regexp %v", s, got, want)
		}
	}
	// Random ASCII soup over the bytes the two alternatives care about.
	alphabet := []string{
		"q", "Q", "u", "U", "e", "r", "y", "s", "S", "a", "c", "h", "t", "m", "p", "o",
		"=", "?", "&", " ", "\t", "\n", "\"", "'", "x", "1", "_",
	}
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 200000; i++ {
		var b strings.Builder
		for n := rng.Intn(20); n > 0; n-- {
			b.WriteString(alphabet[rng.Intn(len(alphabet))])
		}
		s := b.String()
		if got, want := matchesEchoDecoy(s), echoDecoyRe.MatchString(s); got != want {
			t.Fatalf("%q: scanner %v, regexp %v", s, got, want)
		}
	}
	for _, line := range strings.Split(benchContext(20000)+logContext(), "\n") {
		if got, want := matchesEchoDecoy(line), echoDecoyRe.MatchString(line); got != want {
			t.Fatalf("%q: scanner %v, regexp %v", line, got, want)
		}
	}
}
