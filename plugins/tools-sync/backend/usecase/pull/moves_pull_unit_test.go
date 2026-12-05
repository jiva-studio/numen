package pull

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

type pullRevisionReader struct {
	pages     []note.RevisionPage
	errs      map[int]error
	sinceArgs []uint64
	callCount int
}

func (f *pullRevisionReader) GetPage(_ context.Context, _ []byte, since uint64, _ uint32) (note.RevisionPage, error) {
	idx := f.callCount
	f.callCount++
	f.sinceArgs = append(f.sinceArgs, since)
	if err, isSet := f.errs[idx]; isSet {
		return note.RevisionPage{}, err
	}
	if idx < len(f.pages) {
		return f.pages[idx], nil
	}
	return note.RevisionPage{}, nil
}

type pullGuard struct {
	verdict transfer.Verdict
	err     error
	calls   []transfer.GuardInput
}

func (f *pullGuard) Execute(_ context.Context, in transfer.GuardInput) (transfer.Verdict, error) {
	f.calls = append(f.calls, in)
	if f.err != nil {
		return 0, f.err
	}
	if f.verdict == 0 {
		return transfer.Go, nil
	}
	return f.verdict, nil
}

type pullUnitState struct {
	link              vaultlink.Link
	records           []transfer.FileRecord
	readLinkErr       error
	readRecordsErr    error
	writeRecordsErr   error
	updateLinkErr     error
	updateLinkCalls   int
	writeRecordsCalls int
	updateLinkFn      func(link *vaultlink.Link, change func(*vaultlink.Link) error) error
	unrestored        []restore.UnrestoredFile
}

func (f *pullUnitState) ReadLink(_ context.Context, _ domain.VaultID) (vaultlink.Link, error) {
	if f.readLinkErr != nil {
		return vaultlink.Link{}, f.readLinkErr
	}
	return f.link, nil
}

func (f *pullUnitState) WriteLink(_ context.Context, _ domain.VaultID, link vaultlink.Link) error {
	f.link = link
	return nil
}

func (f *pullUnitState) UpdateLink(_ context.Context, _ domain.VaultID, change func(*vaultlink.Link) error) error {
	f.updateLinkCalls++
	if f.updateLinkErr != nil {
		return f.updateLinkErr
	}
	if f.updateLinkFn != nil {
		return f.updateLinkFn(&f.link, change)
	}
	return change(&f.link)
}

func (f *pullUnitState) ReadRecords(_ context.Context, _ domain.VaultID) ([]transfer.FileRecord, error) {
	if f.readRecordsErr != nil {
		return nil, f.readRecordsErr
	}
	return slices.Clone(f.records), nil
}

func (f *pullUnitState) WriteRecords(_ context.Context, _ domain.VaultID, records []transfer.FileRecord) error {
	f.writeRecordsCalls++
	if f.writeRecordsErr != nil {
		return f.writeRecordsErr
	}
	f.records = slices.Clone(records)
	return nil
}

type checkPageCall struct {
	pages   int
	since   uint64
	next    uint64
	hasMore bool
}

type pullUnitFormat struct {
	*fakeRevFormat
	checkPageErr   error
	checkPageCalls []checkPageCall
}

func (f *pullUnitFormat) CheckPage(pages int, since, next uint64, hasMore bool) error {
	f.checkPageCalls = append(f.checkPageCalls, checkPageCall{pages: pages, since: since, next: next, hasMore: hasMore})
	return f.checkPageErr
}

type pullUnitDownloader struct {
	*fakeDownloader
	sweepErr   error
	sweepCalls int
}

func (f *pullUnitDownloader) Sweep(_ context.Context, _ domain.VaultID) error {
	f.sweepCalls++
	return f.sweepErr
}

type pullUnitCrypto struct {
	*fakeCrypto
	openErr error
}

func (f *pullUnitCrypto) OpenData(_ context.Context, _, sealed []byte) ([]byte, error) {
	if f.openErr != nil {
		return nil, f.openErr
	}
	return slices.Clone(sealed), nil
}

type moveCall struct {
	from     string
	to       string
	baseline *domain.FileStat
}

type removeCall struct {
	path     string
	baseline *domain.FileStat
}

type pullUnitTransfers struct {
	*fakeTransfers
	moveCalls   []moveCall
	removeCalls []removeCall
	moveFn      func(from, to string, baseline *domain.FileStat) (host.MoveFileResult, error)
	removeFn    func(filePath string, baseline *domain.FileStat) (host.RemoveFileResult, error)
}

func (f *pullUnitTransfers) MoveFile(ctx context.Context, from, to string, baseline *domain.FileStat) (host.MoveFileResult, error) {
	var copyStat *domain.FileStat
	if baseline != nil {
		s := *baseline
		copyStat = &s
	}
	f.moveCalls = append(f.moveCalls, moveCall{from: from, to: to, baseline: copyStat})
	if f.moveFn != nil {
		return f.moveFn(from, to, baseline)
	}
	return f.fakeTransfers.MoveFile(ctx, from, to, baseline)
}

func (f *pullUnitTransfers) RemoveFile(ctx context.Context, filePath string, baseline *domain.FileStat) (host.RemoveFileResult, error) {
	var copyStat *domain.FileStat
	if baseline != nil {
		s := *baseline
		copyStat = &s
	}
	f.removeCalls = append(f.removeCalls, removeCall{path: filePath, baseline: copyStat})
	if f.removeFn != nil {
		return f.removeFn(filePath, baseline)
	}
	return f.fakeTransfers.RemoveFile(ctx, filePath, baseline)
}

type pullUnitHost struct {
	files     ports.Files
	transfers ports.Transfers
	absent    ports.Absent
}

func (f *pullUnitHost) GetVaults(_ context.Context) ([]domain.Vault, error) { return nil, nil }
func (f *pullUnitHost) GetFiles(_ domain.VaultID) ports.Files               { return f.files }
func (f *pullUnitHost) GetAbsent(_ domain.VaultID) ports.Absent             { return f.absent }
func (f *pullUnitHost) GetTransfers(_ domain.VaultID) ports.Transfers       { return f.transfers }
func (f *pullUnitHost) Store(_ domain.VaultID) ports.Store                  { return nil }

type pullFixture struct {
	apply     *applyFixture
	revisions *pullRevisionReader
	format    *pullUnitFormat
	crypto    *pullUnitCrypto
	transfers *pullUnitTransfers
	state     *pullUnitState
	downloads *pullUnitDownloader
	guard     *pullGuard
	useCase   *PullChanges
	input     ports.PullInput
}

