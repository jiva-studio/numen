package push

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

func TestPassPushGuardAndRestoreAndErrors(t *testing.T) {
	t.Run("read records error", func(t *testing.T) {
		f := newFixture(t)
		wantErr := errors.New("read records failed")
		f.state.ReadRecsErr = wantErr
		if _, err := f.use.push(t.Context(), f.p); !errors.Is(err, wantErr) {
			t.Fatalf("push() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("detect error", func(t *testing.T) {
		f := newFixture(t)
		wantErr := errors.New("detect failed")
		f.detect.Err = wantErr
		if _, err := f.use.push(t.Context(), f.p); !errors.Is(err, wantErr) {
			t.Fatalf("push() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("openVault error", func(t *testing.T) {
		f := newFixture(t)
		wantErr := errors.New("read link failed")
		f.state.ReadLinkErr = wantErr
		if _, err := f.use.push(t.Context(), f.p); !errors.Is(err, wantErr) {
			t.Fatalf("push() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("guard error", func(t *testing.T) {
		f := newFixture(t)
		wantErr := errors.New("guard failed")
		f.guard.Err = wantErr
		if _, err := f.use.push(t.Context(), f.p); !errors.Is(err, wantErr) {
			t.Fatalf("push() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("guard pause returns false nil without sending", func(t *testing.T) {
		f := newFixture(t)
		f.detect.Scan.Removals = []transfer.FileRecord{{FileID: []byte{1}, Path: "gone.md", BaseHash: "h1"}}
		f.guard.Verdict = transfer.Pause

		isRetry, err := f.use.push(t.Context(), f.p)
		if err != nil || isRetry {
			t.Fatalf("push() = (%v, %v), want (false, nil)", isRetry, err)
		}
		if len(f.remove.Inputs) != 0 || len(f.state.Written) != 0 {
			t.Errorf("remove calls = %d, state writes = %d, want 0", len(f.remove.Inputs), len(f.state.Written))
		}
		if len(f.guard.Inputs) != 1 || f.guard.Inputs[0].Direction != transfer.DirectionSend {
			t.Errorf("guard inputs = %+v", f.guard.Inputs)
		}
	})

	t.Run("guard keep drops removed records and rewinds server seq", func(t *testing.T) {
		f := newFixture(t)
		rec1 := transfer.FileRecord{FileID: []byte{1}, Path: "gone.md", BaseHash: "h1"}
		rec2 := transfer.FileRecord{FileID: []byte{2}, Path: "stay.md", BaseHash: "h2"}
		f.state.Records = []transfer.FileRecord{rec1, rec2}
		f.detect.Scan.Removals = []transfer.FileRecord{rec1}
		f.guard.Verdict = transfer.Keep

		isRetry, err := f.use.push(t.Context(), f.p)
		if err != nil || !isRetry {
			t.Fatalf("push() = (%v, %v), want (true, nil)", isRetry, err)
		}
		if len(f.state.Records) != 1 || !bytes.Equal(f.state.Records[0].FileID, []byte{2}) {
			t.Errorf("kept records = %+v, want only rec2", f.state.Records)
		}
		if f.state.Link.ServerSeq != 0 {
			t.Errorf("ServerSeq = %d, want 0", f.state.Link.ServerSeq)
		}
		if f.guard.Inputs[0].Tracked != 2 {
			t.Errorf("guard Tracked = %d, want 2", f.guard.Inputs[0].Tracked)
		}
	})

	t.Run("a failed cursor reset keeps the removed records for the next pass", func(t *testing.T) {
		f := newFixture(t)
		rec1 := transfer.FileRecord{FileID: []byte{1}, Path: "gone.md", BaseHash: "h1"}
		rec2 := transfer.FileRecord{FileID: []byte{2}, Path: "stay.md", BaseHash: "h2"}
		f.state.Records = []transfer.FileRecord{rec1, rec2}
		f.state.Link.ServerSeq = 40
		f.detect.Scan.Removals = []transfer.FileRecord{rec1}
		f.guard.Verdict = transfer.Keep
		updErr := errors.New("update link failed")
		f.state.UpdateErr = updErr

		_, err := f.use.push(t.Context(), f.p)

		if !errors.Is(err, updErr) {
			t.Fatalf("push() err = %v, want %v", err, updErr)
		}
		if len(f.state.Records) != 2 {
			t.Errorf("records = %+v, want both kept: the cursor stays at 40, so a dropped record would never come back", f.state.Records)
		}
	})

	t.Run("restore propagates WriteRecords and UpdateLink errors", func(t *testing.T) {
		f := newFixture(t)
		writeErr := errors.New("write records failed")
		f.state.WriteRecsErr = writeErr
		if err := f.use.restore(t.Context(), vaultID, nil, nil); !errors.Is(err, writeErr) {
			t.Fatalf("restore() err = %v, want %v", err, writeErr)
		}

		f2 := newFixture(t)
		updErr := errors.New("update link failed")
		f2.state.UpdateErr = updErr
		if err := f2.use.restore(t.Context(), vaultID, nil, nil); !errors.Is(err, updErr) {
			t.Fatalf("restore() err = %v, want %v", err, updErr)
		}
		if len(f2.state.Written) != 0 {
			t.Errorf("records written = %d times after the cursor reset failed, want none", len(f2.state.Written))
		}
	})

	t.Run("step error joins with WriteRecords error", func(t *testing.T) {
		f := newFixture(t)
		f.detect.Scan.Moves = []transfer.Move{{Record: transfer.FileRecord{FileID: []byte{1}, Path: "old.md"}, To: "new.md"}}
		moveErr := errors.New("move failed")
		writeErr := errors.New("write failed")
		f.move.Err = moveErr
		f.state.WriteRecsErr = writeErr

		isRetry, err := f.use.push(t.Context(), f.p)
		if isRetry {
			t.Errorf("isRetry = true, want false")
		}
		if !errors.Is(err, moveErr) || !errors.Is(err, writeErr) {
			t.Fatalf("push() err = %v, want both %v and %v", err, moveErr, writeErr)
		}
	})
}

func TestPassHelpersHasWorkWithoutMovedSetRecord(t *testing.T) {
	if hasWork(nil, nil, nil) {
		t.Errorf("hasWork(empty) = true, want false")
	}
	if !hasWork([]transfer.Change{{Path: "a.md"}}, nil, nil) {
		t.Errorf("hasWork(changes) = false, want true")
	}
	if !hasWork(nil, []transfer.Move{{To: "b.md"}}, nil) {
		t.Errorf("hasWork(moves) = false, want true")
	}
	if !hasWork(nil, nil, []transfer.FileRecord{{Path: "c.md"}}) {
		t.Errorf("hasWork(removals) = false, want true")
	}

	changes := []transfer.Change{{Path: "keep.md"}, {Path: "moved.md"}}
	moves := []transfer.Move{{To: "moved.md"}}
	filtered := withoutMoved(changes, moves)
	if len(filtered) != 1 || filtered[0].Path != "keep.md" {
		t.Errorf("withoutMoved = %+v, want [keep.md]", filtered)
	}
	if len(changes) != 2 {
		t.Errorf("withoutMoved mutated original slice")
	}

	recs := setRecord(nil, transfer.FileRecord{FileID: []byte{1}, Path: "a.md"})
	recs = setRecord(recs, transfer.FileRecord{FileID: []byte{1}, Path: "a2.md"})
	recs = setRecord(recs, transfer.FileRecord{FileID: []byte{2}, Path: "b.md"})
	if len(recs) != 2 || recs[0].Path != "a2.md" || recs[1].Path != "b.md" {
		t.Errorf("setRecord result = %+v", recs)
	}
}

func TestPassSendMovesAndSendRemovals(t *testing.T) {
	t.Run("sendMoves empty skips committer", func(t *testing.T) {
		f := newFixture(t)
		recs, isRetry, err := f.use.sendMoves(t.Context(), f.p, transfer.Vault{}, nil, nil)
		if err != nil || isRetry || len(recs) != 0 || len(f.move.Inputs) != 0 {
			t.Fatalf("sendMoves(empty) = (%v, %v, %v), calls=%d", recs, isRetry, err, len(f.move.Inputs))
		}
	})

	t.Run("sendMoves applies committed and flags mismatch", func(t *testing.T) {
		f := newFixture(t)
		f.p.shares = []share.Root{{ID: []byte{9}, Folder: "shared"}}
		oldRec := transfer.FileRecord{FileID: []byte{1}, Path: "old.md"}
		newRec := transfer.FileRecord{FileID: []byte{1}, Path: "new.md", Version: 2}
		f.move.Outcomes = []ports.CommitOutcome{
			{Status: transfer.Committed, Record: newRec},
			{Status: transfer.PathTaken, Path: "clash.md"},
		}
		moves := []transfer.Move{{Record: oldRec, To: "new.md"}}

		recs, isRetry, err := f.use.sendMoves(t.Context(), f.p, transfer.Vault{ID: []byte{7}}, []transfer.FileRecord{oldRec}, moves)
		if err != nil || !isRetry {
			t.Fatalf("sendMoves() = (isRetry=%v, err=%v), want (true, nil)", isRetry, err)
		}
		if len(recs) != 1 || recs[0].Path != "new.md" {
			t.Errorf("records = %+v, want new.md", recs)
		}
		if len(f.move.Inputs) != 1 || len(f.move.Inputs[0].Shares) != 1 {
			t.Errorf("move input shares not forwarded: %+v", f.move.Inputs)
		}
	})

	t.Run("sendRemovals empty skips committer", func(t *testing.T) {
		f := newFixture(t)
		recs, isRetry, err := f.use.sendRemovals(t.Context(), f.p, transfer.Vault{}, nil, nil)
		if err != nil || isRetry || len(recs) != 0 || len(f.remove.Inputs) != 0 {
			t.Fatalf("sendRemovals(empty) = (%v, %v, %v), calls=%d", recs, isRetry, err, len(f.remove.Inputs))
		}
	})

	t.Run("sendRemovals error returns error", func(t *testing.T) {
		f := newFixture(t)
		wantErr := errors.New("remove failed")
		f.remove.Err = wantErr
		_, isRetry, err := f.use.sendRemovals(t.Context(), f.p, transfer.Vault{}, nil, []transfer.FileRecord{{FileID: []byte{1}}})
		if isRetry || !errors.Is(err, wantErr) {
			t.Fatalf("sendRemovals() = (%v, %v), want (false, %v)", isRetry, err, wantErr)
		}
	})

	t.Run("sendRemovals handles committed, already removed, parent mismatch, and path taken", func(t *testing.T) {
		f := newFixture(t)
		r1 := transfer.FileRecord{FileID: []byte{1}, Path: "del1.md", Version: 3}
		r2 := transfer.FileRecord{FileID: []byte{2}, Path: "del2.md", Version: 1}
		r3 := transfer.FileRecord{FileID: []byte{3}, Path: "retry1.md", Version: 2}
		r4 := transfer.FileRecord{FileID: []byte{4}, Path: "retry2.md", Version: 2}
		r5 := transfer.FileRecord{FileID: []byte{5}, Path: "other.md", Version: 2}

		f.remove.Outcomes = []ports.CommitOutcome{
			{Status: transfer.Committed, FileID: []byte{1}, Path: "del1.md", RevID: []byte{0xaa}, Record: r1},
			{
				Status: transfer.ParentMismatch,
				FileID: []byte{2},
				Head:   &note.StoredRevision{ID: []byte{0xbb}, Revision: &note.Revision{IsDeleted: true}},
			},
			{
				Status: transfer.ParentMismatch,
				FileID: []byte{3},
				Head:   &note.StoredRevision{ID: []byte{0xcc}, Revision: &note.Revision{IsDeleted: false}},
			},
			{Status: transfer.PathTaken, FileID: []byte{4}},
			{Status: transfer.TooLarge, FileID: []byte{5}},
		}

		recs, isRetry, err := f.use.sendRemovals(t.Context(), f.p, transfer.Vault{}, []transfer.FileRecord{r1, r2, r3, r4, r5}, []transfer.FileRecord{r1, r2, r3, r4, r5})
		if err != nil || !isRetry {
			t.Fatalf("sendRemovals() = (isRetry=%v, err=%v), want (true, nil)", isRetry, err)
		}
		if len(recs) != 3 {
			t.Fatalf("remaining records = %d, want 3 (r3, r4, r5)", len(recs))
		}
		if len(f.state.Link.Removed) != 1 {
			t.Fatalf("link.Removed = %+v, want 1 entry for r1", f.state.Link.Removed)
		}
		got := f.state.Link.Removed[0]
		if !bytes.Equal(got.FileID, []byte{1}) || got.Path != "del1.md" || got.Version != 4 || got.RemovedAt != f.clock.Time.Unix() {
			t.Errorf("RemovedFile = %+v", got)
		}
	})

	t.Run("sendRemovals without committed skips UpdateLink", func(t *testing.T) {
		f := newFixture(t)
		r1 := transfer.FileRecord{FileID: []byte{1}, Path: "a.md"}
		f.remove.Outcomes = []ports.CommitOutcome{{
			Status: transfer.ParentMismatch,
			FileID: []byte{1},
			Head:   &note.StoredRevision{Revision: &note.Revision{IsDeleted: true}},
		}}
		recs, isRetry, err := f.use.sendRemovals(t.Context(), f.p, transfer.Vault{}, []transfer.FileRecord{r1}, []transfer.FileRecord{r1})
		if err != nil || isRetry || len(recs) != 0 {
			t.Fatalf("sendRemovals() = (%v, %v, %v)", recs, isRetry, err)
		}
		if f.state.UpdateCalls != 0 {
			t.Errorf("UpdateLink calls = %d, want 0", f.state.UpdateCalls)
		}
	})
}

func TestTakeBatchBoundaries(t *testing.T) {
	t.Run("empty returns nil", func(t *testing.T) {
		batch, rest := takeBatch(nil)
		if len(batch) != 0 || rest != nil {
			t.Fatalf("takeBatch(nil) = (%d, %v)", len(batch), rest)
		}
	})

	t.Run("splits at maxBatchFiles boundary", func(t *testing.T) {
		exact := make([]transfer.Change, maxBatchFiles)
		for i := range exact {
			exact[i] = transfer.Change{Path: fmt.Sprintf("f%d.md", i), Size: 10}
		}
		batch, rest := takeBatch(exact)
		if len(batch) != maxBatchFiles || rest != nil {
			t.Fatalf("takeBatch(200) = (%d, %d), want (200, 0)", len(batch), len(rest))
		}

		over := append(slices.Clone(exact), transfer.Change{Path: "extra.md", Size: 10})
		batch, rest = takeBatch(over)
		if len(batch) != maxBatchFiles || len(rest) != 1 || rest[0].Path != "extra.md" {
			t.Fatalf("takeBatch(201) = (%d, %d), want (200, 1)", len(batch), len(rest))
		}
	})

	t.Run("splits at maxBatchBytes only for small files up to SmallFileLimit", func(t *testing.T) {
		// 4 files of exactly SmallFileLimit (4 MiB) == maxBatchBytes (16 MiB) fit in one batch.
		four := make([]transfer.Change, 4)
		for i := range four {
			four[i] = transfer.Change{Path: fmt.Sprintf("s%d.md", i), Size: note.SmallFileLimit}
		}
		batch, rest := takeBatch(four)
		if len(batch) != 4 || rest != nil {
			t.Fatalf("takeBatch(4*4MiB) = (%d, %d), want (4, 0)", len(batch), len(rest))
		}

		// 5th file of SmallFileLimit pushes total to 20 MiB > 16 MiB and splits at 4.
		five := append(slices.Clone(four), transfer.Change{Path: "s5.md", Size: note.SmallFileLimit})
		batch, rest = takeBatch(five)
		if len(batch) != 4 || len(rest) != 1 {
			t.Fatalf("takeBatch(5*4MiB) = (%d, %d), want (4, 1)", len(batch), len(rest))
		}

		// Files above SmallFileLimit do not count toward maxBatchBytes.
		big := make([]transfer.Change, 5)
		for i := range big {
			big[i] = transfer.Change{Path: fmt.Sprintf("b%d.bin", i), Size: note.SmallFileLimit + 1}
		}
		batch, rest = takeBatch(big)
		if len(batch) != 5 || rest != nil {
			t.Fatalf("takeBatch(5 big files) = (%d, %d), want (5, 0)", len(batch), len(rest))
		}
	})
}

func TestPassSendFilesAndSendBatchAndEditsOverRemovals(t *testing.T) {
	t.Run("sendFiles processes multiple batches and propagates WriteRecords error", func(t *testing.T) {
		f := newFixture(t)
		changes := make([]transfer.Change, maxBatchFiles+1)
		for i := range changes {
			p := fmt.Sprintf("n%d.md", i)
			changes[i] = transfer.Change{Path: p, Size: 1}
			f.addSmallFile(p, []byte("x"))
		}
		f.commit.Answer = func(call int, in ports.CommitInput) ([]ports.CommitOutcome, error) {
			out := make([]ports.CommitOutcome, len(in.Files))
			for i, fl := range in.Files {
				status := transfer.Committed
				if call == 1 && i == 0 {
					status = transfer.PathTaken
				}
				out[i] = ports.CommitOutcome{Path: fl.Path, Status: status, Record: transfer.FileRecord{FileID: []byte(fl.Path), Path: fl.Path}}
			}
			return out, nil
		}

		recs, isRetry, err := f.use.files.send(t.Context(), f.p, transfer.Vault{}, nil, changes)
		if err != nil || !isRetry {
			t.Fatalf("sendFiles() = (isRetry=%v, err=%v), want (true, nil)", isRetry, err)
		}
		if len(f.commit.Inputs) != 2 || len(f.state.Written) != 2 {
			t.Errorf("commit calls = %d, state writes = %d, want 2 each", len(f.commit.Inputs), len(f.state.Written))
		}
		if len(recs) != maxBatchFiles {
			t.Errorf("committed records = %d, want %d", len(recs), maxBatchFiles)
		}

		f2 := newFixture(t)
		f2.addSmallFile("a.md", []byte("x"))
		f2.commit.Outcomes = []ports.CommitOutcome{{Path: "a.md", Status: transfer.Committed}}
		writeErr := errors.New("disk full")
		f2.state.WriteRecsErr = writeErr
		if _, _, err := f2.use.files.send(t.Context(), f2.p, transfer.Vault{}, nil, []transfer.Change{{Path: "a.md", Size: 1}}); !errors.Is(err, writeErr) {
			t.Fatalf("sendFiles() err = %v, want %v", err, writeErr)
		}
	})

	t.Run("sendBatch skips commit when all files are conflicted or missing", func(t *testing.T) {
		f := newFixture(t)
		f.p.conflicts = []string{"conflicted.md"}
		changes := []transfer.Change{
			{Path: "conflicted.md", Size: 2},
			{Path: "missing.md", Size: 2},
		}
		recs, isRetry, err := f.use.files.sendBatch(t.Context(), f.p, transfer.Vault{}, nil, changes)
		if err != nil || isRetry || len(recs) != 0 || len(f.commit.Inputs) != 0 {
			t.Fatalf("sendBatch() = (%v, %v, %v), commit calls = %d", recs, isRetry, err, len(f.commit.Inputs))
		}
	})

	t.Run("sendBatch retries pruned file as new file and deleted head with new parent", func(t *testing.T) {
		f := newFixture(t)
		prunedID := []byte{1, 1}
		deletedID := []byte{2, 2}
		newID := []byte{9, 9}
		records := []transfer.FileRecord{
			{FileID: prunedID, Path: "pruned.md", HeadRev: []byte{10}, Version: 3},
			{FileID: deletedID, Path: "deleted.md", HeadRev: []byte{20}, Version: 4},
		}
		f.addSmallFile("pruned.md", []byte("p"))
		f.addSmallFile("deleted.md", []byte("d"))
		f.addSmallFile("clash.md", []byte("c"))
		f.addSmallFile("stale.md", []byte("s"))

		f.commit.Answer = func(call int, in ports.CommitInput) ([]ports.CommitOutcome, error) {
			if call == 1 {
				return []ports.CommitOutcome{
					{Path: "pruned.md", Status: transfer.ParentMismatch, Head: nil},
					{Path: "deleted.md", Status: transfer.ParentMismatch, Head: &note.StoredRevision{
						ID:       []byte{21},
						Revision: &note.Revision{IsDeleted: true, FileVersion: 5},
					}},
					{Path: "clash.md", Status: transfer.CaseClash},
					{Path: "stale.md", Status: transfer.StaleEpoch},
				}, nil
			}
			if len(in.Files) != 2 {
				t.Errorf("retry files = %d, want 2", len(in.Files))
			}
			if in.Files[0].FileID != nil || in.Files[0].ParentRev != nil || in.Files[0].ParentVersion != 0 {
				t.Errorf("pruned retry file not reset: %+v", in.Files[0])
			}
			if !bytes.Equal(in.Files[1].FileID, deletedID) || !bytes.Equal(in.Files[1].ParentRev, []byte{21}) || in.Files[1].ParentVersion != 5 {
				t.Errorf("deleted retry file parent wrong: %+v", in.Files[1])
			}
			return []ports.CommitOutcome{
				{Path: "pruned.md", Status: transfer.Committed, Record: transfer.FileRecord{FileID: newID, Path: "pruned.md", Version: 1}},
				{Path: "deleted.md", Status: transfer.Committed, Record: transfer.FileRecord{FileID: deletedID, Path: "deleted.md", Version: 6}},
			}, nil
		}

		changes := []transfer.Change{
			{Path: "pruned.md", Size: 1},
			{Path: "deleted.md", Size: 1},
			{Path: "clash.md", Size: 1},
			{Path: "stale.md", Size: 1},
		}
		got, isRetry, err := f.use.files.sendBatch(t.Context(), f.p, transfer.Vault{}, records, changes)
		if err != nil || isRetry {
			t.Fatalf("sendBatch() = (isRetry=%v, err=%v), want (false, nil)", isRetry, err)
		}
		if len(got) != 2 {
			t.Fatalf("records = %+v, want 2 (old prunedID removed, newID and deletedID present)", got)
		}
		if slices.ContainsFunc(got, func(r transfer.FileRecord) bool { return bytes.Equal(r.FileID, prunedID) }) {
			t.Errorf("old pruned FileID was not deleted")
		}
		if !f.p.isStaleEpoch {
			t.Errorf("isStaleEpoch = false, want true")
		}
		if !slices.Equal(f.p.clashes, []string{"clash.md"}) {
			t.Errorf("clashes = %v, want [clash.md]", f.p.clashes)
		}
		// Deduplicating clashes: recording same path again does not duplicate.
		f.p.recordClashes([]ports.CommitOutcome{{Path: "clash.md", Status: transfer.CaseClash}})
		if len(f.p.clashes) != 1 {
			t.Errorf("clashes duplicated: %v", f.p.clashes)
		}
	})

	t.Run("sendBatch propagates second commit error", func(t *testing.T) {
		f := newFixture(t)
		f.addSmallFile("a.md", []byte("a"))
		wantErr := errors.New("second commit failed")
		f.commit.Answer = func(call int, _ ports.CommitInput) ([]ports.CommitOutcome, error) {
			if call == 1 {
				return []ports.CommitOutcome{{Path: "a.md", Status: transfer.ParentMismatch, Head: nil}}, nil
			}
			return nil, wantErr
		}
		records := []transfer.FileRecord{{FileID: []byte{1}, Path: "a.md", HeadRev: []byte{2}, Version: 1}}
		if _, _, err := f.use.files.sendBatch(t.Context(), f.p, transfer.Vault{}, records, []transfer.Change{{Path: "a.md", Size: 1}}); !errors.Is(err, wantErr) {
			t.Fatalf("sendBatch() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("getEditsOverRemovals ignores non-deleted head and empty parent", func(t *testing.T) {
		files := []transfer.File{
			{FileID: []byte{1}, ParentRev: nil},
			{FileID: []byte{2}, ParentRev: []byte{9}},
			{FileID: []byte{3}, ParentRev: []byte{9}},
		}
		outcomes := []ports.CommitOutcome{
			{Status: transfer.ParentMismatch, Head: nil},
			{Status: transfer.ParentMismatch, Head: &note.StoredRevision{ID: []byte{8}, Revision: &note.Revision{IsDeleted: false}}},
			{Status: transfer.Committed},
		}
		if got := getEditsOverRemovals(files, outcomes); len(got) != 0 {
			t.Errorf("getEditsOverRemovals = %+v, want empty", got)
		}
	})
}

func TestPassOpenVaultAndReadBody(t *testing.T) {
	t.Run("openVault decodes epoch 0 and later keys", func(t *testing.T) {
		f := newFixture(t)
		key1 := bytes.Repeat([]byte{0x22}, 32)
		f.state.Link.LaterKeys = []vaultlink.SealedKey{{Epoch: 1, Sealed: key1}}

		vault, err := f.openVault(t)
		if err != nil {
			t.Fatalf("openVault() err = %v", err)
		}
		if len(vault.Later) != 1 || vault.Later[0].Epoch != 1 || vault.Later[0].Key != [32]byte(key1) {
			t.Errorf("vault.Later = %+v", vault.Later)
		}
	})

	t.Run("openVault returns errors on bad hex and crypto failure", func(t *testing.T) {
		f := newFixture(t)
		f.state.Link.RemoteVaultID = "not-hex!"
		if _, err := f.openVault(t); err == nil {
			t.Fatalf("openVault(bad hex) err = nil, want error")
		}

		f2 := newFixture(t)
		wantErr := errors.New("decrypt failed")
		f2.crypto.OpenErr = wantErr
		if _, err := f2.openVault(t); !errors.Is(err, wantErr) {
			t.Fatalf("openVault(crypto err) = %v, want %v", err, wantErr)
		}
	})

	t.Run("readBody handles large file, small file, grown file, partial read, missing, and error", func(t *testing.T) {
		f := newFixture(t)
		f.files.Stats["big.bin"] = domain.FileStat{Path: "big.bin", Size: note.SmallFileLimit + 100}
		f.files.StatErr["big-err.bin"] = errors.New("io error")

		f.transfers.Ranges["small.md"] = host.ByteRange{
			Content: []byte("abc"),
			Stat:    domain.FileStat{Path: "small.md", Size: 3},
		}
		f.transfers.Ranges["grew.md"] = host.ByteRange{
			Content: []byte("abc"),
			Stat:    domain.FileStat{Path: "grew.md", Size: note.SmallFileLimit + 5},
		}
		f.transfers.Ranges["partial.md"] = host.ByteRange{
			Content: []byte("ab"),
			Stat:    domain.FileStat{Path: "partial.md", Size: 5},
		}
		f.transfers.ReadErr["small-err.md"] = errors.New("read failed")

		bigFile := transfer.File{Path: "big.bin"}
		ok, err := readBody(t.Context(), f.use.files.host, vaultID, &bigFile, note.SmallFileLimit+1)
		if err != nil || !ok || bigFile.Stat == nil || bigFile.Stat.Size != note.SmallFileLimit+100 {
			t.Fatalf("readBody(big) = (%v, %v, %+v)", ok, err, bigFile.Stat)
		}

		missingBig := transfer.File{Path: "missing-big.bin"}
		if ok, err := readBody(t.Context(), f.use.files.host, vaultID, &missingBig, note.SmallFileLimit+1); err != nil || ok {
			t.Fatalf("readBody(missing big) = (%v, %v), want (false, nil)", ok, err)
		}

		errBig := transfer.File{Path: "big-err.bin"}
		if _, err := readBody(t.Context(), f.use.files.host, vaultID, &errBig, note.SmallFileLimit+1); err == nil {
			t.Fatalf("readBody(big err) = nil, want error")
		}

		smallFile := transfer.File{Path: "small.md"}
		ok, err = readBody(t.Context(), f.use.files.host, vaultID, &smallFile, note.SmallFileLimit)
		if err != nil || !ok || string(smallFile.Content) != "abc" {
			t.Fatalf("readBody(small) = (%v, %v, %q)", ok, err, smallFile.Content)
		}

		grewFile := transfer.File{Path: "grew.md"}
		ok, err = readBody(t.Context(), f.use.files.host, vaultID, &grewFile, 10)
		if err != nil || !ok || grewFile.Stat == nil || grewFile.Content != nil {
			t.Fatalf("readBody(grew) = (%v, %v, stat=%v)", ok, err, grewFile.Stat)
		}

		partialFile := transfer.File{Path: "partial.md"}
		ok, err = readBody(t.Context(), f.use.files.host, vaultID, &partialFile, 10)
		if err != nil || ok {
			t.Fatalf("readBody(partial) = (%v, %v), want (false, nil)", ok, err)
		}

		missingSmall := transfer.File{Path: "missing-small.md"}
		if ok, err := readBody(t.Context(), f.use.files.host, vaultID, &missingSmall, 10); err != nil || ok {
			t.Fatalf("readBody(missing small) = (%v, %v), want (false, nil)", ok, err)
		}

		errSmall := transfer.File{Path: "small-err.md"}
		if _, err := readBody(t.Context(), f.use.files.host, vaultID, &errSmall, 10); err == nil {
			t.Fatalf("readBody(small err) = nil, want error")
		}
	})
}

func TestPushExecute_SendsAgainWithTheNewKeys(t *testing.T) {
	t.Run("Execute refreshes shares and retries push on StaleEpoch", func(t *testing.T) {
		f := newFixture(t)
		f.scan.Changes = []transfer.Change{{Path: "s/a.md", Size: 1}}
		f.addSmallFile("s/a.md", []byte("a"))
		f.shares.Shares = []share.Root{{ID: []byte{5}, Folder: "s", Epoch: 2}}
		f.commit.Answer = func(call int, in ports.CommitInput) ([]ports.CommitOutcome, error) {
			if call == 1 {
				return []ports.CommitOutcome{{Path: "s/a.md", Status: transfer.StaleEpoch}}, nil
			}
			if len(in.Shares) != 1 || in.Shares[0].Epoch != 2 {
				t.Errorf("second push shares = %+v, want epoch 2", in.Shares)
			}
			return []ports.CommitOutcome{{Path: "s/a.md", Status: transfer.PathTaken}}, nil
		}

		isRetry, err := f.use.execute(t.Context(), f.p)
		if err != nil || !isRetry {
			t.Fatalf("Execute() = (%v, %v), want (true, nil)", isRetry, err)
		}
		if f.shares.Calls != 1 || !f.p.isSent || f.p.isStaleEpoch {
			t.Errorf("shares.calls=%d isSent=%v isStaleEpoch=%v", f.shares.Calls, f.p.isSent, f.p.isStaleEpoch)
		}
	})

	t.Run("Execute returns Shares error on StaleEpoch", func(t *testing.T) {
		f := newFixture(t)
		f.scan.Changes = []transfer.Change{{Path: "s/a.md", Size: 1}}
		f.addSmallFile("s/a.md", []byte("a"))
		f.commit.Outcomes = []ports.CommitOutcome{{Path: "s/a.md", Status: transfer.StaleEpoch}}
		wantErr := errors.New("shares fetch failed")
		f.shares.Err = wantErr

		isRetry, err := f.use.execute(t.Context(), f.p)
		if isRetry || !errors.Is(err, wantErr) {
			t.Fatalf("Execute() = (%v, %v), want (false, %v)", isRetry, err, wantErr)
		}
	})
}
