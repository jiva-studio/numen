package restore

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

func TestRecoverVault_MarksMissingBlobsAndBatchesLookups(t *testing.T) {
	t.Parallel()

	t.Run("LostBlobsError marks head missing and triggers send", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		fileID := makeTestID(0x10)
		blobID := makeTestID(0x20)
		stat := f.addLocalFile("note.md", []byte("body"), 4)
		rev := f.newSignedRevision(t, f.key0, 0, fileID, nil, blobID, 1, "note.md", stat.Hash, false)
		f.state.records = []transfer.FileRecord{{FileID: fileID, Path: "note.md", BaseHash: stat.Hash, HeadRev: rev.ID, Version: 1}}
		f.revisions.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{rev}}}
		f.blobs.fn = func([]byte, [][]byte) ([]transfer.BlobLocation, error) {
			return nil, transfer.LostBlobsError{IDs: [][]byte{blobID}}
		}

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err != nil {
			t.Fatal(err)
		}
		if len(f.commit.inputs) != 1 || len(f.commit.inputs[0].Files) != 1 {
			t.Fatalf("commit inputs = %+v, want 1 file sent for lost blob", f.commit.inputs)
		}
	})

	t.Run("location IsFound false marks head missing across multiple batches", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		total := transfer.MaxBlobLocations + 5
		changes := make([]*note.StoredRevision, total)
		records := make([]transfer.FileRecord, total)
		var missingBlob []byte
		var missingPath string
		for i := range total {
			fileID := fmt.Appendf(nil, "file-%011d", i)
			blobID := fmt.Appendf(nil, "blob-%011d", i)
			path := fmt.Sprintf("n%03d.md", i)
			content := fmt.Appendf(nil, "text-%d", i)
			stat := f.addLocalFile(path, content, int64(len(content)))
			rev := f.newSignedRevision(t, f.key0, 0, fileID, nil, blobID, 1, path, stat.Hash, false)
			changes[i] = rev
			records[i] = transfer.FileRecord{FileID: fileID, Path: path, BaseHash: stat.Hash, HeadRev: rev.ID, Version: 1}
			if i == total-1 {
				missingBlob = blobID
				missingPath = path
			}
		}
		f.state.records = records
		f.revisions.pages = []note.RevisionPage{{Changes: changes}}
		f.blobs.fn = func(_ []byte, ids [][]byte) ([]transfer.BlobLocation, error) {
			out := make([]transfer.BlobLocation, len(ids))
			for i, id := range ids {
				out[i] = transfer.BlobLocation{BlobID: id, IsFound: !bytes.Equal(id, missingBlob)}
			}
			return out, nil
		}

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(f.blobs.sizes, []int{transfer.MaxBlobLocations, 5}) {
			t.Errorf("blob lookup batch sizes = %v, want [%d 5]", f.blobs.sizes, transfer.MaxBlobLocations)
		}
		if len(f.commit.inputs) != 1 || len(f.commit.inputs[0].Files) != 1 || f.commit.inputs[0].Files[0].Path != missingPath {
			t.Fatalf("committed files = %+v, want only %s", f.commit.inputs, missingPath)
		}
	})

	t.Run("blob lookup error propagates", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		fileID := makeTestID(0x10)
		stat := f.addLocalFile("note.md", []byte("body"), 4)
		rev := f.newSignedRevision(t, f.key0, 0, fileID, nil, makeTestID(0x20), 1, "note.md", stat.Hash, false)
		f.state.records = []transfer.FileRecord{{FileID: fileID, Path: "note.md", BaseHash: stat.Hash, HeadRev: rev.ID, Version: 1}}
		f.revisions.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{rev}}}
		wantErr := errors.New("blob service down")
		f.blobs.fn = func([]byte, [][]byte) ([]transfer.BlobLocation, error) { return nil, wantErr }

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})
}

