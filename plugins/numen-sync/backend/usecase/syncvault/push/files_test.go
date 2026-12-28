package push

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/syncvaulttest"
)

// sentBytes records the bytes the pushes add to the progress of a vault.
type sentBytes struct {
	pending map[string]int64
}

func (s *sentBytes) AddPendingBytes(id domain.VaultID, n int64) { s.pending[string(id)] += n }
func (s *sentBytes) AddMovedBytes(domain.VaultID, int64)        {}
func (s *sentBytes) GetMovedBytes(id domain.VaultID) (moved, pending int64) {
	return 0, s.pending[string(id)]
}

// rangedTransfers reads length bytes of a file from start, as the host does.
type rangedTransfers struct {
	*syncvaulttest.HostTransfers
	contents map[string][]byte
}

func (r rangedTransfers) ReadBytes(_ context.Context, filePath string, start, length int64) (host.ByteRange, error) {
	content, isFound := r.contents[filePath]
	if !isFound {
		return host.ByteRange{}, host.ErrNotExist
	}
	if start < 0 || start > int64(len(content)) {
		return host.ByteRange{}, fmt.Errorf("read %s from %d: out of range", filePath, start)
	}
	end := min(start+length, int64(len(content)))
	return host.ByteRange{Content: content[start:end], Stat: domain.FileStat{Path: filePath, Size: int64(len(content))}}, nil
}

// rangedHost gives the files of a vault through rangedTransfers.
type rangedHost struct {
	*syncvaulttest.Host
	transfers rangedTransfers
}

func (h rangedHost) GetTransfers(domain.VaultID) ports.Transfers { return h.transfers }

func commitAll(_ int, in ports.CommitInput) ([]ports.CommitOutcome, error) {
	out := make([]ports.CommitOutcome, len(in.Files))
	for i, file := range in.Files {
		out[i] = ports.CommitOutcome{Path: file.Path, Status: transfer.Committed, Record: transfer.FileRecord{FileID: []byte(file.Path), Path: file.Path}}
	}
	return out, nil
}

func getPaths(changes []transfer.Change) []string {
	paths := make([]string, len(changes))
	for i, change := range changes {
		paths[i] = change.Path
	}
	return paths
}

func listCommitPaths(inputs []ports.CommitInput) []string {
	var paths []string
	for _, in := range inputs {
		for _, file := range in.Files {
			paths = append(paths, file.Path)
		}
	}
	return paths
}

func TestTakeBatch_LimitsABatchToTwoHundredFiles(t *testing.T) {
	notes := make([]transfer.Change, 201)
	for i := range notes {
		notes[i] = transfer.Change{Path: fmt.Sprintf("Journal/Day %d.md", i), Size: 10}
	}

	batch, rest := takeBatch(notes[:200])
	if len(batch) != 200 || rest != nil {
		t.Errorf("200 notes go in batches of %d and %d, want one batch of 200", len(batch), len(rest))
	}
	batch, rest = takeBatch(notes)
	if len(batch) != 200 || len(rest) != 1 {
		t.Errorf("201 notes go in batches of %d and %d, want 200 and 1", len(batch), len(rest))
	}
}

func TestTakeBatch_LimitsABatchToSixteenMebibytesOfSmallFiles(t *testing.T) {
	photos := []transfer.Change{
		{Path: "Photos/1.jpg", Size: 4 << 20},
		{Path: "Photos/2.jpg", Size: 4 << 20},
		{Path: "Photos/3.jpg", Size: 4 << 20},
		{Path: "Photos/4.jpg", Size: 4 << 20},
	}

	if batch, rest := takeBatch(append(slices.Clone(photos), transfer.Change{Path: "Notes/Byte.md", Size: 1})); len(batch) != 4 || len(rest) != 1 {
		t.Errorf("16 MiB and 1 byte go in batches of %d and %d, want 4 and 1", len(batch), len(rest))
	}
	if batch, rest := takeBatch(append(slices.Clone(photos), transfer.Change{Path: "Photos/5.jpg", Size: 512 << 10})); len(batch) != 4 || len(rest) != 1 {
		t.Errorf("16.5 MiB go in batches of %d and %d, want 4 and 1", len(batch), len(rest))
	}
	if batch, rest := takeBatch(append(slices.Clone(photos), transfer.Change{Path: "Notes/Empty.md", Size: 0})); len(batch) != 5 || len(rest) != 0 {
		t.Errorf("16 MiB in five files go in batches of %d and %d, want one batch of 5", len(batch), len(rest))
	}
}

