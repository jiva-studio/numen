package syncvault

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

func TestGetEditsOverRemovalsSkipsAHeadWithoutARevision(t *testing.T) {
	files := []transfer.File{{FileID: []byte{1}, ParentRev: []byte{2}, ParentVersion: 1}}
	outcomes := []ports.CommitOutcome{{
		Status: transfer.ParentMismatch,
		Head:   &note.StoredRevision{ID: []byte{3}},
	}}

	if retries := getEditsOverRemovals(files, outcomes); len(retries) != 0 {
		t.Errorf("scheduled %d retries for a head without a revision, want none", len(retries))
	}
}