func TestRecoverVault_ExecutesSmallLargeRecreateAndRemovalActions(t *testing.T) {
	t.Parallel()
	f := newRestoreFixture(t)

	// Small file at exact SmallFileLimit boundary triggers Recreate with Content populated.
	smallID := makeTestID(0x01)
	smallContent := []byte("small-payload")
	f.addLocalFile("small.md", smallContent, note.SmallFileLimit)

	// Large file above SmallFileLimit triggers Send with Stat populated and no Read call.
	largeID := makeTestID(0x02)
	largeStat := f.addLocalFile("large.bin", []byte("large-hash"), note.SmallFileLimit+1)
	largeServerRev := f.newSignedRevision(t, f.key0, 0, largeID, nil, makeTestID(0xB2), 2, "large.bin", "older-hash", false)

	// Deleted locally while server holds a live head triggers removal.
	removedID := makeTestID(0x03)
	removedRev := f.newSignedRevision(t, f.key0, 0, removedID, nil, makeTestID(0xB3), 4, "gone.md", "gone-hash", false)

	// Previously removed file in link.Removed not present locally triggers removal again.
	prevRemovedID := makeTestID(0x04)
	prevRemovedRev := f.newSignedRevision(t, f.key0, 0, prevRemovedID, nil, makeTestID(0xB4), 2, "old-gone.md", "old-hash", false)

	// Previously removed file recreated locally at same path is not treated as removed.
	recreatedID := makeTestID(0x05)
	f.addLocalFile("reborn.md", []byte("reborn"), 6)
	recreatedRev := f.newSignedRevision(t, f.key0, 0, recreatedID, nil, makeTestID(0xB5), 2, "reborn.md", "other-hash", false)

	// File with non-committed outcome keeps old record untouched.
	conflictID := makeTestID(0x06)
	f.addLocalFile("conflict.md", []byte("local-conflict"), 14)

	f.state.records = []transfer.FileRecord{
		{FileID: smallID, Path: "small.md", BaseHash: "h1", HeadRev: makeTestID(0x91), Version: 2},
		{FileID: largeID, Path: "large.bin", BaseHash: "h2", HeadRev: makeTestID(0x92), Version: 3},
		{FileID: removedID, Path: "gone.md", BaseHash: "h3", HeadRev: makeTestID(0x93), Version: 5},
		{FileID: conflictID, Path: "conflict.md", BaseHash: "keep-me", HeadRev: makeTestID(0x96), Version: 2},
	}
	f.state.link.Removed = []vaultlink.RemovedFile{
		{FileID: prevRemovedID, Path: "old-gone.md", HeadRev: makeTestID(0x84), Version: 3},
		{FileID: recreatedID, Path: "reborn.md", HeadRev: makeTestID(0x85), Version: 3},
		{FileID: smallID, Path: "small.md", HeadRev: makeTestID(0x81), Version: 1},
	}
	f.revisions.pages = []note.RevisionPage{
		{Changes: []*note.StoredRevision{largeServerRev, removedRev, prevRemovedRev, recreatedRev}},
	}
	f.commit.fn = func(in ports.CommitInput) ([]ports.CommitOutcome, error) {
		outcomes := make([]ports.CommitOutcome, len(in.Files))
		for i, file := range in.Files {
			if bytes.Equal(file.FileID, conflictID) {
				outcomes[i] = ports.CommitOutcome{Path: file.Path, Status: transfer.ParentMismatch, FileID: file.FileID}
				continue
			}
			revID := makeTestID(byte(0xC1 + i))
			outcomes[i] = ports.CommitOutcome{
				Path:   file.Path,
				Status: transfer.Committed,
				FileID: file.FileID,
				RevID:  revID,
				Record: transfer.FileRecord{FileID: file.FileID, Path: file.Path, HeadRev: revID, Version: file.ParentVersion + 1},
			}
		}
		return outcomes, nil
	}
	f.remove.fn = func(in transfer.RemoveInput) ([]ports.CommitOutcome, error) {
		outcomes := make([]ports.CommitOutcome, len(in.Records))
		for i, rec := range in.Records {
			if bytes.Equal(rec.FileID, prevRemovedID) {
				outcomes[i] = ports.CommitOutcome{Path: rec.Path, Status: transfer.ParentMismatch, FileID: rec.FileID, Record: rec}
				continue
			}
			outcomes[i] = ports.CommitOutcome{
				Path:   rec.Path,
				Status: transfer.Committed,
				FileID: rec.FileID,
				RevID:  makeTestID(0xD1),
				Record: rec,
			}
		}
		return outcomes, nil
	}

	if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err != nil {
		t.Fatal(err)
	}

	if len(f.commit.inputs) != 1 || len(f.commit.inputs[0].Files) != 3 {
		t.Fatalf("commit inputs = %+v, want 3 files (small, large, conflict)", f.commit.inputs)
	}
	for _, file := range f.commit.inputs[0].Files {
		switch {
		case bytes.Equal(file.FileID, smallID):
			if !bytes.Equal(file.Content, smallContent) || file.Stat != nil || file.ModifiedAt != f.now.UnixNano() {
				t.Errorf("small file = %+v, want content set and stat nil", file)
			}
		case bytes.Equal(file.FileID, largeID):
			if file.Content != nil || file.Stat == nil || file.Stat.Size != largeStat.Size || !bytes.Equal(file.ParentRev, largeServerRev.ID) || file.ParentVersion != 2 {
				t.Errorf("large file = %+v, want stat set, content nil, parent rev/version from server", file)
			}
		}
	}
	if f.files.readCalls["large.bin"] != 0 {
		t.Errorf("large.bin Read calls = %d, want 0", f.files.readCalls["large.bin"])
	}
	if len(f.remove.inputs) != 1 || len(f.remove.inputs[0].Records) != 2 {
		t.Fatalf("remove inputs = %+v, want 2 removals (gone.md, old-gone.md)", f.remove.inputs)
	}
	if slices.ContainsFunc(f.state.records, func(r transfer.FileRecord) bool { return bytes.Equal(r.FileID, removedID) }) {
		t.Error("removedID still present in records after committed removal")
	}
	conflictIdx := slices.IndexFunc(f.state.records, func(r transfer.FileRecord) bool { return bytes.Equal(r.FileID, conflictID) })
	if conflictIdx < 0 || f.state.records[conflictIdx].BaseHash != "keep-me" {
		t.Errorf("conflict record = %+v, want original record preserved on ParentMismatch", f.state.records)
	}
	goneIdx := slices.IndexFunc(f.state.link.Removed, func(r vaultlink.RemovedFile) bool { return bytes.Equal(r.FileID, removedID) })
	if goneIdx < 0 || f.state.link.Removed[goneIdx].Version != 5 || f.state.link.Removed[goneIdx].RemovedAt != f.now.Unix() {
		t.Errorf("link.Removed = %+v, want removedID at version 5 with clock timestamp", f.state.link.Removed)
	}
}

