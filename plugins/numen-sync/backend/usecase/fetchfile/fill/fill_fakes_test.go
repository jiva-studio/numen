package fill

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/receivetest"
)

const testVault domain.VaultID = "vault-fill"

// fillCount records what a fill reports of its progress.
type fillCount struct {
	total  int64
	bytes  []int64
	staged bool
}

func (c *fillCount) SetBytes(n int64) { c.bytes = append(c.bytes, n) }
func (c *fillCount) SetTotal(n int64) { c.total = n }
func (c *fillCount) MarkStaged()      { c.staged = true }

// fakeHead is the head the server serves of the file.
type fakeHead struct {
	rev   *note.Revision
	meta  note.Meta
	err   error
	calls int
}

func (f *fakeHead) Execute(context.Context, ports.AbsentHead, []vaultlink.VaultKey) (*note.Revision, note.Meta, error) {
	f.calls++
	return f.rev, f.meta, f.err
}

type fakeState struct {
	State
	link    vaultlink.Link
	records []transfer.FileRecord
}

func (f *fakeState) ReadLink(context.Context, domain.VaultID) (vaultlink.Link, error) {
	return f.link, nil
}

func (f *fakeState) ReadRecords(context.Context, domain.VaultID) ([]transfer.FileRecord, error) {
	return slices.Clone(f.records), nil
}

// fakeStore fails the reads of the names in readErr and the deletes of the names in deleteErr.
type fakeStore struct {
	ports.Store
	files     map[string][]byte
	readErr   map[string]error
	deleteErr map[string]error
	deleted   []string
}

func (f *fakeStore) Read(_ context.Context, name string) ([]byte, error) {
	if err, isSet := f.readErr[name]; isSet {
		return nil, err
	}
	content, isFound := f.files[name]
	if !isFound {
		return nil, host.ErrNotExist
	}
	return slices.Clone(content), nil
}

func (f *fakeStore) Write(_ context.Context, name string, content []byte) error {
	f.files[name] = slices.Clone(content)
	return nil
}

func (f *fakeStore) Append(_ context.Context, name string, content []byte) error {
	f.files[name] = append(f.files[name], content...)
	return nil
}

func (f *fakeStore) Delete(_ context.Context, name string) error {
	f.deleted = append(f.deleted, name)
	if err, isSet := f.deleteErr[name]; isSet {
		return err
	}
	delete(f.files, name)
	return nil
}

type fakeAbsent struct {
	ports.Absent
	listed  []host.AbsentFile
	fillErr error
	store   *fakeStore
	filled  map[string][]byte
}

func (f *fakeAbsent) ListAbsentFiles(context.Context) ([]host.AbsentFile, error) {
	return slices.Clone(f.listed), nil
}

func (f *fakeAbsent) FillFile(_ context.Context, path, storeName string) error {
	if f.fillErr != nil {
		return f.fillErr
	}
	f.filled[path] = slices.Clone(f.store.files[storeName])
	return nil
}

type fakeHost struct {
	ports.Host
	files  *receivetest.Files
	absent *fakeAbsent
	store  *fakeStore
}

func (f *fakeHost) GetFiles(domain.VaultID) ports.Files   { return f.files }
func (f *fakeHost) GetAbsent(domain.VaultID) ports.Absent { return f.absent }
func (f *fakeHost) Store(domain.VaultID) ports.Store      { return f.store }

type fakeStager struct {
	stagedName  string
	execCalls   int
	forgetCalls int
}

func (f *fakeStager) Execute(context.Context, transfer.DownloadInput) (string, error) {
	f.execCalls++
	return f.stagedName, nil
}

func (f *fakeStager) Forget(context.Context, domain.VaultID, []byte) error {
	f.forgetCalls++
	return nil
}

func (f *fakeStager) Hold(domain.VaultID, string) func() { return func() {} }

// fakeBlobs serves the blob from data and records where each stream starts. The first stream ends at breakAt with
// breakErr and closes with closeErr; with isCut every stream ends at breakAt. The first open fails with openErr.
type fakeBlobs struct {
	ports.BlobReader
	data     []byte
	breakAt  int
	breakErr error
	isCut    bool
	closeErr error
	opens    []int64
	openErr  error
}

