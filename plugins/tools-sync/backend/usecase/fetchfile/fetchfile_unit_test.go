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
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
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
	read := head.NewReadHead(head.Deps{Revisions: d.Revisions, Format: d.Format, Shares: d.Shares, Identity: d.Identity, Chain: d.Chain})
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
	encMeta, err := note.SealMeta(rand.Reader, vaultKey, h.remoteID, fileID, meta)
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

func TestFetchFile_RangeChunkingResumeAndCleanup(t *testing.T) {
	t.Parallel()

	t.Run("downloads multi-range blob, closes bodies, holds and releases names, cleans store", func(t *testing.T) {
		t.Parallel()
		plain := bytes.Repeat([]byte("A"), fill.RangeSize+123)
		h := newFetchHarness(t, "Guide.pdf", plain)

		if err := h.uc.Execute(t.Context(), testFetchVault, "Guide.pdf"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !bytes.Equal(h.absent.filled["Guide.pdf"], plain) {
			t.Fatalf("filled len = %d, want %d", len(h.absent.filled["Guide.pdf"]), len(plain))
		}
		if !slices.Equal(h.blobs.openFroms, []int64{0, fill.RangeSize}) {
			t.Fatalf("openFroms = %v, want [0 %d]", h.blobs.openFroms, fill.RangeSize)
		}
		if h.blobs.closeCount != 2 {
			t.Fatalf("closeCount = %d, want 2", h.blobs.closeCount)
		}
		partName := note.GetFetchPartName(h.blobID)
		plainName := note.GetFetchPlainName(h.fileID)
		if !slices.Equal(h.stager.heldNames, []string{partName, plainName}) || h.stager.releasedCnt != 2 {
			t.Fatalf("held=%v released=%d", h.stager.heldNames, h.stager.releasedCnt)
		}
		if h.store.has(partName) || h.store.has(plainName) {
			t.Fatal("expected part and plain files to be deleted after successful fill")
		}
		if _, isRunning := h.uc.GetProgress(testFetchVault, "Guide.pdf"); isRunning {
			t.Fatal("expected GetProgress to report false after completion")
		}
	})

	t.Run("resumes from existing partial file and skips OpenBlob when already complete", func(t *testing.T) {
		t.Parallel()
		plain := []byte("0123456789abcdef")
		h := newFetchHarness(t, "Part.bin", plain)
		partName := note.GetFetchPartName(h.blobID)
		h.store.files[partName] = slices.Clone(plain[:6])

		if err := h.uc.Execute(t.Context(), testFetchVault, "Part.bin"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !slices.Equal(h.blobs.openFroms, []int64{6}) {
			t.Fatalf("openFroms = %v, want [6]", h.blobs.openFroms)
		}

		// Already complete part skips OpenBlob completely.
		h2 := newFetchHarness(t, "Done.bin", plain)
		h2.store.files[note.GetFetchPartName(h2.blobID)] = slices.Clone(plain)
		if err := h2.uc.Execute(t.Context(), testFetchVault, "Done.bin"); err != nil {
			t.Fatalf("complete part: unexpected error: %v", err)
		}
		if len(h2.blobs.openFroms) != 0 {
			t.Fatalf("openFroms = %v, want empty", h2.blobs.openFroms)
		}
	})

	t.Run("oversized partial file is deleted and redownloaded from zero", func(t *testing.T) {
		t.Parallel()
		plain := []byte("short")
		h := newFetchHarness(t, "Over.bin", plain)
		partName := note.GetFetchPartName(h.blobID)
		h.store.files[partName] = bytes.Repeat([]byte("X"), len(plain)+5)

		if err := h.uc.Execute(t.Context(), testFetchVault, "Over.bin"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !slices.Equal(h.blobs.openFroms, []int64{0}) {
			t.Fatalf("openFroms = %v, want [0]", h.blobs.openFroms)
		}

		// Delete error on oversized part propagates.
		h2 := newFetchHarness(t, "OverErr.bin", plain)
		p2 := note.GetFetchPartName(h2.blobID)
		h2.store.files[p2] = bytes.Repeat([]byte("X"), len(plain)+5)
		h2.store.deleteErr[p2] = errFakeDelete
		if err := h2.uc.Execute(t.Context(), testFetchVault, "OverErr.bin"); !errors.Is(err, errFakeDelete) {
			t.Fatalf("err = %v, want %v", err, errFakeDelete)
		}
	})
}

func TestFetchFile_OpenAndCheckHeldErrors(t *testing.T) {
	t.Parallel()

	t.Run("ListAbsentFiles error", func(t *testing.T) {
		t.Parallel()
		h := newFetchHarness(t, "A.pdf", []byte("a"))
		h.absent.listErr = errFakeFetchBoom
		if err := h.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, errFakeFetchBoom) {
			t.Fatalf("err = %v, want %v", err, errFakeFetchBoom)
		}
	})

	t.Run("not listed as absent and held locally returns nil", func(t *testing.T) {
		t.Parallel()
		h := newFetchHarness(t, "Held.pdf", []byte("a"))
		h.absent.listed = nil
		h.files.present["Held.pdf"] = domain.FileStat{Size: 1}
		if err := h.uc.Execute(t.Context(), testFetchVault, "Held.pdf"); err != nil {
			t.Fatalf("err = %v, want nil for already placed file", err)
		}
		if h.revisions.calls != 0 {
			t.Fatalf("revisions.calls = %d, want 0", h.revisions.calls)
		}
	})

	t.Run("not listed as absent and missing from records or disk returns ErrNotAbsent", func(t *testing.T) {
		t.Parallel()
		h1 := newFetchHarness(t, "None.pdf", []byte("a"))
		h1.absent.listed = nil
		h1.state.records = nil
		if err := h1.uc.Execute(t.Context(), testFetchVault, "None.pdf"); !errors.Is(err, ErrNotAbsent) {
			t.Fatalf("no record: err = %v, want %v", err, ErrNotAbsent)
		}

		h2 := newFetchHarness(t, "Gone.pdf", []byte("a"))
		h2.absent.listed = nil
		if err := h2.uc.Execute(t.Context(), testFetchVault, "Gone.pdf"); !errors.Is(err, ErrNotAbsent) {
			t.Fatalf("not on disk: err = %v, want %v", err, ErrNotAbsent)
		}

		h3 := newFetchHarness(t, "RecErr.pdf", []byte("a"))
		h3.absent.listed = nil
		h3.state.recordsErr = errFakeFetchBoom
		if err := h3.uc.Execute(t.Context(), testFetchVault, "RecErr.pdf"); !errors.Is(err, errFakeFetchBoom) {
			t.Fatalf("checkHeld readRecords: err = %v, want %v", err, errFakeFetchBoom)
		}
	})

	t.Run("open failures on records, link, hex, and keys", func(t *testing.T) {
		t.Parallel()
		h1 := newFetchHarness(t, "A.pdf", []byte("a"))
		h1.state.recordsErr = errFakeFetchBoom
		if err := h1.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, errFakeFetchBoom) {
			t.Fatalf("ReadRecords: err = %v, want %v", err, errFakeFetchBoom)
		}

		h2 := newFetchHarness(t, "A.pdf", []byte("a"))
		h2.state.records = nil
		if err := h2.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, ErrNotAbsent) {
			t.Fatalf("missing record: err = %v, want %v", err, ErrNotAbsent)
		}

		h3 := newFetchHarness(t, "A.pdf", []byte("a"))
		h3.state.linkErr = errFakeFetchBoom
		if err := h3.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, errFakeFetchBoom) {
			t.Fatalf("ReadLink: err = %v, want %v", err, errFakeFetchBoom)
		}

		h4 := newFetchHarness(t, "A.pdf", []byte("a"))
		h4.state.link.RemoteVaultID = "zz-not-hex"
		if err := h4.uc.Execute(t.Context(), testFetchVault, "A.pdf"); err == nil {
			t.Fatal("expected error for invalid RemoteVaultID hex")
		}

		h5 := newFetchHarness(t, "A.pdf", []byte("a"))
		h5.crypto.openErr = errFakeFetchBoom
		if err := h5.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, errFakeFetchBoom) {
			t.Fatalf("OpenKeys: err = %v, want %v", err, errFakeFetchBoom)
		}
	})
}

