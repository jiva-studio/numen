package upload

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"slices"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const unitVaultID domain.VaultID = "unit-vault"

type fakeTransfers struct {
	ports.Transfers
	readFn func(ctx context.Context, path string, start, length int64) (host.ByteRange, error)
}

func (f *fakeTransfers) ReadBytes(ctx context.Context, path string, start, length int64) (host.ByteRange, error) {
	return f.readFn(ctx, path, start, length)
}

type fakeHost struct {
	ports.Host
	transfers ports.Transfers
	lastVault domain.VaultID
}

func (f *fakeHost) GetTransfers(id domain.VaultID) ports.Transfers {
	f.lastVault = id
	return f.transfers
}

type fakeStoredBlob struct {
	storedSize int64
	readFn     func(p []byte, offset int64, plain io.ReaderAt) (int, error)
}

func (f *fakeStoredBlob) GetStoredSize() int64 { return f.storedSize }

func (f *fakeStoredBlob) ReadStoredAt(p []byte, offset int64, plain io.ReaderAt) (int, error) {
	if f.readFn != nil {
		return f.readFn(p, offset, plain)
	}
	return plain.ReadAt(p, offset)
}

type fakeBlobEncoder struct {
	saltErr          error
	sealer           ports.StoredBlob
	sealerErr        error
	sealErr          error
	sealCalls        int
	lastCompressible bool
	lastSealKey      [32]byte
	lastSealFileID   [16]byte
	lastSealPlain    []byte
}

func (f *fakeBlobEncoder) Seal(_ io.Reader, key [32]byte, fileID [16]byte, plain []byte, isCompressible bool) ([]byte, error) {
	f.sealCalls++
	f.lastSealKey = key
	f.lastSealFileID = fileID
	f.lastSealPlain = slices.Clone(plain)
	f.lastCompressible = isCompressible
	if f.sealErr != nil {
		return nil, f.sealErr
	}
	return slices.Concat([]byte("sealed:"), plain), nil
}

func (f *fakeBlobEncoder) GenerateSalt(random io.Reader) ([16]byte, error) {
	if f.saltErr != nil {
		return [16]byte{}, f.saltErr
	}
	var out [16]byte
	if _, err := io.ReadFull(random, out[:]); err != nil {
		return [16]byte{}, err
	}
	return out, nil
}

func (f *fakeBlobEncoder) NewSealer(_ [32]byte, _, _ [16]byte, plainSize int64) (ports.StoredBlob, error) {
	if f.sealerErr != nil {
		return nil, f.sealerErr
	}
	if f.sealer != nil {
		return f.sealer, nil
	}
	return &fakeStoredBlob{storedSize: plainSize}, nil
}

type recordedPut struct {
	number int
	body   []byte
	blob   []byte
}

type fakeUploads struct {
	mu              sync.Mutex
	startOut        transfer.Upload
	startErr        error
	startCalls      int
	lastStartVault  []byte
	lastStartSize   int64
	resumeOut       transfer.Upload
	resumeErr       error
	resumeCalls     int
	lastResumeBlob  []byte
	putErr          error
	putErrPart      int
	puts            []recordedPut
	finishErr       error
	finishCalls     int
	abortErr        error
	abortCalls      int
	lastAbortedBlob []byte
}

func (f *fakeUploads) Start(_ context.Context, vault []byte, storedSize int64) (transfer.Upload, error) {
	f.startCalls++
	f.lastStartVault = slices.Clone(vault)
	f.lastStartSize = storedSize
	if f.startErr != nil {
		return transfer.Upload{}, f.startErr
	}
	return f.startOut, nil
}

func (f *fakeUploads) Resume(_ context.Context, _, blob []byte) (transfer.Upload, error) {
	f.resumeCalls++
	f.lastResumeBlob = slices.Clone(blob)
	if f.resumeErr != nil {
		return transfer.Upload{}, f.resumeErr
	}
	return f.resumeOut, nil
}

func (f *fakeUploads) PutPart(_ context.Context, up transfer.Upload, number int, body []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.puts = append(f.puts, recordedPut{number: number, body: slices.Clone(body), blob: slices.Clone(up.Blob)})
	if f.putErr != nil && (f.putErrPart == 0 || number == f.putErrPart) {
		return f.putErr
	}
	return nil
}

func (f *fakeUploads) Finish(_ context.Context, _ transfer.Upload) error {
	f.finishCalls++
	return f.finishErr
}

