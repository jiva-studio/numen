package restore

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	domainrestore "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore/localfiles"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore/resend"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore/serverheads"
)

func signTestRevision(key, message []byte) []byte {
	sum := sha512.Sum512(slices.Concat(key, message))
	return sum[:]
}

type fakeRevisionFormat struct {
	checkRevErr  error
	checkPageErr error
}

func (f *fakeRevisionFormat) CheckRevision(*note.Revision) error { return f.checkRevErr }

func (*fakeRevisionFormat) GetRevisionID(rev *note.Revision) [32]byte {
	return sha256.Sum256(fmt.Appendf(nil, "rev:%x:%x:%x:%d:%t", rev.VaultID, rev.FileID, rev.ParentID, rev.FileVersion, rev.IsDeleted))
}

func (*fakeRevisionFormat) GetRevisionMessage(rev *note.Revision) []byte {
	return fmt.Appendf(nil, "revmsg:%x:%x:%d:%x:%t", rev.VaultID, rev.FileID, rev.FileVersion, rev.EncryptedMeta, rev.IsDeleted)
}

func (f *fakeRevisionFormat) CheckPage(int, uint64, uint64, bool) error { return f.checkPageErr }

func (*fakeRevisionFormat) VerifySignature(key, signature, message []byte) bool {
	return bytes.Equal(signature, signTestRevision(key, message))
}

type fakeCrypto struct {
	openErr error
}

func (*fakeCrypto) SealData(_ context.Context, dataContext, plain []byte) ([]byte, error) {
	tag := sha256.Sum256(dataContext)
	return append(tag[:], plain...), nil
}

func (c *fakeCrypto) OpenData(_ context.Context, dataContext, sealed []byte) ([]byte, error) {
	if c.openErr != nil {
		return nil, c.openErr
	}
	if len(sealed) < sha256.Size {
		return nil, errors.New("ciphertext too short")
	}
	tag := sha256.Sum256(dataContext)
	if !bytes.Equal(sealed[:sha256.Size], tag[:]) {
		return nil, errors.New("context mismatch")
	}
	return slices.Clone(sealed[sha256.Size:]), nil
}

type fakeIdentity struct {
	id  session.Identity
	err error
}

func (i *fakeIdentity) GetPublicIdentity(context.Context) (session.Identity, error) {
	if i.err != nil {
		return session.Identity{}, i.err
	}
	return i.id, nil
}

func (i *fakeIdentity) SignAsDevice(_ context.Context, message []byte) ([]byte, error) {
	return signTestRevision(i.id.DeviceSignKey, message), nil
}

type fakeChain struct {
	raw []byte
	err error
}

func (c *fakeChain) GetAccountChain(context.Context) ([]byte, error) {
	if c.err != nil {
		return nil, c.err
	}
	return c.raw, nil
}

func (*fakeChain) SendAccountChain(context.Context) error                      { return nil }
func (*fakeChain) AppendChain(_ context.Context, chain []byte) ([]byte, error) { return chain, nil }

type fakeEpochs struct {
	id    []byte
	err   error
	calls int
}

func (e *fakeEpochs) GetRestoreID(context.Context) ([]byte, error) {
	e.calls++
	if e.err != nil {
		return nil, e.err
	}
	return e.id, nil
}

type fakeRevisions struct {
	pages  []note.RevisionPage
	err    error
	sinces []uint64
}

func (r *fakeRevisions) GetPage(_ context.Context, _ []byte, since uint64, _ uint32) (note.RevisionPage, error) {
	r.sinces = append(r.sinces, since)
	if r.err != nil {
		return note.RevisionPage{}, r.err
	}
	idx := len(r.sinces) - 1
	if idx < len(r.pages) {
		return r.pages[idx], nil
	}
	return note.RevisionPage{}, nil
}

type fakeBlobs struct {
	calls [][]byte
	sizes []int
	fn    func(vaultID []byte, blobIDs [][]byte) ([]transfer.BlobLocation, error)
}

func (b *fakeBlobs) GetBlobLocations(_ context.Context, vaultID []byte, blobIDs [][]byte) ([]transfer.BlobLocation, error) {
	b.sizes = append(b.sizes, len(blobIDs))
	b.calls = append(b.calls, blobIDs...)
	if b.fn != nil {
		return b.fn(vaultID, blobIDs)
	}
	out := make([]transfer.BlobLocation, len(blobIDs))
	for i, id := range blobIDs {
		out[i] = transfer.BlobLocation{BlobID: id, IsFound: true}
	}
	return out, nil
}