func newPullFixture(t *testing.T) *pullFixture {
	t.Helper()
	af := newApplyFixture(t)
	revReader := &pullRevisionReader{errs: map[int]error{}}
	fmtFake := &pullUnitFormat{fakeRevFormat: af.format}
	cryptoFake := &pullUnitCrypto{fakeCrypto: af.crypto}
	transfersFake := &pullUnitTransfers{fakeTransfers: af.transfers}
	stateFake := &pullUnitState{
		link: vaultlink.Link{
			RemoteVaultID: hex.EncodeToString(af.remote),
			SealedKey:     slices.Clone(af.vaultKey[:]),
		},
	}
	dlFake := &pullUnitDownloader{fakeDownloader: af.downloads}
	guardFake := &pullGuard{verdict: transfer.Go}
	hostFake := &pullUnitHost{files: af.files, transfers: transfersFake, absent: af.absent}

	af.r.deps.Revisions = revReader
	af.r.deps.Format = fmtFake
	af.r.deps.Crypto = cryptoFake
	af.r.deps.Host = hostFake
	af.r.deps.State = stateFake
	af.r.deps.Downloads = dlFake
	af.r.deps.Guard = guardFake
	af.r.moves = transfersFake

	deps := Deps{
		Revisions:  revReader,
		Format:     fmtFake,
		Opener:     af.opener,
		Blobs:      af.blobs,
		Crypto:     cryptoFake,
		Host:       hostFake,
		State:      stateFake,
		Downloads:  dlFake,
		Uploads:    fakeUploads{},
		Guard:      guardFake,
		Conflicts:  af.conflicts,
		Clock:      af.clock,
		Health:     af.health,
		Unrestored: stateFake,
	}
	return &pullFixture{
		apply:     af,
		revisions: revReader,
		format:    fmtFake,
		crypto:    cryptoFake,
		transfers: transfersFake,
		state:     stateFake,
		downloads: dlFake,
		guard:     guardFake,
		useCase:   NewPullChanges(deps),
		input:     ports.PullInput{VaultID: "v1", IsAuthor: func(_ []byte) bool { return true }},
	}
}

func makeRecordForRevision(stored *note.StoredRevision, meta note.Meta, recordPath string, version uint64) transfer.FileRecord {
	return transfer.FileRecord{
		FileID:     stored.Revision.FileID,
		Path:       recordPath,
		BaseHash:   meta.Hash,
		HeadRev:    []byte("old-head"),
		Size:       meta.Size,
		ModifiedAt: meta.MTime,
		Kind:       meta.Kind,
		BlobID:     stored.Revision.BlobID,
		BlobHash:   stored.Revision.BlobHash,
		BlobSize:   stored.Revision.BlobSize,
		SealedKey:  []byte("cached-key"),
		Version:    version,
	}
}

