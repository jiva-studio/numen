package indexing_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
)

// A cancel is bound to the content hash the next pass sees, and a different
// hash ends it.
func TestCanceledSourceIsClearedByAnotherHash(t *testing.T) {
	skips := indexing.NewVectorSkips()
	skips.Add("Book.pdf")

	if !skips.IsSkipped("Book.pdf", "aa") {
		t.Fatal("a canceled source was embedded on the next pass")
	}
	if !skips.IsSkipped("Book.pdf", "aa") {
		t.Error("a canceled source with the same hash was embedded")
	}
	if skips.IsSkipped("Other.pdf", "aa") {
		t.Error("a source nobody canceled was skipped")
	}
	if skips.IsSkipped("Book.pdf", "bb") {
		t.Error("a canceled source whose content changed was skipped")
	}
	if skips.IsSkipped("Book.pdf", "aa") {
		t.Error("a cancel outlived the change of its source")
	}

	skips.Add("Scan.pdf")
	skips.Clear([]string{"Scan.pdf"})
	if skips.IsSkipped("Scan.pdf", "aa") {
		t.Error("a reported change left the source canceled")
	}
}

// The count of skipped chunks is the one of the list it was counted for: a change of the list forgets
// it, and a pass that started before the change records nothing.
func TestSkippedChunksAreForgottenWhenTheListChanges(t *testing.T) {
	skips := indexing.NewVectorSkips()
	skips.Add("Book.pdf")
	_, generation := skips.ReadChunks()
	skips.SetChunks(12, generation)
	if got, _ := skips.ReadChunks(); got != 12 {
		t.Fatalf("skipped chunks = %d, want 12", got)
	}

	skips.Clear([]string{"Book.pdf"})
	if got, _ := skips.ReadChunks(); got != 0 {
		t.Errorf("skipped chunks after a clear = %d, want 0", got)
	}
	skips.SetChunks(12, generation)
	if got, _ := skips.ReadChunks(); got != 0 {
		t.Errorf("a pass that started before the clear recorded %d skipped chunks", got)
	}
}
