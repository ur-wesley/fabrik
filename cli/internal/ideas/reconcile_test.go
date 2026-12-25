package ideas

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestReconcileKeepsUnchangedIds(t *testing.T) {
	stored := []StoredParagraph{
		{ID: "a", Body: "Erster Gedanke"},
		{ID: "b", Body: "Zweiter Gedanke"},
	}
	got := Reconcile(stored, []string{"Erster Gedanke", "Zweiter Gedanke"})
	assert.Equal(t, []string{"a", "b"}, got)
}

func TestReconcileEditedParagraphKeepsId(t *testing.T) {
	stored := []StoredParagraph{
		{ID: "a", Body: "Erster Gedanke"},
		{ID: "b", Body: "Zweiter Gedanke"},
		{ID: "c", Body: "Dritter Gedanke"},
	}

	assert.Equal(t, []string{"a", "b", "c"}, Reconcile(stored, []string{
		"Erster Gedanke", "Zweiter Gedanke neu", "Dritter Gedanke",
	}))
	assert.Equal(t, []string{"a", "b", "c"}, Reconcile(stored, []string{
		"Erster Gedanke neu", "Zweiter Gedanke", "Dritter Gedanke",
	}))
	assert.Equal(t, []string{"a", "b", "c"}, Reconcile(stored, []string{
		"Erster Gedanke", "Zweiter Gedanke", "Dritter Gedanke neu",
	}))
}

func TestReconcileSplitFirstPartKeepsId(t *testing.T) {
	stored := []StoredParagraph{{ID: "a", Body: "Eins zwei drei"}}
	got := Reconcile(stored, []string{"Eins zwei", "drei"})
	assert.Equal(t, []string{"a", ""}, got)

	stored = []StoredParagraph{
		{ID: "x", Body: "Anfang"},
		{ID: "a", Body: "Eins zwei drei"},
		{ID: "y", Body: "Ende"},
	}
	got = Reconcile(stored, []string{"Anfang", "Eins zwei", "drei", "Ende"})
	assert.Equal(t, []string{"x", "a", "", "y"}, got)
}

func TestReconcileMergeFirstParagraphKeepsId(t *testing.T) {
	stored := []StoredParagraph{
		{ID: "a", Body: "Eins"},
		{ID: "b", Body: "Zwei"},
	}
	got := Reconcile(stored, []string{"Eins Zwei"})
	assert.Equal(t, []string{"a"}, got)

	stored = []StoredParagraph{
		{ID: "x", Body: "Anfang"},
		{ID: "a", Body: "Eins"},
		{ID: "b", Body: "Zwei"},
		{ID: "y", Body: "Ende"},
	}
	got = Reconcile(stored, []string{"Anfang", "Eins Zwei", "Ende"})
	assert.Equal(t, []string{"x", "a", "y"}, got)
}

func TestReconcileMovedParagraphKeepsId(t *testing.T) {
	stored := []StoredParagraph{
		{ID: "a", Body: "A"},
		{ID: "b", Body: "B"},
		{ID: "c", Body: "C"},
	}
	got := Reconcile(stored, []string{"C", "A", "B"})
	assert.Equal(t, []string{"c", "a", "b"}, got)
}

func TestReconcileDuplicateParagraphsUseEachIdOnce(t *testing.T) {
	stored := []StoredParagraph{
		{ID: "a", Body: "Gleich"},
		{ID: "b", Body: "Gleich"},
	}
	assert.Equal(t, []string{"a"}, Reconcile(stored, []string{"Gleich"}))
	assert.Equal(t, []string{"a", "b"}, Reconcile(stored, []string{"Gleich", "Gleich"}))
	assert.Equal(t, []string{"a", "b", ""}, Reconcile(stored, []string{"Gleich", "Gleich", "Gleich"}))
}

func TestReconcilePrefersLiveOverDeleted(t *testing.T) {
	stored := []StoredParagraph{
		{ID: "d", Body: "Wieder da", Deleted: true},
		{ID: "a", Body: "Wieder da"},
	}
	assert.Equal(t, []string{"a"}, Reconcile(stored, []string{"Wieder da"}))

	stored = []StoredParagraph{
		{ID: "a", Body: "Wieder da"},
		{ID: "d", Body: "Wieder da", Deleted: true},
	}
	assert.Equal(t, []string{"a"}, Reconcile(stored, []string{"Wieder da"}))
	assert.Equal(t, []string{"a", "d"}, Reconcile(stored, []string{"Wieder da", "Wieder da"}))
}