func (f *fakeUploads) Abort(_ context.Context, up transfer.Upload) error {
	f.abortCalls++
	f.lastAbortedBlob = slices.Clone(up.Blob)
	return f.abortErr
}

type fakeUploadEntries struct {
	entries    []transfer.UploadEntry
	readErr    error
	readErrAt  int
	readCalls  int
	writeErr   error
	writeErrAt int
	writeCalls int
}

func (f *fakeUploadEntries) ReadUploads(_ context.Context, _ domain.VaultID) ([]transfer.UploadEntry, error) {
	f.readCalls++
	if f.readErr != nil && (f.readErrAt == 0 || f.readCalls == f.readErrAt) {
		return nil, f.readErr
	}
	return slices.Clone(f.entries), nil
}

func (f *fakeUploadEntries) WriteUploads(_ context.Context, _ domain.VaultID, entries []transfer.UploadEntry) error {
	f.writeCalls++
	if f.writeErr != nil && (f.writeErrAt == 0 || f.writeCalls == f.writeErrAt) {
		return f.writeErr
	}
	f.entries = slices.Clone(entries)
	return nil
}

type fakeCrypto struct {
	sealErr     error
	openErr     error
	lastSealCtx []byte
	lastOpenCtx []byte
}

func (f *fakeCrypto) SealData(_ context.Context, dataContext, plain []byte) ([]byte, error) {
	f.lastSealCtx = slices.Clone(dataContext)
	if f.sealErr != nil {
		return nil, f.sealErr
	}
	return slices.Concat([]byte("S:"), dataContext, []byte("|"), plain), nil
}

func (f *fakeCrypto) OpenData(_ context.Context, dataContext, sealed []byte) ([]byte, error) {
	f.lastOpenCtx = slices.Clone(dataContext)
	if f.openErr != nil {
		return nil, f.openErr
	}
	prefix := slices.Concat([]byte("S:"), dataContext, []byte("|"))
	if !bytes.HasPrefix(sealed, prefix) {
		return nil, errors.New("unexpected crypto context")
	}
	return slices.Clone(sealed[len(prefix):]), nil
}

type fakeDigest struct {
	buf          []byte
	writeErr     error
	saveErr      error
	restoreErr   error
	saveCalls    int
	restoreCalls int
}

func (d *fakeDigest) Write(p []byte) (int, error) {
	if d.writeErr != nil {
		return 0, d.writeErr
	}
	d.buf = append(d.buf, p...)
	return len(p), nil
}

func (d *fakeDigest) Sum() []byte {
	sum := sha256.Sum256(d.buf)
	return sum[:]
}

func (d *fakeDigest) Save() ([]byte, error) {
	d.saveCalls++
	if d.saveErr != nil {
		return nil, d.saveErr
	}
	return slices.Clone(d.buf), nil
}

func (d *fakeDigest) Restore(state []byte) error {
	d.restoreCalls++
	if d.restoreErr != nil {
		return d.restoreErr
	}
	d.buf = slices.Clone(state)
	return nil
}

// fakeDigests gives next as the digest of the stored bytes. A session makes that digest first and the digest of the
// plain bytes second.
type fakeDigests struct {
	next    *fakeDigest
	created int
}

func (f *fakeDigests) Create() ports.Digest {
	f.created++
	if f.next != nil && f.created%2 == 1 {
		return f.next
	}
	return &fakeDigest{}
}

type seqRandom struct {
	next byte
	err  error
}

func (r *seqRandom) Read(p []byte) (int, error) {
	if r.err != nil {
		return 0, r.err
	}
	for i := range p {
		r.next++
		p[i] = r.next
	}
	return len(p), nil
}

func fixedTime() time.Time {
	return time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
}

func unitFileID(seed byte) []byte {
	id := make([]byte, 16)
	for i := range id {
		id[i] = seed + byte(i)
	}
	return id
}

func unitRemoteID() []byte {
	return []byte{0xaa, 0xbb, 0xcc, 0xdd}
}

func memoryTransfers(data []byte, stat domain.FileStat) *fakeTransfers {
	return &fakeTransfers{
		readFn: func(_ context.Context, _ string, start, length int64) (host.ByteRange, error) {
			if start >= int64(len(data)) {
				return host.ByteRange{Content: nil, Stat: stat}, nil
			}
			end := min(start+length, int64(len(data)))
			return host.ByteRange{Content: slices.Clone(data[start:end]), Stat: stat}, nil
		},
	}
}
