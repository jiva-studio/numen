package download

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"slices"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const (
	unitVault      domain.VaultID = "vault-a"
	unitOtherVault domain.VaultID = "vault-b"
)

var (
	errUnitNetwork   = errors.New("network failure")
	errUnitStoreList = errors.New("store list failure")
	errUnitStoreDel  = errors.New("store delete failure")
	errUnitStoreApp  = errors.New("store append failure")
	errUnitReadEnt   = errors.New("read downloads failure")
	errUnitWriteEnt  = errors.New("write downloads failure")
	errUnitAbsent    = errors.New("list absent failure")
	errUnitRecords   = errors.New("read records failure")
	errUnitClose     = errors.New("body close failure")
	errUnitHashWrite = errors.New("digest write failure")
	errUnitHashSave  = errors.New("digest save failure")
	errUnitHashRest  = errors.New("digest restore failure")
	errUnitDecode    = errors.New("decode failure")
)

type fakeAppendCall struct {
	name   string
	length int
}

type fakeStore struct {
	files       map[string][]byte
	appendCalls []fakeAppendCall
	deleteCalls []string
	listErr     error
	deleteErr   map[string]error
	deleteAny   error
	appendErr   error
	appendErrAt int
	appendCount int
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		files:     map[string][]byte{},
		deleteErr: map[string]error{},
	}
}

func (s *fakeStore) Read(_ context.Context, name string) ([]byte, error) {
	data, ok := s.files[name]
	if !ok {
		return nil, host.ErrNotExist
	}
	return slices.Clone(data), nil
}

func (s *fakeStore) Write(_ context.Context, name string, content []byte) error {
	s.files[name] = slices.Clone(content)
	return nil
}

func (s *fakeStore) Append(_ context.Context, name string, content []byte) error {
	s.appendCount++
	s.appendCalls = append(s.appendCalls, fakeAppendCall{name: name, length: len(content)})
	if s.appendErr != nil && (s.appendErrAt == 0 || s.appendCount == s.appendErrAt) {
		return s.appendErr
	}
	s.files[name] = append(s.files[name], content...)
	return nil
}

func (s *fakeStore) List(_ context.Context) ([]host.StoreFile, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	names := make([]string, 0, len(s.files))
	for name := range s.files {
		names = append(names, name)
	}
	slices.Sort(names)
	out := make([]host.StoreFile, len(names))
	for i, name := range names {
		out[i] = host.StoreFile{Name: name, Size: int64(len(s.files[name]))}
	}
	return out, nil
}

func (s *fakeStore) Delete(_ context.Context, name string) error {
	s.deleteCalls = append(s.deleteCalls, name)
	if err, ok := s.deleteErr[name]; ok {
		return err
	}
	if s.deleteAny != nil {
		return s.deleteAny
	}
	delete(s.files, name)
	return nil
}

type fakeAbsent struct {
	files     []host.AbsentFile
	listErr   error
	listCalls int
	onList    func()
}

func (a *fakeAbsent) PutAbsentFiles(_ context.Context, files []host.AbsentFile) error {
	a.files = slices.Clone(files)
	return nil
}

func (a *fakeAbsent) ListAbsentFiles(_ context.Context) ([]host.AbsentFile, error) {
	a.listCalls++
	if a.onList != nil {
		a.onList()
	}
	if a.listErr != nil {
		return nil, a.listErr
	}
	return slices.Clone(a.files), nil
}

func (a *fakeAbsent) FillFile(_ context.Context, _, _ string) error  { return nil }
func (a *fakeAbsent) EvictFile(_ context.Context, _, _ string) error { return nil }

func (a *fakeAbsent) CompleteAbsentFiles(context.Context, time.Time) error { return nil }

type fakeHost struct {
	stores  map[domain.VaultID]*fakeStore
	absents map[domain.VaultID]*fakeAbsent
}

func newFakeHost() *fakeHost {
	return &fakeHost{
		stores:  map[domain.VaultID]*fakeStore{},
		absents: map[domain.VaultID]*fakeAbsent{},
	}
}

func (h *fakeHost) storeFor(id domain.VaultID) *fakeStore {
	if h.stores[id] == nil {
		h.stores[id] = newFakeStore()
	}
	return h.stores[id]
}

func (h *fakeHost) absentFor(id domain.VaultID) *fakeAbsent {
	if h.absents[id] == nil {
		h.absents[id] = &fakeAbsent{}
	}
	return h.absents[id]
}

func (h *fakeHost) GetVaults(_ context.Context) ([]domain.Vault, error) { return nil, nil }
func (h *fakeHost) GetFiles(_ domain.VaultID) ports.Files               { return nil }
func (h *fakeHost) GetAbsent(id domain.VaultID) ports.Absent            { return h.absentFor(id) }
func (h *fakeHost) GetTransfers(_ domain.VaultID) ports.Transfers       { return nil }
func (h *fakeHost) Store(id domain.VaultID) ports.Store                 { return h.storeFor(id) }