func TestFetchFile_ReadHeadAuthorsAndMetaPaths(t *testing.T) {
	t.Parallel()

	t.Run("getAuthors errors", func(t *testing.T) {
		t.Parallel()
		h1 := newFetchHarness(t, "A.pdf", []byte("a"))
		h1.identity.err = errFakeFetchBoom
		if err := h1.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, errFakeFetchBoom) {
			t.Fatalf("identity err = %v, want %v", err, errFakeFetchBoom)
		}

		h2 := newFetchHarness(t, "A.pdf", []byte("a"))
		h2.chain.err = errFakeFetchBoom
		if err := h2.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, errFakeFetchBoom) {
			t.Fatalf("chain err = %v, want %v", err, errFakeFetchBoom)
		}

		h3 := newFetchHarness(t, "A.pdf", []byte("a"))
		other := newFakeFetchAccount(t)
		h3.chain.chain = other.chain.Bytes()
		if err := h3.uc.Execute(t.Context(), testFetchVault, "A.pdf"); err == nil {
			t.Fatal("expected error for untrusted account chain")
		}
	})

	t.Run("pagination skips nil, other files, and deleted revisions to find head on page two", func(t *testing.T) {
		t.Parallel()
		plain := []byte("page-two-content")
		h := newFetchHarness(t, "Two.pdf", plain)
		otherFile := h.makeStoredRevision(t, 1, bytes.Repeat([]byte{0x99}, 16), h.blobID, "Other.pdf", plain, uint64(len(plain)), 0, h.vaultKey)
		deletedSame := h.makeStoredRevision(t, 2, h.fileID, h.blobID, "Two.pdf", plain, uint64(len(plain)), 0, h.vaultKey)
		deletedSame.Revision.IsDeleted = true
		realHead := h.makeStoredRevision(t, 3, h.fileID, h.blobID, "Two.pdf", plain, uint64(len(plain)), 0, h.vaultKey)

		h.revisions.pages = []note.RevisionPage{
			{Changes: []*note.StoredRevision{nil, {Revision: nil}, otherFile, deletedSame}, NextSeq: 2, HasMore: true},
			{Changes: []*note.StoredRevision{realHead}, NextSeq: 3, HasMore: false},
		}

		if err := h.uc.Execute(t.Context(), testFetchVault, "Two.pdf"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !slices.Equal(h.revisions.sinceCalls, []uint64{0, 2}) {
			t.Fatalf("sinceCalls = %v, want [0 2]", h.revisions.sinceCalls)
		}
		if !slices.Equal(h.format.checkPages, []int{1}) {
			t.Fatalf("checkPages = %v, want [1]", h.format.checkPages)
		}
	})

	t.Run("GetPage error, CheckPage stuck, and missing head ErrHeadChanged", func(t *testing.T) {
		t.Parallel()
		h1 := newFetchHarness(t, "A.pdf", []byte("a"))
		h1.revisions.err = errFakeFetchBoom
		if err := h1.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, errFakeFetchBoom) {
			t.Fatalf("GetPage err = %v, want %v", err, errFakeFetchBoom)
		}

		h2 := newFetchHarness(t, "A.pdf", []byte("a"))
		h2.revisions.pages = []note.RevisionPage{{Changes: nil, NextSeq: 0, HasMore: true}}
		if err := h2.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, note.ErrPageStuck) {
			t.Fatalf("CheckPage err = %v, want %v", err, note.ErrPageStuck)
		}

		h3 := newFetchHarness(t, "A.pdf", []byte("a"))
		h3.revisions.pages = []note.RevisionPage{{Changes: nil, NextSeq: 1, HasMore: false}}
		if err := h3.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, ErrHeadChanged) {
			t.Fatalf("not found err = %v, want %v", err, ErrHeadChanged)
		}
	})

	t.Run("unverified revision, hash mismatch, short key, and unknown epoch", func(t *testing.T) {
		t.Parallel()
		plain := []byte("data")

		// Bad signature -> note.ErrUnverified.
		h1 := newFetchHarness(t, "A.pdf", plain)
		h1.revisions.pages[0].Changes[0].Revision.Signature[0] ^= 0xff
		if err := h1.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, note.ErrUnverified) {
			t.Fatalf("bad sig: err = %v, want %v", err, note.ErrUnverified)
		}

		// Meta hash != absent entry hash -> ErrHeadChanged.
		h2 := newFetchHarness(t, "A.pdf", plain)
		h2.absent.listed[0].Hash = note.Hash([]byte("different"))
		if err := h2.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, ErrHeadChanged) {
			t.Fatalf("hash mismatch: err = %v, want %v", err, ErrHeadChanged)
		}

		// Meta key wrong length -> ErrHeadChanged.
		h3 := newFetchHarness(t, "A.pdf", plain)
		badMeta := note.Meta{Path: "A.pdf", Size: int64(len(plain)), Hash: note.Hash(plain), Key: []byte{1, 2, 3}}
		encBad, err := note.SealMeta(rand.Reader, h3.vaultKey, h3.remoteID, h3.fileID, badMeta)
		if err != nil {
			t.Fatal(err)
		}
		rev3 := h3.revisions.pages[0].Changes[0].Revision
		rev3.EncryptedMeta = encBad
		rev3.Signature = fakeFetchSign(rev3.AuthorKey, h3.format.GetRevisionMessage(rev3))
		id3 := h3.format.GetRevisionID(rev3)
		h3.revisions.pages[0].Changes[0].ID = id3[:]
		if err := h3.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, ErrHeadChanged) {
			t.Fatalf("short key: err = %v, want %v", err, ErrHeadChanged)
		}

		// Unknown epoch -> ErrHeadChanged.
		h4 := newFetchHarness(t, "A.pdf", plain)
		h4.revisions.pages[0].Changes[0] = h4.makeStoredRevision(t, 1, h4.fileID, h4.blobID, "A.pdf", plain, uint64(len(plain)), 9, h4.vaultKey)
		if err := h4.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, ErrHeadChanged) {
			t.Fatalf("unknown epoch: err = %v, want %v", err, ErrHeadChanged)
		}

		// Later epoch key in LaterKeys succeeds.
		h5 := newFetchHarness(t, "Later.pdf", plain)
		var epoch1Key [32]byte
		for i := range epoch1Key {
			epoch1Key[i] = byte(0xa0 + i)
		}
		h5.state.link.LaterKeys = []vaultlink.SealedKey{{Epoch: 1, Sealed: epoch1Key[:]}}
		h5.revisions.pages[0].Changes[0] = h5.makeStoredRevision(t, 1, h5.fileID, h5.blobID, "Later.pdf", plain, uint64(len(plain)), 1, epoch1Key)
		if err := h5.uc.Execute(t.Context(), testFetchVault, "Later.pdf"); err != nil {
			t.Fatalf("later epoch: unexpected error: %v", err)
		}
	})

	t.Run("shared revision opens via SharesReader and handles missing share or key", func(t *testing.T) {
		t.Parallel()
		plain := []byte("shared-file")
		shareID := bytes.Repeat([]byte{0x66}, 16)
		var shareKey [32]byte
		for i := range shareKey {
			shareKey[i] = byte(0x40 + i)
		}

		makeShared := func(t *testing.T, h *fetchHarness, epoch uint32) {
			t.Helper()
			meta := note.Meta{Path: "Shared.pdf", Size: int64(len(plain)), Hash: note.Hash(plain), Key: h.fileKey[:]}
			encMeta, err := share.SealMeta(rand.Reader, shareKey, shareID, h.fileID, epoch, meta)
			if err != nil {
				t.Fatal(err)
			}
			blobSum := sha256.Sum256(plain)
			rev := &note.Revision{
				VaultID:       h.remoteID,
				FileID:        h.fileID,
				BlobID:        h.blobID,
				BlobHash:      blobSum[:],
				BlobSize:      uint64(len(plain)),
				EncryptedMeta: encMeta,
				ShareRootID:   shareID,
				Epoch:         epoch,
				AuthorKey:     h.account.device.Public().Sign,
				FileVersion:   1,
			}
			rev.Signature = fakeFetchSign(rev.AuthorKey, h.format.GetRevisionMessage(rev))
			id := h.format.GetRevisionID(rev)
			h.revisions.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{{Revision: rev, ID: id[:], Seq: 1}}}}
		}

		// Happy path.
		h1 := newFetchHarness(t, "Shared.pdf", plain)
		makeShared(t, h1, 2)
		h1.shares.roots = []share.Root{{ID: shareID, Keys: share.Keys{{Epoch: 2, Key: shareKey[:]}}}}
		if err := h1.uc.Execute(t.Context(), testFetchVault, "Shared.pdf"); err != nil {
			t.Fatalf("shared happy: unexpected error: %v", err)
		}

		// Nil Shares dep -> ErrHeadChanged.
		h2 := newFetchHarness(t, "Shared.pdf", plain)
		makeShared(t, h2, 2)
		h2.deps.Shares = nil
		h2.uc = newFetchFile(h2.deps)
		if err := h2.uc.Execute(t.Context(), testFetchVault, "Shared.pdf"); !errors.Is(err, ErrHeadChanged) {
			t.Fatalf("nil shares: err = %v, want %v", err, ErrHeadChanged)
		}

		// Shares.Execute error propagates.
		h3 := newFetchHarness(t, "Shared.pdf", plain)
		makeShared(t, h3, 2)
		h3.shares.err = errFakeFetchBoom
		if err := h3.uc.Execute(t.Context(), testFetchVault, "Shared.pdf"); !errors.Is(err, errFakeFetchBoom) {
			t.Fatalf("shares err = %v, want %v", err, errFakeFetchBoom)
		}

		// Share root not found -> ErrHeadChanged.
		h4 := newFetchHarness(t, "Shared.pdf", plain)
		makeShared(t, h4, 2)
		h4.shares.roots = nil
		if err := h4.uc.Execute(t.Context(), testFetchVault, "Shared.pdf"); !errors.Is(err, ErrHeadChanged) {
			t.Fatalf("root missing: err = %v, want %v", err, ErrHeadChanged)
		}

		// Share epoch key not found -> ErrHeadChanged.
		h5 := newFetchHarness(t, "Shared.pdf", plain)
		makeShared(t, h5, 2)
		h5.shares.roots = []share.Root{{ID: shareID, Keys: share.Keys{{Epoch: 0, Key: shareKey[:]}}}}
		if err := h5.uc.Execute(t.Context(), testFetchVault, "Shared.pdf"); !errors.Is(err, ErrHeadChanged) {
			t.Fatalf("epoch missing: err = %v, want %v", err, ErrHeadChanged)
		}
	})
}