func (f *fakeBlobs) OpenBlob(_ context.Context, _, _ []byte, from int64) (io.ReadCloser, error) {
	f.opens = append(f.opens, from)
	if len(f.opens) == 1 && f.openErr != nil {
		return nil, f.openErr
	}
	isBroken := len(f.opens) == 1 && f.breakErr != nil
	if !f.isCut && !isBroken {
		return io.NopCloser(bytes.NewReader(f.data[from:])), nil
	}
	rest := bytes.NewReader(f.data[from:f.breakAt])
	if !isBroken {
		return io.NopCloser(rest), nil
	}
	return &brokenBody{Reader: io.MultiReader(rest, &failedReader{err: f.breakErr}), err: f.closeErr}, nil
}

type failedReader struct{ err error }

func (r *failedReader) Read([]byte) (int, error) { return 0, r.err }

type brokenBody struct {
	io.Reader
	err error
}

func (b *brokenBody) Close() error { return b.err }

type fillHarness struct {
	fileID  []byte
	blobID  []byte
	fileKey [32]byte
	head    *fakeHead
	state   *fakeState
	store   *fakeStore
	absent  *fakeAbsent
	files   *receivetest.Files
	stager  *fakeStager
	blobs   *fakeBlobs
}

func newFillHarness(path string, plain []byte) *fillHarness {
	remoteID, fileID, blobID := bytes.Repeat([]byte{0x33}, 16), bytes.Repeat([]byte{0x44}, 16), bytes.Repeat([]byte{0x55}, 16)
	fileKey := [32]byte(bytes.Repeat([]byte{0x70}, 32))
	sum := sha256.Sum256(plain)
	store := &fakeStore{files: map[string][]byte{}, readErr: map[string]error{}, deleteErr: map[string]error{}}
	return &fillHarness{
		fileID: fileID, blobID: blobID, fileKey: fileKey, store: store,
		head: &fakeHead{
			rev:  &note.Revision{VaultID: remoteID, FileID: fileID, BlobID: blobID, BlobHash: sum[:], BlobSize: uint64(len(plain)), FileVersion: 1},
			meta: note.Meta{Path: path, Size: int64(len(plain)), Hash: note.Hash(plain), Key: fileKey[:], Kind: note.KindBinary},
		},
		state: &fakeState{
			link:    vaultlink.Link{RemoteVaultID: hex.EncodeToString(remoteID), SealedKey: bytes.Repeat([]byte{0x10}, 32)},
			records: []transfer.FileRecord{{FileID: fileID, Path: path}},
		},
		absent: &fakeAbsent{
			listed: []host.AbsentFile{{Path: path, Size: int64(len(plain)), Hash: note.Hash(plain)}}, store: store, filled: map[string][]byte{},
		},
		files:  &receivetest.Files{Data: map[string][]byte{}, Stats: map[string]domain.FileStat{}},
		stager: &fakeStager{stagedName: note.GetStoredName(fileID)},
		blobs:  &fakeBlobs{data: slices.Clone(plain)},
	}
}

func (h *fillHarness) fill(t *testing.T, path string) (*fillCount, error) {
	t.Helper()
	count := &fillCount{}
	use := NewFill(Deps{
		Stage: h.stager, Opener: &receivetest.BlobOpener{}, Blobs: h.blobs, Crypto: &receivetest.Crypto{},
		Host: &fakeHost{files: h.files, absent: h.absent, store: h.store}, State: h.state, Head: h.head,
	})
	return count, use.Execute(t.Context(), count, testVault, path)
}

func (h *fillHarness) recordWithHead(path string, plain []byte) transfer.FileRecord {
	sum := sha256.Sum256(plain)
	return transfer.FileRecord{
		FileID: h.fileID, Path: path, BaseHash: note.Hash(plain), BlobID: h.blobID, BlobHash: sum[:], BlobSize: uint64(len(plain)),
		SealedKey: slices.Clone(h.fileKey[:]), Size: int64(len(plain)), Kind: note.KindBinary, Version: 1,
	}
}
