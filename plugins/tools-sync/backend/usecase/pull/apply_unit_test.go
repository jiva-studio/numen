package pull

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

type fakeRevFormat struct {
	checkErr error
	verifyOK bool
}

func (f *fakeRevFormat) CheckRevision(_ *note.Revision) error { return f.checkErr }

func (f *fakeRevFormat) GetRevisionID(rev *note.Revision) [32]byte {
	var buf []byte
	buf = append(buf, rev.VaultID...)
	buf = append(buf, rev.FileID...)
	buf = binary.BigEndian.AppendUint64(buf, rev.FileVersion)
	buf = append(buf, rev.BlobID...)
	if rev.IsDeleted {
		buf = append(buf, 1)
	}
	return sha256.Sum256(buf)
}

func (f *fakeRevFormat) GetRevisionMessage(rev *note.Revision) []byte { return rev.FileID }

func (f *fakeRevFormat) CheckPage(_ int, _, _ uint64, _ bool) error { return nil }

func (f *fakeRevFormat) VerifySignature(_, _, _ []byte) bool { return f.verifyOK }

type fakeBlobOpener struct {
	err error
}

func (f *fakeBlobOpener) Open(_ [32]byte, _ [16]byte, blob []byte) ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	return blob, nil
}

type fakeBlobReader struct {
	blobs map[string][]byte
	err   error
}

func (f *fakeBlobReader) GetBlob(ctx context.Context, _, blobID []byte) ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	body, isFound := f.blobs[string(blobID)]
	if !isFound {
		return nil, transfer.ErrBlobMissing
	}
	return body, nil
}

func (f *fakeBlobReader) OpenBlob(ctx context.Context, _, _ []byte, _ int64) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(nil)), nil
}

type fakeCrypto struct {
	sealCalls int
	sealErr   error
}

func (f *fakeCrypto) SealData(ctx context.Context, _, plain []byte) ([]byte, error) {
	f.sealCalls++
	if f.sealErr != nil {
		return nil, f.sealErr
	}
	return append([]byte("sealed:"), plain...), nil
}

func (f *fakeCrypto) OpenData(ctx context.Context, _, sealed []byte) ([]byte, error) {
	return slices.Clone(sealed), nil
}

type fakeFiles struct {
	stats     map[string]domain.FileStat
	statErr   map[string]error
	created   map[string][]byte
	written   map[string][]byte
	createErr error
	writeErr  error
	statFn    func(filePath string) (domain.FileStat, error)
}

func newFakeFiles() *fakeFiles {
	return &fakeFiles{
		stats:   map[string]domain.FileStat{},
		statErr: map[string]error{},
		created: map[string][]byte{},
		written: map[string][]byte{},
	}
}

func (f *fakeFiles) StatFile(ctx context.Context, filePath string) (domain.FileStat, error) {
	if f.statFn != nil {
		return f.statFn(filePath)
	}
	if err, isSet := f.statErr[filePath]; isSet {
		return domain.FileStat{}, err
	}
	stat, isFound := f.stats[filePath]
	if !isFound {
		return domain.FileStat{}, host.ErrNotExist
	}
	return stat, nil
}

func (f *fakeFiles) Read(ctx context.Context, _ string) ([]byte, domain.FileStat, error) {
	return nil, domain.FileStat{}, host.ErrNotExist
}

func (f *fakeFiles) Write(ctx context.Context, filePath string, content []byte, _ domain.FileStat) (domain.FileStat, error) {
	if f.writeErr != nil {
		return domain.FileStat{}, f.writeErr
	}
	f.written[filePath] = slices.Clone(content)
	stat := domain.FileStat{Path: filePath, Size: int64(len(content)), Hash: note.Hash(content)}
	f.stats[filePath] = stat
	return stat, nil
}

func (f *fakeFiles) Create(ctx context.Context, filePath string, content []byte) error {
	if f.createErr != nil {
		return f.createErr
	}
	f.created[filePath] = slices.Clone(content)
	f.stats[filePath] = domain.FileStat{Path: filePath, Size: int64(len(content)), Hash: note.Hash(content)}
	return nil
}

func (f *fakeFiles) ListFileChanges(ctx context.Context, _ host.FileChangeQuery) (host.FileChangePage, error) {
	return host.FileChangePage{}, nil
}

type fakeTransfers struct {
	moved     [][2]string
	removed   []string
	placed    []string
	moveErr   error
	removeErr error
	placeErr  error
}

func (f *fakeTransfers) ReadBytes(ctx context.Context, _ string, _, _ int64) (host.ByteRange, error) {
	return host.ByteRange{}, host.ErrNotExist
}

func (f *fakeTransfers) MoveFile(ctx context.Context, from, to string, _ *domain.FileStat) (host.MoveFileResult, error) {
	f.moved = append(f.moved, [2]string{from, to})
	if f.moveErr != nil {
		return host.MoveFileResult{}, f.moveErr
	}
	return host.MoveFileResult{Count: 1}, nil
}

func (f *fakeTransfers) RemoveFile(ctx context.Context, filePath string, _ *domain.FileStat) (host.RemoveFileResult, error) {
	f.removed = append(f.removed, filePath)
	if f.removeErr != nil {
		return host.RemoveFileResult{}, f.removeErr
	}
	return host.RemoveFileResult{Count: 1}, nil
}

func (f *fakeTransfers) PlaceFile(ctx context.Context, _, filePath, _ string, _ *domain.FileStat) (domain.FileStat, error) {
	f.placed = append(f.placed, filePath)
	if f.placeErr != nil {
		return domain.FileStat{}, f.placeErr
	}
	return domain.FileStat{Path: filePath}, nil
}

type fakeAbsent struct {
	files   []host.AbsentFile
	put     []host.AbsentFile
	listErr error
	putErr  error
	evErr   error
}

func (f *fakeAbsent) PutAbsentFiles(ctx context.Context, files []host.AbsentFile) error {
	if f.putErr != nil {
		return f.putErr
	}
	f.put = append(f.put, files...)
	f.files = append(f.files, files...)
	return nil
}

func (f *fakeAbsent) ListAbsentFiles(ctx context.Context) ([]host.AbsentFile, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return slices.Clone(f.files), nil
}