func TestFetchFile_BlobAndPlaceErrorPaths(t *testing.T) {
	t.Parallel()

	t.Run("zero blob size returns ErrCorruptBlob", func(t *testing.T) {
		t.Parallel()
		h := newFetchHarness(t, "Zero.pdf", []byte("a"))
		h.revisions.pages[0].Changes[0] = h.makeStoredRevision(t, 1, h.fileID, h.blobID, "Zero.pdf", []byte("a"), 0, 0, h.vaultKey)
		if err := h.uc.Execute(t.Context(), testFetchVault, "Zero.pdf"); !errors.Is(err, note.ErrCorruptBlob) {
			t.Fatalf("err = %v, want %v", err, note.ErrCorruptBlob)
		}
	})

	t.Run("store Read, Append, and Write errors propagate", func(t *testing.T) {
		t.Parallel()
		h1 := newFetchHarness(t, "A.pdf", []byte("abc"))
		h1.store.readErr = errFakeRead
		if err := h1.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, errFakeRead) {
			t.Fatalf("store.Read err = %v, want %v", err, errFakeRead)
		}

		h2 := newFetchHarness(t, "A.pdf", []byte("abc"))
		h2.store.appendErr = errFakeFetchBoom
		if err := h2.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, errFakeFetchBoom) {
			t.Fatalf("store.Append err = %v, want %v", err, errFakeFetchBoom)
		}

		h3 := newFetchHarness(t, "A.pdf", []byte("abc"))
		h3.store.writeErr = errFakeFetchBoom
		if err := h3.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, errFakeFetchBoom) {
			t.Fatalf("store.Write err = %v, want %v", err, errFakeFetchBoom)
		}
	})

	t.Run("OpenBlob missing, read error, close error, and premature EOF", func(t *testing.T) {
		t.Parallel()
		h1 := newFetchHarness(t, "A.pdf", []byte("abc"))
		h1.blobs.openErr = ErrBlobMissing
		if err := h1.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, ErrBlobMissing) {
			t.Fatalf("ErrBlobMissing: err = %v", err)
		}

		h2 := newFetchHarness(t, "A.pdf", []byte("abc"))
		h2.blobs.readErr = errFakeRead
		if err := h2.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, errFakeRead) {
			t.Fatalf("body read: err = %v, want %v", err, errFakeRead)
		}

		h3 := newFetchHarness(t, "A.pdf", []byte("abc"))
		h3.blobs.closeErr = errFakeClose
		if err := h3.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, errFakeClose) {
			t.Fatalf("body close: err = %v, want %v", err, errFakeClose)
		}

		h4 := newFetchHarness(t, "A.pdf", []byte("abc"))
		h4.blobs.emptyEOF = true
		if err := h4.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, note.ErrCorruptBlob) {
			t.Fatalf("premature EOF: err = %v, want %v", err, note.ErrCorruptBlob)
		}
	})

	t.Run("corrupt blob drops part file", func(t *testing.T) {
		t.Parallel()
		h := newFetchHarness(t, "Corrupt.pdf", []byte("abc"))
		h.opener.err = errFakeFetchBoom
		if err := h.uc.Execute(t.Context(), testFetchVault, "Corrupt.pdf"); !errors.Is(err, note.ErrCorruptBlob) {
			t.Fatalf("err = %v, want %v", err, note.ErrCorruptBlob)
		}
		if h.store.has(note.GetFetchPartName(h.blobID)) {
			t.Fatal("expected part file to be dropped on corrupt blob")
		}
	})

	t.Run("FillFile ErrHashMismatch drops part while other FillFile error keeps part", func(t *testing.T) {
		t.Parallel()
		h1 := newFetchHarness(t, "Hash.pdf", []byte("abc"))
		h1.absent.fillErr = host.ErrHashMismatch
		if err := h1.uc.Execute(t.Context(), testFetchVault, "Hash.pdf"); !errors.Is(err, host.ErrHashMismatch) {
			t.Fatalf("err = %v, want %v", err, host.ErrHashMismatch)
		}
		if h1.store.has(note.GetFetchPartName(h1.blobID)) || h1.store.has(note.GetFetchPlainName(h1.fileID)) {
			t.Fatal("expected both part and plain files deleted on ErrHashMismatch")
		}

		h2 := newFetchHarness(t, "Temp.pdf", []byte("abc"))
		h2.absent.fillErr = errFakeFill
		if err := h2.uc.Execute(t.Context(), testFetchVault, "Temp.pdf"); !errors.Is(err, errFakeFill) {
			t.Fatalf("err = %v, want %v", err, errFakeFill)
		}
		if !h2.store.has(note.GetFetchPartName(h2.blobID)) {
			t.Fatal("expected part file kept on non-hash FillFile error")
		}
		if h2.store.has(note.GetFetchPlainName(h2.fileID)) {
			t.Fatal("expected plain file deleted on FillFile error")
		}
	})
}