func TestApplyMoveBranches(t *testing.T) {
	t.Run("adopts immediately when target already has remote hash", func(t *testing.T) {
		pf := newPullFixture(t)
		content := []byte("hello world")
		stored, meta := pf.apply.makeVaultRevision(t, 4, makeFileID(1), 2, "new.md", content)
		record := makeRecordForRevision(stored, meta, "old.md", 1)
		pf.apply.r.records = []transfer.FileRecord{record}

		isHandled, err := pf.apply.r.applyMove(t.Context(), stored, meta, record, meta.Hash, domain.FileStat{Path: "new.md", Hash: meta.Hash})
		if err != nil || !isHandled {
			t.Fatalf("applyMove() = (%v, %v), want (true, nil)", isHandled, err)
		}
		if len(pf.transfers.moveCalls) != 0 {
			t.Errorf("MoveFile calls = %d, want 0", len(pf.transfers.moveCalls))
		}
		if len(pf.apply.r.result.Applied) != 0 {
			t.Errorf("Applied = %v, want empty", pf.apply.r.result.Applied)
		}
		got, isKnown := pf.apply.r.getRecord(record.FileID)
		if !isKnown || got.Path != "new.md" || got.Version != 2 {
			t.Errorf("record = %+v (known=%v), want Path=new.md Version=2", got, isKnown)
		}
	})

	t.Run("returns false when source file is missing locally", func(t *testing.T) {
		pf := newPullFixture(t)
		stored, meta := pf.apply.makeVaultRevision(t, 4, makeFileID(1), 2, "new.md", []byte("body"))
		record := makeRecordForRevision(stored, meta, "old.md", 1)

		isHandled, err := pf.apply.r.applyMove(t.Context(), stored, meta, record, "", domain.FileStat{})
		if err != nil || isHandled {
			t.Fatalf("applyMove() = (%v, %v), want (false, nil)", isHandled, err)
		}
		if len(pf.transfers.moveCalls) != 0 {
			t.Errorf("MoveFile calls = %d, want 0", len(pf.transfers.moveCalls))
		}
	})

	t.Run("returns false and error when reading source stat fails", func(t *testing.T) {
		pf := newPullFixture(t)
		stored, meta := pf.apply.makeVaultRevision(t, 4, makeFileID(1), 2, "new.md", []byte("body"))
		record := makeRecordForRevision(stored, meta, "old.md", 1)
		statErr := errors.New("disk read error")
		pf.apply.files.statErr["old.md"] = statErr

		isHandled, err := pf.apply.r.applyMove(t.Context(), stored, meta, record, "", domain.FileStat{})
		if isHandled || !errors.Is(err, statErr) {
			t.Fatalf("applyMove() = (%v, %v), want (false, %v)", isHandled, err, statErr)
		}
	})

	t.Run("moves local file with stat baseline and adopts record", func(t *testing.T) {
		pf := newPullFixture(t)
		content := []byte("body")
		stored, meta := pf.apply.makeVaultRevision(t, 7, makeFileID(1), 2, "New.md", content)
		record := makeRecordForRevision(stored, meta, "old.md", 1)
		pf.apply.r.records = []transfer.FileRecord{record}
		oldStat := domain.FileStat{Path: "old.md", Size: int64(len(content)), Hash: meta.Hash}
		pf.apply.files.stats["old.md"] = oldStat

		isHandled, err := pf.apply.r.applyMove(t.Context(), stored, meta, record, "", domain.FileStat{})
		if err != nil || !isHandled {
			t.Fatalf("applyMove() = (%v, %v), want (true, nil)", isHandled, err)
		}
		if len(pf.transfers.moveCalls) != 1 {
			t.Fatalf("MoveFile calls = %d, want 1", len(pf.transfers.moveCalls))
		}
		call := pf.transfers.moveCalls[0]
		if call.from != "old.md" || call.to != "New.md" || call.baseline == nil || *call.baseline != oldStat {
			t.Errorf("MoveFile call = %+v, want from=old.md to=New.md baseline=%+v", call, oldStat)
		}
		if !slices.Equal(pf.apply.r.result.Applied, []string{"New.md"}) {
			t.Errorf("Applied = %v, want [New.md]", pf.apply.r.result.Applied)
		}
		got, isKnown := pf.apply.r.getRecord(record.FileID)
		if !isKnown || got.Path != "New.md" || got.Version != 2 {
			t.Errorf("record = %+v (known=%v), want Path=New.md Version=2", got, isKnown)
		}
	})

	t.Run("moves absent listed file with nil baseline", func(t *testing.T) {
		pf := newPullFixture(t)
		content := []byte("lazy content")
		stored, meta := pf.apply.makeVaultRevision(t, 7, makeFileID(1), 2, "dest.md", content)
		record := makeRecordForRevision(stored, meta, "src.md", 1)
		pf.apply.r.records = []transfer.FileRecord{record}
		pf.apply.files.statErr["src.md"] = host.ErrFileAbsent
		pf.apply.absent.files = []host.AbsentFile{{Path: "src.md", Hash: meta.Hash, Size: meta.Size}}

		isHandled, err := pf.apply.r.applyMove(t.Context(), stored, meta, record, "", domain.FileStat{})
		if err != nil || !isHandled {
			t.Fatalf("applyMove() = (%v, %v), want (true, nil)", isHandled, err)
		}
		if len(pf.transfers.moveCalls) != 1 || pf.transfers.moveCalls[0].baseline != nil {
			t.Errorf("MoveFile calls = %+v, want 1 call with nil baseline", pf.transfers.moveCalls)
		}
	})

	t.Run("records conflict and holds seq on stale or already-exists move error", func(t *testing.T) {
		for _, moveErr := range []error{host.ErrStale, host.ErrAlreadyExists} {
			pf := newPullFixture(t)
			content := []byte("body")
			stored, meta := pf.apply.makeVaultRevision(t, 12, makeFileID(1), 2, "new.md", content)
			record := makeRecordForRevision(stored, meta, "old.md", 1)
			pf.apply.files.stats["old.md"] = domain.FileStat{Path: "old.md", Size: int64(len(content)), Hash: meta.Hash}
			pf.apply.transfers.moveErr = moveErr

			isHandled, err := pf.apply.r.applyMove(t.Context(), stored, meta, record, "", domain.FileStat{})
			if err != nil || !isHandled {
				t.Fatalf("applyMove(%v) = (%v, %v), want (true, nil)", moveErr, isHandled, err)
			}
			if !slices.Equal(pf.apply.r.result.Conflicts, []string{"new.md"}) {
				t.Errorf("Conflicts = %v, want [new.md]", pf.apply.r.result.Conflicts)
			}
			if !pf.apply.r.isHeld || pf.apply.r.holdSeq != 11 {
				t.Errorf("hold = (%v, %d), want (true, 11)", pf.apply.r.isHeld, pf.apply.r.holdSeq)
			}
		}
	})

	t.Run("returns error on unexpected MoveFile failure", func(t *testing.T) {
		pf := newPullFixture(t)
		content := []byte("body")
		stored, meta := pf.apply.makeVaultRevision(t, 12, makeFileID(1), 2, "new.md", content)
		record := makeRecordForRevision(stored, meta, "old.md", 1)
		pf.apply.files.stats["old.md"] = domain.FileStat{Path: "old.md", Size: int64(len(content)), Hash: meta.Hash}
		ioErr := errors.New("rename failed")
		pf.apply.transfers.moveErr = ioErr

		isHandled, err := pf.apply.r.applyMove(t.Context(), stored, meta, record, "", domain.FileStat{})
		if !isHandled || !errors.Is(err, ioErr) {
			t.Fatalf("applyMove() = (%v, %v), want (true, %v)", isHandled, err, ioErr)
		}
	})

	t.Run("delegates to resolveTaken when target path is occupied by different content", func(t *testing.T) {
		pf := newPullFixture(t)
		content := []byte("remote body")
		stored, meta := pf.apply.makeVaultRevision(t, 9, makeFileID(1), 2, "taken.md", content)
		record := makeRecordForRevision(stored, meta, "old.md", 1)
		pf.apply.r.records = []transfer.FileRecord{record}
		oldStat := domain.FileStat{Path: "old.md", Size: int64(len(content)), Hash: meta.Hash}
		pf.apply.files.stats["old.md"] = oldStat
		newStat := domain.FileStat{Path: "taken.md", Size: 5, Hash: note.Hash([]byte("other"))}
		pf.apply.conflicts.outcome = ports.ConflictOutcome{Applied: []string{"taken.md"}, Copy: "taken (conflict).md"}

		isHandled, err := pf.apply.r.applyMove(t.Context(), stored, meta, record, newStat.Hash, newStat)
		if err != nil || !isHandled {
			t.Fatalf("applyMove() = (%v, %v), want (true, nil)", isHandled, err)
		}
		if len(pf.apply.conflicts.calls) != 1 {
			t.Fatalf("ConflictResolver calls = %d, want 1", len(pf.apply.conflicts.calls))
		}
		if len(pf.transfers.removeCalls) != 1 || pf.transfers.removeCalls[0].path != "old.md" {
			t.Errorf("RemoveFile calls = %+v, want removal of old.md", pf.transfers.removeCalls)
		}
		if pf.transfers.removeCalls[0].baseline == nil || *pf.transfers.removeCalls[0].baseline != oldStat {
			t.Errorf("RemoveFile baseline = %+v, want %+v", pf.transfers.removeCalls[0].baseline, oldStat)
		}
	})
}