type fakeEntries struct {
	byVault    map[domain.VaultID][]transfer.DownloadEntry
	readErr    error
	writeErr   error
	writeCalls int
	written    [][]transfer.DownloadEntry
}

func newFakeEntries() *fakeEntries {
	return &fakeEntries{byVault: map[domain.VaultID][]transfer.DownloadEntry{}}
}

func (e *fakeEntries) ReadDownloads(_ context.Context, id domain.VaultID) ([]transfer.DownloadEntry, error) {
	if e.readErr != nil {
		return nil, e.readErr
	}
	return slices.Clone(e.byVault[id]), nil
}

func (e *fakeEntries) WriteDownloads(_ context.Context, id domain.VaultID, entries []transfer.DownloadEntry) error {
	e.writeCalls++
	cloned := slices.Clone(entries)
	e.written = append(e.written, cloned)
	if e.writeErr != nil {
		return e.writeErr
	}
	e.byVault[id] = cloned
	return nil
}

type fakeRecords struct {
	byVault   map[domain.VaultID][]transfer.FileRecord
	readErr   error
	readCalls int
}

func newFakeRecords() *fakeRecords {
	return &fakeRecords{byVault: map[domain.VaultID][]transfer.FileRecord{}}
}

func (r *fakeRecords) ReadRecords(_ context.Context, id domain.VaultID) ([]transfer.FileRecord, error) {
	r.readCalls++
	if r.readErr != nil {
		return nil, r.readErr
	}
	return slices.Clone(r.byVault[id]), nil
}

func (r *fakeRecords) WriteRecords(_ context.Context, id domain.VaultID, records []transfer.FileRecord) error {
	r.byVault[id] = slices.Clone(records)
	return nil
}

type fakeReadCloser struct {
	data     []byte
	offset   int
	closeErr error
	closed   bool
}

func (r *fakeReadCloser) Read(p []byte) (int, error) {
	if r.offset < len(r.data) {
		n := copy(p, r.data[r.offset:])
		r.offset += n
		return n, nil
	}
	return 0, io.EOF
}

func (r *fakeReadCloser) Close() error {
	r.closed = true
	return r.closeErr
}

type fakeBlobReader struct {
	getBlobData   []byte
	getBlobErr    error
	onGetBlob     func(vault, blob []byte)
	getBlobCalls  int
	lastGetVault  []byte
	lastGetBlob   []byte
	lastGetRange  [2]int64
	openBody      io.ReadCloser
	openErr       error
	openCalls     int
	lastOpenVault []byte
	lastOpenBlob  []byte
	lastOpenFrom  int64
}

func (b *fakeBlobReader) GetBlobPart(_ context.Context, vault, blob []byte, from, size int64) ([]byte, error) {
	b.getBlobCalls++
	b.lastGetVault = slices.Clone(vault)
	b.lastGetBlob = slices.Clone(blob)
	b.lastGetRange = [2]int64{from, size}
	if b.onGetBlob != nil {
		b.onGetBlob(vault, blob)
	}
	if b.getBlobErr != nil {
		return nil, b.getBlobErr
	}
	return slices.Clone(b.getBlobData), nil
}

func (b *fakeBlobReader) OpenBlob(_ context.Context, vault, blob []byte, from int64) (io.ReadCloser, error) {
	b.openCalls++
	b.lastOpenVault = slices.Clone(vault)
	b.lastOpenBlob = slices.Clone(blob)
	b.lastOpenFrom = from
	if b.openErr != nil {
		return nil, b.openErr
	}
	return b.openBody, nil
}

type fakeDigest struct {
	buf        []byte
	writeErr   error
	saveErr    error
	restoreErr error
	writes     [][]byte
}

func (d *fakeDigest) Write(p []byte) (int, error) {
	d.writes = append(d.writes, slices.Clone(p))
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
	if d.saveErr != nil {
		return nil, d.saveErr
	}
	return slices.Clone(d.buf), nil
}

func (d *fakeDigest) Restore(state []byte) error {
	if d.restoreErr != nil {
		return d.restoreErr
	}
	d.buf = slices.Clone(state)
	return nil
}

type fakeDigests struct {
	writeErr   error
	saveErr    error
	restoreErr error
	created    []*fakeDigest
}

func (d *fakeDigests) Create() ports.Digest {
	digest := &fakeDigest{
		writeErr:   d.writeErr,
		saveErr:    d.saveErr,
		restoreErr: d.restoreErr,
	}
	d.created = append(d.created, digest)
	return digest
}

type fakePlainStep struct {
	plain          []byte
	stored         []byte
	readFromSource int
	chunkIndex     uint64
	atBoundary     bool
	err            error
}

type fakePlainBlob struct {
	header     []byte
	sink       io.Writer
	source     io.Reader
	steps      []fakePlainStep
	stepIdx    int
	chunkIndex uint64
	atBoundary bool
}

