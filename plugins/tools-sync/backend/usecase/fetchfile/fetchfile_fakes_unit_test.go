package fetchfile

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"slices"
	"sync"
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
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchfile/fill"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchfile/head"
)

const testFetchVault domain.VaultID = "vault-fetch"

var (
	errFakeFetchBoom = errors.New("fake fetch failure")
	errFakeFill      = errors.New("fake fill failure")
	errFakeClose     = errors.New("fake close failure")
	errFakeRead      = errors.New("fake read failure")
	errFakeDelete    = errors.New("fake delete failure")
	errFakeForget    = errors.New("fake forget failure")
)

type fakeFetchAccount struct {
	device identity.DeviceKey
	chain  identity.Chain
}

func newFakeFetchAccount(t *testing.T) fakeFetchAccount {
	t.Helper()
	words, err := identity.NewRecoveryWords(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	root, err := words.DeriveRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	device, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, time.November, 23, 12, 0, 0, 0, time.UTC)
	chain, err := identity.NewChain(root, keys, at)
	if err != nil {
		t.Fatal(err)
	}
	chain, err = chain.AppendDevice(root, device.Public(), "laptop", at)
	if err != nil {
		t.Fatal(err)
	}
	return fakeFetchAccount{device: device, chain: chain}
}

func fakeFetchSign(key, msg []byte) []byte {
	h1 := sha256.Sum256(bytes.Join([][]byte{key, msg}, []byte{0}))
	h2 := sha256.Sum256(bytes.Join([][]byte{msg, key}, []byte{1}))
	return append(h1[:], h2[:]...)
}

type fakeRevFormat struct {
	mu          sync.Mutex
	checkRevErr error
	checkPages  []int
	checkSinces []uint64
	checkNexts  []uint64
}

func (f *fakeRevFormat) CheckRevision(rev *note.Revision) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.checkRevErr != nil {
		return f.checkRevErr
	}
	if rev == nil {
		return errors.New("nil revision")
	}
	return nil
}

func (f *fakeRevFormat) GetRevisionID(rev *note.Revision) [32]byte {
	msg := f.GetRevisionMessage(rev)
	return sha256.Sum256(append(msg, rev.AuthorKey...))
}

func (f *fakeRevFormat) GetRevisionMessage(rev *note.Revision) []byte {
	var buf []byte
	buf = append(buf, rev.VaultID...)
	buf = append(buf, rev.FileID...)
	buf = append(buf, rev.BlobID...)
	buf = append(buf, rev.BlobHash...)
	buf = append(buf, rev.EncryptedMeta...)
	buf = append(buf, rev.ShareRootID...)
	buf = binary.BigEndian.AppendUint32(buf, rev.Epoch)
	buf = binary.BigEndian.AppendUint64(buf, rev.BlobSize)
	buf = binary.BigEndian.AppendUint64(buf, rev.FileVersion)
	return buf
}

func (f *fakeRevFormat) CheckPage(pages int, since, next uint64, hasMore bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.checkPages = append(f.checkPages, pages)
	f.checkSinces = append(f.checkSinces, since)
	f.checkNexts = append(f.checkNexts, next)
	if hasMore && next <= since {
		return note.ErrPageStuck
	}
	return nil
}

func (f *fakeRevFormat) VerifySignature(key, signature, message []byte) bool {
	return len(signature) == 64 && bytes.Equal(signature, fakeFetchSign(key, message))
}

type fakeRevisions struct {
	mu         sync.Mutex
	pages      []note.RevisionPage
	err        error
	calls      int
	sinceCalls []uint64
}

func (f *fakeRevisions) GetPage(ctx context.Context, _ []byte, since uint64, _ uint32) (note.RevisionPage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.sinceCalls = append(f.sinceCalls, since)
	if f.err != nil {
		return note.RevisionPage{}, f.err
	}
	if since == 0 && len(f.pages) > 0 {
		return f.pages[0], nil
	}
	for i := range len(f.pages) - 1 {
		if f.pages[i].NextSeq == since {
			return f.pages[i+1], nil
		}
	}
	return note.RevisionPage{Changes: nil, NextSeq: since, HasMore: false}, nil
}