func (f *fakeAbsent) FillFile(ctx context.Context, _, _ string) error  { return nil }
func (f *fakeAbsent) EvictFile(ctx context.Context, _, _ string) error { return f.evErr }

type fakeHost struct {
	files     *fakeFiles
	transfers *fakeTransfers
	absent    *fakeAbsent
}

func (f *fakeHost) GetVaults(ctx context.Context) ([]domain.Vault, error) { return nil, nil }
func (f *fakeHost) GetFiles(_ domain.VaultID) ports.Files                 { return f.files }
func (f *fakeHost) GetAbsent(_ domain.VaultID) ports.Absent               { return f.absent }
func (f *fakeHost) GetTransfers(_ domain.VaultID) ports.Transfers         { return f.transfers }
func (f *fakeHost) Store(_ domain.VaultID) ports.Store                    { return nil }

type fakeState struct {
	records  []transfer.FileRecord
	writeErr error
}

func (f *fakeState) ReadLink(ctx context.Context, _ domain.VaultID) (vaultlink.Link, error) {
	return vaultlink.Link{}, nil
}

func (f *fakeState) WriteLink(ctx context.Context, _ domain.VaultID, _ vaultlink.Link) error {
	return nil
}

func (f *fakeState) UpdateLink(ctx context.Context, _ domain.VaultID, _ func(*vaultlink.Link) error) error {
	return nil
}

func (f *fakeState) ReadRecords(ctx context.Context, _ domain.VaultID) ([]transfer.FileRecord, error) {
	return slices.Clone(f.records), nil
}

func (f *fakeState) WriteRecords(ctx context.Context, _ domain.VaultID, records []transfer.FileRecord) error {
	if f.writeErr != nil {
		return f.writeErr
	}
	f.records = slices.Clone(records)
	return nil
}

type fakeUploads struct{}

func (fakeUploads) DropNewFiles(context.Context, domain.VaultID, []byte, []transfer.FileRecord) error {
	return nil
}

type fakeDownloader struct {
	execCalls  []transfer.DownloadInput
	forgot     [][]byte
	discarded  [][]byte
	execName   string
	execErr    error
	forgetErr  error
	discardErr error
}

func (f *fakeDownloader) Execute(ctx context.Context, in transfer.DownloadInput) (string, error) {
	f.execCalls = append(f.execCalls, in)
	if f.execErr != nil {
		return "", f.execErr
	}
	if f.execName == "" {
		return "staged.part", nil
	}
	return f.execName, nil
}

func (f *fakeDownloader) Forget(ctx context.Context, _ domain.VaultID, fileID []byte) error {
	f.forgot = append(f.forgot, slices.Clone(fileID))
	return f.forgetErr
}

func (f *fakeDownloader) Discard(ctx context.Context, _ domain.VaultID, fileID []byte) error {
	f.discarded = append(f.discarded, slices.Clone(fileID))
	return f.discardErr
}

func (f *fakeDownloader) Sweep(ctx context.Context, _ domain.VaultID) error { return nil }

type fakeConflicts struct {
	calls   []ports.ConflictInput
	outcome ports.ConflictOutcome
	err     error
}

func (f *fakeConflicts) Execute(ctx context.Context, in ports.ConflictInput) (ports.ConflictOutcome, error) {
	f.calls = append(f.calls, in)
	if f.err != nil {
		return ports.ConflictOutcome{}, f.err
	}
	return f.outcome, nil
}

type fakeClock struct {
	now time.Time
}

func (f *fakeClock) Now() time.Time                                  { return f.now }
func (f *fakeClock) Wait(ctx context.Context, _ time.Duration) error { return nil }

type fakeHealth struct {
	reported  map[string]health.Item
	cleared   []string
	reportErr error
	clearErr  error
}

func newFakeHealth() *fakeHealth {
	return &fakeHealth{reported: map[string]health.Item{}}
}

func (f *fakeHealth) Report(ctx context.Context, item health.Item) error {
	if f.reportErr != nil {
		return f.reportErr
	}
	f.reported[item.Key] = item
	return nil
}

func (f *fakeHealth) Clear(ctx context.Context, key string) error {
	if f.clearErr != nil {
		return f.clearErr
	}
	f.cleared = append(f.cleared, key)
	delete(f.reported, key)
	return nil
}

type applyFixture struct {
	r         *run
	remote    []byte
	vaultKey  [32]byte
	format    *fakeRevFormat
	opener    *fakeBlobOpener
	blobs     *fakeBlobReader
	crypto    *fakeCrypto
	files     *fakeFiles
	transfers *fakeTransfers
	absent    *fakeAbsent
	state     *fakeState
	downloads *fakeDownloader
	conflicts *fakeConflicts
	clock     *fakeClock
	health    *fakeHealth
}

func makeFileID(b byte) []byte { return bytes.Repeat([]byte{b}, 16) }

func makeKey(b byte) [32]byte { return [32]byte(bytes.Repeat([]byte{b}, 32)) }

func newApplyFixture(t *testing.T) *applyFixture {
	t.Helper()
	remote := bytes.Repeat([]byte{0xde}, 16)
	vKey := makeKey(0x33)
	now := time.Date(2026, time.February, 10, 12, 0, 0, 0, time.UTC)

	f := &applyFixture{
		remote:    remote,
		vaultKey:  vKey,
		format:    &fakeRevFormat{verifyOK: true},
		opener:    &fakeBlobOpener{},
		blobs:     &fakeBlobReader{blobs: map[string][]byte{}},
		crypto:    &fakeCrypto{},
		files:     newFakeFiles(),
		transfers: &fakeTransfers{},
		absent:    &fakeAbsent{},
		state:     &fakeState{},
		downloads: &fakeDownloader{},
		conflicts: &fakeConflicts{},
		clock:     &fakeClock{now: now},
		health:    newFakeHealth(),
	}

	h := &fakeHost{files: f.files, transfers: f.transfers, absent: f.absent}
	f.r = &run{
		deps: Deps{
			Format:    f.format,
			Opener:    f.opener,
			Blobs:     f.blobs,
			Crypto:    f.crypto,
			Host:      h,
			State:     f.state,
			Downloads: f.downloads,
			Uploads:   fakeUploads{},
			Conflicts: f.conflicts,
			Clock:     f.clock,
			Health:    f.health,
		},
		in:      ports.PullInput{VaultID: "v1", IsAuthor: func(_ []byte) bool { return true }},
		files:   f.files,
		moves:   f.transfers,
		remote:  remote,
		keys:    []vaultlink.VaultKey{{Epoch: 0, Key: vKey[:]}},
		link:    vaultlink.Link{RemoteVaultID: hex.EncodeToString(remote)},
		result:  restore.PullResult{Verdict: restore.Same},
		retries: NewRetries(),
	}
	return f
}