type fakeLocalFile struct {
	stat    domain.FileStat
	content []byte
}

type fakeFiles struct {
	entries    map[string]fakeLocalFile
	statErr    map[string]error
	statErrOnN map[string]int
	statCalls  map[string]int
	readErr    map[string]error
	readCalls  map[string]int
}

func newFakeFiles() *fakeFiles {
	return &fakeFiles{
		entries:    map[string]fakeLocalFile{},
		statErr:    map[string]error{},
		statErrOnN: map[string]int{},
		statCalls:  map[string]int{},
		readErr:    map[string]error{},
		readCalls:  map[string]int{},
	}
}

func (f *fakeFiles) StatFile(_ context.Context, path string) (domain.FileStat, error) {
	f.statCalls[path]++
	if err := f.statErr[path]; err != nil {
		onN := f.statErrOnN[path]
		if onN == 0 || f.statCalls[path] == onN {
			return domain.FileStat{}, err
		}
	}
	entry, ok := f.entries[path]
	if !ok {
		return domain.FileStat{}, host.ErrNotExist
	}
	return entry.stat, nil
}

func (f *fakeFiles) Read(_ context.Context, path string) ([]byte, domain.FileStat, error) {
	f.readCalls[path]++
	if err := f.readErr[path]; err != nil {
		return nil, domain.FileStat{}, err
	}
	entry, ok := f.entries[path]
	if !ok {
		return nil, domain.FileStat{}, host.ErrNotExist
	}
	return slices.Clone(entry.content), entry.stat, nil
}

func (*fakeFiles) Write(context.Context, string, []byte, domain.FileStat) (domain.FileStat, error) {
	return domain.FileStat{}, nil
}

func (*fakeFiles) Create(context.Context, string, []byte) error { return nil }

func (*fakeFiles) ListFileChanges(context.Context, host.FileChangeQuery) (host.FileChangePage, error) {
	return host.FileChangePage{}, nil
}

type fakeAbsent struct {
	files     []host.AbsentFile
	listErr   error
	listCalls int
	changes   int
}

func (a *fakeAbsent) PutAbsentFiles(context.Context, []host.AbsentFile) error {
	a.changes++
	return nil
}

func (a *fakeAbsent) ListAbsentFiles(context.Context) ([]host.AbsentFile, error) {
	a.listCalls++
	if a.listErr != nil {
		return nil, a.listErr
	}
	return slices.Clone(a.files), nil
}

func (a *fakeAbsent) FillFile(context.Context, string, string) error {
	a.changes++
	return nil
}

func (a *fakeAbsent) EvictFile(context.Context, string, string) error {
	a.changes++
	return nil
}

type fakeHost struct {
	files  *fakeFiles
	absent *fakeAbsent
}

func (*fakeHost) GetVaults(context.Context) ([]domain.Vault, error) { return nil, nil }
func (h *fakeHost) GetFiles(domain.VaultID) ports.Files             { return h.files }
func (h *fakeHost) GetAbsent(domain.VaultID) ports.Absent           { return h.absent }
func (*fakeHost) GetTransfers(domain.VaultID) ports.Transfers       { return nil }
func (*fakeHost) Store(domain.VaultID) ports.Store                  { return nil }

type fakeState struct {
	link         vaultlink.Link
	records      []transfer.FileRecord
	readLinkErr  error
	readRecErr   error
	writeRecErr  error
	writeCalls   int
	updateErr    error
	updateFailAt int
	updateCalls  int
}

func (s *fakeState) ReadLink(context.Context, domain.VaultID) (vaultlink.Link, error) {
	if s.readLinkErr != nil {
		return vaultlink.Link{}, s.readLinkErr
	}
	return s.link, nil
}

func (s *fakeState) WriteLink(_ context.Context, _ domain.VaultID, link vaultlink.Link) error {
	s.link = link
	return nil
}

func (s *fakeState) UpdateLink(_ context.Context, _ domain.VaultID, change func(*vaultlink.Link) error) error {
	s.updateCalls++
	if s.updateErr != nil && (s.updateFailAt == 0 || s.updateCalls == s.updateFailAt) {
		return s.updateErr
	}
	link := s.link
	if err := change(&link); err != nil {
		return err
	}
	s.link = link
	return nil
}