func TestTakeBatch_CountsNoBytesOfABigFile(t *testing.T) {
	videos := make([]transfer.Change, 5)
	for i := range videos {
		videos[i] = transfer.Change{Path: fmt.Sprintf("Videos/%d.mp4", i), Size: note.SmallFileLimit + 1}
	}

	if batch, rest := takeBatch(videos); len(batch) != 5 || len(rest) != 0 {
		t.Errorf("five big files go in batches of %d and %d, want one batch of 5: their bytes go through the upload", len(batch), len(rest))
	}
}

func TestSend_CountsTheBytesOfEachFileToSendOnce(t *testing.T) {
	f := newFixture(t)
	sent := &sentBytes{pending: map[string]int64{}}
	f.use.files.sent = sent
	f.p.conflicts = []string{"Draft.md"}
	f.addSmallFile("Plan.md", []byte("plan"))
	f.addSmallFile("List.md", []byte("milk and eggs"))
	f.commit.Answer = commitAll
	changes := []transfer.Change{{Path: "Plan.md", Size: 4}, {Path: "Draft.md", Size: 100}, {Path: "List.md", Size: 13}}

	if _, _, err := f.use.files.send(t.Context(), f.p, transfer.Vault{}, nil, changes); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.use.files.send(t.Context(), f.p, transfer.Vault{}, nil, changes); err != nil {
		t.Fatal(err)
	}

	if _, pending := sent.GetMovedBytes(vaultID); pending != 17 {
		t.Errorf("pending bytes = %d, want 17: Plan.md and List.md once each, the conflicted Draft.md never", pending)
	}
}

func TestSend_ReturnsTheRecordsOfTheBatchesBeforeAFailure(t *testing.T) {
	t.Run("the commit fails", func(t *testing.T) {
		f := newFixture(t)
		f.addSmallFile("Plan.md", []byte("plan"))
		unavailable := errors.New("the server is unavailable")
		f.commit.Outcomes = []ports.CommitOutcome{{Path: "Plan.md", Status: transfer.Committed, Record: transfer.FileRecord{FileID: []byte("plan"), Path: "Plan.md"}}}
		f.commit.Err = unavailable
		old := transfer.FileRecord{FileID: []byte("old"), Path: "Old.md"}

		records, isRetry, err := f.use.files.send(t.Context(), f.p, transfer.Vault{}, []transfer.FileRecord{old}, []transfer.Change{{Path: "Plan.md", Size: 4}})

		if !errors.Is(err, unavailable) || isRetry {
			t.Fatalf("send = (retry %v, %v), want (false, %v)", isRetry, err, unavailable)
		}
		if len(records) != 2 || records[0].Path != "Old.md" || records[1].Path != "Plan.md" {
			t.Errorf("records = %+v, want Old.md and the committed Plan.md", records)
		}
	})

	t.Run("the records cannot be written", func(t *testing.T) {
		f := newFixture(t)
		f.addSmallFile("Plan.md", []byte("plan"))
		f.commit.Outcomes = []ports.CommitOutcome{
			{Path: "Plan.md", Status: transfer.Committed, Record: transfer.FileRecord{FileID: []byte("plan"), Path: "Plan.md"}},
			{Path: "Taken.md", Status: transfer.PathTaken},
		}
		full := errors.New("the disk is full")
		f.state.WriteRecsErr = full

		records, isRetry, err := f.use.files.send(t.Context(), f.p, transfer.Vault{}, nil, []transfer.Change{{Path: "Plan.md", Size: 4}})

		if !errors.Is(err, full) || isRetry {
			t.Fatalf("send = (retry %v, %v), want (false, %v)", isRetry, err, full)
		}
		if len(records) != 1 || records[0].Path != "Plan.md" {
			t.Errorf("records = %+v, want the committed Plan.md", records)
		}
	})
}