func (f *applyFixture) makeVaultRevision(t *testing.T, seq uint64, fileID []byte, version uint64, filePath string, content []byte) (*note.StoredRevision, note.Meta) {
	t.Helper()
	revKey := makeKey(0x55)
	meta := note.Meta{
		Path:  filePath,
		Size:  int64(len(content)),
		MTime: f.clock.now.UnixNano(),
		Hash:  note.Hash(content),
		Key:   revKey[:],
		Kind:  note.KindMarkdown,
	}
	nonceSrc := bytes.NewReader(bytes.Repeat([]byte{byte(seq + 1)}, 64))
	sealed, err := note.SealMeta(nonceSrc, f.vaultKey, f.remote, fileID, meta)
	if err != nil {
		t.Fatalf("SealMeta: %v", err)
	}
	blobID := bytes.Repeat([]byte{byte(seq + 10)}, 16)
	blobSum := sha256.Sum256(content)
	f.blobs.blobs[string(blobID)] = slices.Clone(content)
	rev := &note.Revision{
		VaultID:       f.remote,
		FileID:        fileID,
		BlobID:        blobID,
		BlobHash:      blobSum[:],
		BlobSize:      uint64(len(content)),
		EncryptedMeta: sealed,
		FileVersion:   version,
		AuthorKey:     bytes.Repeat([]byte{0x01}, 32),
		Signature:     bytes.Repeat([]byte{0x02}, 64),
	}
	id := f.format.GetRevisionID(rev)
	return &note.StoredRevision{Revision: rev, ID: id[:], Seq: seq}, meta
}

func (f *applyFixture) makeDeleteRevision(seq uint64, fileID []byte, version uint64) *note.StoredRevision {
	rev := &note.Revision{
		VaultID:     f.remote,
		FileID:      fileID,
		IsDeleted:   true,
		FileVersion: version,
		AuthorKey:   bytes.Repeat([]byte{0x01}, 32),
		Signature:   bytes.Repeat([]byte{0x02}, 64),
	}
	id := f.format.GetRevisionID(rev)
	return &note.StoredRevision{Revision: rev, ID: id[:], Seq: seq}
}

func TestApplyPageHandlesErrorsBlobFailureAndRoomLimits(t *testing.T) {
	t.Run("write refusal skips file and continues page", func(t *testing.T) {
		f := newApplyFixture(t)
		rev1, _ := f.makeVaultRevision(t, 5, makeFileID(1), 1, "bad.md", []byte("one"))
		rev2, _ := f.makeVaultRevision(t, 6, makeFileID(2), 1, "good.md", []byte("two"))
		f.files.createErr = errors.New("permission denied")

		if err := f.r.applyPage(t.Context(), []*note.StoredRevision{rev1, rev2}); err != nil {
			t.Fatalf("applyPage() err = %v, want nil", err)
		}
		if !slices.Equal(f.r.unsaved, []string{"bad.md", "good.md"}) {
			t.Errorf("unsaved = %v, want [bad.md good.md]", f.r.unsaved)
		}
		if !f.r.isHeld || f.r.holdSeq != 4 {
			t.Errorf("hold = (%v, %d), want (true, 4)", f.r.isHeld, f.r.holdSeq)
		}
	})

	t.Run("unsaved room limit returns ErrTooManyPages", func(t *testing.T) {
		f := newApplyFixture(t)
		f.r.unsaved = make([]string, maxHeldChanges)
		rev1, _ := f.makeVaultRevision(t, 5, makeFileID(1), 1, "bad.md", []byte("one"))
		f.files.createErr = errors.New("permission denied")

		if err := f.r.applyPage(t.Context(), []*note.StoredRevision{rev1}); !errors.Is(err, note.ErrTooManyPages) {
			t.Fatalf("applyPage() err = %v, want ErrTooManyPages", err)
		}
	})

	t.Run("blob missing and corrupt blob hold seq and collect failures", func(t *testing.T) {
		f := newApplyFixture(t)
		rev1, _ := f.makeVaultRevision(t, 8, makeFileID(1), 1, "missing.md", []byte("one"))
		delete(f.blobs.blobs, string(rev1.Revision.BlobID))
		rev2, _ := f.makeVaultRevision(t, 9, makeFileID(2), 1, "corrupt.md", []byte("two"))
		f.blobs.blobs[string(rev2.Revision.BlobID)] = []byte("tampered")

		if err := f.r.applyPage(t.Context(), []*note.StoredRevision{rev1, rev2}); err != nil {
			t.Fatalf("applyPage() err = %v, want nil", err)
		}
		if len(f.r.failures) != 2 || !errors.Is(f.r.failures[0], errBlobMissing) || !errors.Is(f.r.failures[1], ErrCorruptBlob) {
			t.Fatalf("failures = %v, want [errBlobMissing, ErrCorruptBlob]", f.r.failures)
		}
		if !f.r.isHeld || f.r.holdSeq != 7 {
			t.Errorf("hold = (%v, %d), want (true, 7)", f.r.isHeld, f.r.holdSeq)
		}
	})

	t.Run("failures room limit returns ErrTooManyPages", func(t *testing.T) {
		f := newApplyFixture(t)
		f.r.failures = make([]error, maxHeldChanges)
		rev1, _ := f.makeVaultRevision(t, 8, makeFileID(1), 1, "missing.md", []byte("one"))
		delete(f.blobs.blobs, string(rev1.Revision.BlobID))

		if err := f.r.applyPage(t.Context(), []*note.StoredRevision{rev1}); !errors.Is(err, note.ErrTooManyPages) {
			t.Fatalf("applyPage() err = %v, want ErrTooManyPages", err)
		}
	})

	t.Run("fatal error stops applyPage immediately", func(t *testing.T) {
		f := newApplyFixture(t)
		rev1, _ := f.makeVaultRevision(t, 8, makeFileID(1), 1, "err.md", []byte("one"))
		wantErr := errors.New("stat fatal")
		f.files.statErr["err.md"] = wantErr

		if err := f.r.applyPage(t.Context(), []*note.StoredRevision{rev1}); !errors.Is(err, wantErr) {
			t.Fatalf("applyPage() err = %v, want %v", err, wantErr)
		}
	})
}