type trackingReadCloser struct {
	reader   io.Reader
	readErr  error
	closeErr error
	onClose  func()
}

func (r *trackingReadCloser) Read(p []byte) (int, error) {
	if r.readErr != nil {
		return 0, r.readErr
	}
	return r.reader.Read(p)
}

func (r *trackingReadCloser) Close() error {
	if r.onClose != nil {
		r.onClose()
	}
	return r.closeErr
}

type fakeBlobs struct {
	mu         sync.Mutex
	data       map[string][]byte
	openErr    error
	readErr    error
	closeErr   error
	emptyEOF   bool
	openFroms  []int64
	closeCount int
	onOpen     func(ctx context.Context, from int64) error
}

func (f *fakeBlobs) GetBlob(ctx context.Context, _, blob []byte) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.data[hex.EncodeToString(blob)]
	if !ok {
		return nil, ErrBlobMissing
	}
	return slices.Clone(b), nil
}

func (f *fakeBlobs) OpenBlob(ctx context.Context, _, blob []byte, from int64) (io.ReadCloser, error) {
	f.mu.Lock()
	f.openFroms = append(f.openFroms, from)
	hook := f.onOpen
	openErr := f.openErr
	readErr := f.readErr
	closeErr := f.closeErr
	emptyEOF := f.emptyEOF
	raw, ok := f.data[hex.EncodeToString(blob)]
	f.mu.Unlock()

	if hook != nil {
		if err := hook(ctx, from); err != nil {
			return nil, err
		}
	}
	if openErr != nil {
		return nil, openErr
	}
	if !ok {
		return nil, ErrBlobMissing
	}
	var slice []byte
	if !emptyEOF && from < int64(len(raw)) {
		slice = slices.Clone(raw[from:])
	}
	return &trackingReadCloser{
		reader:   bytes.NewReader(slice),
		readErr:  readErr,
		closeErr: closeErr,
		onClose: func() {
			f.mu.Lock()
			f.closeCount++
			f.mu.Unlock()
		},
	}, nil
}

type fakeOpener struct {
	err error
}

func (f *fakeOpener) Open(_ [32]byte, _ [16]byte, blob []byte) ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	return slices.Clone(blob), nil
}

type fakeFetchCrypto struct {
	openErr error
}

func (f *fakeFetchCrypto) SealData(ctx context.Context, _, plain []byte) ([]byte, error) {
	return slices.Clone(plain), nil
}

func (f *fakeFetchCrypto) OpenData(ctx context.Context, _, sealed []byte) ([]byte, error) {
	if f.openErr != nil {
		return nil, f.openErr
	}
	return slices.Clone(sealed), nil
}

type fakeStore struct {
	mu        sync.Mutex
	files     map[string][]byte
	readErr   error
	writeErr  error
	appendErr error
	deleteErr map[string]error
	deleted   []string
}

func (f *fakeStore) Read(ctx context.Context, name string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.readErr != nil {
		return nil, f.readErr
	}
	b, ok := f.files[name]
	if !ok {
		return nil, host.ErrNotExist
	}
	return slices.Clone(b), nil
}

func (f *fakeStore) Write(ctx context.Context, name string, content []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.writeErr != nil {
		return f.writeErr
	}
	f.files[name] = slices.Clone(content)
	return nil
}

func (f *fakeStore) Append(ctx context.Context, name string, content []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.appendErr != nil {
		return f.appendErr
	}
	f.files[name] = append(f.files[name], content...)
	return nil
}

func (f *fakeStore) List(ctx context.Context) ([]host.StoreFile, error) {
	return nil, nil
}

func (f *fakeStore) Delete(ctx context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, name)
	if err, ok := f.deleteErr[name]; ok {
		return err
	}
	delete(f.files, name)
	return nil
}

func (f *fakeStore) has(name string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.files[name]
	return ok
}