func TestResolveTakenBranches(t *testing.T) {
	t.Run("returns error when resolve fails", func(t *testing.T) {
		pf := newPullFixture(t)
		content := []byte("remote body")
		stored, meta := pf.apply.makeVaultRevision(t, 5, makeFileID(1), 2, "taken.md", content)
		record := makeRecordForRevision(stored, meta, "old.md", 1)
		pf.apply.r.records = []transfer.FileRecord{record}
		writeErr := errors.New("store write failed")
		pf.state.writeRecordsErr = writeErr

		err := pf.apply.r.resolveTaken(
			t.Context(), stored, meta, note.Hash([]byte("local")), domain.FileStat{Path: "taken.md"},
			moveSource{record: record, stat: domain.FileStat{Path: "old.md", Hash: record.BaseHash}},
		)
		if !errors.Is(err, writeErr) {
			t.Fatalf("resolveTaken() err = %v, want %v", err, writeErr)
		}
		if len(pf.transfers.removeCalls) != 0 {
			t.Errorf("RemoveFile calls = %d, want 0", len(pf.transfers.removeCalls))
		}
	})

	t.Run("skips removal when source file was edited locally", func(t *testing.T) {
		pf := newPullFixture(t)
		content := []byte("remote body")
		stored, meta := pf.apply.makeVaultRevision(t, 5, makeFileID(1), 2, "taken.md", content)
		record := makeRecordForRevision(stored, meta, "old.md", 1)
		pf.apply.r.records = []transfer.FileRecord{record}

		err := pf.apply.r.resolveTaken(
			t.Context(), stored, meta, note.Hash([]byte("local")), domain.FileStat{Path: "taken.md"},
			moveSource{record: record, stat: domain.FileStat{Path: "old.md", Hash: note.Hash([]byte("edited"))}},
		)
		if err != nil {
			t.Fatalf("resolveTaken() err = %v, want nil", err)
		}
		if len(pf.transfers.removeCalls) != 0 {
			t.Errorf("RemoveFile calls = %d, want 0 when source hash changed", len(pf.transfers.removeCalls))
		}
	})

	t.Run("skips removal when conflict resolution held the record at old path", func(t *testing.T) {
		pf := newPullFixture(t)
		content := []byte("remote body")
		stored, meta := pf.apply.makeVaultRevision(t, 5, makeFileID(1), 2, "taken.md", content)
		record := makeRecordForRevision(stored, meta, "old.md", 1)
		pf.apply.r.records = []transfer.FileRecord{record}
		pf.apply.conflicts.err = errors.New("conflict unresolved")

		err := pf.apply.r.resolveTaken(
			t.Context(), stored, meta, note.Hash([]byte("local")), domain.FileStat{Path: "taken.md"},
			moveSource{record: record, stat: domain.FileStat{Path: "old.md", Hash: record.BaseHash}},
		)
		if err != nil {
			t.Fatalf("resolveTaken() err = %v, want nil", err)
		}
		if len(pf.transfers.removeCalls) != 0 {
			t.Errorf("RemoveFile calls = %d, want 0 when record did not move", len(pf.transfers.removeCalls))
		}
	})

	t.Run("ignores ErrNotExist and ErrStale from RemoveFile and returns other errors", func(t *testing.T) {
		for _, remErr := range []error{host.ErrNotExist, host.ErrStale} {
			pf := newPullFixture(t)
			content := []byte("remote body")
			stored, meta := pf.apply.makeVaultRevision(t, 5, makeFileID(1), 2, "taken.md", content)
			record := makeRecordForRevision(stored, meta, "old.md", 1)
			pf.apply.r.records = []transfer.FileRecord{record}
			pf.apply.transfers.removeErr = remErr

			err := pf.apply.r.resolveTaken(
				t.Context(), stored, meta, note.Hash([]byte("local")), domain.FileStat{Path: "taken.md"},
				moveSource{record: record, stat: domain.FileStat{Path: "old.md", Hash: record.BaseHash}},
			)
			if err != nil {
				t.Fatalf("resolveTaken(%v) err = %v, want nil", remErr, err)
			}
		}

		pf := newPullFixture(t)
		content := []byte("remote body")
		stored, meta := pf.apply.makeVaultRevision(t, 5, makeFileID(1), 2, "taken.md", content)
		record := makeRecordForRevision(stored, meta, "old.md", 1)
		pf.apply.r.records = []transfer.FileRecord{record}
		ioErr := errors.New("remove io failure")
		pf.apply.transfers.removeErr = ioErr

		err := pf.apply.r.resolveTaken(
			t.Context(), stored, meta, note.Hash([]byte("local")), domain.FileStat{Path: "taken.md"},
			moveSource{record: record, stat: domain.FileStat{Path: "old.md", Hash: record.BaseHash}},
		)
		if !errors.Is(err, ioErr) {
			t.Fatalf("resolveTaken(ioErr) err = %v, want %v", err, ioErr)
		}
	})
}

func TestGetFolderMove(t *testing.T) {
	cases := []struct {
		from string
		to   string
		want folderMove
	}{
		{from: "old/a.md", to: "new/a.md", want: folderMove{from: "old", to: "new"}},
		{from: "a/b/sub/c.md", to: "x/y/sub/c.md", want: folderMove{from: "a/b", to: "x/y"}},
		{from: "a/b/c.md", to: "a/d/c.md", want: folderMove{from: "a/b", to: "a/d"}},
		{from: "dir/a.md", to: "a.md", want: folderMove{from: "dir/a.md", to: "a.md"}},
		{from: "old/a.md", to: "new/b.md", want: folderMove{from: "old/a.md", to: "new/b.md"}},
	}
	for _, tc := range cases {
		got := getFolderMove(tc.from, tc.to)
		if got != tc.want {
			t.Errorf("getFolderMove(%q, %q) = %+v, want %+v", tc.from, tc.to, got, tc.want)
		}
	}
}