func TestApplyHandlesKnownHeadJumpRollbackWaitingAndForget(t *testing.T) {
	t.Run("already applied head is skipped", func(t *testing.T) {
		f := newApplyFixture(t)
		fileID := makeFileID(1)
		rev, _ := f.makeVaultRevision(t, 2, fileID, 1, "a.md", []byte("hello"))
		f.r.records = []transfer.FileRecord{{FileID: fileID, HeadRev: rev.ID, Version: 1, Path: "a.md"}}

		if err := f.r.apply(t.Context(), rev); err != nil {
			t.Fatalf("apply() err = %v", err)
		}
		if len(f.files.created) != 0 {
			t.Errorf("created = %d, want 0", len(f.files.created))
		}
	})

	t.Run("version jump skips and holds seq for live and deleted files", func(t *testing.T) {
		f := newApplyFixture(t)
		liveID := makeFileID(1)
		revLive, _ := f.makeVaultRevision(t, 10, liveID, maxVersionStep+2, "jump.md", []byte("x"))
		if err := f.r.apply(t.Context(), revLive); err != nil {
			t.Fatalf("apply(jump live) err = %v", err)
		}
		delID := makeFileID(2)
		revDel := f.makeDeleteRevision(11, delID, maxVersionStep+2)
		if err := f.r.apply(t.Context(), revDel); err != nil {
			t.Fatalf("apply(jump del) err = %v", err)
		}
		if !slices.Equal(f.r.jumped, []string{"jump.md", hex.EncodeToString(delID)}) {
			t.Errorf("jumped = %v", f.r.jumped)
		}
		if !f.r.isHeld || f.r.holdSeq != 9 {
			t.Errorf("hold = (%v, %d), want (true, 9)", f.r.isHeld, f.r.holdSeq)
		}
	})

	t.Run("rollback records live and known deleted, ignores unknown deleted at floor", func(t *testing.T) {
		f := newApplyFixture(t)
		id1 := makeFileID(1)
		f.r.records = []transfer.FileRecord{{FileID: id1, HeadRev: []byte{9}, Version: 5, Path: "old.md"}}
		revLive, _ := f.makeVaultRevision(t, 2, id1, 5, "old.md", []byte("old"))
		if err := f.r.apply(t.Context(), revLive); err != nil {
			t.Fatalf("apply(live rollback) err = %v", err)
		}

		id2 := makeFileID(2)
		f.r.records = append(f.r.records, transfer.FileRecord{FileID: id2, HeadRev: []byte{8}, Version: 4, Path: "del.md"})
		revDelKnown := f.makeDeleteRevision(3, id2, 3)
		if err := f.r.apply(t.Context(), revDelKnown); err != nil {
			t.Fatalf("apply(known deleted rollback) err = %v", err)
		}

		id3 := makeFileID(3)
		f.r.link.AddRetired(vaultlink.CreateRetiredFile(id3, 5, f.clock.now))
		revDelUnknown := f.makeDeleteRevision(4, id3, 3)
		if err := f.r.apply(t.Context(), revDelUnknown); err != nil {
			t.Fatalf("apply(unknown deleted below floor) err = %v", err)
		}

		wantRolled := []string{"old.md", hex.EncodeToString(id2)}
		if !slices.Equal(f.r.rolledBack, wantRolled) {
			t.Errorf("rolledBack = %v, want %v", f.r.rolledBack, wantRolled)
		}
	})

	t.Run("waiting revision stays unsaved, then forgets retry on success", func(t *testing.T) {
		f := newApplyFixture(t)
		fileID := makeFileID(1)
		rev, _ := f.makeVaultRevision(t, 3, fileID, 1, "wait.md", []byte("ok"))
		f.r.retries.fail(f.r.getRetryKey(rev), string(rev.ID), f.clock.now)

		if err := f.r.apply(t.Context(), rev); err != nil {
			t.Fatalf("apply(waiting) err = %v", err)
		}
		if !slices.Equal(f.r.unsaved, []string{"wait.md"}) || len(f.files.created) != 0 {
			t.Errorf("waiting revision should stay unsaved, got unsaved=%v created=%d", f.r.unsaved, len(f.files.created))
		}

		f.clock.now = f.clock.now.Add(2 * time.Minute)
		if err := f.r.apply(t.Context(), rev); err != nil {
			t.Fatalf("apply(after backoff) err = %v", err)
		}
		if _, isCreated := f.files.created["wait.md"]; !isCreated {
			t.Errorf("wait.md was not created after backoff")
		}
		if f.r.isWaiting(rev) {
			t.Errorf("retry was not forgotten after success")
		}
	})
}