func (s *fakeState) ReadRecords(context.Context, domain.VaultID) ([]transfer.FileRecord, error) {
	if s.readRecErr != nil {
		return nil, s.readRecErr
	}
	return slices.Clone(s.records), nil
}

func (s *fakeState) WriteRecords(_ context.Context, _ domain.VaultID, records []transfer.FileRecord) error {
	s.writeCalls++
	if s.writeRecErr != nil {
		return s.writeRecErr
	}
	s.records = slices.Clone(records)
	return nil
}

type fakeCommitter struct {
	inputs []ports.CommitInput
	fn     func(in ports.CommitInput) ([]ports.CommitOutcome, error)
}

func (c *fakeCommitter) Execute(_ context.Context, in ports.CommitInput) ([]ports.CommitOutcome, error) {
	c.inputs = append(c.inputs, in)
	if c.fn != nil {
		return c.fn(in)
	}
	outcomes := make([]ports.CommitOutcome, len(in.Files))
	for i, file := range in.Files {
		revID := makeTestID(byte(0xC0 + (i % 60)))
		outcomes[i] = ports.CommitOutcome{
			Path:   file.Path,
			Status: transfer.Committed,
			FileID: file.FileID,
			RevID:  revID,
			Record: transfer.FileRecord{
				FileID:   file.FileID,
				Path:     file.Path,
				BaseHash: note.Hash(file.Content),
				HeadRev:  revID,
				Version:  file.ParentVersion + 1,
			},
		}
	}
	return outcomes, nil
}

type fakeRemover struct {
	inputs []transfer.RemoveInput
	fn     func(in transfer.RemoveInput) ([]ports.CommitOutcome, error)
}

func (r *fakeRemover) Execute(_ context.Context, in transfer.RemoveInput) ([]ports.CommitOutcome, error) {
	r.inputs = append(r.inputs, in)
	if r.fn != nil {
		return r.fn(in)
	}
	outcomes := make([]ports.CommitOutcome, len(in.Records))
	for i, rec := range in.Records {
		revID := makeTestID(byte(0xD0 + (i % 40)))
		outcomes[i] = ports.CommitOutcome{
			Path:   rec.Path,
			Status: transfer.Committed,
			FileID: rec.FileID,
			RevID:  revID,
			Record: rec,
		}
	}
	return outcomes, nil
}

type fakeClock struct {
	now time.Time
}

func (c *fakeClock) Now() time.Time                          { return c.now }
func (*fakeClock) Wait(context.Context, time.Duration) error { return nil }

type fakeShares struct{}

func (fakeShares) Execute(context.Context, domain.VaultID) ([]share.Root, error) { return nil, nil }

func makeTestID(seed byte) []byte {
	return bytes.Repeat([]byte{seed}, 16)
}

func makeTestKey(seed byte) [32]byte {
	var key [32]byte
	for i := range key {
		key[i] = seed
	}
	return key
}

