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
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/syncformat"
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
		Heads:      serverheads.NewReader(serverheads.Deps{Identity: f.identity, Chain: f.chain, Revisions: f.revisions, RevisionFormat: f.format, Metas: syncformat.New()}),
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
		encMeta, err = syncformat.New().SealVaultMeta(bytes.NewReader(bytes.Repeat([]byte{0x55}, 64)), key, f.remoteID, fileID, note.Meta{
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
