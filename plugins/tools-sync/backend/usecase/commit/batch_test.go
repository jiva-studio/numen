package commit

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

func TestSettleClashKeepsPathTakenIfTheHeadHasNoRevision(t *testing.T) {
	run := batchRun{}
	outcome := run.settleClash(ports.CommitOutcome{
		Path:   "note.md",
		Status: transfer.PathTaken,
		Head:   &note.StoredRevision{ID: []byte{1}},
	})
	if outcome.Status != transfer.PathTaken {
		t.Errorf("status = %v, want PathTaken", outcome.Status)
	}
}