func newTestRestoreChain(t *testing.T) (chainBytes, deviceSignKey []byte) {
	t.Helper()
	words, err := identity.NewRecoveryWords(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	recovery, err := words.DeriveRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	baseTime := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	chain, err := identity.NewChain(recovery, keys, baseTime)
	if err != nil {
		t.Fatal(err)
	}
	device, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	chain, err = chain.AppendDevice(recovery, device.Public(), "Desktop", baseTime.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	return chain.Bytes(), device.Public().Sign
}

type restoreFixture struct {
	epochs    *fakeEpochs
	chain     *fakeChain
	identity  *fakeIdentity
	revisions *fakeRevisions
	format    *fakeRevisionFormat
	blobs     *fakeBlobs
	crypto    *fakeCrypto
	files     *fakeFiles
	absent    *fakeAbsent
	host      *fakeHost
	state     *fakeState
	commit    *fakeCommitter
	remove    *fakeRemover
	clock     *fakeClock
	lost      *fakeUnrestored
	remoteID  []byte
	key0      [32]byte
	signKey   []byte
	now       time.Time
}

func newRestoreFixture(t *testing.T) *restoreFixture {
	t.Helper()
	chainBytes, signKey := newTestRestoreChain(t)
	remoteID := makeTestID(0x11)
	key0 := makeTestKey(0x22)
	crypto := &fakeCrypto{}
	sealedKey0, err := crypto.SealData(t.Context(), vaultlink.GetStateKeyContext(remoteID), key0[:])
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 15, 10, 30, 0, 0, time.UTC)
	files := newFakeFiles()
	absent := &fakeAbsent{}
	return &restoreFixture{
		epochs:    &fakeEpochs{},
		chain:     &fakeChain{raw: chainBytes},
		identity:  &fakeIdentity{id: session.Identity{DeviceSignKey: signKey, Chain: chainBytes}},
		revisions: &fakeRevisions{},
		format:    &fakeRevisionFormat{},
		blobs:     &fakeBlobs{},
		crypto:    crypto,
		files:     files,
		absent:    absent,
		host:      &fakeHost{files: files, absent: absent},
		state: &fakeState{
			link: vaultlink.Link{
				RemoteVaultID: hex.EncodeToString(remoteID),
				SealedKey:     sealedKey0,
				ServerSeq:     42,
				HighSeq:       99,
			},
		},
		commit:   &fakeCommitter{},
		remove:   &fakeRemover{},
		clock:    &fakeClock{now: now},
		lost:     &fakeUnrestored{},
		remoteID: remoteID,
		key0:     key0,
		signKey:  signKey,
		now:      now,
	}
}

func (f *restoreFixture) deps() VaultDeps {
	return VaultDeps{
		Heads:      serverheads.NewReader(serverheads.Deps{Identity: f.identity, Chain: f.chain, Revisions: f.revisions, RevisionFormat: f.format}),
		Files:      localfiles.NewReader(f.host),
		Send:       resend.NewSender(resend.Deps{Commit: f.commit, Remove: f.remove, Records: f.state, Clock: f.clock}),
		Epochs:     f.epochs,
		Blobs:      f.blobs,
		Crypto:     f.crypto,
		State:      f.state,
		Clock:      f.clock,
		Unrestored: f.lost,
		Shares:     fakeShares{},
	}
}

func (f *restoreFixture) newSignedRevision(t *testing.T, key [32]byte, epoch uint32, fileID, parentID, blobID []byte, version uint64, path, hash string, deleted bool) *note.StoredRevision {
	t.Helper()
	var encMeta []byte
	if !deleted {
		var err error
		encMeta, err = note.SealMeta(bytes.NewReader(bytes.Repeat([]byte{0x55}, 64)), key, f.remoteID, fileID, note.Meta{
			Path: path,
			Hash: hash,
			Key:  bytes.Repeat([]byte{0x33}, 32),
			Kind: note.KindMarkdown,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	rev := &note.Revision{
		VaultID:       f.remoteID,
		FileID:        fileID,
		ParentID:      parentID,
		BlobID:        blobID,
		EncryptedMeta: encMeta,
		IsDeleted:     deleted,
		Epoch:         epoch,
		AuthorKey:     f.signKey,
		FileVersion:   version,
	}
	rev.Signature = signTestRevision(f.signKey, f.format.GetRevisionMessage(rev))
	id := f.format.GetRevisionID(rev)
	return &note.StoredRevision{Revision: rev, ID: id[:], Seq: version}
}

func (f *restoreFixture) addLocalFile(path string, content []byte, size int64) domain.FileStat {
	stat := domain.FileStat{
		Path:    path,
		Kind:    domain.KindNote,
		Size:    size,
		ModTime: f.now,
		Hash:    note.Hash(content),
	}
	f.files.entries[path] = fakeLocalFile{stat: stat, content: content}
	return stat
}

func TestRecoverVault_ValidatesLinkKeysAndRecords(t *testing.T) {
	t.Parallel()

	t.Run("read link error", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		wantErr := errors.New("read link failed")
		f.state.readLinkErr = wantErr

		err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1")
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("invalid remote vault hex", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		f.state.link.RemoteVaultID = "not-hex!"

		err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1")
		if err == nil {
			t.Fatal("err = nil, want hex decode error")
		}
	})

	t.Run("open keys error", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		wantErr := errors.New("cannot decrypt key")
		f.crypto.openErr = wantErr

		err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1")
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("read records error", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		wantErr := errors.New("read records failed")
		f.state.readRecErr = wantErr

		err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1")
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})
}

func TestRecoverVault_MultiEpochKeysPaginationAndEpochChecks(t *testing.T) {
	t.Parallel()

	t.Run("opens later epoch keys across multiple pages and adopts matching note", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		key1 := makeTestKey(0x31)
		key2 := makeTestKey(0x32)
		sealed1, err := f.crypto.SealData(t.Context(), vaultlink.GetEpochKeyContext(f.remoteID, 1), key1[:])
		if err != nil {
			t.Fatal(err)
		}
		sealed2, err := f.crypto.SealData(t.Context(), vaultlink.GetEpochKeyContext(f.remoteID, 2), key2[:])
		if err != nil {
			t.Fatal(err)
		}
		f.state.link.LaterKeys = []vaultlink.SealedKey{
			{Epoch: 1, Sealed: sealed1},
			{Epoch: 2, Sealed: sealed2},
		}

		epochID := makeTestID(0xEE)
		f.epochs.id = epochID

		file1 := makeTestID(0x01)
		file2 := makeTestID(0x02)
		fileBad := makeTestID(0x03)
		stat1 := f.addLocalFile("epoch1.md", []byte("one"), 3)
		stat2 := f.addLocalFile("epoch2.md", []byte("two"), 3)

		rev1 := f.newSignedRevision(t, key1, 1, file1, nil, makeTestID(0xB1), 2, "epoch1.md", stat1.Hash, false)
		rev2 := f.newSignedRevision(t, key2, 2, file2, nil, makeTestID(0xB2), 3, "epoch2.md", stat2.Hash, false)
		revBadGood := f.newSignedRevision(t, f.key0, 0, fileBad, nil, makeTestID(0xB3), 1, "bad.md", "h", false)
		revBadForged := f.newSignedRevision(t, f.key0, 0, fileBad, nil, makeTestID(0xB4), 2, "bad.md", "h", false)
		revBadForged.Revision.Signature = bytes.Repeat([]byte{0x00}, 64)

		f.state.records = []transfer.FileRecord{
			{FileID: file1, Path: "epoch1.md", BaseHash: "old1", HeadRev: makeTestID(0x91), Version: 1, Kind: note.KindMarkdown},
			{FileID: file2, Path: "epoch2.md", BaseHash: "old2", HeadRev: makeTestID(0x92), Version: 1, Kind: note.KindMarkdown},
		}
		f.revisions.pages = []note.RevisionPage{
			{Changes: []*note.StoredRevision{rev1, revBadGood}, NextSeq: 5, HasMore: true, RestoreEpochID: epochID},
			{Changes: []*note.StoredRevision{rev2, revBadForged}, NextSeq: 10, HasMore: false, RestoreEpochID: epochID},
		}

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(f.revisions.sinces, []uint64{0, 5}) {
			t.Errorf("page sinces = %v, want [0 5]", f.revisions.sinces)
		}
		if !bytes.Equal(f.state.link.RestoreEpochID, epochID) {
			t.Errorf("RestoreEpochID = %x, want %x", f.state.link.RestoreEpochID, epochID)
		}
		if f.state.link.Recovery != nil || f.state.link.ServerSeq != 0 || f.state.link.HighSeq != 0 {
			t.Errorf("final link state = recovery %v seq %d high %d, want nil 0 0", f.state.link.Recovery, f.state.link.ServerSeq, f.state.link.HighSeq)
		}
		if len(f.commit.inputs) != 0 || len(f.remove.inputs) != 0 {
			t.Errorf("commits = %d, removals = %d, want 0 each for adopted notes", len(f.commit.inputs), len(f.remove.inputs))
		}
		if len(f.state.records) != 2 || !bytes.Equal(f.state.records[0].HeadRev, rev1.ID) || f.state.records[0].Version != 2 || f.state.records[0].Kind != note.KindMarkdown {
			t.Errorf("record[0] = %+v, want adopted rev1 preserving Kind", f.state.records[0])
		}
		if !bytes.Equal(f.state.records[1].HeadRev, rev2.ID) || f.state.records[1].Version != 3 {
			t.Errorf("record[1] = %+v, want adopted rev2", f.state.records[1])
		}
	})

	t.Run("fails when restore epoch changes between pages", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		f.revisions.pages = []note.RevisionPage{
			{NextSeq: 5, HasMore: true, RestoreEpochID: makeTestID(0xA1)},
			{NextSeq: 10, HasMore: false, RestoreEpochID: makeTestID(0xA2)},
		}

		err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1")
		if !errors.Is(err, serverheads.ErrEpochMoved) {
			t.Fatalf("err = %v, want ErrEpochMoved", err)
		}
	})

	t.Run("skips epoch lookup when claimed epoch is empty", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		f.revisions.pages = []note.RevisionPage{{RestoreEpochID: nil}}

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err != nil {
			t.Fatal(err)
		}
		if f.epochs.calls != 0 {
			t.Errorf("GetRestoreID calls = %d, want 0", f.epochs.calls)
		}
	})

	t.Run("epoch lookup errors and mismatches", func(t *testing.T) {
		t.Parallel()
		claimed := makeTestID(0xAA)

		cases := []struct {
			name    string
			id      []byte
			err     error
			wantErr error
		}{
			{name: "epochs error", err: errors.New("epoch rpc failed"), wantErr: nil},
			{name: "nil announced epoch", id: nil, wantErr: ErrEpochUntrusted},
			{name: "mismatched epoch", id: makeTestID(0xBB), wantErr: ErrEpochUntrusted},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				f := newRestoreFixture(t)
				f.revisions.pages = []note.RevisionPage{{RestoreEpochID: claimed}}
				f.epochs.id = tc.id
				f.epochs.err = tc.err

				err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1")
				if tc.err != nil {
					if !errors.Is(err, tc.err) {
						t.Fatalf("err = %v, want %v", err, tc.err)
					}
					return
				}
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
			})
		}
	})
}