func TestApplyContentRoutesAdoptDownloadLazyMoveAndConflict(t *testing.T) {
	t.Run("adopt updates record without writing file", func(t *testing.T) {
		f := newApplyFixture(t)
		fileID := makeFileID(1)
		content := []byte("same")
		rev, meta := f.makeVaultRevision(t, 1, fileID, 1, "same.md", content)
		f.files.stats["same.md"] = domain.FileStat{Path: "same.md", Size: int64(len(content)), Hash: meta.Hash}

		if err := f.r.applyContent(t.Context(), rev, meta, transfer.FileRecord{}, false); err != nil {
			t.Fatalf("applyContent(adopt) err = %v", err)
		}
		if len(f.files.created) != 0 || len(f.files.written) != 0 {
			t.Errorf("adopt wrote files unexpectedly")
		}
		if rec, ok := f.r.getRecord(fileID); !ok || rec.BaseHash != meta.Hash {
			t.Errorf("record = (%+v, %v)", rec, ok)
		}
	})

	t.Run("lazy heavy lists absent file without downloading", func(t *testing.T) {
		f := newApplyFixture(t)
		f.r.deps.LazyHeavy = true
		fileID := makeFileID(1)
		rev, meta := f.makeVaultRevision(t, 1, fileID, 1, "doc.pdf", []byte("pdfdata"))
		meta.Kind = note.KindBinary

		if err := f.r.applyContent(t.Context(), rev, meta, transfer.FileRecord{}, false); err != nil {
			t.Fatalf("applyContent(lazy) err = %v", err)
		}
		if len(f.absent.put) != 1 || f.absent.put[0].Path != "doc.pdf" {
			t.Errorf("absent.put = %+v, want [doc.pdf]", f.absent.put)
		}
		if len(f.downloads.execCalls) != 0 {
			t.Errorf("downloader called for lazy file")
		}
	})

	t.Run("metadata-only move calls applyMove", func(t *testing.T) {
		f := newApplyFixture(t)
		fileID := makeFileID(1)
		content := []byte("moved")
		rev, meta := f.makeVaultRevision(t, 2, fileID, 2, "new.md", content)
		oldRec := transfer.FileRecord{
			FileID:   fileID,
			Path:     "old.md",
			BaseHash: meta.Hash,
			BlobID:   rev.Revision.BlobID,
			Version:  1,
		}
		f.r.records = []transfer.FileRecord{oldRec}
		f.files.stats["old.md"] = domain.FileStat{Path: "old.md", Size: int64(len(content)), Hash: meta.Hash}

		if err := f.r.applyContent(t.Context(), rev, meta, oldRec, true); err != nil {
			t.Fatalf("applyContent(move) err = %v", err)
		}
		if len(f.transfers.moved) != 1 || f.transfers.moved[0] != [2]string{"old.md", "new.md"} {
			t.Errorf("moved = %v, want [old.md -> new.md]", f.transfers.moved)
		}
	})

	t.Run("conflict routes to conflict resolver", func(t *testing.T) {
		f := newApplyFixture(t)
		fileID := makeFileID(1)
		rev, meta := f.makeVaultRevision(t, 2, fileID, 2, "c.md", []byte("remote"))
		f.files.stats["c.md"] = domain.FileStat{Path: "c.md", Size: 5, Hash: note.Hash([]byte("local"))}
		f.conflicts.outcome = ports.ConflictOutcome{Applied: []string{"c.md"}, Copy: "c (conflict).md"}

		rec := transfer.FileRecord{FileID: fileID, Path: "c.md", BaseHash: note.Hash([]byte("base")), Version: 1}
		f.r.records = []transfer.FileRecord{rec}
		if err := f.r.applyContent(t.Context(), rev, meta, rec, true); err != nil {
			t.Fatalf("applyContent(conflict) err = %v", err)
		}
		if len(f.conflicts.calls) != 1 || !slices.Equal(f.r.result.Resolved, []string{"c.md"}) {
			t.Errorf("conflicts.calls=%d resolved=%v", len(f.conflicts.calls), f.r.result.Resolved)
		}
	})
}

func TestSetContentRecordAndReplacePreviousPath(t *testing.T) {
	t.Run("removes unmodified old path when path and hash changed", func(t *testing.T) {
		f := newApplyFixture(t)
		fileID := makeFileID(1)
		prev := transfer.FileRecord{FileID: fileID, Path: "old.md", BaseHash: "h1", BlobID: []byte{1}}
		next := transfer.FileRecord{FileID: fileID, Path: "new.md", BaseHash: "h2", BlobID: []byte{2}}
		f.r.records = []transfer.FileRecord{prev}
		f.files.stats["old.md"] = domain.FileStat{Path: "old.md", Hash: "h1"}

		if err := f.r.setContentRecord(t.Context(), next, prev, true); err != nil {
			t.Fatalf("setContentRecord() err = %v", err)
		}
		if !slices.Equal(f.transfers.removed, []string{"old.md"}) {
			t.Errorf("removed = %v, want [old.md]", f.transfers.removed)
		}
	})

	t.Run("keeps locally modified old path", func(t *testing.T) {
		f := newApplyFixture(t)
		fileID := makeFileID(1)
		prev := transfer.FileRecord{FileID: fileID, Path: "old.md", BaseHash: "h1", BlobID: []byte{1}}
		next := transfer.FileRecord{FileID: fileID, Path: "new.md", BaseHash: "h2", BlobID: []byte{2}}
		f.files.stats["old.md"] = domain.FileStat{Path: "old.md", Hash: "modified"}

		if err := f.r.setContentRecord(t.Context(), next, prev, true); err != nil {
			t.Fatalf("setContentRecord() err = %v", err)
		}
		if len(f.transfers.removed) != 0 {
			t.Errorf("removed = %v, want empty", f.transfers.removed)
		}
	})

	t.Run("equivalent case-alias moves and handles ErrStale and ErrNotANote", func(t *testing.T) {
		f := newApplyFixture(t)
		fileID := makeFileID(1)
		prev := transfer.FileRecord{FileID: fileID, Path: "dir/Note.md", BaseHash: "h1", BlobID: []byte{1}}
		next := transfer.FileRecord{FileID: fileID, Path: "dir/note.md", BaseHash: "h2", BlobID: []byte{2}}
		f.files.stats["dir/Note.md"] = domain.FileStat{Path: "dir/Note.md", Hash: "h1"}
		f.files.stats["dir/note.md"] = domain.FileStat{Path: "dir/note.md", Hash: "h1"}

		if err := f.r.setContentRecord(t.Context(), next, prev, true); err != nil {
			t.Fatalf("setContentRecord(alias) err = %v", err)
		}
		if rec, _ := f.r.getRecord(fileID); rec.Path != "dir/note.md" {
			t.Errorf("record.Path = %q, want dir/note.md", rec.Path)
		}

		f.transfers.moveErr = host.ErrStale
		if got, err := f.r.moveAlias(t.Context(), "dir/Note.md", "dir/note.md"); err != nil || got != "dir/Note.md" {
			t.Errorf("moveAlias(ErrStale) = (%q, %v), want (dir/Note.md, nil)", got, err)
		}

		f.transfers.moveErr = host.ErrNotANote
		if got, err := f.r.moveAlias(t.Context(), "dir/Note.md", "dir/note.md"); err != nil || got != "dir/note.md" {
			t.Errorf("moveAlias(ErrNotANote) = (%q, %v), want (dir/note.md, nil)", got, err)
		}

		f.transfers.moveErr = host.ErrAlreadyExists
		if got, err := f.r.moveAlias(t.Context(), "dir/Note.md", "dir/note.md"); err != nil || got != "" {
			t.Errorf("moveAlias(ErrAlreadyExists) = (%q, %v), want (\"\", nil)", got, err)
		}

		f.transfers.moveErr = errors.New("move boom")
		if _, err := f.r.moveAlias(t.Context(), "dir/Note.md", "dir/note.md"); err == nil {
			t.Errorf("moveAlias(boom) = nil, want error")
		}
	})

	t.Run("claimed previous path is neither moved nor removed", func(t *testing.T) {
		f := newApplyFixture(t)
		modTime := f.clock.now
		id1, id2 := makeFileID(1), makeFileID(2)
		prev := transfer.FileRecord{FileID: id1, Path: "Note.md", BaseHash: "h1", BlobID: []byte{1}}
		other := transfer.FileRecord{FileID: id2, Path: "NOTE.md", BaseHash: "h1"}
		f.r.records = []transfer.FileRecord{prev, other}
		stat := domain.FileStat{Path: "Note.md", Size: 10, ModTime: modTime, Hash: "h1"}
		f.files.stats["Note.md"] = stat
		f.files.stats["NOTE.md"] = stat

		got, err := f.r.replacePreviousPath(t.Context(), prev, "other.md")
		if err != nil || got != "other.md" || len(f.transfers.removed) != 0 {
			t.Fatalf("replacePreviousPath(claimed) = (%q, %v), removed=%v", got, err, f.transfers.removed)
		}
	})

	t.Run("removeFileAtBaseline ignores ErrNotExist ErrNotANote ErrStale and returns other errors", func(t *testing.T) {
		f := newApplyFixture(t)
		for _, ignored := range []error{nil, host.ErrNotExist, host.ErrNotANote, host.ErrStale} {
			f.transfers.removeErr = ignored
			if err := f.r.removeFileAtBaseline(t.Context(), "a.md", domain.FileStat{}); err != nil {
				t.Errorf("removeFileAtBaseline(%v) = %v, want nil", ignored, err)
			}
		}
		wantErr := errors.New("io fail")
		f.transfers.removeErr = wantErr
		if err := f.r.removeFileAtBaseline(t.Context(), "a.md", domain.FileStat{}); !errors.Is(err, wantErr) {
			t.Errorf("removeFileAtBaseline(io fail) = %v, want %v", err, wantErr)
		}
	})
}