type fakeAbsent struct {
	mu        sync.Mutex
	listed    []host.AbsentFile
	listErr   error
	fillErr   error
	store     *fakeStore
	filled    map[string][]byte
	listCalls int
	fillCalls int
}

func (f *fakeAbsent) PutAbsentFiles(ctx context.Context, files []host.AbsentFile) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listed = slices.Clone(files)
	return nil
}

func (f *fakeAbsent) ListAbsentFiles(ctx context.Context) ([]host.AbsentFile, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listCalls++
	if f.listErr != nil {
		return nil, f.listErr
	}
	return slices.Clone(f.listed), nil
}

func (f *fakeAbsent) FillFile(ctx context.Context, path, storeName string) error {
	f.mu.Lock()
	f.fillCalls++
	fillErr := f.fillErr
	f.mu.Unlock()
	if fillErr != nil {
		return fillErr
	}
	content, err := f.store.Read(ctx, storeName)
	if err != nil {
		return err
	}
	f.mu.Lock()
	f.filled[path] = content
	f.listed = slices.DeleteFunc(f.listed, func(one host.AbsentFile) bool { return one.Path == path })
	f.mu.Unlock()
	return nil
}

func (f *fakeAbsent) EvictFile(ctx context.Context, _, _ string) error {
	return nil
}

type fakeFetchFiles struct {
	mu      sync.Mutex
	present map[string]domain.FileStat
	statErr error
}

func (f *fakeFetchFiles) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.statErr != nil {
		return domain.FileStat{}, f.statErr
	}
	stat, ok := f.present[path]
	if !ok {
		return domain.FileStat{}, host.ErrNotExist
	}
	return stat, nil
}

func (f *fakeFetchFiles) Read(ctx context.Context, _ string) ([]byte, domain.FileStat, error) {
	return nil, domain.FileStat{}, host.ErrNotExist
}

func (f *fakeFetchFiles) Write(ctx context.Context, _ string, _ []byte, _ domain.FileStat) (domain.FileStat, error) {
	return domain.FileStat{}, nil
}

func (f *fakeFetchFiles) Create(ctx context.Context, _ string, _ []byte) error { return nil }

func (f *fakeFetchFiles) ListFileChanges(ctx context.Context, _ host.FileChangeQuery) (host.FileChangePage, error) {
	return host.FileChangePage{}, nil
}

type fakeFetchHost struct {
	files  *fakeFetchFiles
	absent *fakeAbsent
	store  *fakeStore
}

func (f *fakeFetchHost) GetVaults(ctx context.Context) ([]domain.Vault, error) { return nil, nil }
func (f *fakeFetchHost) GetFiles(_ domain.VaultID) ports.Files                 { return f.files }
func (f *fakeFetchHost) GetAbsent(_ domain.VaultID) ports.Absent               { return f.absent }
func (f *fakeFetchHost) GetTransfers(_ domain.VaultID) ports.Transfers         { return nil }
func (f *fakeFetchHost) Store(_ domain.VaultID) ports.Store                    { return f.store }

type fakeState struct {
	mu         sync.Mutex
	link       vaultlink.Link
	records    []transfer.FileRecord
	linkErr    error
	recordsErr error
}

func (f *fakeState) ReadLink(ctx context.Context, _ domain.VaultID) (vaultlink.Link, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.linkErr != nil {
		return vaultlink.Link{}, f.linkErr
	}
	return f.link, nil
}

func (f *fakeState) WriteLink(ctx context.Context, _ domain.VaultID, link vaultlink.Link) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.link = link
	return nil
}

func (f *fakeState) UpdateLink(ctx context.Context, _ domain.VaultID, change func(*vaultlink.Link) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return change(&f.link)
}

func (f *fakeState) ReadRecords(ctx context.Context, _ domain.VaultID) ([]transfer.FileRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.recordsErr != nil {
		return nil, f.recordsErr
	}
	return slices.Clone(f.records), nil
}

func (f *fakeState) WriteRecords(ctx context.Context, _ domain.VaultID, records []transfer.FileRecord) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.records = slices.Clone(records)
	return nil
}

