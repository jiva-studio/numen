package restore

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	domainrestore "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

func TestRecovery_GetAdoptedRecordAndGetRemovalCreateEmptyRecordWhenMissing(t *testing.T) {
	t.Parallel()
	fileID := makeTestID(0x77)
	revID := makeTestID(0x88)
	run := &recovery{
		hashes: map[string]string{"new.md": "hash-new"},
		target: ports.RecoveryTarget{Records: transfer.NewTable(nil)},
	}

	adopted := run.getAdoptedRecord(domainrestore.Action{
		Kind:          domainrestore.Adopt,
		FileID:        fileID,
		Path:          "new.md",
		ParentRev:     revID,
		ParentVersion: 4,
	})
	if !bytes.Equal(adopted.FileID, fileID) || adopted.Path != "new.md" || adopted.BaseHash != "hash-new" || !bytes.Equal(adopted.HeadRev, revID) || adopted.Version != 4 {
		t.Errorf("adopted = %+v, want populated new record", adopted)
	}

	removal := run.getRemoval(domainrestore.Action{
		Kind:          domainrestore.Tombstone,
		FileID:        fileID,
		Path:          "old.md",
		ParentRev:     revID,
		ParentVersion: 3,
	})
	if !bytes.Equal(removal.FileID, fileID) || removal.Path != "old.md" || !bytes.Equal(removal.HeadRev, revID) || removal.Version != 3 {
		t.Errorf("removal = %+v, want populated removal record", removal)
	}

	run.target.Records.Set(adopted)
	if records := run.target.Records.List(); len(records) != 1 || !bytes.Equal(records[0].FileID, fileID) {
		t.Fatalf("records = %+v, want 1 appended record", records)
	}
}

func TestRecoverVault_ReadsTheHashOfAnAbsentFileFromTheList(t *testing.T) {
	t.Parallel()
	f := newRestoreFixture(t)
	guideID, receiptID := makeTestID(0x10), makeTestID(0x11)
	older := f.newSignedRevision(t, f.key0, 0, guideID, nil, makeTestID(0x20), 2, "Books/Guide.pdf", "guide-hash", false)
	receipt := f.newSignedRevision(t, f.key0, 0, receiptID, nil, makeTestID(0x21), 1, "Books/Receipt.pdf", "receipt-hash", false)
	f.addAbsentFile("Books/Guide.pdf", "guide-hash", true)
	f.addAbsentFile("Books/Receipt.pdf", "receipt-hash", true)
	kept := transfer.FileRecord{FileID: receiptID, Path: "Books/Receipt.pdf", BaseHash: "receipt-hash", HeadRev: receipt.ID, Version: 1}
	f.state.records = []transfer.FileRecord{
		{FileID: guideID, Path: "Books/Guide.pdf", BaseHash: "guide-hash", HeadRev: makeTestID(0x92), Version: 3},
		kept,
	}
	f.revisions.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{older, receipt}}}

	if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err != nil {
		t.Fatal(err)
	}

	if len(f.commit.inputs) != 0 || len(f.remove.inputs) != 0 {
		t.Errorf("commits %d removals %d, want none", len(f.commit.inputs), len(f.remove.inputs))
	}
	adopted := transfer.FileRecord{FileID: guideID, Path: "Books/Guide.pdf", BaseHash: "guide-hash", HeadRev: older.ID, Version: 2}
	if got, _ := f.findRecord(guideID); !isSameRecord(got, adopted) {
		t.Errorf("record of Books/Guide.pdf = %+v, want %+v adopted at the head the server holds", got, adopted)
	}
	if got, _ := f.findRecord(receiptID); !isSameRecord(got, kept) {
		t.Errorf("record of Books/Receipt.pdf = %+v, want %+v unchanged", got, kept)
	}
	if f.absent.listCalls != 1 {
		t.Errorf("reads of the absent list = %d, want 1", f.absent.listCalls)
	}
	if f.lost.writes != 0 {
		t.Errorf("writes of the unrestored files = %d, want none for files the server has", f.lost.writes)
	}
	f.checkRecoveryFinished(t)
}