func TestVerifyVaultAndSharedRevisions(t *testing.T) {
	t.Run("nil stored or nil revision is unverified without hold", func(t *testing.T) {
		f := newApplyFixture(t)
		if _, ok := f.r.verify(nil); ok {
			t.Errorf("verify(nil) = true, want false")
		}
		if _, ok := f.r.verify(&note.StoredRevision{Seq: 4}); ok {
			t.Errorf("verify(nil rev) = true, want false")
		}
		if f.r.result.Unverified != 2 || f.r.isHeld {
			t.Errorf("Unverified=%d isHeld=%v, want 2 false", f.r.result.Unverified, f.r.isHeld)
		}
	})

	t.Run("unknown vault epoch holds seq for live revision, allows deleted", func(t *testing.T) {
		f := newApplyFixture(t)
		rev, _ := f.makeVaultRevision(t, 7, makeFileID(1), 1, "e.md", []byte("x"))
		rev.Revision.Epoch = 99
		if _, ok := f.r.verify(rev); ok {
			t.Fatalf("verify(unknown epoch) = true, want false")
		}
		if !f.r.isHeld || f.r.holdSeq != 6 || f.r.result.Unverified != 1 {
			t.Errorf("hold=(%v,%d) unverified=%d", f.r.isHeld, f.r.holdSeq, f.r.result.Unverified)
		}

		del := f.makeDeleteRevision(8, makeFileID(2), 1)
		del.Revision.Epoch = 99
		id := f.format.GetRevisionID(del.Revision)
		del.ID = id[:]
		if _, ok := f.r.verify(del); !ok {
			t.Errorf("verify(deleted unknown epoch) = false, want true")
		}
	})

	t.Run("shared revision checks root, epoch, meta, and path containment", func(t *testing.T) {
		f := newApplyFixture(t)
		shareID := makeFileID(0x77)
		shareKey := makeKey(0x88)
		f.r.in.Shares = []share.Root{{
			ID:     shareID,
			Folder: "team",
			Epoch:  1,
			Keys:   share.Keys{{Epoch: 1, Key: shareKey[:]}},
		}}

		makeShared := func(seq uint64, sID []byte, epoch uint32, relPath string, revKey []byte, isDel bool) *note.StoredRevision {
			fileID := makeFileID(byte(seq))
			var sealed []byte
			if !isDel {
				var err error
				meta := note.Meta{Path: relPath, Size: 3, Hash: note.Hash([]byte("abc")), Key: revKey, Kind: note.KindMarkdown}
				sealed, err = share.SealMeta(bytes.NewReader(bytes.Repeat([]byte{byte(seq)}, 64)), shareKey, shareID, fileID, epoch, meta)
				if err != nil {
					t.Fatalf("share.SealMeta: %v", err)
				}
			}
			rev := &note.Revision{
				VaultID:       f.remote,
				FileID:        fileID,
				ShareRootID:   sID,
				Epoch:         epoch,
				EncryptedMeta: sealed,
				IsDeleted:     isDel,
				FileVersion:   1,
				AuthorKey:     bytes.Repeat([]byte{0x01}, 32),
				Signature:     bytes.Repeat([]byte{0x02}, 64),
			}
			id := f.format.GetRevisionID(rev)
			return &note.StoredRevision{Revision: rev, ID: id[:], Seq: seq}
		}

		validKey := makeKey(0x99)
		good := makeShared(1, shareID, 1, "doc.md", validKey[:], false)
		meta, ok := f.r.verify(good)
		if !ok || meta.Path != "team/doc.md" {
			t.Fatalf("verify(good share) = (%q, %v), want (team/doc.md, true)", meta.Path, ok)
		}

		delShare := makeShared(2, shareID, 99, "", nil, true)
		if _, ok := f.r.verify(delShare); !ok {
			t.Errorf("verify(deleted share) = false, want true")
		}

		escape := makeShared(3, shareID, 1, "../outside.md", validKey[:], false)
		if _, ok := f.r.verify(escape); ok {
			t.Errorf("verify(escaped path) = true, want false")
		}

		shortKey := makeShared(4, shareID, 1, "short.md", []byte{1, 2, 3}, false)
		if _, ok := f.r.verify(shortKey); ok {
			t.Errorf("verify(short key) = true, want false")
		}

		unknownEpoch := makeShared(5, shareID, 2, "a.md", validKey[:], false)
		if _, ok := f.r.verify(unknownEpoch); ok || !f.r.isHeld {
			t.Errorf("verify(unknown share epoch) = %v isHeld=%v, want false true", ok, f.r.isHeld)
		}

		f.r.isHeld = false
		unknownShare := makeShared(6, makeFileID(0x99), 1, "a.md", validKey[:], false)
		if _, ok := f.r.verify(unknownShare); ok || !f.r.isHeld {
			t.Errorf("verify(unknown share) = %v isHeld=%v, want false true", ok, f.r.isHeld)
		}
	})
}