func TestReconcileRevivesDeletedExactMatch(t *testing.T) {
	stored := []StoredParagraph{
		{ID: "a", Body: "Bleibt"},
		{ID: "d", Body: "Gelöscht", Deleted: true},
	}
	assert.Equal(t, []string{"a", "d"}, Reconcile(stored, []string{"Bleibt", "Gelöscht"}))
}

func TestReconcileDeleteAndUndo(t *testing.T) {
	stored := []StoredParagraph{
		{ID: "a", Body: "A"},
		{ID: "b", Body: "B"},
	}
	assert.Equal(t, []string{"b"}, Reconcile(stored, []string{"B"}))
	assert.Equal(t, []string{"a", "b"}, Reconcile(stored, []string{"A", "B"}))
}

func TestReconcileDoesNotPairNewParagraphWithUnrelatedDeletedSlot(t *testing.T) {
	stored := []StoredParagraph{
		{ID: "a", Body: "A"},
		{ID: "b", Body: "B"},
		{ID: "c", Body: "C"},
	}
	got := Reconcile(stored, []string{"B", "C", "Neu"})
	assert.Equal(t, []string{"b", "c", ""}, got)
}

func TestReconcileUnchangedBodyUsesLiveBeforeDeletedAndEditsInGap(t *testing.T) {
	stored := []StoredParagraph{
		{ID: "a", Body: "A"},
		{ID: "b", Body: "B"},
		{ID: "c", Body: "C"},
	}
	got := Reconcile(stored, []string{"A neu", "B neu", "C"})
	assert.Equal(t, []string{"a", "b", "c"}, got)
}

func TestReconcileAllAtOnce(t *testing.T) {
	stored := []StoredParagraph{
		{ID: "a", Body: "Eins"},
		{ID: "b", Body: "Zwei drei"},
		{ID: "c", Body: "Vier"},
		{ID: "d", Body: "Fünf"},
		{ID: "e", Body: "Sechs", Deleted: true},
	}
	got := Reconcile(stored, []string{
		"Fünf",   // moved exact
		"Eins",   // moved exact, old position
		"Zwei",   // split of "Zwei drei": first part keeps b
		"drei",   // split second part: new idea
		"Vier",   // exact
		"Sechs",  // revived deleted exact
		"Sieben", // new
	})
	assert.Equal(t, []string{"d", "a", "b", "", "c", "e", ""}, got)
}

func TestReconcileEmptyInputs(t *testing.T) {
	assert.Empty(t, Reconcile(nil, nil))
	assert.Equal(t, []string{"", ""}, Reconcile(nil, []string{"A", "B"}))
	assert.Empty(t, Reconcile([]StoredParagraph{{ID: "a", Body: "A"}}, nil))
}

func TestReconcileKeepsIDOfMovedAndEditedParagraph(t *testing.T) {
	stored := []StoredParagraph{
		{ID: "a", Body: "Beim Joggen kommen mir gute Ideen"},
		{ID: "b", Body: "Eine Taste genügt"},
	}
	next := []string{"Eine Taste genügt", "Beim Joggen kommen mir richtig gute Ideen"}
	if got := Reconcile(stored, next); got[0] != "b" || got[1] != "a" {
		t.Fatalf("Reconcile() = %v, want [b a]", got)
	}
}

func TestReconcileDoesNotReuseIDForUnrelatedText(t *testing.T) {
	stored := []StoredParagraph{{ID: "a", Body: "Alte Idee über Podcasts"}, {ID: "b", Body: "Eine Taste genügt"}}
	next := []string{"Eine Taste genügt", "Morgens kein Handy im Zimmer"}
	if got := Reconcile(stored, next); got[1] != "" {
		t.Fatalf("Reconcile() = %v, want a new idea at index 1", got)
	}
}

func TestTokenizeDropsFoldedStopwords(t *testing.T) {
	if got := Tokenize("für Ideen"); len(got) != 1 || got[0] != "ideen" {
		t.Fatalf("Tokenize() = %v, want [ideen]", got)
	}
}