func TestRecoverVault_SendsNothingForAnAbsentFileTheServerLost(t *testing.T) {
	t.Parallel()
	guideID, guideBlob := makeTestID(0x10), makeTestID(0x20)
	cases := []struct {
		name  string
		heads func(t *testing.T, f *restoreFixture, record *transfer.FileRecord) []*note.StoredRevision
	}{
		{name: "head lost", heads: func(t *testing.T, _ *restoreFixture, _ *transfer.FileRecord) []*note.StoredRevision {
			t.Helper()
			return nil
		}},
		{name: "body lost", heads: func(t *testing.T, f *restoreFixture, record *transfer.FileRecord) []*note.StoredRevision {
			t.Helper()
			head := f.newSignedRevision(t, f.key0, 0, guideID, nil, guideBlob, 3, "Books/Guide.pdf", "guide-hash", false)
			record.HeadRev = head.ID
			f.blobs.fn = func(_ []byte, ids [][]byte) ([]transfer.BlobLocation, error) {
				out := make([]transfer.BlobLocation, len(ids))
				for i, id := range ids {
					out[i] = transfer.BlobLocation{BlobID: id, IsFound: !bytes.Equal(id, guideBlob)}
				}
				return out, nil
			}
			return []*note.StoredRevision{head}
		}},
		{name: "older head of another hash", heads: func(t *testing.T, f *restoreFixture, _ *transfer.FileRecord) []*note.StoredRevision {
			t.Helper()
			return []*note.StoredRevision{f.newSignedRevision(t, f.key0, 0, guideID, nil, guideBlob, 2, "Books/Guide.pdf", "old-hash", false)}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newRestoreFixture(t)
			f.addAbsentFile("Books/Guide.pdf", "guide-hash", true)
			f.addLocalFile("Shopping list.md", []byte("milk"), 4)
			record := transfer.FileRecord{FileID: guideID, Path: "Books/Guide.pdf", BaseHash: "guide-hash", HeadRev: makeTestID(0x92), Version: 3}
			f.revisions.pages = []note.RevisionPage{{Changes: tc.heads(t, f, &record)}}
			f.state.records = []transfer.FileRecord{
				record,
				{FileID: makeTestID(0x12), Path: "Shopping list.md", BaseHash: note.Hash([]byte("milk")), HeadRev: makeTestID(0x93), Version: 1},
			}

			if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err != nil {
				t.Fatal(err)
			}

			if len(f.commit.inputs) != 1 || len(f.commit.inputs[0].Files) != 1 || f.commit.inputs[0].Files[0].Path != "Shopping list.md" {
				t.Errorf("commit inputs = %+v, want only Shopping list.md sent", f.commit.inputs)
			}
			if len(f.remove.inputs) != 0 {
				t.Errorf("removals = %+v, want none", f.remove.inputs)
			}
			if got, _ := f.findRecord(guideID); !isSameRecord(got, record) {
				t.Errorf("record of Books/Guide.pdf = %+v, want %+v unchanged", got, record)
			}
			f.checkRecoveryFinished(t)
		})
	}
}

func TestRecoverVault_SendsNoRemovalForAnAbsentFileThatIsNotListed(t *testing.T) {
	t.Parallel()
	f := newRestoreFixture(t)
	fileID := makeTestID(0x10)
	head := f.newSignedRevision(t, f.key0, 0, fileID, nil, makeTestID(0x20), 1, "Books/Guide.pdf", "guide-hash", false)
	f.addAbsentFile("Books/Guide.pdf", "guide-hash", false)
	record := transfer.FileRecord{FileID: fileID, Path: "Books/Guide.pdf", BaseHash: "guide-hash", HeadRev: head.ID, Version: 1}
	f.state.records = []transfer.FileRecord{record}
	f.revisions.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{head}}}

	if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err != nil {
		t.Fatal(err)
	}

	if len(f.commit.inputs) != 0 || len(f.remove.inputs) != 0 {
		t.Errorf("commits %d removals %d, want none", len(f.commit.inputs), len(f.remove.inputs))
	}
	if got, isThere := f.findRecord(fileID); !isThere || !isSameRecord(got, record) {
		t.Errorf("record = %+v (there: %v), want %+v unchanged", got, isThere, record)
	}
	if len(f.state.link.Removed) != 0 {
		t.Errorf("removed files of the link = %+v, want none", f.state.link.Removed)
	}
	f.checkRecoveryFinished(t)
}

func TestRecoverVault_ReturnsTheErrorOfTheAbsentList(t *testing.T) {
	t.Parallel()
	f := newRestoreFixture(t)
	wantErr := errors.New("absent list unreadable")
	f.absent.listErr = wantErr
	f.addAbsentFile("Books/Guide.pdf", "guide-hash", true)
	f.state.records = []transfer.FileRecord{{FileID: makeTestID(0x10), Path: "Books/Guide.pdf", BaseHash: "guide-hash", HeadRev: makeTestID(0x92), Version: 1}}

	if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want %v", err, wantErr)
	}

	if f.state.link.ServerSeq != 42 || f.state.link.Recovery != nil {
		t.Errorf("link = server seq %d recovery %+v, want it untouched", f.state.link.ServerSeq, f.state.link.Recovery)
	}
	if len(f.commit.inputs) != 0 || len(f.remove.inputs) != 0 {
		t.Errorf("commits %d removals %d, want none", len(f.commit.inputs), len(f.remove.inputs))
	}
}