func TestReadLocalMakeRecordAndHelpers(t *testing.T) {
	t.Run("readLocal handles absent listed, unlisted, error, and regular", func(t *testing.T) {
		f := newApplyFixture(t)
		f.files.statErr["listed.pdf"] = host.ErrFileAbsent
		f.files.statErr["unlisted.pdf"] = host.ErrFileAbsent
		f.files.statErr["broken.md"] = errors.New("stat boom")
		f.files.stats["ok.md"] = domain.FileStat{Path: "ok.md", Hash: "h-ok"}
		f.absent.files = []host.AbsentFile{{Path: "listed.pdf", Hash: "h-listed"}}

		h, _, isListed, err := f.r.readLocal(t.Context(), "missing.md")
		if err != nil || isListed || h != "" {
			t.Errorf("readLocal(missing) = (%q, %v, %v)", h, isListed, err)
		}
		h, _, isListed, err = f.r.readLocal(t.Context(), "listed.pdf")
		if err != nil || !isListed || h != "h-listed" {
			t.Errorf("readLocal(listed) = (%q, %v, %v)", h, isListed, err)
		}
		if _, _, _, err := f.r.readLocal(t.Context(), "unlisted.pdf"); !errors.Is(err, host.ErrFileAbsent) {
			t.Errorf("readLocal(unlisted) err = %v, want ErrFileAbsent", err)
		}
		if _, _, _, err := f.r.readLocal(t.Context(), "broken.md"); err == nil {
			t.Errorf("readLocal(broken) = nil, want error")
		}
		h, _, isListed, err = f.r.readLocal(t.Context(), "ok.md")
		if err != nil || isListed || h != "h-ok" {
			t.Errorf("readLocal(ok) = (%q, %v, %v)", h, isListed, err)
		}
	})

	t.Run("makeRecord reuses SealedKey for same BlobID and seals on new BlobID", func(t *testing.T) {
		f := newApplyFixture(t)
		fileID := makeFileID(1)
		rev, meta := f.makeVaultRevision(t, 1, fileID, 2, "a.md", []byte("x"))
		prev := transfer.FileRecord{FileID: fileID, BlobID: rev.Revision.BlobID, SealedKey: []byte("reused")}

		rec, err := f.r.makeRecord(t.Context(), rev, meta, prev, true)
		if err != nil || string(rec.SealedKey) != "reused" || f.crypto.sealCalls != 0 {
			t.Fatalf("makeRecord(reuse) = (%q, %v, calls=%d)", rec.SealedKey, err, f.crypto.sealCalls)
		}

		prev.BlobID = []byte{0xff}
		rec, err = f.r.makeRecord(t.Context(), rev, meta, prev, true)
		if err != nil || !bytes.HasPrefix(rec.SealedKey, []byte("sealed:")) || f.crypto.sealCalls != 1 {
			t.Fatalf("makeRecord(new blob) = (%q, %v, calls=%d)", rec.SealedKey, err, f.crypto.sealCalls)
		}

		f.crypto.sealErr = errors.New("seal failed")
		if _, err := f.r.makeRecord(t.Context(), rev, meta, transfer.FileRecord{}, false); err == nil {
			t.Fatalf("makeRecord(seal err) = nil, want error")
		}
	})

	t.Run("isMetadataOnly addConflict and getKey", func(t *testing.T) {
		rev := &note.Revision{BlobID: []byte{1, 2}}
		rec := transfer.FileRecord{BlobID: []byte{1, 2}, BaseHash: "h1"}
		if !isMetadataOnly(rev, rec, note.Meta{Hash: "h1"}) {
			t.Errorf("isMetadataOnly = false, want true")
		}
		if isMetadataOnly(rev, transfer.FileRecord{BlobID: nil, BaseHash: "h1"}, note.Meta{Hash: "h1"}) {
			t.Errorf("isMetadataOnly(empty blob) = true, want false")
		}
		if isMetadataOnly(rev, rec, note.Meta{Hash: "h2"}) {
			t.Errorf("isMetadataOnly(diff hash) = true, want false")
		}

		f := newApplyFixture(t)
		f.r.addConflict("c.md", 10)
		f.r.addConflict("c.md", 5)
		if !slices.Equal(f.r.result.Conflicts, []string{"c.md"}) || f.r.holdSeq != 4 {
			t.Errorf("conflicts=%v holdSeq=%d", f.r.result.Conflicts, f.r.holdSeq)
		}

		f.r.keys = append(f.r.keys, vaultlink.VaultKey{Epoch: 2, Key: []byte("short")})
		if _, ok := f.r.getKey(0); !ok {
			t.Errorf("getKey(0) = false, want true")
		}
		if _, ok := f.r.getKey(2); ok {
			t.Errorf("getKey(short) = true, want false")
		}
		if _, ok := f.r.getKey(99); ok {
			t.Errorf("getKey(missing) = true, want false")
		}
	})
}