func TestSendBatch_ReturnsTheRecordsWhenNoFileIsRead(t *testing.T) {
	f := newFixture(t)
	old := []transfer.FileRecord{{FileID: []byte("old"), Path: "Old.md"}}

	records, isRetry, err := f.use.files.sendBatch(t.Context(), f.p, transfer.Vault{}, old, []transfer.Change{{Path: "Gone.md", Size: 3}})

	if err != nil || isRetry || len(records) != 1 || records[0].Path != "Old.md" {
		t.Errorf("sendBatch = (%+v, %v, %v), want the record of Old.md", records, isRetry, err)
	}
	if len(f.commit.Inputs) != 0 {
		t.Errorf("commits = %d, want none without a file", len(f.commit.Inputs))
	}
}

func TestSendBatch_StopsAtTheFirstFileItCannotReadOnceThePassIsCanceled(t *testing.T) {
	f := newFixture(t)
	f.addSmallFile("First.md", []byte("one"))
	f.addSmallFile("Third.md", []byte("three"))
	locked := errors.New("the file is locked")
	f.transfers.ReadErr["Second.md"] = locked
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	old := []transfer.FileRecord{{FileID: []byte("old"), Path: "Old.md"}}
	changes := []transfer.Change{{Path: "First.md", Size: 3}, {Path: "Second.md", Size: 3}, {Path: "Third.md", Size: 5}}

	records, _, err := f.use.files.sendBatch(ctx, f.p, transfer.Vault{}, old, changes)

	if !errors.Is(err, locked) {
		t.Fatalf("error = %v, want the read error of Second.md", err)
	}
	if len(f.commit.Inputs) != 0 || len(f.p.unread) != 0 {
		t.Errorf("commits = %d, unread = %v, want none of either", len(f.commit.Inputs), f.p.unread)
	}
	if len(records) != 1 || records[0].Path != "Old.md" {
		t.Errorf("records = %+v, want the record of Old.md", records)
	}
}

func TestSendBatch_SendsTheFilesAfterOneInConflictOrMissing(t *testing.T) {
	f := newFixture(t)
	f.p.conflicts = []string{"Conflict.md"}
	f.addSmallFile("Conflict.md", []byte("mine"))
	f.addSmallFile("Plan.md", []byte("plan"))
	f.commit.Answer = commitAll
	changes := []transfer.Change{{Path: "Conflict.md", Size: 4}, {Path: "Gone.md", Size: 4}, {Path: "Plan.md", Size: 4}}

	if _, _, err := f.use.files.sendBatch(t.Context(), f.p, transfer.Vault{}, nil, changes); err != nil {
		t.Fatal(err)
	}

	if got := listCommitPaths(f.commit.Inputs); !slices.Equal(got, []string{"Plan.md"}) {
		t.Errorf("committed = %v, want [Plan.md]", got)
	}
	if file := f.commit.Inputs[0].Files[0]; file.FileID != nil || file.ParentRev != nil || file.ParentVersion != 0 {
		t.Errorf("Plan.md is committed as %+v, want a new file with no parent", file)
	}
}

func TestSendBatch_MarksTheHashSentBeforeTheCommit(t *testing.T) {
	f := newFixture(t)
	f.addSmallFile("New.md", []byte("new"))
	f.addSmallFile("Plan.md", []byte("plan v2"))
	f.addSmallFile("List.md", []byte("list v2"))
	f.addSmallFile("Diary.md", []byte("diary v3"))
	records := []transfer.FileRecord{
		{FileID: []byte{1}, Path: "Plan.md", HeadRev: []byte{10}, Version: 1},
		{FileID: []byte{2, 2}, Path: "List.md", HeadRev: []byte{20}, Version: 1},
		{FileID: []byte{3, 3}, Path: "Diary.md", HeadRev: []byte{30}, Version: 2, SentHash: "diary v2"},
	}
	changes := []transfer.Change{
		{Path: "New.md", Hash: "new", Size: 3},
		{Path: "Plan.md", Hash: "plan v2", Size: 7},
		{Path: "List.md", Hash: "list v2", Size: 7},
		{Path: "Diary.md", Hash: "diary v3", Size: 8},
	}
	var marked []transfer.FileRecord
	f.commit.Answer = func(int, ports.CommitInput) ([]ports.CommitOutcome, error) {
		marked = slices.Clone(f.state.Records)
		return nil, errors.New("the server is unavailable")
	}

	if _, _, err := f.use.files.sendBatch(t.Context(), f.p, transfer.Vault{}, records, changes); err == nil {
		t.Fatal("sendBatch err = nil, want the commit error")
	}

	want := []string{"plan v2", "list v2", "diary v2"}
	if len(marked) != 3 {
		t.Fatalf("records written before the commit = %+v, want 3", marked)
	}
	for i, record := range marked {
		if record.SentHash != want[i] {
			t.Errorf("sent hash of %s = %q, want %q", record.Path, record.SentHash, want[i])
		}
	}
	if records[0].SentHash != "" || records[1].SentHash != "" {
		t.Errorf("the records of the caller = %+v, want them unchanged", records)
	}
}