func refuseVersionsBelowFloors(floors map[string]uint64, newID []byte) func(in ports.CommitInput) ([]ports.CommitOutcome, error) {
	return func(in ports.CommitInput) ([]ports.CommitOutcome, error) {
		for _, file := range in.Files {
			if floor, isPruned := floors[string(file.FileID)]; isPruned && file.ParentVersion+1 != floor+1 {
				return nil, fmt.Errorf("commit: %w", transfer.ErrInvalidRevision)
			}
		}
		outcomes := make([]ports.CommitOutcome, len(in.Files))
		for i, file := range in.Files {
			fileID := file.FileID
			if len(fileID) == 0 {
				fileID = newID
			}
			revID := makeTestID(byte(0xC0 + i))
			outcomes[i] = ports.CommitOutcome{
				Path: file.Path, Status: transfer.Committed, FileID: fileID, RevID: revID,
				Record: transfer.FileRecord{FileID: fileID, Path: file.Path, BaseHash: note.Hash(file.Content), HeadRev: revID, Version: file.ParentVersion + 1},
			}
		}
		return outcomes, nil
	}
}

func TestRecoverVault_SendsANoteWhoseFileIDTheServerPrunedAsANewFileAndTheOthersWithTheirIDs(t *testing.T) {
	t.Parallel()
	f := newRestoreFixture(t)
	pruned, lost, older, fresh := makeTestID(0x01), makeTestID(0x02), makeTestID(0x03), makeTestID(0x0E)
	f.addLocalFile("Shopping list.md", []byte("milk"), 4)
	f.addLocalFile("Plan.md", []byte("tea"), 3)
	f.addLocalFile("Recipes.md", []byte("bread"), 5)
	f.state.records = []transfer.FileRecord{
		{FileID: pruned, Path: "Shopping list.md", BaseHash: note.Hash([]byte("milk")), HeadRev: makeTestID(0x91), Version: 2},
		{FileID: lost, Path: "Plan.md", BaseHash: note.Hash([]byte("tea")), HeadRev: makeTestID(0x92), Version: 4},
		{FileID: older, Path: "Recipes.md", BaseHash: note.Hash([]byte("bread")), HeadRev: makeTestID(0x93), Version: 3},
	}
	f.revisions.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{
		f.newSignedRevision(t, f.key0, 0, older, nil, makeTestID(0xB3), 2, "Recipes.md", "flour", false),
	}}}
	f.commit.fn = refuseVersionsBelowFloors(map[string]uint64{string(pruned): 3}, fresh)

	if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err != nil {
		t.Fatal(err)
	}

	byPath := map[string][]byte{}
	for _, record := range f.state.records {
		if _, isTwice := byPath[record.Path]; isTwice {
			t.Errorf("records hold %s twice, want one record for each note", record.Path)
		}
		byPath[record.Path] = record.FileID
	}
	if !bytes.Equal(byPath["Shopping list.md"], fresh) {
		t.Errorf("file id of Shopping list.md = %x, want the new one %x", byPath["Shopping list.md"], fresh)
	}
	if !bytes.Equal(byPath["Plan.md"], lost) || !bytes.Equal(byPath["Recipes.md"], older) {
		t.Errorf("file ids of Plan.md and Recipes.md = %x and %x, want their own %x and %x", byPath["Plan.md"], byPath["Recipes.md"], lost, older)
	}
	if f.state.link.Recovery != nil {
		t.Errorf("recovery of the link = %+v, want it finished", f.state.link.Recovery)
	}
}

func TestRecoverVault_ReturnsTheErrorWhenTheServerRejectsANoteThatHasAHead(t *testing.T) {
	t.Parallel()
	f := newRestoreFixture(t)
	older := makeTestID(0x03)
	f.addLocalFile("Recipes.md", []byte("bread"), 5)
	f.state.records = []transfer.FileRecord{{FileID: older, Path: "Recipes.md", BaseHash: note.Hash([]byte("bread")), HeadRev: makeTestID(0x93), Version: 3}}
	f.revisions.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{
		f.newSignedRevision(t, f.key0, 0, older, nil, makeTestID(0xB3), 2, "Recipes.md", "flour", false),
	}}}
	f.commit.fn = refuseVersionsBelowFloors(map[string]uint64{string(older): 7}, makeTestID(0x0E))

	err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1")

	if !errors.Is(err, transfer.ErrInvalidRevision) {
		t.Fatalf("Execute = %v, want ErrInvalidRevision", err)
	}
	for _, in := range f.commit.inputs {
		if slices.ContainsFunc(in.Files, func(file transfer.File) bool { return len(file.FileID) == 0 }) {
			t.Error("the note was sent under a new file id, want its own id: the server holds a head of it")
		}
	}
}