func TestDownloadPrepareFetchAndSettleFailures(t *testing.T) {
	t.Run("small markdown creates when absent and writes when present", func(t *testing.T) {
		f := newApplyFixture(t)
		fileID := makeFileID(1)
		rev, meta := f.makeVaultRevision(t, 1, fileID, 1, "note.md", []byte("body"))

		if err := f.r.download(t.Context(), rev, meta, domain.FileStat{}, true); err != nil {
			t.Fatalf("download(create) err = %v", err)
		}
		if string(f.files.created["note.md"]) != "body" || len(f.downloads.forgot) != 1 {
			t.Errorf("created=%q forgot=%d", f.files.created["note.md"], len(f.downloads.forgot))
		}

		rev2, meta2 := f.makeVaultRevision(t, 2, fileID, 2, "note.md", []byte("body2"))
		if err := f.r.download(t.Context(), rev2, meta2, domain.FileStat{Path: "note.md"}, false); err != nil {
			t.Fatalf("download(write) err = %v", err)
		}
		if string(f.files.written["note.md"]) != "body2" {
			t.Errorf("written=%q, want body2", f.files.written["note.md"])
		}
	})

	t.Run("binary or large markdown uses Downloader and PlaceFile", func(t *testing.T) {
		f := newApplyFixture(t)
		fileID := makeFileID(2)
		rev, meta := f.makeVaultRevision(t, 1, fileID, 1, "img.png", []byte("png"))
		meta.Kind = note.KindBinary

		if err := f.r.download(t.Context(), rev, meta, domain.FileStat{}, true); err != nil {
			t.Fatalf("download(binary) err = %v", err)
		}
		if len(f.downloads.execCalls) != 1 || !slices.Equal(f.transfers.placed, []string{"img.png"}) {
			t.Errorf("execCalls=%d placed=%v", len(f.downloads.execCalls), f.transfers.placed)
		}
	})

	t.Run("settleFailure handles integrity error and race", func(t *testing.T) {
		f := newApplyFixture(t)
		fileID := makeFileID(1)
		rev, meta := f.makeVaultRevision(t, 6, fileID, 1, "corrupt.bin", []byte("x"))
		meta.Kind = note.KindBinary
		f.transfers.placeErr = transfer.ErrIntegrity

		if err := f.r.download(t.Context(), rev, meta, domain.FileStat{}, true); err != nil {
			t.Fatalf("download(ErrIntegrity) err = %v, want nil", err)
		}
		if !f.r.isHeld || f.r.holdSeq != 5 || len(f.downloads.discarded) != 1 {
			t.Errorf("hold=(%v,%d) discarded=%d", f.r.isHeld, f.r.holdSeq, len(f.downloads.discarded))
		}
		if _, ok := f.health.reported[KeyIntegrity]; !ok {
			t.Errorf("missing KeyIntegrity health report")
		}

		// Stale write triggers settleRace -> absent local adds conflict.
		f2 := newApplyFixture(t)
		rev2, meta2 := f2.makeVaultRevision(t, 9, makeFileID(2), 1, "race.md", []byte("x"))
		f2.files.createErr = host.ErrAlreadyExists
		if err := f2.r.download(t.Context(), rev2, meta2, domain.FileStat{}, true); err != nil {
			t.Fatalf("download(ErrAlreadyExists) err = %v, want nil", err)
		}
		if !slices.Equal(f2.r.result.Conflicts, []string{"race.md"}) {
			t.Errorf("conflicts = %v, want [race.md]", f2.r.result.Conflicts)
		}
	})

	t.Run("settleWrite wraps error in fileError only when context is active", func(t *testing.T) {
		f := newApplyFixture(t)
		rev, meta := f.makeVaultRevision(t, 1, makeFileID(1), 1, "a.md", []byte("x"))
		rawErr := errors.New("disk locked")

		got := f.r.settleWrite(t.Context(), rev, meta, rawErr)
		if fe, ok := errors.AsType[*fileError](got); !ok || fe.path != "a.md" {
			t.Fatalf("settleWrite(active ctx) = %T (%v), want *fileError", got, got)
		}

		canceled, cancel := context.WithCancel(t.Context())
		cancel()
		gotCanceled := f.r.settleWrite(canceled, rev, meta, rawErr)
		if feCanceled, ok := errors.AsType[*fileError](gotCanceled); ok || feCanceled != nil {
			t.Fatalf("settleWrite(canceled ctx) wrapped in *fileError unexpectedly")
		}
	})

	t.Run("fetch maps blob errors and opener corruption", func(t *testing.T) {
		f := newApplyFixture(t)
		rev, meta := f.makeVaultRevision(t, 1, makeFileID(1), 1, "a.md", []byte("abc"))
		f.blobs.err = errors.New("server 500")
		if _, err := f.r.fetch(t.Context(), rev.Revision, meta); err == nil || errors.Is(err, errBlobMissing) {
			t.Errorf("fetch(500) = %v, want raw error", err)
		}

		f.blobs.err = nil
		f.opener.err = errors.New("bad cipher")
		if _, err := f.r.fetch(t.Context(), rev.Revision, meta); !errors.Is(err, ErrCorruptBlob) {
			t.Errorf("fetch(opener err) = %v, want ErrCorruptBlob", err)
		}
	})
}

func TestCheckRoomAndReportRollbacks(t *testing.T) {
	if err := checkRoom(maxHeldChanges - 1); err != nil {
		t.Errorf("checkRoom(max-1) = %v, want nil", err)
	}
	if err := checkRoom(maxHeldChanges); !errors.Is(err, note.ErrTooManyPages) {
		t.Errorf("checkRoom(max) = %v, want ErrTooManyPages", err)
	}

	f := newApplyFixture(t)
	if err := f.r.reportRollbacks(t.Context()); err != nil {
		t.Fatalf("reportRollbacks(empty) err = %v", err)
	}
	if !slices.Equal(f.health.cleared, []string{KeyRollback}) {
		t.Errorf("cleared = %v, want [%s]", f.health.cleared, KeyRollback)
	}

	f.r.rolledBack = []string{"first.md", "second.md"}
	if err := f.r.reportRollbacks(t.Context()); err != nil {
		t.Fatalf("reportRollbacks(non-empty) err = %v", err)
	}
	item, ok := f.health.reported[KeyRollback]
	if !ok || item.Detail != "first.md" || item.Severity != health.Error {
		t.Errorf("reported rollback = (%+v, %v)", item, ok)
	}
}
