package restore

import (
	"bytes"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

func TestRecoverVault_PointsTheRecordOfARejectedNoteAtTheServerHeadForThePush(t *testing.T) {
	f := newRestoreFixture(t)
	fileID := makeTestID(0x10)
	stat := f.addLocalFile("Shopping list.md", []byte("milk and eggs"), 13)
	serverRev := f.newSignedRevision(t, f.key0, 0, fileID, nil, makeTestID(0x20), 1, "Shopping list.md", note.Hash([]byte("milk")), false)
	f.state.records = []transfer.FileRecord{{FileID: fileID, Path: "Shopping list.md", BaseHash: stat.Hash, HeadRev: makeTestID(0x91), Version: 2}}
	f.revisions.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{serverRev}}}
	f.commit.fn = func(in ports.CommitInput) ([]ports.CommitOutcome, error) {
		outcomes := make([]ports.CommitOutcome, len(in.Files))
		for i, file := range in.Files {
			outcomes[i] = ports.CommitOutcome{Path: file.Path, Status: transfer.StorageRejected, FileID: file.FileID}
		}
		return outcomes, nil
	}

	if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err != nil {
		t.Fatal(err)
	}

	if len(f.commit.inputs) != 1 {
		t.Fatalf("commits = %d, want the note sent once", len(f.commit.inputs))
	}
	if len(f.state.records) != 1 || f.state.records[0].BaseHash == stat.Hash || !bytes.Equal(f.state.records[0].HeadRev, serverRev.ID) {
		t.Errorf("records = %+v, want the server head with no base, so the push sends the note on top of it", f.state.records)
	}
}
