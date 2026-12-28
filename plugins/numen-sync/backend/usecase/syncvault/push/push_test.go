package push

import (
	"bytes"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

func TestPush_ReturnsTheErrorOfTheRecords(t *testing.T) {
	f := newFixture(t)
	wantErr := errors.New("read records failed")
	f.state.ReadRecsErr = wantErr
	if _, err := f.use.push(t.Context(), f.p); !errors.Is(err, wantErr) {
		t.Fatalf("push() err = %v, want %v", err, wantErr)
	}
}

func TestPush_ReturnsTheErrorOfTheDetection(t *testing.T) {
	f := newFixture(t)
	wantErr := errors.New("detect failed")
	f.detect.Err = wantErr
	if _, err := f.use.push(t.Context(), f.p); !errors.Is(err, wantErr) {
		t.Fatalf("push() err = %v, want %v", err, wantErr)
	}
}

func TestPush_ReturnsTheErrorOfTheLink(t *testing.T) {
	f := newFixture(t)
	wantErr := errors.New("read link failed")
	f.state.ReadLinkErr = wantErr
	if _, err := f.use.push(t.Context(), f.p); !errors.Is(err, wantErr) {
		t.Fatalf("push() err = %v, want %v", err, wantErr)
	}
}

func TestPush_ReturnsTheErrorOfTheGuard(t *testing.T) {
	f := newFixture(t)
	wantErr := errors.New("guard failed")
	f.guard.Err = wantErr
	if _, err := f.use.push(t.Context(), f.p); !errors.Is(err, wantErr) {
		t.Fatalf("push() err = %v, want %v", err, wantErr)
	}
}

func TestPush_SendsNothingWhenTheGuardPauses(t *testing.T) {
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
}

func TestPush_DropsTheRemovedRecordsAndResetsTheCursorWhenTheGuardKeepsTheFiles(t *testing.T) {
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
}

func TestPush_KeepsTheRemovedRecordsWhenTheCursorResetFails(t *testing.T) {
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
}

func TestRestore_ReturnsTheErrorsOfTheRecordsAndOfTheLink(t *testing.T) {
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
}

func TestPush_JoinsTheErrorOfAMoveWithTheErrorOfTheRecords(t *testing.T) {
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
}

func TestPush_WritesTheRecordsWithoutARemovedFileWhenTheCommitAfterItFails(t *testing.T) {
	f := newFixture(t)
	report := transfer.FileRecord{FileID: []byte{1}, Path: "Report.pdf", BaseHash: "h1"}
	plan := transfer.FileRecord{FileID: []byte{2}, Path: "Plan.md", BaseHash: "h2"}
	f.state.Records = []transfer.FileRecord{report, plan}
	f.detect.Scan.Removals = []transfer.FileRecord{report}
	f.remove.Outcomes = []ports.CommitOutcome{{FileID: report.FileID, Path: report.Path, Status: transfer.Committed, Record: report}}
	f.scan.Changes = []transfer.Change{{Path: "New.md", Size: 3}}
	f.addSmallFile("New.md", []byte("new"))
	unavailable := errors.New("the server is unavailable")
	f.commit.Err = unavailable

	if _, err := f.use.push(t.Context(), f.p); !errors.Is(err, unavailable) {
		t.Fatalf("push() err = %v, want %v", err, unavailable)
	}

	if sent := f.remove.Inputs; len(sent) != 1 || len(sent[0].Records) != 1 || sent[0].Records[0].Path != "Report.pdf" {
		t.Errorf("removals sent = %+v, want Report.pdf", sent)
	}
	if got := f.state.Records; len(got) != 1 || got[0].Path != "Plan.md" {
		t.Errorf("records = %+v, want only Plan.md", got)
	}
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

func TestSendMoves_KeepsTheMovedRecordAndRetriesATakenPath(t *testing.T) {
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
}

func TestSendRemovals_RemembersTheRemovedFileAndKeepsTheOnesNotRemoved(t *testing.T) {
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
}

func TestSendRemovals_WritesNoLinkWhenTheServerRemovedTheFileBefore(t *testing.T) {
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
}

func TestOpenVault_OpensTheKeysOfTheLaterEpochs(t *testing.T) {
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
}

func TestOpenVault_ReturnsTheErrorsOfTheVaultIDAndOfTheKey(t *testing.T) {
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
}

func TestReadBody_ReadsTheContentOfASmallFileAndTheStatOfABigOne(t *testing.T) {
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

func (f *fixture) push(t *testing.T) (ports.PushResult, error) {
	t.Helper()
	return f.use.Execute(t.Context(), ports.PushInput{VaultID: vaultID, Shares: nil, Conflicts: nil})
}

func TestExecute_DoesNotReadTheKeysAgainWhenThePushFails(t *testing.T) {
	f := newFixture(t)
	f.scan.Changes = []transfer.Change{{Path: "Shared/Plan.md", Size: 4}}
	f.addSmallFile("Shared/Plan.md", []byte("plan"))
	f.commit.Outcomes = []ports.CommitOutcome{{Path: "Shared/Plan.md", Status: transfer.StaleEpoch}}
	full := errors.New("the disk is full")
	f.state.WriteRecsErr = full

	if _, err := f.push(t); !errors.Is(err, full) {
		t.Fatalf("Execute err = %v, want %v", err, full)
	}
	if f.shares.Calls != 0 {
		t.Errorf("shares read %d times, want none", f.shares.Calls)
	}
}

func TestExecute_ReportsARetryOfASinglePush(t *testing.T) {
	f := newFixture(t)
	f.scan.Changes = []transfer.Change{{Path: "Plan.md", Size: 4}}
	f.addSmallFile("Plan.md", []byte("plan"))
	f.commit.Outcomes = []ports.CommitOutcome{{Path: "Plan.md", Status: transfer.PathTaken}}

	result, err := f.push(t)

	if err != nil || !result.IsRetry || !result.IsSent || result.IsAccepted {
		t.Errorf("Execute = (%+v, %v), want a sent and refused push to retry", result, err)
	}
}

func TestExecute_ReportsTheCommittedFileAccepted(t *testing.T) {
	f := newFixture(t)
	f.scan.Changes = []transfer.Change{{Path: "Plan.md", Size: 4}}
	f.addSmallFile("Plan.md", []byte("plan"))
	f.commit.Answer = commitAll

	result, err := f.push(t)

	if err != nil || !result.IsAccepted || result.IsRetry {
		t.Errorf("Execute = (%+v, %v), want an accepted push without a retry", result, err)
	}
	if f.state.UpdateCalls != 0 {
		t.Errorf("link updated %d times with no failure to keep, want none", f.state.UpdateCalls)
	}
}

func TestExecute_KeepsTheRetryOfTheFirstPush(t *testing.T) {
	f := newFixture(t)
	f.scan.Changes = []transfer.Change{{Path: "Shared/Plan.md", Size: 4}, {Path: "Shared/List.md", Size: 4}}
	f.addSmallFile("Shared/Plan.md", []byte("plan"))
	f.addSmallFile("Shared/List.md", []byte("list"))
	f.commit.Answer = func(call int, in ports.CommitInput) ([]ports.CommitOutcome, error) {
		if call == 1 {
			return []ports.CommitOutcome{{Path: "Shared/Plan.md", Status: transfer.StaleEpoch}, {Path: "Shared/List.md", Status: transfer.PathTaken}}, nil
		}
		return commitAll(call, in)
	}

	if result, err := f.push(t); err != nil || !result.IsRetry {
		t.Errorf("Execute = (%+v, %v), want a retry", result, err)
	}
}

func TestExecute_ReportsNoRetryWhenTheSecondPushIsAccepted(t *testing.T) {
	f := newFixture(t)
	f.scan.Changes = []transfer.Change{{Path: "Shared/Plan.md", Size: 4}}
	f.addSmallFile("Shared/Plan.md", []byte("plan"))
	f.commit.Answer = func(call int, in ports.CommitInput) ([]ports.CommitOutcome, error) {
		if call == 1 {
			return []ports.CommitOutcome{{Path: "Shared/Plan.md", Status: transfer.StaleEpoch}}, nil
		}
		return commitAll(call, in)
	}

	result, err := f.push(t)

	if err != nil || result.IsRetry || !result.IsAccepted || f.shares.Calls != 1 {
		t.Errorf("Execute = (%+v, %v), shares read %d times, want one read and an accepted push", result, err, f.shares.Calls)
	}
}

func TestExecute_ReportsTheSecondPushSentWhenItFindsNothing(t *testing.T) {
	f := newFixture(t)
	f.scan.Changes = []transfer.Change{{Path: "Shared/Plan.md", Size: 4}}
	f.addSmallFile("Shared/Plan.md", []byte("plan"))
	f.commit.Answer = func(int, ports.CommitInput) ([]ports.CommitOutcome, error) {
		f.scan.Changes = nil
		return []ports.CommitOutcome{{Path: "Shared/Plan.md", Status: transfer.StaleEpoch}}, nil
	}

	result, err := f.push(t)

	if err != nil || !result.IsSent {
		t.Errorf("Execute = (%+v, %v), want the pass sent", result, err)
	}
}

func TestExecute_ReturnsTheErrorOfTheSecondPush(t *testing.T) {
	f := newFixture(t)
	f.scan.Changes = []transfer.Change{{Path: "Shared/Plan.md", Size: 4}}
	f.addSmallFile("Shared/Plan.md", []byte("plan"))
	failed := errors.New("the server is unavailable")
	f.commit.Answer = func(call int, _ ports.CommitInput) ([]ports.CommitOutcome, error) {
		if call == 1 {
			return []ports.CommitOutcome{{Path: "Shared/Plan.md", Status: transfer.StaleEpoch}}, nil
		}
		return nil, failed
	}

	if _, err := f.push(t); !errors.Is(err, failed) {
		t.Errorf("Execute err = %v, want %v", err, failed)
	}
}

func TestExecute_ReportsNoRetryWhenTheChangesCannotBeRead(t *testing.T) {
	f := newFixture(t)
	f.state.ReadRecsErr = errors.New("the records cannot be read")

	if result, err := f.push(t); err == nil || result.IsRetry {
		t.Errorf("Execute = (%+v, %v), want an error and no retry", result, err)
	}
}

func TestExecute_StopsWhenTheKeyOfTheVaultCannotBeOpened(t *testing.T) {
	f := newFixture(t)
	f.scan.Changes = []transfer.Change{{Path: "Plan.md", Size: 4}}
	f.addSmallFile("Plan.md", []byte("plan"))
	locked := errors.New("the keychain is locked")
	f.crypto.OpenErr = locked

	if result, err := f.push(t); !errors.Is(err, locked) || result.IsRetry {
		t.Fatalf("Execute = (retry %v, %v), want (false, %v)", result.IsRetry, err, locked)
	}
	if len(f.commit.Inputs) != 0 {
		t.Errorf("commits = %d, want none", len(f.commit.Inputs))
	}
}

func TestExecute_KeepsTheRetryOfTheMoves(t *testing.T) {
	f := newFixture(t)
	f.detect.Scan.Moves = []transfer.Move{{Record: transfer.FileRecord{FileID: []byte{1}, Path: "Old.md"}, To: "New.md"}}
	f.move.Outcomes = []ports.CommitOutcome{{Path: "New.md", Status: transfer.PathTaken}}

	if result, err := f.push(t); err != nil || !result.IsRetry {
		t.Errorf("Execute = (%+v, %v), want a retry", result, err)
	}
}

func TestExecute_GuardsEveryRemoval(t *testing.T) {
	f := newFixture(t)
	f.detect.Scan.Removals = []transfer.FileRecord{
		{FileID: []byte{1}, Path: "Plan.md", BaseHash: "plan"},
		{FileID: []byte{2}, Path: "List.md", BaseHash: "list"},
	}
	f.guard.Verdict = transfer.Pause

	if _, err := f.push(t); err != nil {
		t.Fatal(err)
	}

	want := []transfer.Removal{{FileID: []byte{1}, Path: "Plan.md", BaseHash: "plan"}, {FileID: []byte{2}, Path: "List.md", BaseHash: "list"}}
	got := f.guard.Inputs[0].Candidates
	if len(got) != len(want) {
		t.Fatalf("candidates = %+v, want %+v", got, want)
	}
	for i := range want {
		if !bytes.Equal(got[i].FileID, want[i].FileID) || got[i].Path != want[i].Path || got[i].BaseHash != want[i].BaseHash || got[i].RevID != nil {
			t.Errorf("candidate %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestOpenVault_ReturnsTheErrorOfTheLink(t *testing.T) {
	f := newFixture(t)
	errLink := errors.New("the link is missing")
	f.state.ReadLinkErr = errLink

	if _, err := f.openVault(t); !errors.Is(err, errLink) {
		t.Errorf("openVault err = %v, want %v", err, errLink)
	}
}

func TestSendMoves_KeepsTheRecords(t *testing.T) {
	records := []transfer.FileRecord{{FileID: []byte{1}, Path: "Plan.md"}}

	t.Run("no move", func(t *testing.T) {
		f := newFixture(t)
		got, isRetry, err := f.use.sendMoves(t.Context(), f.p, transfer.Vault{}, records, nil)
		if err != nil || isRetry || len(got) != 1 || len(f.move.Inputs) != 0 {
			t.Errorf("sendMoves = (%+v, %v, %v) with %d calls, want the record of Plan.md and no call", got, isRetry, err, len(f.move.Inputs))
		}
	})

	t.Run("the moves fail", func(t *testing.T) {
		f := newFixture(t)
		failed := errors.New("the server is unavailable")
		f.move.Err = failed
		got, isRetry, err := f.use.sendMoves(t.Context(), f.p, transfer.Vault{}, records, []transfer.Move{{Record: records[0], To: "Plans.md"}})
		if !errors.Is(err, failed) || isRetry || len(got) != 1 {
			t.Errorf("sendMoves = (%+v, %v, %v), want the record of Plan.md, no retry and %v", got, isRetry, err, failed)
		}
	})
}

func TestSendMoves_LearnsTheStaleKeyWithoutARetry(t *testing.T) {
	f := newFixture(t)
	f.move.Outcomes = []ports.CommitOutcome{{Path: "Shared/Plan.md", Status: transfer.StaleEpoch}}

	_, isRetry, err := f.use.sendMoves(t.Context(), f.p, transfer.Vault{}, nil, []transfer.Move{{To: "Shared/Plan.md"}})

	if err != nil || isRetry || !f.p.isStaleEpoch {
		t.Errorf("sendMoves = (retry %v, %v), stale %v, want no retry and the stale key", isRetry, err, f.p.isStaleEpoch)
	}
}

func TestSendRemovals_KeepsTheRecords(t *testing.T) {
	records := []transfer.FileRecord{{FileID: []byte{1}, Path: "Plan.md"}}

	t.Run("no removal", func(t *testing.T) {
		f := newFixture(t)
		got, isRetry, err := f.use.sendRemovals(t.Context(), f.p, transfer.Vault{}, records, nil)
		if err != nil || isRetry || len(got) != 1 || len(f.remove.Inputs) != 0 {
			t.Errorf("sendRemovals = (%+v, %v, %v) with %d calls, want the record of Plan.md and no call", got, isRetry, err, len(f.remove.Inputs))
		}
	})

	t.Run("the removals fail", func(t *testing.T) {
		f := newFixture(t)
		failed := errors.New("the server is unavailable")
		f.remove.Err = failed
		got, isRetry, err := f.use.sendRemovals(t.Context(), f.p, transfer.Vault{}, records, records)
		if !errors.Is(err, failed) || isRetry || len(got) != 1 {
			t.Errorf("sendRemovals = (%+v, %v, %v), want the record of Plan.md, no retry and %v", got, isRetry, err, failed)
		}
	})
}

func TestSendRemovals_LearnsTheStaleKey(t *testing.T) {
	f := newFixture(t)
	record := transfer.FileRecord{FileID: []byte{1}, Path: "Shared/Plan.md"}
	f.remove.Outcomes = []ports.CommitOutcome{{FileID: []byte{1}, Path: "Shared/Plan.md", Status: transfer.StaleEpoch}}

	if _, _, err := f.use.sendRemovals(t.Context(), f.p, transfer.Vault{}, []transfer.FileRecord{record}, []transfer.FileRecord{record}); err != nil {
		t.Fatal(err)
	}
	if !f.p.isStaleEpoch {
		t.Error("isStaleEpoch = false, want true")
	}
}

func TestSendRemovals_TellsEachAnswer(t *testing.T) {
	plan := transfer.FileRecord{FileID: []byte{1}, Path: "Plan.md"}
	list := transfer.FileRecord{FileID: []byte{2}, Path: "List.md"}
	removedHead := &note.StoredRevision{ID: []byte{9}, Revision: &note.Revision{IsDeleted: true}}
	editedHead := &note.StoredRevision{ID: []byte{9}, Revision: &note.Revision{IsDeleted: false}}
	tests := []struct {
		name       string
		outcomes   []ports.CommitOutcome
		isAccepted bool
		isRetry    bool
		kept       int
	}{
		{
			name:       "an accepted removal before a refused one",
			outcomes:   []ports.CommitOutcome{{FileID: []byte{1}, Status: transfer.Committed}, {FileID: []byte{2}, Status: transfer.PathTaken}},
			isAccepted: true, isRetry: true, kept: 1,
		},
		{
			name:     "a path taken",
			outcomes: []ports.CommitOutcome{{FileID: []byte{1}, Status: transfer.PathTaken, Head: removedHead}},
			isRetry:  true, kept: 2,
		},
		{
			name:     "a file edited on the server",
			outcomes: []ports.CommitOutcome{{FileID: []byte{1}, Status: transfer.ParentMismatch, Head: editedHead}},
			isRetry:  true, kept: 2,
		},
		{
			name:     "a file too large",
			outcomes: []ports.CommitOutcome{{FileID: []byte{1}, Status: transfer.TooLarge}},
			kept:     2,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.remove.Outcomes = tt.outcomes

			got, isRetry, err := f.use.sendRemovals(t.Context(), f.p, transfer.Vault{}, []transfer.FileRecord{plan, list}, []transfer.FileRecord{plan, list})

			if err != nil || isRetry != tt.isRetry || f.p.isAccepted != tt.isAccepted || len(got) != tt.kept {
				t.Errorf("sendRemovals = (%d records, retry %v, %v), accepted %v, want (%d, %v, nil), %v",
					len(got), isRetry, err, f.p.isAccepted, tt.kept, tt.isRetry, tt.isAccepted)
			}
		})
	}
}

func TestHasMismatch_ReportsParentMismatchAndPathTaken(t *testing.T) {
	if !hasMismatch([]ports.CommitOutcome{{Status: transfer.ParentMismatch}}) {
		t.Error("hasMismatch(ParentMismatch) = false, want true")
	}
	if !hasMismatch([]ports.CommitOutcome{{Status: transfer.PathTaken}}) {
		t.Error("hasMismatch(PathTaken) = false, want true")
	}
	if hasMismatch([]ports.CommitOutcome{{Status: transfer.Committed}}) {
		t.Error("hasMismatch(Committed) = true, want false")
	}
}