func TestApplyFolderMovesBranches(t *testing.T) {
	t.Run("moves folder when all tracked files in folder move together and exist locally", func(t *testing.T) {
		pf := newPullFixture(t)
		rev1, meta1 := pf.apply.makeVaultRevision(t, 1, makeFileID(1), 2, "dst/a.md", []byte("one"))
		rev2, meta2 := pf.apply.makeVaultRevision(t, 2, makeFileID(2), 2, "dst/sub/b.md", []byte("two"))
		rec1 := makeRecordForRevision(rev1, meta1, "src/a.md", 1)
		rec2 := makeRecordForRevision(rev2, meta2, "src/sub/b.md", 1)
		sibling := transfer.FileRecord{FileID: makeFileID(3), Path: "src2/keep.md", BaseHash: "h3", Version: 1}
		pf.apply.r.records = []transfer.FileRecord{rec1, rec2, sibling}
		pf.apply.files.stats["src/a.md"] = domain.FileStat{Path: "src/a.md", Hash: meta1.Hash}
		pf.apply.files.stats["src/sub/b.md"] = domain.FileStat{Path: "src/sub/b.md", Hash: meta2.Hash}

		if err := pf.apply.r.applyFolderMoves(t.Context(), []*note.StoredRevision{rev1, rev2}); err != nil {
			t.Fatalf("applyFolderMoves() err = %v, want nil", err)
		}
		if len(pf.transfers.moveCalls) != 1 {
			t.Fatalf("MoveFile calls = %d, want 1", len(pf.transfers.moveCalls))
		}
		call := pf.transfers.moveCalls[0]
		if call.from != "src" || call.to != "dst" || call.baseline != nil {
			t.Errorf("MoveFile call = %+v, want from=src to=dst baseline=nil", call)
		}
		if !slices.Equal(pf.apply.r.result.Applied, []string{"dst/a.md", "dst/sub/b.md"}) {
			t.Errorf("Applied = %v, want [dst/a.md dst/sub/b.md]", pf.apply.r.result.Applied)
		}
		got1, _ := pf.apply.r.getRecord(rec1.FileID)
		got2, _ := pf.apply.r.getRecord(rec2.FileID)
		got3, _ := pf.apply.r.getRecord(sibling.FileID)
		if got1.Path != "dst/a.md" || got2.Path != "dst/sub/b.md" || got3.Path != "src2/keep.md" {
			t.Errorf("records paths = [%s, %s, %s], want [dst/a.md, dst/sub/b.md, src2/keep.md]", got1.Path, got2.Path, got3.Path)
		}
	})

	t.Run("skips folder move when fewer than two files or folder has unmoved tracked file", func(t *testing.T) {
		pf := newPullFixture(t)
		rev1, meta1 := pf.apply.makeVaultRevision(t, 1, makeFileID(1), 2, "dst/a.md", []byte("one"))
		rev2, meta2 := pf.apply.makeVaultRevision(t, 2, makeFileID(2), 2, "dst/b.md", []byte("two"))
		rec1 := makeRecordForRevision(rev1, meta1, "src/a.md", 1)
		rec2 := makeRecordForRevision(rev2, meta2, "src/b.md", 1)
		extra := transfer.FileRecord{FileID: makeFileID(3), Path: "src/stay.md", BaseHash: "h3", Version: 1}
		pf.apply.files.stats["src/a.md"] = domain.FileStat{Path: "src/a.md", Hash: meta1.Hash}
		pf.apply.files.stats["src/b.md"] = domain.FileStat{Path: "src/b.md", Hash: meta2.Hash}

		pf.apply.r.records = []transfer.FileRecord{rec1}
		if err := pf.apply.r.applyFolderMoves(t.Context(), []*note.StoredRevision{rev1}); err != nil {
			t.Fatalf("single-file applyFolderMoves() err = %v", err)
		}
		if len(pf.transfers.moveCalls) != 0 {
			t.Errorf("single-file MoveFile calls = %d, want 0", len(pf.transfers.moveCalls))
		}

		pf.apply.r.records = []transfer.FileRecord{rec1, rec2, extra}
		if err := pf.apply.r.applyFolderMoves(t.Context(), []*note.StoredRevision{rev1, rev2}); err != nil {
			t.Fatalf("partial-folder applyFolderMoves() err = %v", err)
		}
		if len(pf.transfers.moveCalls) != 0 {
			t.Errorf("partial-folder MoveFile calls = %d, want 0", len(pf.transfers.moveCalls))
		}
	})

	t.Run("skips invalid, unknown, deleted, unchanged, content-changed, and regressed revisions", func(t *testing.T) {
		pf := newPullFixture(t)
		revValid, metaValid := pf.apply.makeVaultRevision(t, 1, makeFileID(1), 2, "dst/a.md", []byte("one"))
		revUnknown, _ := pf.apply.makeVaultRevision(t, 2, makeFileID(9), 2, "dst/u.md", []byte("u"))
		revDeleted := pf.apply.makeDeleteRevision(3, makeFileID(2), 2)
		revSamePath, metaSamePath := pf.apply.makeVaultRevision(t, 4, makeFileID(3), 2, "src/same.md", []byte("same"))
		revDiffBlob, metaDiffBlob := pf.apply.makeVaultRevision(t, 5, makeFileID(4), 2, "dst/diff.md", []byte("diff"))
		revRegressed, metaRegressed := pf.apply.makeVaultRevision(t, 6, makeFileID(5), 1, "dst/reg.md", []byte("reg"))

		recValid := makeRecordForRevision(revValid, metaValid, "src/a.md", 1)
		recDeleted := transfer.FileRecord{FileID: makeFileID(2), Path: "src/del.md", Version: 1}
		recSame := makeRecordForRevision(revSamePath, metaSamePath, "src/same.md", 1)
		recDiff := makeRecordForRevision(revDiffBlob, metaDiffBlob, "src/diff.md", 1)
		recDiff.BlobID = []byte("other-blob-id-16")
		recReg := makeRecordForRevision(revRegressed, metaRegressed, "src/reg.md", 2)

		pf.apply.r.records = []transfer.FileRecord{recValid, recDeleted, recSame, recDiff, recReg}
		page := []*note.StoredRevision{nil, revValid, revUnknown, revDeleted, revSamePath, revDiffBlob, revRegressed}
		if err := pf.apply.r.applyFolderMoves(t.Context(), page); err != nil {
			t.Fatalf("applyFolderMoves() err = %v, want nil", err)
		}
		if len(pf.transfers.moveCalls) != 0 {
			t.Errorf("MoveFile calls = %d, want 0", len(pf.transfers.moveCalls))
		}
	})

	t.Run("handles missing local file, stat error, benign move errors, and fatal move errors", func(t *testing.T) {
		makeTwo := func(t *testing.T) (*pullFixture, []*note.StoredRevision) {
			t.Helper()
			pf := newPullFixture(t)
			rev1, meta1 := pf.apply.makeVaultRevision(t, 1, makeFileID(1), 2, "dst/a.md", []byte("one"))
			rev2, meta2 := pf.apply.makeVaultRevision(t, 2, makeFileID(2), 2, "dst/b.md", []byte("two"))
			rec1 := makeRecordForRevision(rev1, meta1, "src/a.md", 1)
			rec2 := makeRecordForRevision(rev2, meta2, "src/b.md", 1)
			pf.apply.r.records = []transfer.FileRecord{rec1, rec2}
			pf.apply.files.stats["src/a.md"] = domain.FileStat{Path: "src/a.md", Hash: meta1.Hash}
			pf.apply.files.stats["src/b.md"] = domain.FileStat{Path: "src/b.md", Hash: meta2.Hash}
			return pf, []*note.StoredRevision{rev1, rev2}
		}

		// Missing local file skips folder move without error.
		pf, page := makeTwo(t)
		delete(pf.apply.files.stats, "src/b.md")
		if err := pf.apply.r.applyFolderMoves(t.Context(), page); err != nil {
			t.Fatalf("missing local file err = %v, want nil", err)
		}
		if len(pf.transfers.moveCalls) != 0 {
			t.Errorf("MoveFile calls when local file missing = %d, want 0", len(pf.transfers.moveCalls))
		}

		// Stat error propagates.
		pf, page = makeTwo(t)
		statErr := errors.New("stat failed")
		pf.apply.files.statErr["src/b.md"] = statErr
		if err := pf.apply.r.applyFolderMoves(t.Context(), page); !errors.Is(err, statErr) {
			t.Fatalf("stat error = %v, want %v", err, statErr)
		}

		// ErrAlreadyExists and ErrNotExist on folder move are ignored.
		for _, benign := range []error{host.ErrAlreadyExists, host.ErrNotExist} {
			pf, page = makeTwo(t)
			pf.apply.transfers.moveErr = benign
			if err := pf.apply.r.applyFolderMoves(t.Context(), page); err != nil {
				t.Fatalf("benign move error (%v) returned %v, want nil", benign, err)
			}
			if len(pf.apply.r.result.Applied) != 0 {
				t.Errorf("Applied after benign error = %v, want empty", pf.apply.r.result.Applied)
			}
		}

		// Unexpected folder move error propagates.
		pf, page = makeTwo(t)
		fatalErr := errors.New("folder rename io error")
		pf.apply.transfers.moveErr = fatalErr
		if err := pf.apply.r.applyFolderMoves(t.Context(), page); !errors.Is(err, fatalErr) {
			t.Fatalf("fatal move error = %v, want %v", err, fatalErr)
		}
	})
}