func TestRecoverVault_PropagatesHeadReadingErrors(t *testing.T) {
	t.Parallel()

	t.Run("identity error", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		wantErr := errors.New("identity failed")
		f.identity.err = wantErr

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("chain error", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		wantErr := errors.New("chain failed")
		f.chain.err = wantErr

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("invalid chain", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		f.chain.raw = []byte("invalid-chain")

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err == nil {
			t.Fatal("err = nil, want chain parse error")
		}
	})

	t.Run("revisions page error", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		wantErr := errors.New("page failed")
		f.revisions.err = wantErr

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("check page error", func(t *testing.T) {
		t.Parallel()
		f := newRestoreFixture(t)
		f.format.checkPageErr = note.ErrPageStuck

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); !errors.Is(err, note.ErrPageStuck) {
			t.Fatalf("err = %v, want ErrPageStuck", err)
		}
	})
}

func (f *restoreFixture) addAbsentFile(path, hash string, isListed bool) {
	f.files.statErr[path] = host.ErrFileAbsent
	f.files.readErr[path] = host.ErrFileAbsent
	if isListed {
		f.absent.files = append(f.absent.files, host.AbsentFile{Path: path, Size: note.SmallFileLimit + 1, ModTime: f.now, Hash: hash})
	}
}

func (f *restoreFixture) findRecord(fileID []byte) (transfer.FileRecord, bool) {
	at := slices.IndexFunc(f.state.records, func(r transfer.FileRecord) bool { return bytes.Equal(r.FileID, fileID) })
	if at < 0 {
		return transfer.FileRecord{}, false
	}
	return f.state.records[at], true
}

func isSameRecord(a, b transfer.FileRecord) bool {
	return bytes.Equal(a.FileID, b.FileID) && a.Path == b.Path && a.BaseHash == b.BaseHash && bytes.Equal(a.HeadRev, b.HeadRev) && a.Version == b.Version
}

func (f *restoreFixture) checkRecoveryFinished(t *testing.T) {
	t.Helper()
	if f.state.link.Recovery != nil || f.state.link.ServerSeq != 0 {
		t.Errorf("link = recovery %+v server seq %d, want the recovery finished", f.state.link.Recovery, f.state.link.ServerSeq)
	}
	if f.absent.changes != 0 {
		t.Errorf("changes of the absent list = %d, want none", f.absent.changes)
	}
}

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
		f.addLocalFile("a.md", []byte("a"), 1)
		f.state.records = []transfer.FileRecord{{FileID: makeTestID(0x01), Path: "a.md"}}
		wantErr := errors.New("commit failed")
		f.commit.fn = func(ports.CommitInput) ([]ports.CommitOutcome, error) { return nil, wantErr }

		if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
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