type fakeStager struct {
	mu          sync.Mutex
	stagedName  string
	execErr     error
	forgetErr   error
	lastInput   transfer.DownloadInput
	execCalls   int
	forgetCalls int
	heldNames   []string
	releasedCnt int
	onExec      func(ctx context.Context, in transfer.DownloadInput) (string, error)
}

func (f *fakeStager) Execute(ctx context.Context, in transfer.DownloadInput) (string, error) {
	f.mu.Lock()
	f.execCalls++
	f.lastInput = in
	hook := f.onExec
	name := f.stagedName
	err := f.execErr
	f.mu.Unlock()
	if hook != nil {
		return hook(ctx, in)
	}
	return name, err
}

func (f *fakeStager) Forget(ctx context.Context, _ domain.VaultID, _ []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.forgetCalls++
	return f.forgetErr
}

func (f *fakeStager) Hold(_ domain.VaultID, name string) func() {
	f.mu.Lock()
	f.heldNames = append(f.heldNames, name)
	f.mu.Unlock()
	return func() {
		f.mu.Lock()
		f.releasedCnt++
		f.mu.Unlock()
	}
}

type fakeSharesReader struct {
	roots []share.Root
	err   error
}

func (f *fakeSharesReader) Execute(ctx context.Context, _ domain.VaultID) ([]share.Root, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.roots, nil
}

type fakeFetchIdentity struct {
	pub session.Identity
	err error
}

func (f *fakeFetchIdentity) GetPublicIdentity(ctx context.Context) (session.Identity, error) {
	if f.err != nil {
		return session.Identity{}, f.err
	}
	return f.pub, nil
}

func (f *fakeFetchIdentity) SignAsDevice(ctx context.Context, _ []byte) ([]byte, error) {
	return nil, nil
}

type fakeChain struct {
	chain []byte
	err   error
}

func (f *fakeChain) GetAccountChain(ctx context.Context) ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	return slices.Clone(f.chain), nil
}

func (f *fakeChain) SendAccountChain(ctx context.Context) error { return nil }

func (f *fakeChain) AppendChain(ctx context.Context, chain []byte) ([]byte, error) {
	return slices.Clone(chain), nil
}

type fetchHarness struct {
	account   fakeFetchAccount
	remoteID  []byte
	vaultKey  [32]byte
	fileID    []byte
	blobID    []byte
	fileKey   [32]byte
	stager    *fakeStager
	revisions *fakeRevisions
	format    *fakeRevFormat
	opener    *fakeOpener
	blobs     *fakeBlobs
	crypto    *fakeFetchCrypto
	store     *fakeStore
	absent    *fakeAbsent
	files     *fakeFetchFiles
	state     *fakeState
	shares    *fakeSharesReader
	identity  *fakeFetchIdentity
	chain     *fakeChain
	deps      fetchDeps
	uc        *FetchFile
}

// fetchDeps are the ports a download reads the head and the blob of a file through.
type fetchDeps struct {
	Stage     fill.Stager
	Revisions ports.RevisionReader
	Format    note.RevisionFormat
	Opener    ports.BlobOpener
	Blobs     ports.BlobReader
	Crypto    ports.Crypto
	Host      ports.Host
	State     fill.State
	Shares    head.SharesReader
	Identity  ports.Identity
	Chain     ports.Chain
}

func newFetchFile(d fetchDeps) *FetchFile {
	read := head.NewReadHead(head.Deps{Revisions: d.Revisions, Format: d.Format, Metas: syncformat.New(), Shares: d.Shares, Identity: d.Identity, Chain: d.Chain})
	return NewFetchFile(Deps{Fill: fill.NewFill(fill.Deps{Stage: d.Stage, Opener: d.Opener, Blobs: d.Blobs, Crypto: d.Crypto, Host: d.Host, State: d.State, Head: read})})
}