func TestFolderMoveCountsAFileOnceInAPullPage(t *testing.T) {
	pf := newPullFixture(t)
	content := []byte("p")
	first, metaFirst := pf.apply.makeVaultRevision(t, 1, makeFileID(1), 2, "y/p.md", content)
	away, _ := pf.apply.makeVaultRevision(t, 2, makeFileID(1), 3, "z/p.md", content)
	back, _ := pf.apply.makeVaultRevision(t, 3, makeFileID(1), 4, "y/p.md", content)
	for _, stored := range []*note.StoredRevision{away, back} {
		stored.Revision.BlobID = first.Revision.BlobID
		id := pf.apply.format.GetRevisionID(stored.Revision)
		stored.ID = id[:]
	}
	movedFile := makeRecordForRevision(first, metaFirst, "x/p.md", 1)
	keptFile := transfer.FileRecord{FileID: makeFileID(2), Path: "x/q.md", BaseHash: "hq", BlobID: []byte("q-blob-id-16byte"), Version: 1}
	pf.apply.r.records = []transfer.FileRecord{movedFile, keptFile}
	pf.apply.files.stats["x/p.md"] = domain.FileStat{Path: "x/p.md", Hash: metaFirst.Hash}
	pf.apply.files.stats["x/q.md"] = domain.FileStat{Path: "x/q.md", Hash: "hq"}

	if err := pf.apply.r.applyFolderMoves(t.Context(), []*note.StoredRevision{first, away, back}); err != nil {
		t.Fatalf("applyFolderMoves() err = %v, want nil", err)
	}

	for _, call := range pf.transfers.moveCalls {
		if call.from == "x" {
			t.Errorf("MoveFile(%q, %q): the folder x moved with q.md although only p.md moved", call.from, call.to)
		}
	}
	if got, _ := pf.apply.r.getRecord(keptFile.FileID); got.Path != "x/q.md" {
		t.Errorf("record of q.md = %q, want x/q.md where the server keeps it", got.Path)
	}
}