func TestRecoverVault_ReadHashesAndReadFileErrorsAndSkips(t *testing.T) {
	t.Parallel()

	t.Run("skips ErrNotANote in readHashes and ErrNotExist on second StatFile or Read", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		f.files.statErr["folder"] = host.ErrNotANote
		f.addLocalFile("vanish-stat.md", []byte("a"), 1)
		f.files.statErr["vanish-stat.md"] = host.ErrNotExist
		f.files.statErrOnN["vanish-stat.md"] = 2
		f.addLocalFile("vanish-read.md", []byte("b"), 1)
		f.files.readErr["vanish-read.md"] = host.ErrNotExist

		f.state.records = []transfer.FileRecord{
			{FileID: makeTestID(0x01), Path: "folder", HeadRev: makeTestID(0x11), Version: 1},
			{FileID: makeTestID(0x02), Path: "vanish-stat.md", HeadRev: makeTestID(0x12), Version: 1},
			{FileID: makeTestID(0x03), Path: "vanish-read.md", HeadRev: makeTestID(0x13), Version: 1},
		}

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err != nil {
			t.Fatal(err)
		}
		if len(f.commit.inputs) != 0 {
			t.Errorf("commit calls = %d, want 0 when files vanish before read", len(f.commit.inputs))
		}
	})

	t.Run("readHashes stat error", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		wantErr := errors.New("disk io error")
		f.files.statErr["bad.md"] = wantErr
		f.state.records = []transfer.FileRecord{{FileID: makeTestID(0x01), Path: "bad.md"}}

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("readFile stat error on second call", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		wantErr := errors.New("stat failed during batch")
		f.addLocalFile("note.md", []byte("x"), 1)
		f.files.statErr["note.md"] = wantErr
		f.files.statErrOnN["note.md"] = 2
		f.state.records = []transfer.FileRecord{{FileID: makeTestID(0x01), Path: "note.md"}}

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("readFile skips ErrFileAbsent from StatFile", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		f.addLocalFile("Books/Guide.pdf", []byte("guide"), note.SmallFileLimit+1)
		f.files.statErr["Books/Guide.pdf"] = host.ErrFileAbsent
		f.files.statErrOnN["Books/Guide.pdf"] = 2
		record := transfer.FileRecord{FileID: makeTestID(0x01), Path: "Books/Guide.pdf", BaseHash: "h1", HeadRev: makeTestID(0x91), Version: 1}
		f.state.records = []transfer.FileRecord{record}

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err != nil {
			t.Fatal(err)
		}
		if len(f.commit.inputs) != 0 || len(f.remove.inputs) != 0 {
			t.Errorf("commits %d removals %d, want none for a file evicted before the send", len(f.commit.inputs), len(f.remove.inputs))
		}
		if got, _ := f.findRecord(record.FileID); !isSameRecord(got, record) {
			t.Errorf("record = %+v, want %+v unchanged", got, record)
		}
		f.checkRecoveryFinished(t)
	})

	t.Run("readFile skips ErrFileAbsent from Read", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		f.addLocalFile("Books/Receipt.pdf", []byte("receipt"), 7)
		f.files.readErr["Books/Receipt.pdf"] = host.ErrFileAbsent
		record := transfer.FileRecord{FileID: makeTestID(0x01), Path: "Books/Receipt.pdf", BaseHash: "h1", HeadRev: makeTestID(0x91), Version: 1}
		f.state.records = []transfer.FileRecord{record}

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err != nil {
			t.Fatal(err)
		}
		if len(f.commit.inputs) != 0 || len(f.remove.inputs) != 0 {
			t.Errorf("commits %d removals %d, want none for a file evicted before the read", len(f.commit.inputs), len(f.remove.inputs))
		}
		if got, _ := f.findRecord(record.FileID); !isSameRecord(got, record) {
			t.Errorf("record = %+v, want %+v unchanged", got, record)
		}
		f.checkRecoveryFinished(t)
	})

	t.Run("readFile read error", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		wantErr := errors.New("read failed")
		f.addLocalFile("note.md", []byte("x"), 1)
		f.files.readErr["note.md"] = wantErr
		f.state.records = []transfer.FileRecord{{FileID: makeTestID(0x01), Path: "note.md"}}

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})
}