func TestSendBatch_DoesNotCommitWhenTheSentHashFailsToSave(t *testing.T) {
	f := newFixture(t)
	f.addSmallFile("Plan.md", []byte("plan v2"))
	full := errors.New("the disk is full")
	f.state.WriteRecsErr = full
	records := []transfer.FileRecord{{FileID: []byte{1}, Path: "Plan.md", HeadRev: []byte{10}, Version: 1}}

	got, isRetry, err := f.use.files.sendBatch(t.Context(), f.p, transfer.Vault{}, records, []transfer.Change{{Path: "Plan.md", Hash: "plan v2", Size: 7}})

	if !errors.Is(err, full) || isRetry {
		t.Fatalf("sendBatch = (retry %v, %v), want (false, %v)", isRetry, err, full)
	}
	if len(got) != 1 || got[0].SentHash != "plan v2" {
		t.Errorf("records = %+v, want Plan.md with the sent hash to write again", got)
	}
	if len(f.commit.Inputs) != 0 {
		t.Errorf("commits = %d, want none", len(f.commit.Inputs))
	}
}

func TestSendBatch_KeepsTheRecordOnAMismatchOfTheSecondCommit(t *testing.T) {
	f := newFixture(t)
	f.addSmallFile("Pruned.md", []byte("p"))
	other := transfer.FileRecord{FileID: []byte("other"), Path: "Other.md", Version: 2}
	pruned := transfer.FileRecord{FileID: []byte{7}, Path: "Pruned.md", HeadRev: []byte{10}, Version: 3}
	f.commit.Answer = func(int, ports.CommitInput) ([]ports.CommitOutcome, error) {
		return []ports.CommitOutcome{{Path: "Pruned.md", Status: transfer.ParentMismatch}}, nil
	}

	records, isRetry, err := f.use.files.sendBatch(t.Context(), f.p, transfer.Vault{}, []transfer.FileRecord{other, pruned}, []transfer.Change{{Path: "Pruned.md", Size: 1}})

	if err != nil || !isRetry {
		t.Fatalf("sendBatch = (retry %v, %v), want (true, nil)", isRetry, err)
	}
	if len(records) != 2 || !bytes.Equal(records[1].FileID, []byte{7}) {
		t.Errorf("records = %+v, want Other.md and Pruned.md kept", records)
	}
}

func TestSendBatch_ReplacesThePrunedRecordAndKeepsTheOthers(t *testing.T) {
	f := newFixture(t)
	f.addSmallFile("Pruned.md", []byte("p"))
	other := transfer.FileRecord{FileID: []byte("other"), Path: "Other.md", Version: 2}
	pruned := transfer.FileRecord{FileID: []byte{7}, Path: "Pruned.md", HeadRev: []byte{10}, Version: 3}
	f.commit.Answer = func(call int, _ ports.CommitInput) ([]ports.CommitOutcome, error) {
		if call == 1 {
			return []ports.CommitOutcome{{Path: "Pruned.md", Status: transfer.ParentMismatch}}, nil
		}
		return []ports.CommitOutcome{{Path: "Pruned.md", Status: transfer.Committed, Record: transfer.FileRecord{FileID: []byte{8}, Path: "Pruned.md", Version: 1}}}, nil
	}

	records, _, err := f.use.files.sendBatch(t.Context(), f.p, transfer.Vault{}, []transfer.FileRecord{other, pruned}, []transfer.Change{{Path: "Pruned.md", Size: 1}})

	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 || records[0].Path != "Other.md" || !bytes.Equal(records[1].FileID, []byte{8}) {
		t.Errorf("records = %+v, want Other.md and Pruned.md under its new id", records)
	}
}

