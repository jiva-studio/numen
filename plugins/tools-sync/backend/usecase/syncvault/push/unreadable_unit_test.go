package push

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

func TestSend_CommitsTheOtherFilesWhenOneCannotBeRead(t *testing.T) {
	f := newFixture(t)
	locked := errors.New("the file is locked by another program")
	f.transfers.ReadErr["Plan.md"] = locked
	f.addSmallFile("Shopping list.md", []byte("milk"))
	f.commit.Outcomes = []ports.CommitOutcome{{Path: "Shopping list.md", Status: transfer.Committed, Record: transfer.FileRecord{FileID: []byte("list"), Path: "Shopping list.md"}}}
	changes := []transfer.Change{{Path: "Plan.md", Size: 3}, {Path: "Shopping list.md", Size: 4}}

	records, _, err := f.use.files.send(t.Context(), f.p, transfer.Vault{}, nil, changes)

	if !errors.Is(err, locked) {
		t.Errorf("error = %v, want the read error of Plan.md", err)
	}
	if len(f.commit.Inputs) != 1 || len(f.commit.Inputs[0].Files) != 1 || f.commit.Inputs[0].Files[0].Path != "Shopping list.md" {
		t.Fatalf("commits = %+v, want one of Shopping list.md", f.commit.Inputs)
	}
	if len(records) != 1 || len(f.state.Written) != 1 {
		t.Errorf("records = %+v, writes = %d, want the record of Shopping list.md written", records, len(f.state.Written))
	}
}