func newFetchHarness(t *testing.T, path string, plain []byte) *fetchHarness {
	t.Helper()
	acc := newFakeFetchAccount(t)
	remoteID := bytes.Repeat([]byte{0x33}, 16)
	fileID := bytes.Repeat([]byte{0x44}, 16)
	blobID := bytes.Repeat([]byte{0x55}, 16)
	var vaultKey [32]byte
	var fileKey [32]byte
	for i := range vaultKey {
		vaultKey[i] = byte(0x10 + i)
		fileKey[i] = byte(0x70 + i)
	}

	store := &fakeStore{files: map[string][]byte{}, deleteErr: map[string]error{}}
	absent := &fakeAbsent{
		listed: []host.AbsentFile{{Path: path, Size: int64(len(plain)), Hash: note.Hash(plain)}},
		store:  store,
		filled: map[string][]byte{},
	}
	files := &fakeFetchFiles{present: map[string]domain.FileStat{}}
	state := &fakeState{
		link: vaultlink.Link{
			RemoteVaultID: hex.EncodeToString(remoteID),
			SealedKey:     vaultKey[:],
		},
		records: []transfer.FileRecord{{FileID: fileID, Path: path}},
	}
	format := &fakeRevFormat{}
	revisions := &fakeRevisions{}
	blobs := &fakeBlobs{data: map[string][]byte{hex.EncodeToString(blobID): slices.Clone(plain)}}
	opener := &fakeOpener{}
	crypto := &fakeFetchCrypto{}
	stager := &fakeStager{stagedName: note.GetStoredName(fileID)}
	shares := &fakeSharesReader{}
	ident := &fakeFetchIdentity{pub: session.Identity{DeviceSignKey: acc.device.Public().Sign, Chain: acc.chain.Bytes()}}
	chain := &fakeChain{chain: acc.chain.Bytes()}

	h := &fetchHarness{
		account:   acc,
		remoteID:  remoteID,
		vaultKey:  vaultKey,
		fileID:    fileID,
		blobID:    blobID,
		fileKey:   fileKey,
		stager:    stager,
		revisions: revisions,
		format:    format,
		opener:    opener,
		blobs:     blobs,
		crypto:    crypto,
		store:     store,
		absent:    absent,
		files:     files,
		state:     state,
		shares:    shares,
		identity:  ident,
		chain:     chain,
	}
	rev := h.makeStoredRevision(t, 1, fileID, blobID, path, plain, uint64(len(plain)), 0, vaultKey)
	revisions.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{rev}, NextSeq: 1, HasMore: false}}
	h.deps = fetchDeps{
		Stage:     stager,
		Revisions: revisions,
		Format:    format,
		Opener:    opener,
		Blobs:     blobs,
		Crypto:    crypto,
		Host:      &fakeFetchHost{files: files, absent: absent, store: store},
		State:     state,
		Shares:    shares,
		Identity:  ident,
		Chain:     chain,
	}
	h.uc = newFetchFile(h.deps)
	return h
}

func (h *fetchHarness) makeStoredRevision(t *testing.T, seq uint64, fileID, blobID []byte, path string, plain []byte, blobSize uint64, epoch uint32, vaultKey [32]byte) *note.StoredRevision {
	t.Helper()
	meta := note.Meta{Path: path, Size: int64(len(plain)), Hash: note.Hash(plain), Key: h.fileKey[:], Kind: note.KindBinary}
	encMeta, err := syncformat.New().SealVaultMeta(rand.Reader, vaultKey, h.remoteID, fileID, meta)
	if err != nil {
		t.Fatal(err)
	}
	blobSum := sha256.Sum256(plain)
	rev := &note.Revision{
		VaultID:       h.remoteID,
		FileID:        fileID,
		BlobID:        blobID,
		BlobHash:      blobSum[:],
		BlobSize:      blobSize,
		EncryptedMeta: encMeta,
		Epoch:         epoch,
		AuthorKey:     h.account.device.Public().Sign,
		FileVersion:   1,
	}
	rev.Signature = fakeFetchSign(rev.AuthorKey, h.format.GetRevisionMessage(rev))
	id := h.format.GetRevisionID(rev)
	return &note.StoredRevision{Revision: rev, ID: id[:], Seq: seq}
}