func TestSendBatch_ReturnsTheFirstAnswersWhenTheSecondCommitFails(t *testing.T) {
	f := newFixture(t)
	f.addSmallFile("Plan.md", []byte("plan"))
	f.addSmallFile("Pruned.md", []byte("p"))
	failed := errors.New("the second commit failed")
	f.commit.Answer = func(call int, _ ports.CommitInput) ([]ports.CommitOutcome, error) {
		if call == 1 {
			return []ports.CommitOutcome{
				{Path: "Plan.md", Status: transfer.Committed, Record: transfer.FileRecord{FileID: []byte("plan"), Path: "Plan.md"}},
				{Path: "Pruned.md", Status: transfer.ParentMismatch},
			}, nil
		}
		return nil, failed
	}
	records := []transfer.FileRecord{{FileID: []byte{7}, Path: "Pruned.md", HeadRev: []byte{10}, Version: 3}}

	got, isRetry, err := f.use.files.sendBatch(t.Context(), f.p, transfer.Vault{}, records, []transfer.Change{{Path: "Plan.md", Size: 4}, {Path: "Pruned.md", Size: 1}})

	if !errors.Is(err, failed) || isRetry {
		t.Fatalf("sendBatch = (retry %v, %v), want (false, %v)", isRetry, err, failed)
	}
	if len(got) != 2 || got[1].Path != "Plan.md" {
		t.Errorf("records = %+v, want Pruned.md and the committed Plan.md", got)
	}
}

func TestGetEditsOverRemovals_LooksPastAnAcceptedFile(t *testing.T) {
	files := []transfer.File{{Path: "Plan.md"}, {FileID: []byte{1}, ParentRev: []byte{2}, Path: "Pruned.md"}}
	outcomes := []ports.CommitOutcome{{Status: transfer.Committed}, {Status: transfer.ParentMismatch}}

	if again := getEditsOverRemovals(files, outcomes); len(again) != 1 || again[0].index != 1 {
		t.Errorf("repeats = %+v, want Pruned.md", again)
	}
}

func TestGetEditsOverRemovals_CommitsAnEditOverTheRemovalOfItsFile(t *testing.T) {
	removal := &note.StoredRevision{ID: []byte{8}, Revision: &note.Revision{IsDeleted: true, FileVersion: 5}}
	files := []transfer.File{
		{FileID: []byte{1}, ParentRev: []byte{9}, ParentVersion: 2, Path: "Edited.md"},
		{FileID: []byte{2}, ParentRev: []byte{9}, ParentVersion: 2, Path: "Taken.md"},
	}
	outcomes := []ports.CommitOutcome{{Status: transfer.ParentMismatch, Head: removal}, {Status: transfer.PathTaken, Head: removal}}

	again := getEditsOverRemovals(files, outcomes)

	if len(again) != 1 || again[0].index != 0 || again[0].replaced != nil {
		t.Fatalf("repeats = %+v, want Edited.md under its own id", again)
	}
	if file := again[0].file; !bytes.Equal(file.FileID, []byte{1}) || !bytes.Equal(file.ParentRev, []byte{8}) || file.ParentVersion != 5 {
		t.Errorf("file = %+v, want the removal as its parent", file)
	}
}

func TestGetEditsOverRemovals_RepeatsNoFileWithoutARemovedHead(t *testing.T) {
	files := []transfer.File{
		{FileID: []byte{1}, Path: "New.md"},
		{FileID: []byte{2}, ParentRev: []byte{9}, ParentVersion: 1, Path: "Edited.md"},
		{FileID: []byte{3}, ParentRev: []byte{9}, ParentVersion: 1, Path: "Unopened.md"},
	}
	outcomes := []ports.CommitOutcome{
		{Status: transfer.ParentMismatch, Head: nil},
		{Status: transfer.ParentMismatch, Head: &note.StoredRevision{ID: []byte{8}, Revision: &note.Revision{IsDeleted: false}}},
		{Status: transfer.ParentMismatch, Head: &note.StoredRevision{ID: []byte{7}}},
	}

	if again := getEditsOverRemovals(files, outcomes); len(again) != 0 {
		t.Errorf("repeats = %+v, want none: no parent, a live head, a head without a revision", again)
	}
}