func TestPullChangesExecuteSetupErrors(t *testing.T) {
	t.Run("returns ReadLink error", func(t *testing.T) {
		pf := newPullFixture(t)
		wantErr := errors.New("read link failed")
		pf.state.readLinkErr = wantErr

		_, err := pf.useCase.Execute(t.Context(), pf.input)
		if !errors.Is(err, wantErr) {
			t.Fatalf("Execute() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("returns ReadRecords error", func(t *testing.T) {
		pf := newPullFixture(t)
		wantErr := errors.New("read records failed")
		pf.state.readRecordsErr = wantErr

		_, err := pf.useCase.Execute(t.Context(), pf.input)
		if !errors.Is(err, wantErr) {
			t.Fatalf("Execute() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("returns error on invalid remote vault hex", func(t *testing.T) {
		pf := newPullFixture(t)
		pf.state.link.RemoteVaultID = "not-valid-hex"

		_, err := pf.useCase.Execute(t.Context(), pf.input)
		if err == nil || !strings.Contains(err.Error(), "read the remote id of the link") {
			t.Fatalf("Execute() err = %v, want hex decode wrapper", err)
		}
	})

	t.Run("returns error when opening vault keys fails", func(t *testing.T) {
		pf := newPullFixture(t)
		wantErr := errors.New("open key failed")
		pf.crypto.openErr = wantErr

		_, err := pf.useCase.Execute(t.Context(), pf.input)
		if !errors.Is(err, wantErr) {
			t.Fatalf("Execute() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("returns Sweep error without fetching pages", func(t *testing.T) {
		pf := newPullFixture(t)
		wantErr := errors.New("sweep failed")
		pf.downloads.sweepErr = wantErr

		_, err := pf.useCase.Execute(t.Context(), pf.input)
		if !errors.Is(err, wantErr) {
			t.Fatalf("Execute() err = %v, want %v", err, wantErr)
		}
		if pf.revisions.callCount != 0 {
			t.Errorf("GetPage calls = %d, want 0", pf.revisions.callCount)
		}
	})

	t.Run("uses provided Retries instance when non-nil", func(t *testing.T) {
		retries := NewRetries()
		u := NewPullChanges(Deps{Retries: retries})
		if u.retries != retries {
			t.Errorf("NewPullChanges did not retain provided Retries")
		}
	})
}

func TestPullChangesExecutePaginationAndVerdicts(t *testing.T) {
	t.Run("paginates across multiple pages, raises HighSeq, advances ServerSeq, and clears health", func(t *testing.T) {
		pf := newPullFixture(t)
		pf.state.link.ServerSeq = 5
		pf.state.link.HighSeq = 5
		rev1, _ := pf.apply.makeVaultRevision(t, 6, makeFileID(1), 1, "one.md", []byte("one"))
		rev2, _ := pf.apply.makeVaultRevision(t, 8, makeFileID(2), 1, "two.md", []byte("two"))
		pf.revisions.pages = []note.RevisionPage{
			{Changes: []*note.StoredRevision{rev1}, NextSeq: 6, HasMore: true, HeadSeq: 8},
			{Changes: []*note.StoredRevision{rev2}, NextSeq: 8, HasMore: false, HeadSeq: 8},
		}

		res, err := pf.useCase.Execute(t.Context(), pf.input)
		if err != nil {
			t.Fatalf("Execute() err = %v, want nil", err)
		}
		if res.Verdict != restore.Same {
			t.Errorf("Verdict = %v, want Same", res.Verdict)
		}
		if !slices.Equal(res.Applied, []string{"one.md", "two.md"}) {
			t.Errorf("Applied = %v, want [one.md two.md]", res.Applied)
		}
		if !slices.Equal(pf.revisions.sinceArgs, []uint64{5, 6}) {
			t.Errorf("GetPage since args = %v, want [5 6]", pf.revisions.sinceArgs)
		}
		if len(pf.format.checkPageCalls) != 1 || pf.format.checkPageCalls[0] != (checkPageCall{pages: 1, since: 5, next: 6, hasMore: true}) {
			t.Errorf("CheckPage calls = %+v, want [{pages:1 since:5 next:6 hasMore:true}]", pf.format.checkPageCalls)
		}
		if pf.state.link.ServerSeq != 8 || pf.state.link.HighSeq != 8 {
			t.Errorf("link seqs = (ServerSeq=%d, HighSeq=%d), want (8, 8)", pf.state.link.ServerSeq, pf.state.link.HighSeq)
		}
		if pf.downloads.sweepCalls != 1 {
			t.Errorf("Sweep calls = %d, want 1", pf.downloads.sweepCalls)
		}
		wantCleared := []string{
			healthkey.Create(KeyUnsaved, "v1"),
			KeyRollback,
			healthkey.Create(KeyVersionJump, "v1"),
		}
		if !slices.Equal(pf.apply.health.cleared, wantCleared) {
			t.Errorf("health cleared = %v, want %v", pf.apply.health.cleared, wantCleared)
		}
	})

	t.Run("stops on CheckPage error between pages", func(t *testing.T) {
		pf := newPullFixture(t)
		pf.revisions.pages = []note.RevisionPage{
			{NextSeq: 0, HasMore: true, HeadSeq: 10},
		}
		pf.format.checkPageErr = note.ErrPageStuck

		_, err := pf.useCase.Execute(t.Context(), pf.input)
		if !errors.Is(err, note.ErrPageStuck) {
			t.Fatalf("Execute() err = %v, want ErrPageStuck", err)
		}
	})

	t.Run("returns Changed verdict without applying or updating HighSeq", func(t *testing.T) {
		pf := newPullFixture(t)
		pf.state.link.RestoreEpochID = []byte("epoch-1")
		pf.state.link.HighSeq = 2
		pf.revisions.pages = []note.RevisionPage{
			{RestoreEpochID: []byte("epoch-2"), HeadSeq: 99, NextSeq: 99},
		}

		res, err := pf.useCase.Execute(t.Context(), pf.input)
		if err != nil {
			t.Fatalf("Execute() err = %v, want nil", err)
		}
		if res.Verdict != restore.Changed || !bytes.Equal(res.EpochID, []byte("epoch-2")) {
			t.Errorf("result = (%v, %q), want (Changed, epoch-2)", res.Verdict, res.EpochID)
		}
		if pf.state.updateLinkCalls != 0 {
			t.Errorf("UpdateLink calls = %d, want 0", pf.state.updateLinkCalls)
		}
		if len(pf.apply.health.cleared) != 0 {
			t.Errorf("health cleared = %v, want empty when verdict != Same", pf.apply.health.cleared)
		}
	})

	t.Run("returns WentBack verdict when HeadSeq is below HighSeq", func(t *testing.T) {
		pf := newPullFixture(t)
		pf.state.link.ServerSeq = 2
		pf.state.link.HighSeq = 10
		pf.revisions.pages = []note.RevisionPage{
			{HeadSeq: 9, NextSeq: 9},
		}

		res, err := pf.useCase.Execute(t.Context(), pf.input)
		if err != nil {
			t.Fatalf("Execute() err = %v, want nil", err)
		}
		if res.Verdict != restore.WentBack {
			t.Errorf("Verdict = %v, want WentBack", res.Verdict)
		}
		if pf.state.updateLinkCalls != 0 {
			t.Errorf("UpdateLink calls = %d, want 0", pf.state.updateLinkCalls)
		}
	})

	t.Run("reconciles when page has IsReset set and retires absent records", func(t *testing.T) {
		pf := newPullFixture(t)
		keptRev, _ := pf.apply.makeVaultRevision(t, 1, makeFileID(1), 1, "kept.md", []byte("kept"))
		goneRec := transfer.FileRecord{FileID: makeFileID(2), Path: "gone.md", BaseHash: "h2", Version: 3}
		pf.state.records = []transfer.FileRecord{goneRec}
		pf.revisions.pages = []note.RevisionPage{
			{IsReset: true, HeadSeq: 5},
			{Changes: []*note.StoredRevision{keptRev}, NextSeq: 5, HasMore: false, HeadSeq: 5},
		}

		res, err := pf.useCase.Execute(t.Context(), pf.input)
		if err != nil {
			t.Fatalf("Execute() err = %v, want nil", err)
		}
		if !slices.Equal(res.Applied, []string{"kept.md"}) {
			t.Errorf("Applied = %v, want [kept.md]", res.Applied)
		}
		if !slices.Equal(pf.revisions.sinceArgs, []uint64{0, 0}) {
			t.Errorf("GetPage since args = %v, want [0 0]", pf.revisions.sinceArgs)
		}
		if pf.state.link.GetFloor(makeFileID(2)) != 3 {
			t.Errorf("retired floor for gone file = %d, want 3", pf.state.link.GetFloor(makeFileID(2)))
		}
		if pf.state.link.ServerSeq != 5 {
			t.Errorf("ServerSeq = %d, want 5", pf.state.link.ServerSeq)
		}
	})

	t.Run("returns GetPage error", func(t *testing.T) {
		pf := newPullFixture(t)
		wantErr := errors.New("network timeout")
		pf.revisions.errs[0] = wantErr

		_, err := pf.useCase.Execute(t.Context(), pf.input)
		if !errors.Is(err, wantErr) {
			t.Fatalf("Execute() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("returns raiseHighSeq UpdateLink error and preserves higher fresh HighSeq", func(t *testing.T) {
		pf := newPullFixture(t)
		wantErr := errors.New("update link failed")
		pf.state.updateLinkErr = wantErr
		pf.revisions.pages = []note.RevisionPage{{HeadSeq: 7}}

		_, err := pf.useCase.Execute(t.Context(), pf.input)
		if !errors.Is(err, wantErr) {
			t.Fatalf("Execute() err = %v, want %v", err, wantErr)
		}

		pf2 := newPullFixture(t)
		pf2.apply.r.link.HighSeq = 3
		pf2.state.link.HighSeq = 12
		if err := pf2.apply.r.raiseHighSeq(t.Context(), 8); err != nil {
			t.Fatalf("raiseHighSeq() err = %v", err)
		}
		if pf2.state.link.HighSeq != 12 {
			t.Errorf("fresh HighSeq = %d, want 12 (max preserved)", pf2.state.link.HighSeq)
		}
	})

	t.Run("joins rollback and jump health errors on successful pull", func(t *testing.T) {
		pf := newPullFixture(t)
		regRev, _ := pf.apply.makeVaultRevision(t, 1, makeFileID(1), 1, "reg.md", []byte("reg"))
		jumpRev, _ := pf.apply.makeVaultRevision(t, 2, makeFileID(2), maxVersionStep+5, "jump.md", []byte("jump"))
		pf.state.records = []transfer.FileRecord{
			{FileID: makeFileID(1), Path: "reg.md", BaseHash: "h1", Version: 2},
		}
		pf.revisions.pages = []note.RevisionPage{
			{Changes: []*note.StoredRevision{regRev, jumpRev}, NextSeq: 2, HasMore: false, HeadSeq: 2},
		}
		reportErr := errors.New("health report failed")
		pf.apply.health.reportErr = reportErr

		_, err := pf.useCase.Execute(t.Context(), pf.input)
		if !errors.Is(err, reportErr) {
			t.Fatalf("Execute() err = %v, want %v", err, reportErr)
		}
	})
}

func TestPullRunSaveHoldAndFinish(t *testing.T) {
	t.Run("hold tracks lowest seq minus one", func(t *testing.T) {
		r := &run{}
		r.hold(10)
		if !r.isHeld || r.holdSeq != 9 {
			t.Fatalf("after hold(10): (%v, %d), want (true, 9)", r.isHeld, r.holdSeq)
		}
		r.hold(15)
		if r.holdSeq != 9 {
			t.Errorf("after hold(15): %d, want 9", r.holdSeq)
		}
		r.hold(4)
		if r.holdSeq != 3 {
			t.Errorf("after hold(4): %d, want 3", r.holdSeq)
		}
	})

	t.Run("save skips UpdateLink while listing and returns WriteRecords error", func(t *testing.T) {
		pf := newPullFixture(t)
		pf.apply.r.isListing = true
		pf.apply.r.next = 20
		if err := pf.apply.r.save(t.Context()); err != nil {
			t.Fatalf("save(isListing) err = %v", err)
		}
		if pf.state.writeRecordsCalls != 1 || pf.state.updateLinkCalls != 0 {
			t.Errorf("calls = (WriteRecords=%d, UpdateLink=%d), want (1, 0)", pf.state.writeRecordsCalls, pf.state.updateLinkCalls)
		}

		writeErr := errors.New("write records failed")
		pf.state.writeRecordsErr = writeErr
		if err := pf.apply.r.save(t.Context()); !errors.Is(err, writeErr) {
			t.Fatalf("save(writeErr) err = %v, want %v", err, writeErr)
		}
	})

	t.Run("save clamps ServerSeq by holdSeq and removalSeq, merges retired, and prunes old floors", func(t *testing.T) {
		pf := newPullFixture(t)
		now := time.Date(2026, time.May, 1, 12, 0, 0, 0, time.UTC)
		pf.apply.clock.now = now
		expired := vaultlink.CreateRetiredFile(makeFileID(10), 2, now.Add(-vaultlink.FloorRetention-time.Hour))
		fresh := vaultlink.CreateRetiredFile(makeFileID(11), 4, now.Add(-time.Hour))
		pf.state.link.Retired = []vaultlink.RetiredFile{expired}
		pf.apply.r.link.Retired = []vaultlink.RetiredFile{fresh}
		pf.apply.r.next = 30
		pf.apply.r.hold(20)
		pf.apply.r.removals = []removal{{record: transfer.FileRecord{FileID: makeFileID(1)}}}
		pf.apply.r.removalSeq = 12

		if err := pf.apply.r.save(t.Context()); err != nil {
			t.Fatalf("save() err = %v", err)
		}
		if pf.state.link.ServerSeq != 11 {
			t.Errorf("ServerSeq = %d, want 11 (min of 30, 19, 11)", pf.state.link.ServerSeq)
		}
		if pf.state.link.GetFloor(makeFileID(10)) != 0 {
			t.Errorf("expired floor was not pruned")
		}
		if pf.state.link.GetFloor(makeFileID(11)) != 4 {
			t.Errorf("fresh floor = %d, want 4", pf.state.link.GetFloor(makeFileID(11)))
		}
	})

	t.Run("finish returns guard error, reportUnsaved error, or joined blob failures", func(t *testing.T) {
		pf := newPullFixture(t)
		guardErr := errors.New("guard failed")
		pf.guard.err = guardErr
		if err := pf.apply.r.finish(t.Context()); !errors.Is(err, guardErr) {
			t.Fatalf("finish(guardErr) = %v, want %v", err, guardErr)
		}

		pf2 := newPullFixture(t)
		pf2.apply.r.unsaved = []string{"blocked.md"}
		reportErr := errors.New("health report failed")
		pf2.apply.health.reportErr = reportErr
		if err := pf2.apply.r.finish(t.Context()); !errors.Is(err, reportErr) {
			t.Fatalf("finish(reportErr) = %v, want %v", err, reportErr)
		}

		pf3 := newPullFixture(t)
		pf3.apply.r.failures = []error{errBlobMissing, ErrCorruptBlob}
		err := pf3.apply.r.finish(t.Context())
		if !errors.Is(err, errBlobMissing) || !errors.Is(err, ErrCorruptBlob) {
			t.Fatalf("finish(failures) = %v, want both errBlobMissing and ErrCorruptBlob", err)
		}
	})

	t.Run("isBlobFailure classifies missing and corrupt blob errors", func(t *testing.T) {
		if !isBlobFailure(errBlobMissing) {
			t.Errorf("isBlobFailure(errBlobMissing) = false, want true")
		}
		if !isBlobFailure(ErrCorruptBlob) {
			t.Errorf("isBlobFailure(ErrCorruptBlob) = false, want true")
		}
		if isBlobFailure(errors.New("other")) || isBlobFailure(nil) {
			t.Errorf("isBlobFailure(other/nil) = true, want false")
		}
	})
}

func (f *pullUnitState) ReadUnrestoredFiles(_ context.Context, _ domain.VaultID) ([]restore.UnrestoredFile, error) {
	return slices.Clone(f.unrestored), nil
}

func (f *pullUnitState) WriteUnrestoredFiles(_ context.Context, _ domain.VaultID, files []restore.UnrestoredFile) error {
	f.unrestored = slices.Clone(files)
	return nil
}