func (p *fakePlainBlob) Read(buf []byte) (int, error) {
	if p.stepIdx >= len(p.steps) {
		return 0, io.EOF
	}
	step := p.steps[p.stepIdx]
	p.stepIdx++
	if step.readFromSource > 0 && p.source != nil {
		scratch := make([]byte, step.readFromSource)
		for remaining := step.readFromSource; remaining > 0; {
			n, err := p.source.Read(scratch[:remaining])
			remaining -= n
			if err != nil {
				break
			}
		}
	}
	if len(step.stored) > 0 && p.sink != nil {
		if _, err := p.sink.Write(step.stored); err != nil {
			return 0, err
		}
	}
	n := copy(buf, step.plain)
	p.chunkIndex = step.chunkIndex
	p.atBoundary = step.atBoundary
	return n, step.err
}

func (p *fakePlainBlob) GetHeader() []byte         { return slices.Clone(p.header) }
func (p *fakePlainBlob) GetChunkIndex() uint64     { return p.chunkIndex }
func (p *fakePlainBlob) IsAtChunkBoundary() bool   { return p.atBoundary }
func (p *fakePlainBlob) SetStoredSink(w io.Writer) { p.sink = w }

type fakeDecoder struct {
	openPlain           []byte
	openErr             error
	openCalls           int
	lastOpenKey         [32]byte
	lastOpenFileID      [16]byte
	lastOpenBlob        []byte
	openStreamFn        func(key [32]byte, fileID [16]byte, stored io.Reader) (ports.PlainBlob, error)
	openStreamFromFn    func(key [32]byte, fileID [16]byte, header []byte, nextChunk uint64, plainSize int64, stored io.Reader) (ports.PlainBlob, error)
	offsetsFn           func(header []byte, nextChunk uint64) (int64, int64, bool)
	openStreamCalls     int
	openStreamFromCalls int
	lastFromHeader      []byte
	lastFromNextChunk   uint64
	lastFromPlainSize   int64
}

func (d *fakeDecoder) Open(key [32]byte, fileID [16]byte, blob []byte) ([]byte, error) {
	d.openCalls++
	d.lastOpenKey = key
	d.lastOpenFileID = fileID
	d.lastOpenBlob = slices.Clone(blob)
	if d.openErr != nil {
		return nil, d.openErr
	}
	return slices.Clone(d.openPlain), nil
}

func (d *fakeDecoder) OpenStream(key [32]byte, fileID [16]byte, stored io.Reader) (ports.PlainBlob, error) {
	d.openStreamCalls++
	if d.openStreamFn != nil {
		return d.openStreamFn(key, fileID, stored)
	}
	return nil, errUnitDecode
}

func (d *fakeDecoder) OpenStreamFrom(key [32]byte, fileID [16]byte, header []byte, nextChunk uint64, plainSize int64, stored io.Reader) (ports.PlainBlob, error) {
	d.openStreamFromCalls++
	d.lastFromHeader = slices.Clone(header)
	d.lastFromNextChunk = nextChunk
	d.lastFromPlainSize = plainSize
	if d.openStreamFromFn != nil {
		return d.openStreamFromFn(key, fileID, header, nextChunk, plainSize, stored)
	}
	return nil, errUnitDecode
}

func (d *fakeDecoder) GetBlobOffsets(header []byte, nextChunk uint64) (int64, int64, bool) {
	if d.offsetsFn != nil {
		return d.offsetsFn(header, nextChunk)
	}
	return 0, 0, true
}

type unitHarness struct {
	use     *DownloadFile
	blobs   *fakeBlobReader
	cipher  *fakeDecoder
	entries *fakeEntries
	records *fakeRecords
	host    *fakeHost
	digests *fakeDigests
}

func newUnitHarness() *unitHarness {
	blobs := &fakeBlobReader{}
	cipher := &fakeDecoder{}
	entries := newFakeEntries()
	records := newFakeRecords()
	hostFake := newFakeHost()
	digests := &fakeDigests{}
	use := NewDownloadFile(Deps{
		Blobs:   blobs,
		Cipher:  cipher,
		Entries: entries,
		Records: records,
		Host:    hostFake,
		Digests: digests,
	})
	return &unitHarness{
		use:     use,
		blobs:   blobs,
		cipher:  cipher,
		entries: entries,
		records: records,
		host:    hostFake,
		digests: digests,
	}
}

func makeFileID(b byte) []byte {
	return bytes.Repeat([]byte{b}, 16)
}

func makeKey(b byte) [32]byte {
	var key [32]byte
	for i := range key {
		key[i] = b
	}
	return key
}

func sha256Bytes(data []byte) []byte {
	sum := sha256.Sum256(data)
	return sum[:]
}

func makeWholeInput(blob, plain []byte) transfer.DownloadInput {
	return transfer.DownloadInput{
		Vault:    unitVault,
		RemoteID: []byte("remote-vault-1"),
		FileID:   makeFileID(0x11),
		Path:     "Papers/Note.pdf",
		BlobID:   []byte("blob-1"),
		BlobHash: sha256Bytes(blob),
		BlobSize: uint64(len(blob)),
		Key:      makeKey(0x22),
		Hash:     note.Hash(plain),
		Size:     int64(len(plain)),
		HeadRev:  []byte("rev-1"),
	}
}
