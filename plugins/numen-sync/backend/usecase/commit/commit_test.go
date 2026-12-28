package commit

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

func TestCommitRevisionsExecute_ReturnsTheOutcomesOfTheBatchBeforeAFailure(t *testing.T) {
	h := newBatchHarness()
	files := make([]transfer.File, note.BatchFiles+1)
	for i := range files {
		files[i] = transfer.File{Path: fmt.Sprintf("Recipes/Recipe %03d.md", i), Content: []byte("salt")}
	}
	unreachable := errors.New("the server cannot be reached")
	h.blobs.reserveFn = func(_ []byte, sizes []uint64) ([]transfer.BlobReservation, error) {
		if h.blobs.reserveCalls > 1 {
			return nil, unreachable
		}
		reserved := make([]transfer.BlobReservation, len(sizes))
		for i, size := range sizes {
			reserved[i] = transfer.BlobReservation{ID: []byte{byte(i), 0xbb}, URL: fmt.Sprintf("https://blobs.example/%d", i), Size: size}
		}
		return reserved, nil
	}

	outcomes, err := NewCommitRevisions(h.run.deps).Execute(t.Context(), ports.CommitInput{Vault: h.run.in.Vault, Files: files})

	if !errors.Is(err, unreachable) {
		t.Fatalf("Execute() err = %v, want %v", err, unreachable)
	}
	if len(outcomes) != note.BatchFiles {
		t.Fatalf("outcomes = %d, want the %d files of the first batch", len(outcomes), note.BatchFiles)
	}
	for i, outcome := range outcomes {
		if outcome.Status != transfer.Committed || outcome.Path != files[i].Path {
			t.Errorf("outcome %d = %+v, want %s committed", i, outcome, files[i].Path)
		}
	}
}