func TestRecoverVault_ResumesPendingAndBatchesOverBatchSize(t *testing.T) {
	t.Parallel()

	t.Run("resumes only pending file IDs from existing RecoveryProgress", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		id1 := makeTestID(0x01)
		id2 := makeTestID(0x02)
		f.addLocalFile("done.md", []byte("done"), 4)
		f.addLocalFile("left.md", []byte("left"), 4)
		f.state.records = []transfer.FileRecord{
			{FileID: id1, Path: "done.md", HeadRev: makeTestID(0x91), Version: 1},
			{FileID: id2, Path: "left.md", HeadRev: makeTestID(0x92), Version: 1},
		}
		f.state.link.Recovery = &vaultlink.RecoveryProgress{Pending: [][]byte{id2}}

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err != nil {
			t.Fatal(err)
		}
		if len(f.commit.inputs) != 1 || len(f.commit.inputs[0].Files) != 1 || !bytes.Equal(f.commit.inputs[0].Files[0].FileID, id2) {
			t.Fatalf("committed = %+v, want only pending id2", f.commit.inputs)
		}
		// One UpdateLink in finish + one final UpdateLink (no initial Recovery write).
		if f.state.updateCalls != 2 {
			t.Errorf("update calls = %d, want 2", f.state.updateCalls)
		}
	})

	t.Run("splits more than batchSize items into multiple batches", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		total := batchSize + 5
		records := make([]transfer.FileRecord, total)
		for i := range total {
			fileID := fmt.Appendf(nil, "file-%011d", i)
			path := fmt.Sprintf("f%03d.md", i)
			content := fmt.Appendf(nil, "c-%d", i)
			f.addLocalFile(path, content, int64(len(content)))
			records[i] = transfer.FileRecord{FileID: fileID, Path: path, HeadRev: makeTestID(0x99), Version: 1}
		}
		f.state.records = records

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err != nil {
			t.Fatal(err)
		}
		if len(f.commit.inputs) != 2 || len(f.commit.inputs[0].Files) != batchSize || len(f.commit.inputs[1].Files) != 5 {
			t.Fatalf("commit batch sizes = %d batches, want [%d, 5]", len(f.commit.inputs), batchSize)
		}
		if f.state.writeCalls != 2 {
			t.Errorf("WriteRecords calls = %d, want 2", f.state.writeCalls)
		}
		// 1 initial Recovery write + 2 batch finish updates + 1 final UpdateLink.
		if f.state.updateCalls != 4 {
			t.Errorf("UpdateLink calls = %d, want 4", f.state.updateCalls)
		}
	})
}

