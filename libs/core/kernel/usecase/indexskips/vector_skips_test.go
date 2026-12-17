package indexskips_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexskips"
)

// A cancel is bound to the content hash the next pass sees, and a different
// hash ends it.
func TestCanceledSourceIsClearedByAnotherHash(t *testing.T) {
	canceled := indexskips.NewVectorSkips()
	canceled.Add("Book.pdf")

	if !canceled.IsSkipped("Book.pdf", "aa") {
		t.Fatal("a canceled source was embedded on the next pass")
	}
	if !canceled.IsSkipped("Book.pdf", "aa") {
		t.Error("a canceled source with the same hash was embedded")
	}
	if canceled.IsSkipped("Other.pdf", "aa") {
		t.Error("a source nobody canceled was skipped")
	}
	if canceled.IsSkipped("Book.pdf", "bb") {
		t.Error("a canceled source whose content changed was skipped")
	}
	if canceled.IsSkipped("Book.pdf", "aa") {
		t.Error("a cancel outlived the change of its source")
	}

	canceled.Add("Scan.pdf")
	canceled.Clear([]string{"Scan.pdf"})
	if canceled.IsSkipped("Scan.pdf", "aa") {
		t.Error("a reported change left the source canceled")
	}
}

// The count of skipped chunks is the one of the list it was counted for: a change of the list forgets
// it, and a pass that started before the change records nothing.
func TestSkippedChunksAreForgottenWhenTheListChanges(t *testing.T) {
	canceled := indexskips.NewVectorSkips()
	canceled.Add("Book.pdf")
	_, generation := canceled.ReadChunks()
	canceled.SetChunks(12, generation)
	if got, _ := canceled.ReadChunks(); got != 12 {
		t.Fatalf("skipped chunks = %d, want 12", got)
	}

	canceled.Clear([]string{"Book.pdf"})
	if got, _ := canceled.ReadChunks(); got != 0 {
		t.Errorf("skipped chunks after a clear = %d, want 0", got)
	}
	canceled.SetChunks(12, generation)
	if got, _ := canceled.ReadChunks(); got != 0 {
		t.Errorf("a pass that started before the clear recorded %d skipped chunks", got)
	}
}