func TestReadBody_ReadsTheFileFromItsStart(t *testing.T) {
	f := newFixture(t)
	vaults := rangedHost{
		Host:      &syncvaulttest.Host{Files: f.files, Transfers: f.transfers},
		transfers: rangedTransfers{HostTransfers: f.transfers, contents: map[string][]byte{"Plan.md": []byte("plan for the week")}},
	}
	file := transfer.File{Path: "Plan.md"}

	isFound, err := readBody(t.Context(), vaults, vaultID, &file, 17)

	if err != nil || !isFound || string(file.Content) != "plan for the week" {
		t.Errorf("readBody = (%v, %v, %q), want the whole note", isFound, err, file.Content)
	}
}

func TestReadBody_ReadsAFileOfTheSmallLimitWhole(t *testing.T) {
	f := newFixture(t)
	content := bytes.Repeat([]byte{'a'}, note.SmallFileLimit)
	f.addSmallFile("Book.md", content)
	file := transfer.File{Path: "Book.md"}

	isFound, err := readBody(t.Context(), f.use.files.host, vaultID, &file, note.SmallFileLimit)

	if err != nil || !isFound || len(file.Content) != note.SmallFileLimit || file.Stat != nil {
		t.Errorf("readBody = (%v, %v, %d bytes, stat %v), want the content and no stat", isFound, err, len(file.Content), file.Stat)
	}
}

func TestMarkSent_WritesTheRecordsItMarks(t *testing.T) {
	f := newFixture(t)
	records := []transfer.FileRecord{{FileID: []byte{1}, Path: "Plan.md"}}
	read := []transfer.File{{FileID: []byte{1}, Path: "Plan.md"}}

	got, err := f.use.files.markSent(t.Context(), vaultID, records, []transfer.Change{{Path: "Plan.md", Hash: "plan v2"}}, read)

	if err != nil || len(got) != 1 || got[0].SentHash != "plan v2" {
		t.Fatalf("markSent = (%+v, %v), want Plan.md marked", got, err)
	}
	if len(f.state.Written) != 1 || f.state.Written[0][0].SentHash != "plan v2" {
		t.Errorf("written = %+v, want Plan.md marked", f.state.Written)
	}
}

func TestMarkSent_ReturnsTheWriteError(t *testing.T) {
	f := newFixture(t)
	full := errors.New("the disk is full")
	f.state.WriteRecsErr = full
	records := []transfer.FileRecord{{FileID: []byte{1}, Path: "Plan.md"}}

	_, err := f.use.files.markSent(t.Context(), vaultID, records, []transfer.Change{{Path: "Plan.md", Hash: "plan v2"}}, []transfer.File{{FileID: []byte{1}, Path: "Plan.md"}})

	if !errors.Is(err, full) {
		t.Errorf("markSent err = %v, want %v", err, full)
	}
}

func TestMarkSent_MarksEachFileWithItsOwnChange(t *testing.T) {
	f := newFixture(t)
	records := []transfer.FileRecord{{FileID: []byte{1}, Path: "Plan.md"}, {FileID: []byte{2}, Path: "List.md"}}
	changes := []transfer.Change{{Path: "Plan.md", Hash: "plan v2"}, {Path: "List.md", Hash: "list v2"}}
	read := []transfer.File{{FileID: []byte{2}, Path: "List.md"}}

	got, err := f.use.files.markSent(t.Context(), vaultID, records, changes, read)

	if err != nil {
		t.Fatal(err)
	}
	if got[0].SentHash != "" || got[1].SentHash != "list v2" {
		t.Errorf("records = %+v, want only List.md marked, with list v2", got)
	}
	if got := getPaths(changes); !slices.Equal(got, []string{"Plan.md", "List.md"}) {
		t.Errorf("changes = %v, want them unchanged", got)
	}
}

func TestSend_CommitsEachBatchAndWritesItsRecords(t *testing.T) {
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
}

func TestSendBatch_SendsAPrunedFileAsNewAndAnEditOverTheRemoval(t *testing.T) {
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
	f.p.recordClashes([]ports.CommitOutcome{{Path: "clash.md", Status: transfer.CaseClash}})
	if len(f.p.clashes) != 1 {
		t.Errorf("clashes duplicated: %v", f.p.clashes)
	}
}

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