func TestRecoverVault_PropagatesExecutionAndPersistenceErrors(t *testing.T) {
	t.Parallel()

	t.Run("initial recovery progress update error", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		f.addLocalFile("a.md", []byte("a"), 1)
		f.state.records = []transfer.FileRecord{{FileID: makeTestID(0x01), Path: "a.md"}}
		wantErr := errors.New("save pending failed")
		f.state.updateErr = wantErr
		f.state.updateFailAt = 1

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
		if len(f.commit.inputs) != 0 {
			t.Errorf("commit calls = %d, want 0", len(f.commit.inputs))
		}
	})

	t.Run("commit error", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		f.epochs.id = makeTestID(0xEE)
		f.revisions.pages = []note.RevisionPage{{RestoreEpochID: f.epochs.id}}
		f.addLocalFile("a.md", []byte("a"), 1)
		f.state.records = []transfer.FileRecord{{FileID: makeTestID(0x01), Path: "a.md"}}
		wantErr := errors.New("commit failed")
		f.commit.fn = func(ports.CommitInput) ([]ports.CommitOutcome, error) { return nil, wantErr }

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
		if link := f.state.link; len(link.RestoreEpochID) != 0 || link.Recovery == nil || len(link.Recovery.Pending) != 1 {
			t.Errorf("link = epoch %x recovery %+v, want no epoch id and a.md still pending", link.RestoreEpochID, link.Recovery)
		}
	})

	t.Run("remove error", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		fileID := makeTestID(0x01)
		rev := f.newSignedRevision(t, f.key0, 0, fileID, nil, makeTestID(0xB1), 1, "gone.md", "h", false)
		f.state.records = []transfer.FileRecord{{FileID: fileID, Path: "gone.md", HeadRev: makeTestID(0x91), Version: 2}}
		f.revisions.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{rev}}}
		wantErr := errors.New("remove failed")
		f.remove.fn = func(transfer.RemoveInput) ([]ports.CommitOutcome, error) { return nil, wantErr }

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("finish WriteRecords error", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		f.addLocalFile("a.md", []byte("a"), 1)
		f.state.records = []transfer.FileRecord{{FileID: makeTestID(0x01), Path: "a.md"}}
		wantErr := errors.New("write records failed")
		f.state.writeRecErr = wantErr

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("finish UpdateLink error", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		f.addLocalFile("a.md", []byte("a"), 1)
		f.state.records = []transfer.FileRecord{{FileID: makeTestID(0x01), Path: "a.md"}}
		wantErr := errors.New("finish link update failed")
		f.state.updateErr = wantErr
		f.state.updateFailAt = 2

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("final UpdateLink error", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		f.addLocalFile("a.md", []byte("a"), 1)
		f.state.records = []transfer.FileRecord{{FileID: makeTestID(0x01), Path: "a.md"}}
		wantErr := errors.New("final link update failed")
		f.state.updateErr = wantErr
		f.state.updateFailAt = 3

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})
}