func TestFetchFile_LargeFileStagerPath(t *testing.T) {
	t.Parallel()

	t.Run("blob above BigFileLimit delegates to Stager, sets IsStaged progress, and cleans up", func(t *testing.T) {
		t.Parallel()
		plain := []byte("large-stub")
		h := newFetchHarness(t, "Big.bin", plain)
		bigSize := uint64(note.BigFileLimit) + 1
		h.revisions.pages[0].Changes[0] = h.makeStoredRevision(t, 1, h.fileID, h.blobID, "Big.bin", plain, bigSize, 0, h.vaultKey)
		h.store.files[h.stager.stagedName] = slices.Clone(plain)

		var sawStaged bool
		h.stager.onExec = func(ctx context.Context, _ transfer.DownloadInput) (string, error) {
			prog, ok := h.uc.GetProgress(testFetchVault, "Big.bin")
			sawStaged = ok && prog.IsStaged && prog.Vault == testFetchVault && prog.Total == int64(len(plain))
			return h.stager.stagedName, nil
		}

		if err := h.uc.Execute(t.Context(), testFetchVault, "Big.bin"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !sawStaged {
			t.Fatal("expected GetProgress to report IsStaged=true during large download")
		}
		if h.stager.execCalls != 1 || h.stager.forgetCalls != 1 {
			t.Fatalf("execCalls=%d forgetCalls=%d, want 1 and 1", h.stager.execCalls, h.stager.forgetCalls)
		}
		if h.stager.lastInput.BlobSize != bigSize || h.stager.lastInput.Path != "Big.bin" || h.stager.lastInput.Key != h.fileKey {
			t.Fatalf("DownloadInput = %+v", h.stager.lastInput)
		}
		if !slices.Equal(h.stager.heldNames, []string{note.GetStoredName(h.fileID)}) || h.stager.releasedCnt != 1 {
			t.Fatalf("held=%v released=%d", h.stager.heldNames, h.stager.releasedCnt)
		}
		if h.store.has(h.stager.stagedName) {
			t.Fatal("expected staged file deleted after fill")
		}
	})

	t.Run("Stager ErrIntegrity wraps ErrCorruptBlob and generic error skips FillFile", func(t *testing.T) {
		t.Parallel()
		plain := []byte("large-stub")
		bigSize := uint64(note.BigFileLimit) + 1

		h1 := newFetchHarness(t, "Big.bin", plain)
		h1.revisions.pages[0].Changes[0] = h1.makeStoredRevision(t, 1, h1.fileID, h1.blobID, "Big.bin", plain, bigSize, 0, h1.vaultKey)
		h1.stager.execErr = transfer.ErrIntegrity
		err := h1.uc.Execute(t.Context(), testFetchVault, "Big.bin")
		if !errors.Is(err, note.ErrCorruptBlob) || !errors.Is(err, transfer.ErrIntegrity) {
			t.Fatalf("err = %v, want both ErrCorruptBlob and ErrIntegrity", err)
		}

		h2 := newFetchHarness(t, "Big.bin", plain)
		h2.revisions.pages[0].Changes[0] = h2.makeStoredRevision(t, 1, h2.fileID, h2.blobID, "Big.bin", plain, bigSize, 0, h2.vaultKey)
		h2.stager.execErr = errFakeFetchBoom
		if err := h2.uc.Execute(t.Context(), testFetchVault, "Big.bin"); !errors.Is(err, errFakeFetchBoom) {
			t.Fatalf("err = %v, want %v", err, errFakeFetchBoom)
		}
		if h2.absent.fillCalls != 0 || h2.stager.forgetCalls != 0 {
			t.Fatalf("fillCalls=%d forgetCalls=%d, want 0", h2.absent.fillCalls, h2.stager.forgetCalls)
		}
	})

	t.Run("large FillFile failure still deletes staged file and calls Forget", func(t *testing.T) {
		t.Parallel()
		plain := []byte("large-stub")
		bigSize := uint64(note.BigFileLimit) + 1
		h := newFetchHarness(t, "Big.bin", plain)
		h.revisions.pages[0].Changes[0] = h.makeStoredRevision(t, 1, h.fileID, h.blobID, "Big.bin", plain, bigSize, 0, h.vaultKey)
		h.absent.fillErr = errFakeFill
		h.stager.forgetErr = errFakeForget

		err := h.uc.Execute(t.Context(), testFetchVault, "Big.bin")
		if !errors.Is(err, errFakeFill) || !errors.Is(err, errFakeForget) {
			t.Fatalf("err = %v, want both errFakeFill and errFakeForget", err)
		}
		if h.stager.forgetCalls != 1 {
			t.Fatalf("forgetCalls = %d, want 1", h.stager.forgetCalls)
		}
	})
}

func TestFetchFile_ConcurrencyProgressCancellationAndClose(t *testing.T) {
	t.Parallel()

	t.Run("concurrent callers share one download and clamp progress to total", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			plain := []byte("shared-bytes-1234567890")
			h := newFetchHarness(t, "Shared.pdf", plain)
			// Entry size smaller than blob size tests min(bytes, total) clamping.
			h.absent.listed[0].Size = 10

			entered := make(chan struct{})
			release := make(chan struct{})
			var releaseOnce sync.Once
			releaseWorker := func() { releaseOnce.Do(func() { close(release) }) }
			defer releaseWorker()

			h.blobs.onOpen = func(ctx context.Context, _ int64) error {
				close(entered)
				select {
				case <-release:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}

			errs := make(chan error, 2)
			go func() { errs <- h.uc.Execute(t.Context(), testFetchVault, "Shared.pdf") }()
			<-entered

			// Verify GetProgress while running (and false for another path/vault), plus clamping when bytes > total.
			if prog, ok := h.uc.GetProgress(testFetchVault, "Shared.pdf"); !ok || prog.Total != 10 || prog.Bytes != 0 || prog.IsStaged {
				t.Fatalf("prog = %+v (ok=%v)", prog, ok)
			}
			h.uc.mu.Lock()
			h.uc.running[string(testFetchVault)+"\x00Shared.pdf"].progress.SetBytes(25)
			h.uc.mu.Unlock()
			if prog, ok := h.uc.GetProgress(testFetchVault, "Shared.pdf"); !ok || prog.Bytes != 10 || prog.Total != 10 {
				t.Fatalf("clamped prog = %+v (ok=%v), want Bytes=10 Total=10", prog, ok)
			}
			if _, ok := h.uc.GetProgress(testFetchVault, "Other.pdf"); ok {
				t.Fatal("expected false for unrelated path")
			}
			if _, ok := h.uc.GetProgress("other-vault", "Shared.pdf"); ok {
				t.Fatal("expected false for unrelated vault")
			}

			// Second caller joins the same in-flight download.
			go func() { errs <- h.uc.Execute(t.Context(), testFetchVault, "Shared.pdf") }()
			synctest.Wait()

			h.uc.mu.Lock()
			own := h.uc.running[string(testFetchVault)+"\x00Shared.pdf"]
			waiters := 0
			if own != nil {
				waiters = own.waiters
			}
			h.uc.mu.Unlock()
			if waiters != 2 {
				t.Fatalf("waiters = %d, want 2", waiters)
			}

			releaseWorker()
			for range 2 {
				if err := <-errs; err != nil {
					t.Fatalf("caller err = %v, want nil", err)
				}
			}
			if h.absent.listCalls != 1 {
				t.Fatalf("listCalls = %d, want 1 (deduplicated)", h.absent.listCalls)
			}
		})
	})

	t.Run("canceling first caller keeps download alive for second caller", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			plain := []byte("keep-alive")
			h := newFetchHarness(t, "Keep.pdf", plain)

			entered := make(chan struct{})
			release := make(chan struct{})
			var releaseOnce sync.Once
			releaseWorker := func() { releaseOnce.Do(func() { close(release) }) }
			defer releaseWorker()

			h.blobs.onOpen = func(ctx context.Context, _ int64) error {
				close(entered)
				select {
				case <-release:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}

			ctx1, cancel1 := context.WithCancel(t.Context())
			err1 := make(chan error, 1)
			err2 := make(chan error, 1)
			go func() { err1 <- h.uc.Execute(ctx1, testFetchVault, "Keep.pdf") }()
			<-entered
			go func() { err2 <- h.uc.Execute(t.Context(), testFetchVault, "Keep.pdf") }()
			synctest.Wait()

			h.uc.mu.Lock()
			own := h.uc.running[string(testFetchVault)+"\x00Keep.pdf"]
			waiters := 0
			if own != nil {
				waiters = own.waiters
			}
			h.uc.mu.Unlock()
			if waiters != 2 {
				t.Fatalf("waiters = %d, want 2", waiters)
			}

			cancel1()
			if err := <-err1; !errors.Is(err, context.Canceled) {
				t.Fatalf("first caller err = %v, want context.Canceled", err)
			}
			releaseWorker()
			if err := <-err2; err != nil {
				t.Fatalf("second caller err = %v, want nil", err)
			}
		})
	})

	t.Run("canceling sole caller drains download and new caller waits then starts fresh", func(t *testing.T) {
		t.Parallel()
		plain := []byte("restart")
		h := newFetchHarness(t, "Restart.pdf", plain)

		firstEntered := make(chan struct{})
		allowFirstExit := make(chan struct{})
		var openCount int
		var mu sync.Mutex
		h.blobs.onOpen = func(ctx context.Context, _ int64) error {
			mu.Lock()
			openCount++
			n := openCount
			mu.Unlock()
			if n == 1 {
				close(firstEntered)
				<-ctx.Done()
				<-allowFirstExit
				return ctx.Err()
			}
			return nil
		}

		ctx1, cancel1 := context.WithCancel(t.Context())
		err1 := make(chan error, 1)
		go func() { err1 <- h.uc.Execute(ctx1, testFetchVault, "Restart.pdf") }()
		<-firstEntered

		cancel1()
		if err := <-err1; !errors.Is(err, context.Canceled) {
			t.Fatalf("first caller err = %v, want context.Canceled", err)
		}

		// Caller 2 arrives while download 1 has waiters == 0 and cancels while waiting for drain.
		ctx2, cancel2 := context.WithCancel(t.Context())
		cancel2()
		if err := h.uc.Execute(ctx2, testFetchVault, "Restart.pdf"); !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled waiting caller err = %v, want context.Canceled", err)
		}

		// Caller 3 arrives while download 1 is draining, waits for drain, and succeeds on fresh run.
		err3 := make(chan error, 1)
		go func() { err3 <- h.uc.Execute(t.Context(), testFetchVault, "Restart.pdf") }()
		close(allowFirstExit)
		if err := <-err3; err != nil {
			t.Fatalf("third caller err = %v, want nil", err)
		}
	})

	t.Run("Close cancels running downloads and refuses subsequent calls with ErrClosed", func(t *testing.T) {
		t.Parallel()
		plain := []byte("closing")
		h := newFetchHarness(t, "Close.pdf", plain)

		entered := make(chan struct{})
		h.blobs.onOpen = func(ctx context.Context, _ int64) error {
			close(entered)
			<-ctx.Done()
			return ctx.Err()
		}

		errCh := make(chan error, 1)
		go func() { errCh <- h.uc.Execute(t.Context(), testFetchVault, "Close.pdf") }()
		<-entered

		h.uc.Close()
		if err := <-errCh; !errors.Is(err, context.Canceled) {
			t.Fatalf("in-flight err after Close = %v, want context.Canceled", err)
		}
		if err := h.uc.Execute(t.Context(), testFetchVault, "Close.pdf"); !errors.Is(err, ErrClosed) {
			t.Fatalf("post-Close Execute err = %v, want %v", err, ErrClosed)
		}
	})
}
