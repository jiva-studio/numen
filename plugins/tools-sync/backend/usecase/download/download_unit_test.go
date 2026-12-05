package download

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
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
}

func (a *fakeAbsent) PutAbsentFiles(_ context.Context, files []host.AbsentFile) error {
	a.files = slices.Clone(files)
	return nil
}

func (a *fakeAbsent) ListAbsentFiles(_ context.Context) ([]host.AbsentFile, error) {
	a.listCalls++
	if a.listErr != nil {
		return nil, a.listErr
	}
	return slices.Clone(a.files), nil
}

func (a *fakeAbsent) FillFile(_ context.Context, _, _ string) error  { return nil }
func (a *fakeAbsent) EvictFile(_ context.Context, _, _ string) error { return nil }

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
	openBody      io.ReadCloser
	openErr       error
	openCalls     int
	lastOpenVault []byte
	lastOpenBlob  []byte
	lastOpenFrom  int64
}

func (b *fakeBlobReader) GetBlob(_ context.Context, vault, blob []byte) ([]byte, error) {
	b.getBlobCalls++
	b.lastGetVault = slices.Clone(vault)
	b.lastGetBlob = slices.Clone(blob)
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

func TestHold_TracksReferenceCountAndReleasesCleanly(t *testing.T) {
	h := newUnitHarness()
	if h.use.isHeld(unitVault, "a.part") {
		t.Fatal("expected unheld file to report false")
	}

	release1 := h.use.Hold(unitVault, "a.part")
	release2 := h.use.Hold(unitVault, "a.part")
	releaseOther := h.use.Hold(unitOtherVault, "a.part")

	if !h.use.isHeld(unitVault, "a.part") {
		t.Fatal("expected held file to report true")
	}
	if h.use.isHeld(unitVault, "b.part") {
		t.Fatal("expected different name to report false")
	}

	release1()
	if !h.use.isHeld(unitVault, "a.part") {
		t.Fatal("expected file to remain held after one of two releases")
	}

	release2()
	if h.use.isHeld(unitVault, "a.part") {
		t.Fatal("expected file to be unheld after all releases")
	}
	if _, exists := h.use.held[unitVault]["a.part"]; exists {
		t.Fatal("expected map entry to be deleted after count reaches zero")
	}
	if !h.use.isHeld(unitOtherVault, "a.part") {
		t.Fatal("expected other vault hold to remain active")
	}

	// Extra release call leaves map clean so a subsequent hold succeeds.
	release2()
	release3 := h.use.Hold(unitVault, "a.part")
	if !h.use.isHeld(unitVault, "a.part") {
		t.Fatal("expected subsequent hold after extra release to be active")
	}
	release3()
	releaseOther()
}

func TestLockEntries_ReusesVaultMutexAndSerializesAccess(t *testing.T) {
	h := newUnitHarness()

	unlock1 := h.use.lockEntries(unitVault)
	firstLock := h.use.vaults[unitVault]

	// Different vault acquires without blocking.
	unlockOther := h.use.lockEntries(unitOtherVault)
	otherLock := h.use.vaults[unitOtherVault]
	if firstLock == otherLock {
		t.Fatal("expected distinct mutexes for distinct vaults")
	}
	unlockOther()

	if firstLock.TryLock() {
		firstLock.Unlock()
		t.Fatal("vault mutex was not locked by lockEntries")
	}

	unlock1()

	if !firstLock.TryLock() {
		t.Fatal("vault mutex was not released by unlock")
	}
	firstLock.Unlock()

	unlock2 := h.use.lockEntries(unitVault)
	if h.use.vaults[unitVault] != firstLock {
		unlock2()
		t.Fatal("expected vault mutex to be reused across calls")
	}
	unlock2()
}

func TestExecute_SelectsWholeOrStreamAtBigFileLimitBoundary(t *testing.T) {
	t.Run("equal_to_limit_uses_whole", func(t *testing.T) {
		h := newUnitHarness()
		blob := []byte("sealed-boundary")
		plain := []byte("plain-boundary")
		h.blobs.getBlobData = blob
		h.cipher.openPlain = plain
		in := makeWholeInput(blob, plain)
		in.BlobSize = note.BigFileLimit

		name, err := h.use.Execute(t.Context(), in)
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if name != note.GetStoredName(in.FileID) {
			t.Fatalf("name = %q, want %q", name, note.GetStoredName(in.FileID))
		}
		if h.blobs.getBlobCalls != 1 || h.blobs.openCalls != 0 {
			t.Fatalf("calls: getBlob=%d openBlob=%d, want 1 and 0", h.blobs.getBlobCalls, h.blobs.openCalls)
		}
	})

	t.Run("above_limit_uses_stream", func(t *testing.T) {
		h := newUnitHarness()
		header := []byte("HDR")
		chunk := []byte("chunk-bytes")
		storedChunk := []byte("enc-chunk")
		body := &fakeReadCloser{data: storedChunk}
		h.blobs.openBody = body
		h.cipher.openStreamFn = func(_ [32]byte, _ [16]byte, r io.Reader) (ports.PlainBlob, error) {
			return &fakePlainBlob{
				header: header,
				source: r,
				steps: []fakePlainStep{
					{plain: chunk, stored: storedChunk, readFromSource: len(storedChunk), chunkIndex: 1, atBoundary: true, err: io.EOF},
				},
			}, nil
		}
		in := transfer.DownloadInput{
			Vault:    unitVault,
			RemoteID: []byte("remote-1"),
			FileID:   makeFileID(0x12),
			Path:     "Videos/Clip.bin",
			BlobID:   []byte("blob-big"),
			BlobHash: sha256Bytes(slices.Concat(header, storedChunk)),
			BlobSize: note.BigFileLimit + 1,
			Key:      makeKey(0x23),
			Hash:     note.Hash(chunk),
			Size:     int64(len(chunk)),
			HeadRev:  []byte("rev-big"),
		}

		name, err := h.use.Execute(t.Context(), in)
		if err != nil {
			t.Fatalf("Execute() error = %v", err)
		}
		if name != note.GetStoredName(in.FileID) {
			t.Fatalf("name = %q, want %q", name, note.GetStoredName(in.FileID))
		}
		if h.blobs.getBlobCalls != 0 || h.blobs.openCalls != 1 {
			t.Fatalf("calls: getBlob=%d openBlob=%d, want 0 and 1", h.blobs.getBlobCalls, h.blobs.openCalls)
		}
	})
}

func TestExecute_ProtectsStagedNameDuringDownloadAndReleasesAfter(t *testing.T) {
	h := newUnitHarness()
	blob := []byte("sealed")
	plain := []byte("plain")
	in := makeWholeInput(blob, plain)
	stagedName := note.GetStoredName(in.FileID)

	var heldDuringCall bool
	h.blobs.getBlobData = blob
	h.blobs.onGetBlob = func(_, _ []byte) {
		heldDuringCall = h.use.isHeld(unitVault, stagedName)
	}
	h.cipher.openPlain = plain

	if _, err := h.use.Execute(t.Context(), in); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if !heldDuringCall {
		t.Fatal("expected staged name to be held while Execute is running")
	}
	if h.use.isHeld(unitVault, stagedName) {
		t.Fatal("expected staged name to be released after Execute returns")
	}
}

func TestExecute_WholeDownloadStagesEmptyExactAndMultiChunkPlaintext(t *testing.T) {
	cases := []struct {
		name           string
		plain          []byte
		wantAppendLens []int
	}{
		{
			name:           "empty",
			plain:          []byte{},
			wantAppendLens: []int{0},
		},
		{
			name:           "exact_stage_size",
			plain:          bytes.Repeat([]byte("a"), stageSize),
			wantAppendLens: []int{stageSize},
		},
		{
			name:           "multi_stage_chunks",
			plain:          append(bytes.Repeat([]byte("b"), 2*stageSize), []byte("tail-17-bytes-end")...),
			wantAppendLens: []int{stageSize, stageSize, 17},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newUnitHarness()
			blob := []byte("sealed-" + tc.name)
			in := makeWholeInput(blob, tc.plain)
			stagedName := note.GetStoredName(in.FileID)
			h.host.storeFor(unitVault).files[stagedName] = []byte("stale-bytes")
			h.blobs.getBlobData = blob
			h.cipher.openPlain = tc.plain

			gotName, err := h.use.Execute(t.Context(), in)
			if err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			if gotName != stagedName {
				t.Fatalf("name = %q, want %q", gotName, stagedName)
			}
			store := h.host.storeFor(unitVault)
			gotBytes, exists := store.files[stagedName]
			if !exists {
				t.Fatal("staged file missing from store")
			}
			if !bytes.Equal(gotBytes, tc.plain) {
				t.Fatalf("staged len = %d, want %d", len(gotBytes), len(tc.plain))
			}
			if len(store.appendCalls) != len(tc.wantAppendLens) {
				t.Fatalf("append calls = %+v, want %d calls", store.appendCalls, len(tc.wantAppendLens))
			}
			for i, wantLen := range tc.wantAppendLens {
				if store.appendCalls[i].name != stagedName || store.appendCalls[i].length != wantLen {
					t.Errorf("append[%d] = %+v, want name=%q len=%d", i, store.appendCalls[i], stagedName, wantLen)
				}
			}
			if !bytes.Equal(h.blobs.lastGetVault, in.RemoteID) || !bytes.Equal(h.blobs.lastGetBlob, in.BlobID) {
				t.Errorf("GetBlob args = (%x, %x), want (%x, %x)", h.blobs.lastGetVault, h.blobs.lastGetBlob, in.RemoteID, in.BlobID)
			}
			if h.cipher.lastOpenKey != in.Key || h.cipher.lastOpenFileID != [16]byte(in.FileID) || !bytes.Equal(h.cipher.lastOpenBlob, blob) {
				t.Errorf("Cipher.Open key/fileID/blob mismatch")
			}
		})
	}
}

func TestExecute_WholeDownloadErrorsAndDiscardBehavior(t *testing.T) {
	otherFileID := makeFileID(0x99)
	otherEntry := transfer.DownloadEntry{FileID: otherFileID, StagedName: note.GetStoredName(otherFileID)}

	t.Run("transient_get_blob_error_preserves_state_and_returns_name", func(t *testing.T) {
		h := newUnitHarness()
		in := makeWholeInput([]byte("b"), []byte("p"))
		stagedName := note.GetStoredName(in.FileID)
		h.host.storeFor(unitVault).files[stagedName] = []byte("existing")
		h.entries.byVault[unitVault] = []transfer.DownloadEntry{{FileID: in.FileID, StagedName: stagedName}, otherEntry}
		h.blobs.getBlobErr = errUnitNetwork

		gotName, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, errUnitNetwork) {
			t.Fatalf("err = %v, want %v", err, errUnitNetwork)
		}
		if gotName != stagedName {
			t.Fatalf("name = %q, want %q", gotName, stagedName)
		}
		if _, ok := h.host.storeFor(unitVault).files[stagedName]; !ok {
			t.Fatal("staged file should not be discarded on transient error")
		}
		if len(h.entries.byVault[unitVault]) != 2 {
			t.Fatalf("entries = %d, want 2", len(h.entries.byVault[unitVault]))
		}
	})

	t.Run("blob_missing_discards_staged_file_and_entry", func(t *testing.T) {
		h := newUnitHarness()
		in := makeWholeInput([]byte("b"), []byte("p"))
		stagedName := note.GetStoredName(in.FileID)
		h.host.storeFor(unitVault).files[stagedName] = []byte("existing")
		h.entries.byVault[unitVault] = []transfer.DownloadEntry{{FileID: in.FileID, StagedName: stagedName}, otherEntry}
		h.blobs.getBlobErr = ErrBlobMissing

		gotName, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, ErrBlobMissing) {
			t.Fatalf("err = %v, want ErrBlobMissing", err)
		}
		if gotName != "" {
			t.Fatalf("name = %q, want empty", gotName)
		}
		if _, ok := h.host.storeFor(unitVault).files[stagedName]; ok {
			t.Fatal("staged file should be deleted on ErrBlobMissing")
		}
		if len(h.entries.byVault[unitVault]) != 1 || !bytes.Equal(h.entries.byVault[unitVault][0].FileID, otherFileID) {
			t.Fatalf("entries = %+v, want only other entry", h.entries.byVault[unitVault])
		}
	})

	t.Run("blob_hash_mismatch_skips_cipher_and_discards", func(t *testing.T) {
		h := newUnitHarness()
		in := makeWholeInput([]byte("b"), []byte("p"))
		in.BlobHash = bytes.Repeat([]byte{0xff}, 32)
		h.blobs.getBlobData = []byte("b")

		gotName, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, ErrIntegrity) {
			t.Fatalf("err = %v, want ErrIntegrity", err)
		}
		if gotName != "" {
			t.Fatalf("name = %q, want empty", gotName)
		}
		if h.cipher.openCalls != 0 {
			t.Fatalf("Cipher.Open calls = %d, want 0", h.cipher.openCalls)
		}
	})

	t.Run("cipher_open_error_returns_integrity_and_discards", func(t *testing.T) {
		h := newUnitHarness()
		blob := []byte("b")
		in := makeWholeInput(blob, []byte("p"))
		h.blobs.getBlobData = blob
		h.cipher.openErr = errUnitDecode

		gotName, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, ErrIntegrity) {
			t.Fatalf("err = %v, want ErrIntegrity", err)
		}
		if gotName != "" {
			t.Fatalf("name = %q, want empty", gotName)
		}
	})

	t.Run("plain_hash_mismatch_returns_integrity_and_discards", func(t *testing.T) {
		h := newUnitHarness()
		blob := []byte("b")
		in := makeWholeInput(blob, []byte("expected"))
		h.blobs.getBlobData = blob
		h.cipher.openPlain = []byte("different")

		gotName, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, ErrIntegrity) {
			t.Fatalf("err = %v, want ErrIntegrity", err)
		}
		if gotName != "" {
			t.Fatalf("name = %q, want empty", gotName)
		}
	})

	t.Run("discard_errors_joined_with_integrity_error", func(t *testing.T) {
		h := newUnitHarness()
		in := makeWholeInput([]byte("b"), []byte("p"))
		in.BlobHash = bytes.Repeat([]byte{0xee}, 32)
		h.blobs.getBlobData = []byte("b")
		h.host.storeFor(unitVault).deleteAny = errUnitStoreDel
		h.entries.writeErr = errUnitWriteEnt

		_, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, ErrIntegrity) || !errors.Is(err, errUnitStoreDel) || !errors.Is(err, errUnitWriteEnt) {
			t.Fatalf("err = %v, want joined ErrIntegrity, deleteErr, writeErr", err)
		}
	})

	t.Run("discard_read_downloads_error_joined_with_blob_missing", func(t *testing.T) {
		h := newUnitHarness()
		in := makeWholeInput([]byte("b"), []byte("p"))
		h.blobs.getBlobErr = ErrBlobMissing
		h.entries.readErr = errUnitReadEnt

		_, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, ErrBlobMissing) || !errors.Is(err, errUnitReadEnt) {
			t.Fatalf("err = %v, want joined ErrBlobMissing and readErr", err)
		}
		if len(h.host.storeFor(unitVault).deleteCalls) != 0 {
			t.Fatalf("deleteCalls = %v, want none when ReadDownloads fails", h.host.storeFor(unitVault).deleteCalls)
		}
	})

	t.Run("store_delete_error_before_append", func(t *testing.T) {
		h := newUnitHarness()
		blob := []byte("b")
		plain := []byte("p")
		in := makeWholeInput(blob, plain)
		h.blobs.getBlobData = blob
		h.cipher.openPlain = plain
		h.host.storeFor(unitVault).deleteAny = errUnitStoreDel

		gotName, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, errUnitStoreDel) {
			t.Fatalf("err = %v, want %v", err, errUnitStoreDel)
		}
		if gotName != note.GetStoredName(in.FileID) {
			t.Fatalf("name = %q, want %q", gotName, note.GetStoredName(in.FileID))
		}
		if len(h.host.storeFor(unitVault).appendCalls) != 0 {
			t.Fatal("expected no Append calls after Delete error")
		}
	})

	t.Run("store_append_error_on_second_chunk", func(t *testing.T) {
		h := newUnitHarness()
		blob := []byte("b")
		plain := bytes.Repeat([]byte("z"), stageSize+10)
		in := makeWholeInput(blob, plain)
		h.blobs.getBlobData = blob
		h.cipher.openPlain = plain
		store := h.host.storeFor(unitVault)
		store.appendErr = errUnitStoreApp
		store.appendErrAt = 2

		gotName, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, errUnitStoreApp) {
			t.Fatalf("err = %v, want %v", err, errUnitStoreApp)
		}
		if gotName != note.GetStoredName(in.FileID) {
			t.Fatalf("name = %q, want %q", gotName, note.GetStoredName(in.FileID))
		}
		if len(store.appendCalls) != 2 {
			t.Fatalf("append calls = %d, want 2", len(store.appendCalls))
		}
	})
}

func TestForget_RemovesEntryOnlyWhenPresent(t *testing.T) {
	fileA := makeFileID(0x01)
	fileB := makeFileID(0x02)

	t.Run("read_error", func(t *testing.T) {
		h := newUnitHarness()
		h.entries.readErr = errUnitReadEnt

		err := h.use.Forget(t.Context(), unitVault, fileA)
		if !errors.Is(err, errUnitReadEnt) {
			t.Fatalf("err = %v, want %v", err, errUnitReadEnt)
		}
		if h.entries.writeCalls != 0 {
			t.Fatalf("writeCalls = %d, want 0", h.entries.writeCalls)
		}
	})

	t.Run("missing_entry_skips_write", func(t *testing.T) {
		h := newUnitHarness()
		h.entries.byVault[unitVault] = []transfer.DownloadEntry{{FileID: fileB}}

		if err := h.use.Forget(t.Context(), unitVault, fileA); err != nil {
			t.Fatalf("Forget() error = %v", err)
		}
		if h.entries.writeCalls != 0 {
			t.Fatalf("writeCalls = %d, want 0", h.entries.writeCalls)
		}
	})

	t.Run("present_entry_removed_and_others_kept", func(t *testing.T) {
		h := newUnitHarness()
		h.entries.byVault[unitVault] = []transfer.DownloadEntry{{FileID: fileA}, {FileID: fileB}}

		if err := h.use.Forget(t.Context(), unitVault, fileA); err != nil {
			t.Fatalf("Forget() error = %v", err)
		}
		if h.entries.writeCalls != 1 {
			t.Fatalf("writeCalls = %d, want 1", h.entries.writeCalls)
		}
		got := h.entries.byVault[unitVault]
		if len(got) != 1 || !bytes.Equal(got[0].FileID, fileB) {
			t.Fatalf("entries = %+v, want only fileB", got)
		}
	})

	t.Run("write_error", func(t *testing.T) {
		h := newUnitHarness()
		h.entries.byVault[unitVault] = []transfer.DownloadEntry{{FileID: fileA}}
		h.entries.writeErr = errUnitWriteEnt

		err := h.use.Forget(t.Context(), unitVault, fileA)
		if !errors.Is(err, errUnitWriteEnt) {
			t.Fatalf("err = %v, want %v", err, errUnitWriteEnt)
		}
	})
}

func TestDiscard_DeletesStagedFileAndRemovesEntry(t *testing.T) {
	fileA := makeFileID(0x0a)
	fileB := makeFileID(0x0b)
	nameA := note.GetStoredName(fileA)

	t.Run("success", func(t *testing.T) {
		h := newUnitHarness()
		h.host.storeFor(unitVault).files[nameA] = []byte("data")
		h.entries.byVault[unitVault] = []transfer.DownloadEntry{{FileID: fileA, StagedName: nameA}, {FileID: fileB}}

		if err := h.use.Discard(t.Context(), unitVault, fileA); err != nil {
			t.Fatalf("Discard() error = %v", err)
		}
		if _, exists := h.host.storeFor(unitVault).files[nameA]; exists {
			t.Fatal("staged file still exists after Discard")
		}
		got := h.entries.byVault[unitVault]
		if len(got) != 1 || !bytes.Equal(got[0].FileID, fileB) {
			t.Fatalf("entries = %+v, want only fileB", got)
		}
	})

	t.Run("read_error_stops_before_delete", func(t *testing.T) {
		h := newUnitHarness()
		h.entries.readErr = errUnitReadEnt

		err := h.use.Discard(t.Context(), unitVault, fileA)
		if !errors.Is(err, errUnitReadEnt) {
			t.Fatalf("err = %v, want %v", err, errUnitReadEnt)
		}
		if len(h.host.storeFor(unitVault).deleteCalls) != 0 {
			t.Fatal("expected no Delete call when ReadDownloads fails")
		}
	})

	t.Run("joins_delete_and_write_errors", func(t *testing.T) {
		h := newUnitHarness()
		h.host.storeFor(unitVault).deleteAny = errUnitStoreDel
		h.entries.writeErr = errUnitWriteEnt

		err := h.use.Discard(t.Context(), unitVault, fileA)
		if !errors.Is(err, errUnitStoreDel) || !errors.Is(err, errUnitWriteEnt) {
			t.Fatalf("err = %v, want both delete and write errors", err)
		}
	})
}

func TestSweep_CleansUnnamedStagedAndUnkeptFetchFiles(t *testing.T) {
	t.Run("list_error", func(t *testing.T) {
		h := newUnitHarness()
		h.host.storeFor(unitVault).listErr = errUnitStoreList

		if err := h.use.Sweep(t.Context(), unitVault); !errors.Is(err, errUnitStoreList) {
			t.Fatalf("err = %v, want %v", err, errUnitStoreList)
		}
	})

	t.Run("read_downloads_error", func(t *testing.T) {
		h := newUnitHarness()
		h.entries.readErr = errUnitReadEnt

		if err := h.use.Sweep(t.Context(), unitVault); !errors.Is(err, errUnitReadEnt) {
			t.Fatalf("err = %v, want %v", err, errUnitReadEnt)
		}
	})

	t.Run("no_fetch_files_skips_absent_and_records_lookup", func(t *testing.T) {
		h := newUnitHarness()
		store := h.host.storeFor(unitVault)
		store.files["named.part"] = []byte("1")
		store.files["orphan.part"] = []byte("2")
		store.files["held.part"] = []byte("3")
		store.files["notes.json"] = []byte("{}")
		h.entries.byVault[unitVault] = []transfer.DownloadEntry{{FileID: makeFileID(1), StagedName: "named.part"}}
		release := h.use.Hold(unitVault, "held.part")
		defer release()

		if err := h.use.Sweep(t.Context(), unitVault); err != nil {
			t.Fatalf("Sweep() error = %v", err)
		}
		if h.host.absentFor(unitVault).listCalls != 0 || h.records.readCalls != 0 {
			t.Fatalf("unexpected lookups: absent=%d records=%d", h.host.absentFor(unitVault).listCalls, h.records.readCalls)
		}
		if _, ok := store.files["orphan.part"]; ok {
			t.Error("expected orphan.part to be deleted")
		}
		for _, kept := range []string{"named.part", "held.part", "notes.json"} {
			if _, ok := store.files[kept]; !ok {
				t.Errorf("expected %s to be kept", kept)
			}
		}
	})

	t.Run("fetch_files_kept_only_when_absent_record_matches_or_held", func(t *testing.T) {
		h := newUnitHarness()
		store := h.host.storeFor(unitVault)
		keptBlob := []byte{0xaa, 0xbb}
		presentBlob := []byte{0xcc, 0xdd}
		keptFetch := note.GetFetchPartName(keptBlob)
		presentFetch := note.GetFetchPartName(presentBlob)
		plainFetch := note.GetFetchPlainName(makeFileID(0x55))
		heldFetch := "fetch-held.part"

		store.files[keptFetch] = []byte("partial-absent")
		store.files[presentFetch] = []byte("partial-present")
		store.files[plainFetch] = []byte("plain-leftover")
		store.files[heldFetch] = []byte("in-flight")
		h.host.absentFor(unitVault).files = []host.AbsentFile{{Path: "Books/Kept.pdf"}}
		h.records.byVault[unitVault] = []transfer.FileRecord{
			{Path: "Books/Kept.pdf", BlobID: keptBlob},
			{Path: "Books/Present.pdf", BlobID: presentBlob},
		}
		release := h.use.Hold(unitVault, heldFetch)
		defer release()

		if err := h.use.Sweep(t.Context(), unitVault); err != nil {
			t.Fatalf("Sweep() error = %v", err)
		}
		for _, kept := range []string{keptFetch, heldFetch} {
			if _, ok := store.files[kept]; !ok {
				t.Errorf("expected %s to be kept", kept)
			}
		}
		for _, removed := range []string{presentFetch, plainFetch} {
			if _, ok := store.files[removed]; ok {
				t.Errorf("expected %s to be deleted", removed)
			}
		}
	})

	t.Run("absent_lookup_error_keeps_fetch_files_but_deletes_orphan_part", func(t *testing.T) {
		h := newUnitHarness()
		store := h.host.storeFor(unitVault)
		store.files["orphan.part"] = []byte("1")
		store.files["fetch-abcd.part"] = []byte("2")
		h.host.absentFor(unitVault).listErr = errUnitAbsent

		err := h.use.Sweep(t.Context(), unitVault)
		if !errors.Is(err, errUnitAbsent) {
			t.Fatalf("err = %v, want %v", err, errUnitAbsent)
		}
		if _, ok := store.files["orphan.part"]; ok {
			t.Error("expected orphan.part to still be deleted")
		}
		if _, ok := store.files["fetch-abcd.part"]; !ok {
			t.Error("expected fetch-abcd.part to be kept when absent list fails")
		}
	})

	t.Run("records_lookup_error_keeps_fetch_files_but_deletes_orphan_part", func(t *testing.T) {
		h := newUnitHarness()
		store := h.host.storeFor(unitVault)
		store.files["orphan.part"] = []byte("1")
		store.files["fetch-abcd.part"] = []byte("2")
		h.records.readErr = errUnitRecords

		err := h.use.Sweep(t.Context(), unitVault)
		if !errors.Is(err, errUnitRecords) {
			t.Fatalf("err = %v, want %v", err, errUnitRecords)
		}
		if _, ok := store.files["orphan.part"]; ok {
			t.Error("expected orphan.part to still be deleted")
		}
		if _, ok := store.files["fetch-abcd.part"]; !ok {
			t.Error("expected fetch-abcd.part to be kept when records read fails")
		}
	})

	t.Run("delete_error_joins_and_continues", func(t *testing.T) {
		h := newUnitHarness()
		store := h.host.storeFor(unitVault)
		store.files["a.part"] = []byte("1")
		store.files["b.part"] = []byte("2")
		store.deleteErr["a.part"] = errUnitStoreDel

		err := h.use.Sweep(t.Context(), unitVault)
		if !errors.Is(err, errUnitStoreDel) {
			t.Fatalf("err = %v, want %v", err, errUnitStoreDel)
		}
		if _, ok := store.files["b.part"]; ok {
			t.Error("expected b.part to be deleted even when a.part delete fails")
		}
	})
}

type scriptedReader struct {
	reads []struct {
		data []byte
		err  error
	}
	idx int
}

func (r *scriptedReader) Read(p []byte) (int, error) {
	if r.idx >= len(r.reads) {
		return 0, io.EOF
	}
	cur := r.reads[r.idx]
	r.idx++
	return copy(p, cur.data), cur.err
}

func TestByteCounter_TracksBytesAndEndedFlag(t *testing.T) {
	src := &scriptedReader{
		reads: []struct {
			data []byte
			err  error
		}{
			{data: []byte("abc"), err: nil},
			{data: []byte("de"), err: io.EOF},
			{data: []byte("f"), err: nil},
		},
	}
	counter := &byteCounter{source: src, want: 10}
	buf := make([]byte, 8)

	n, err := counter.Read(buf)
	if n != 3 || err != nil || counter.count != 3 || counter.isEnded {
		t.Fatalf("after read 1: n=%d err=%v count=%d ended=%v", n, err, counter.count, counter.isEnded)
	}
	n, err = counter.Read(buf)
	if n != 2 || !errors.Is(err, io.EOF) || counter.count != 5 || !counter.isEnded {
		t.Fatalf("after read 2: n=%d err=%v count=%d ended=%v", n, err, counter.count, counter.isEnded)
	}
	n, err = counter.Read(buf)
	if n != 1 || err != nil || counter.count != 6 || !counter.isEnded {
		t.Fatalf("after read 3: n=%d err=%v count=%d ended=%v (isEnded must stay true)", n, err, counter.count, counter.isEnded)
	}
}

func makeStreamInput(fileID, blobID, blobHash []byte, blobSize uint64, plainSize int64, plainHash string) transfer.DownloadInput {
	return transfer.DownloadInput{
		Vault:    unitVault,
		RemoteID: []byte("remote-stream"),
		FileID:   fileID,
		Path:     "Videos/Stream.bin",
		BlobID:   blobID,
		BlobHash: blobHash,
		BlobSize: blobSize,
		Key:      makeKey(0x33),
		Hash:     plainHash,
		Size:     plainSize,
		HeadRev:  []byte("rev-stream"),
	}
}

func TestStageStream_FreshDownloadWritesHeaderChunksAndVerifiesIntegrity(t *testing.T) {
	h := newUnitHarness()
	fileID := makeFileID(0x21)
	otherFileID := makeFileID(0x22)
	stagedName := note.GetStoredName(fileID)
	header := []byte("STREAM-HDR")
	part1 := []byte("part-one-")
	part2 := []byte("part-two-")
	part3 := []byte("part-three")
	fullPlain := slices.Concat(part1, part2, part3)
	stored1 := []byte("enc-1")
	stored2 := []byte("enc-2")
	stored3 := []byte("enc-3")
	allStored := slices.Concat(header, stored1, stored2, stored3)

	h.host.storeFor(unitVault).files[stagedName] = []byte("stale-file")
	h.entries.byVault[unitVault] = []transfer.DownloadEntry{{FileID: otherFileID, StagedName: note.GetStoredName(otherFileID)}}

	body := &fakeReadCloser{data: allStored}
	h.blobs.openBody = body
	h.cipher.openStreamFn = func(_ [32]byte, _ [16]byte, r io.Reader) (ports.PlainBlob, error) {
		return &fakePlainBlob{
			header: header,
			source: r,
			steps: []fakePlainStep{
				{plain: nil, err: nil},
				{plain: part1, stored: stored1, readFromSource: len(stored1), chunkIndex: 0, atBoundary: false, err: nil},
				{plain: part2, stored: stored2, readFromSource: len(stored2), chunkIndex: 1, atBoundary: true, err: nil},
				{plain: part3, stored: stored3, readFromSource: len(stored3), chunkIndex: 2, atBoundary: true, err: io.EOF},
			},
		}, nil
	}

	in := makeStreamInput(fileID, []byte("blob-s1"), sha256Bytes(allStored), note.BigFileLimit+100, int64(len(fullPlain)), note.Hash(fullPlain))
	gotName, err := h.use.Execute(t.Context(), in)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if gotName != stagedName {
		t.Fatalf("name = %q, want %q", gotName, stagedName)
	}
	if !body.closed {
		t.Fatal("expected stream body to be closed")
	}
	if h.blobs.lastOpenFrom != 0 || !bytes.Equal(h.blobs.lastOpenVault, in.RemoteID) || !bytes.Equal(h.blobs.lastOpenBlob, in.BlobID) ||
		h.cipher.openStreamCalls != 1 || h.cipher.openStreamFromCalls != 0 {
		t.Fatalf("openFrom=%d openStream=%d openStreamFrom=%d", h.blobs.lastOpenFrom, h.cipher.openStreamCalls, h.cipher.openStreamFromCalls)
	}
	if got := h.host.storeFor(unitVault).files[stagedName]; !bytes.Equal(got, fullPlain) {
		t.Fatalf("staged bytes = %q, want %q", got, fullPlain)
	}
	// Verify empty read (n == 0, err == nil) did not append, only the 3 non-empty parts did.
	if len(h.host.storeFor(unitVault).appendCalls) != 3 {
		t.Fatalf("appendCalls = %+v, want 3", h.host.storeFor(unitVault).appendCalls)
	}
	// Verify only chunk boundaries triggered WriteDownloads (2 boundary steps).
	if h.entries.writeCalls != 2 {
		t.Fatalf("writeCalls = %d, want 2", h.entries.writeCalls)
	}
	entries := h.entries.byVault[unitVault]
	if len(entries) != 2 {
		t.Fatalf("entries len = %d, want 2 (other + current)", len(entries))
	}
	saved := entries[1]
	if !bytes.Equal(saved.FileID, fileID) || saved.Path != in.Path || !bytes.Equal(saved.BlobID, in.BlobID) ||
		!bytes.Equal(saved.Header, header) || saved.NextChunk != 2 || !bytes.Equal(saved.StoredHashState, allStored) ||
		saved.StagedName != stagedName || saved.MetaHash != in.Hash || !bytes.Equal(saved.HeadRev, in.HeadRev) {
		t.Fatalf("saved entry = %+v, fields mismatch", saved)
	}
}

func TestStageStream_ResumesFromUsableDownloadEntry(t *testing.T) {
	h := newUnitHarness()
	fileID := makeFileID(0x31)
	stagedName := note.GetStoredName(fileID)
	header := []byte("HDR-RESUME")
	prefixPlain := []byte("prefix-plain")
	suffixPlain := []byte("suffix-plain")
	fullPlain := slices.Concat(prefixPlain, suffixPlain)
	prefixStored := slices.Concat(header, []byte("enc-prefix"))
	suffixStored := []byte("enc-suffix")
	allStored := slices.Concat(prefixStored, suffixStored)

	h.host.storeFor(unitVault).files[stagedName] = slices.Clone(prefixPlain)
	keptHeader := slices.Clone(header)
	h.entries.byVault[unitVault] = []transfer.DownloadEntry{{
		FileID:          fileID,
		Path:            "Videos/Stream.bin",
		BlobID:          []byte("blob-res"),
		Header:          keptHeader,
		NextChunk:       1,
		StoredHashState: slices.Clone(prefixStored),
		StagedName:      stagedName,
		MetaHash:        note.Hash(fullPlain),
		HeadRev:         []byte("rev-stream"),
	}}

	storedOffset := int64(len(prefixStored))
	plainOffset := int64(len(prefixPlain))
	h.cipher.offsetsFn = func(hdr []byte, nextChunk uint64) (int64, int64, bool) {
		if bytes.Equal(hdr, header) && nextChunk == 1 {
			return storedOffset, plainOffset, true
		}
		return 0, 0, false
	}

	body := &fakeReadCloser{data: suffixStored}
	h.blobs.openBody = body
	h.cipher.openStreamFromFn = func(_ [32]byte, _ [16]byte, _ []byte, _ uint64, _ int64, r io.Reader) (ports.PlainBlob, error) {
		// Mutate keptHeader to ensure restore cloned the header slice.
		keptHeader[0] = 'X'
		return &fakePlainBlob{
			header: header,
			source: r,
			steps: []fakePlainStep{
				{plain: suffixPlain, stored: suffixStored, readFromSource: len(suffixStored), chunkIndex: 2, atBoundary: true, err: io.EOF},
			},
		}, nil
	}

	in := makeStreamInput(fileID, []byte("blob-res"), sha256Bytes(allStored), note.BigFileLimit+100, int64(len(fullPlain)), note.Hash(fullPlain))
	gotName, err := h.use.Execute(t.Context(), in)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if gotName != stagedName {
		t.Fatalf("name = %q, want %q", gotName, stagedName)
	}
	if h.blobs.lastOpenFrom != storedOffset {
		t.Fatalf("OpenBlob from = %d, want %d", h.blobs.lastOpenFrom, storedOffset)
	}
	if h.cipher.openStreamCalls != 0 || h.cipher.openStreamFromCalls != 1 {
		t.Fatalf("openStream=%d openStreamFrom=%d, want 0 and 1", h.cipher.openStreamCalls, h.cipher.openStreamFromCalls)
	}
	if !bytes.Equal(h.cipher.lastFromHeader, header) || h.cipher.lastFromNextChunk != 1 || h.cipher.lastFromPlainSize != int64(len(fullPlain)) {
		t.Fatalf("OpenStreamFrom args = (%q, %d, %d)", h.cipher.lastFromHeader, h.cipher.lastFromNextChunk, h.cipher.lastFromPlainSize)
	}
	if len(h.host.storeFor(unitVault).deleteCalls) != 0 {
		t.Fatalf("deleteCalls = %v, want none on resume", h.host.storeFor(unitVault).deleteCalls)
	}
	if got := h.host.storeFor(unitVault).files[stagedName]; !bytes.Equal(got, fullPlain) {
		t.Fatalf("staged bytes = %q, want %q", got, fullPlain)
	}
	// Header must not be re-written to restored hasher (only suffixStored written).
	restoredDigest := h.digests.created[len(h.digests.created)-1]
	if len(restoredDigest.writes) != 1 || !bytes.Equal(restoredDigest.writes[0], suffixStored) {
		t.Fatalf("restored digest writes = %q, want only suffixStored", restoredDigest.writes)
	}
}

func TestStageStream_UnusableEntriesResetAndStartFresh(t *testing.T) {
	fileID := makeFileID(0x41)
	otherFileID := makeFileID(0x42)
	stagedName := note.GetStoredName(fileID)
	header := []byte("HDR-FRESH")
	plain := []byte("fresh-plain")
	stored := []byte("fresh-enc")
	allStored := slices.Concat(header, stored)

	cases := []struct {
		name  string
		setup func(h *unitHarness, entry *transfer.DownloadEntry)
	}{
		{
			name: "different_blob_id",
			setup: func(_ *unitHarness, entry *transfer.DownloadEntry) {
				entry.BlobID = []byte("other-blob")
			},
		},
		{
			name: "different_meta_hash",
			setup: func(_ *unitHarness, entry *transfer.DownloadEntry) {
				entry.MetaHash = "other-hash"
			},
		},
		{
			name: "zero_next_chunk",
			setup: func(_ *unitHarness, entry *transfer.DownloadEntry) {
				entry.NextChunk = 0
			},
		},
		{
			name: "invalid_offsets",
			setup: func(h *unitHarness, _ *transfer.DownloadEntry) {
				h.cipher.offsetsFn = func(_ []byte, nextChunk uint64) (int64, int64, bool) {
					if nextChunk > 0 {
						return 0, 0, false
					}
					return 0, 0, true
				}
			},
		},
		{
			name: "missing_staged_file",
			setup: func(h *unitHarness, _ *transfer.DownloadEntry) {
				delete(h.host.storeFor(unitVault).files, stagedName)
			},
		},
		{
			name: "staged_size_mismatch",
			setup: func(h *unitHarness, _ *transfer.DownloadEntry) {
				h.host.storeFor(unitVault).files[stagedName] = []byte("wrong-size")
			},
		},
		{
			name: "corrupt_hash_state",
			setup: func(h *unitHarness, _ *transfer.DownloadEntry) {
				h.digests.restoreErr = errUnitHashRest
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newUnitHarness()
			h.host.storeFor(unitVault).files[stagedName] = []byte("12345")
			h.cipher.offsetsFn = func(_ []byte, nextChunk uint64) (int64, int64, bool) {
				if nextChunk == 1 {
					return 100, 5, true
				}
				return 0, 0, true
			}
			entry := transfer.DownloadEntry{
				FileID:          fileID,
				BlobID:          []byte("blob-ok"),
				Header:          header,
				NextChunk:       1,
				StoredHashState: []byte("state"),
				StagedName:      stagedName,
				MetaHash:        note.Hash(plain),
			}
			tc.setup(h, &entry)
			h.entries.byVault[unitVault] = []transfer.DownloadEntry{entry, {FileID: otherFileID}}

			h.blobs.openBody = &fakeReadCloser{data: allStored}
			h.cipher.openStreamFn = func(_ [32]byte, _ [16]byte, r io.Reader) (ports.PlainBlob, error) {
				return &fakePlainBlob{
					header: header,
					source: r,
					steps: []fakePlainStep{
						{plain: plain, stored: stored, readFromSource: len(stored), chunkIndex: 1, atBoundary: true, err: io.EOF},
					},
				}, nil
			}

			in := makeStreamInput(fileID, []byte("blob-ok"), sha256Bytes(allStored), note.BigFileLimit+10, int64(len(plain)), note.Hash(plain))
			if _, err := h.use.Execute(t.Context(), in); err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			if h.blobs.lastOpenFrom != 0 || h.cipher.openStreamCalls != 1 || h.cipher.openStreamFromCalls != 0 {
				t.Fatalf("expected fresh stream: from=%d openStream=%d openStreamFrom=%d", h.blobs.lastOpenFrom, h.cipher.openStreamCalls, h.cipher.openStreamFromCalls)
			}
			if !slices.Contains(h.host.storeFor(unitVault).deleteCalls, stagedName) {
				t.Fatal("expected stale staged file to be deleted on unusable entry")
			}
			if len(h.entries.written) < 1 || len(h.entries.written[0]) != 1 || !bytes.Equal(h.entries.written[0][0].FileID, otherFileID) {
				t.Fatalf("first write after reset = %+v, want only otherFileID", h.entries.written)
			}
		})
	}
}

func TestStageStream_FindPositionOpenAndCloseErrors(t *testing.T) {
	fileID := makeFileID(0x51)
	stagedName := note.GetStoredName(fileID)

	t.Run("read_downloads_error", func(t *testing.T) {
		h := newUnitHarness()
		h.entries.readErr = errUnitReadEnt
		in := makeStreamInput(fileID, []byte("b"), nil, note.BigFileLimit+1, 10, "h")

		_, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, errUnitReadEnt) || h.blobs.openCalls != 0 {
			t.Fatalf("err=%v openCalls=%d", err, h.blobs.openCalls)
		}
	})

	t.Run("fresh_delete_error", func(t *testing.T) {
		h := newUnitHarness()
		h.host.storeFor(unitVault).deleteAny = errUnitStoreDel
		in := makeStreamInput(fileID, []byte("b"), nil, note.BigFileLimit+1, 10, "h")

		_, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, errUnitStoreDel) || h.blobs.openCalls != 0 {
			t.Fatalf("err=%v openCalls=%d", err, h.blobs.openCalls)
		}
	})

	t.Run("restore_store_list_error", func(t *testing.T) {
		h := newUnitHarness()
		h.entries.byVault[unitVault] = []transfer.DownloadEntry{{
			FileID:     fileID,
			BlobID:     []byte("b"),
			NextChunk:  1,
			StagedName: stagedName,
			MetaHash:   "h",
		}}
		h.host.storeFor(unitVault).listErr = errUnitStoreList
		in := makeStreamInput(fileID, []byte("b"), nil, note.BigFileLimit+1, 10, "h")

		_, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, errUnitStoreList) || h.blobs.openCalls != 0 {
			t.Fatalf("err=%v openCalls=%d", err, h.blobs.openCalls)
		}
	})

	t.Run("unusable_entry_joins_delete_and_write_errors", func(t *testing.T) {
		h := newUnitHarness()
		h.entries.byVault[unitVault] = []transfer.DownloadEntry{{FileID: fileID, BlobID: []byte("old"), NextChunk: 1}}
		h.host.storeFor(unitVault).deleteAny = errUnitStoreDel
		h.entries.writeErr = errUnitWriteEnt
		in := makeStreamInput(fileID, []byte("new"), nil, note.BigFileLimit+1, 10, "h")

		_, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, errUnitStoreDel) || !errors.Is(err, errUnitWriteEnt) || h.blobs.openCalls != 0 {
			t.Fatalf("err=%v openCalls=%d", err, h.blobs.openCalls)
		}
	})

	t.Run("open_blob_missing_discards", func(t *testing.T) {
		h := newUnitHarness()
		h.blobs.openErr = ErrBlobMissing
		in := makeStreamInput(fileID, []byte("b"), nil, note.BigFileLimit+1, 10, "h")

		gotName, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, ErrBlobMissing) || gotName != "" {
			t.Fatalf("name=%q err=%v", gotName, err)
		}
	})

	t.Run("open_blob_transient_error_returns_name", func(t *testing.T) {
		h := newUnitHarness()
		h.blobs.openErr = errUnitNetwork
		in := makeStreamInput(fileID, []byte("b"), nil, note.BigFileLimit+1, 10, "h")

		gotName, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, errUnitNetwork) || gotName != stagedName {
			t.Fatalf("name=%q err=%v", gotName, err)
		}
	})

	t.Run("body_close_error_returned_on_success", func(t *testing.T) {
		h := newUnitHarness()
		header := []byte("H")
		plain := []byte("P")
		stored := []byte("S")
		allStored := slices.Concat(header, stored)
		body := &fakeReadCloser{data: allStored, closeErr: errUnitClose}
		h.blobs.openBody = body
		h.cipher.openStreamFn = func(_ [32]byte, _ [16]byte, r io.Reader) (ports.PlainBlob, error) {
			return &fakePlainBlob{
				header: header,
				source: r,
				steps:  []fakePlainStep{{plain: plain, stored: stored, readFromSource: len(stored), chunkIndex: 1, atBoundary: true, err: io.EOF}},
			}, nil
		}
		in := makeStreamInput(fileID, []byte("b"), sha256Bytes(allStored), note.BigFileLimit+1, int64(len(plain)), note.Hash(plain))

		_, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, errUnitClose) || !body.closed {
			t.Fatalf("err=%v closed=%v, want errUnitClose", err, body.closed)
		}
	})

	t.Run("body_close_error_joined_with_stage_body_error", func(t *testing.T) {
		h := newUnitHarness()
		body := &fakeReadCloser{data: []byte("abc"), closeErr: errUnitClose}
		h.blobs.openBody = body
		h.cipher.openStreamFn = func(_ [32]byte, _ [16]byte, _ io.Reader) (ports.PlainBlob, error) {
			return nil, errUnitNetwork
		}
		in := makeStreamInput(fileID, []byte("b"), nil, note.BigFileLimit+1, 10, "h")

		_, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, errUnitNetwork) || !errors.Is(err, errUnitClose) || !body.closed {
			t.Fatalf("err=%v closed=%v, want joined network and close errors", err, body.closed)
		}
	})
}

func TestStageStream_OpenStreamAndHeaderHashErrors(t *testing.T) {
	fileID := makeFileID(0x61)
	stagedName := note.GetStoredName(fileID)

	t.Run("early_eof_cannot_open_returns_unexpected_eof_not_integrity", func(t *testing.T) {
		h := newUnitHarness()
		h.blobs.openBody = &fakeReadCloser{data: []byte("short")}
		h.cipher.openStreamFn = func(_ [32]byte, _ [16]byte, r io.Reader) (ports.PlainBlob, error) {
			if _, err := io.ReadAll(r); err != nil {
				t.Errorf("ReadAll() error = %v", err)
			}
			return nil, transfer.ErrCannotOpenBlob
		}
		in := makeStreamInput(fileID, []byte("b"), nil, note.BigFileLimit+100, 10, "h")

		gotName, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, ErrIntegrity) {
			t.Fatalf("err = %v, want io.ErrUnexpectedEOF without ErrIntegrity", err)
		}
		if gotName != stagedName {
			t.Fatalf("name = %q, want %q", gotName, stagedName)
		}
	})

	t.Run("full_body_cannot_open_returns_integrity_and_discards", func(t *testing.T) {
		h := newUnitHarness()
		wantLen := uint64(note.BigFileLimit + 1)
		// Use a reader that reports wantLen bytes read and EOF via byteCounter directly in stageBody.
		body := &byteCounter{source: &fakeReadCloser{}, count: int64(wantLen), want: int64(wantLen), isEnded: true}
		r := &run{
			lockEntries: h.use.lockEntries,
			deps:        h.use.deps,
			in:          makeStreamInput(fileID, []byte("b"), nil, wantLen, 10, "h"),
			name:        stagedName,
			store:       h.host.storeFor(unitVault),
		}
		err := body.getReadFailure(transfer.ErrCannotOpenBlob)
		if !errors.Is(err, ErrIntegrity) || !errors.Is(err, transfer.ErrCannotOpenBlob) {
			t.Fatalf("err = %v, want ErrIntegrity wrapping ErrCannotOpenBlob when count == want", err)
		}
	})

	t.Run("not_ended_cannot_open_returns_integrity", func(t *testing.T) {
		h := newUnitHarness()
		h.blobs.openBody = &fakeReadCloser{data: []byte("still-open")}
		h.cipher.openStreamFn = func(_ [32]byte, _ [16]byte, _ io.Reader) (ports.PlainBlob, error) {
			return nil, transfer.ErrCannotOpenBlob
		}
		in := makeStreamInput(fileID, []byte("b"), nil, note.BigFileLimit+100, 10, "h")

		gotName, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, ErrIntegrity) || !errors.Is(err, transfer.ErrCannotOpenBlob) || gotName != "" {
			t.Fatalf("name=%q err=%v, want empty name and ErrIntegrity", gotName, err)
		}
	})

	t.Run("resumed_open_stream_from_uses_remaining_want_for_early_eof", func(t *testing.T) {
		h := newUnitHarness()
		header := []byte("H")
		h.host.storeFor(unitVault).files[stagedName] = []byte("12345")
		h.entries.byVault[unitVault] = []transfer.DownloadEntry{{
			FileID:          fileID,
			BlobID:          []byte("b"),
			Header:          header,
			NextChunk:       1,
			StoredHashState: []byte("state"),
			StagedName:      stagedName,
			MetaHash:        "h",
		}}
		blobSize := uint64(note.BigFileLimit + 10)
		// Resume offset leaves exactly 10 bytes remaining.
		storedOffset := int64(blobSize) - 10
		h.cipher.offsetsFn = func(_ []byte, nextChunk uint64) (int64, int64, bool) {
			if nextChunk == 1 {
				return storedOffset, 5, true
			}
			return 0, 0, true
		}

		// Case A: 10 bytes delivered (count == want == 10) -> ErrIntegrity.
		h.blobs.openBody = &fakeReadCloser{data: bytes.Repeat([]byte("x"), 10)}
		h.cipher.openStreamFromFn = func(_ [32]byte, _ [16]byte, _ []byte, _ uint64, _ int64, r io.Reader) (ports.PlainBlob, error) {
			if _, err := io.ReadAll(r); err != nil {
				t.Errorf("ReadAll() error = %v", err)
			}
			return nil, transfer.ErrCannotOpenBlob
		}
		in := makeStreamInput(fileID, []byte("b"), nil, blobSize, 20, "h")
		if _, err := h.use.Execute(t.Context(), in); !errors.Is(err, ErrIntegrity) {
			t.Fatalf("full resumed stream err = %v, want ErrIntegrity", err)
		}

		// Case B: 9 bytes delivered (count < want == 10) -> io.ErrUnexpectedEOF.
		h.host.storeFor(unitVault).files[stagedName] = []byte("12345")
		h.entries.byVault[unitVault] = []transfer.DownloadEntry{{
			FileID:          fileID,
			BlobID:          []byte("b"),
			Header:          header,
			NextChunk:       1,
			StoredHashState: []byte("state"),
			StagedName:      stagedName,
			MetaHash:        "h",
		}}
		h.blobs.openBody = &fakeReadCloser{data: bytes.Repeat([]byte("x"), 9)}
		if _, err := h.use.Execute(t.Context(), in); !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, ErrIntegrity) {
			t.Fatalf("short resumed stream err = %v, want io.ErrUnexpectedEOF without ErrIntegrity", err)
		}
	})

	t.Run("header_hash_write_error", func(t *testing.T) {
		h := newUnitHarness()
		h.digests.writeErr = errUnitHashWrite
		h.blobs.openBody = &fakeReadCloser{data: []byte("hdr")}
		h.cipher.openStreamFn = func(_ [32]byte, _ [16]byte, r io.Reader) (ports.PlainBlob, error) {
			return &fakePlainBlob{header: []byte("HDR"), source: r}, nil
		}
		in := makeStreamInput(fileID, []byte("b"), nil, note.BigFileLimit+1, 10, "h")

		_, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, errUnitHashWrite) {
			t.Fatalf("err = %v, want %v", err, errUnitHashWrite)
		}
	})
}

func TestStageStream_CopyChunksAdvanceAndSettleErrors(t *testing.T) {
	fileID := makeFileID(0x71)
	stagedName := note.GetStoredName(fileID)

	t.Run("append_error_stops_copy", func(t *testing.T) {
		h := newUnitHarness()
		h.host.storeFor(unitVault).appendErr = errUnitStoreApp
		h.blobs.openBody = &fakeReadCloser{data: []byte("data")}
		h.cipher.openStreamFn = func(_ [32]byte, _ [16]byte, r io.Reader) (ports.PlainBlob, error) {
			return &fakePlainBlob{
				header: []byte("H"),
				source: r,
				steps:  []fakePlainStep{{plain: []byte("chunk"), chunkIndex: 1, atBoundary: true}},
			}, nil
		}
		in := makeStreamInput(fileID, []byte("b"), nil, note.BigFileLimit+1, 5, "h")

		_, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, errUnitStoreApp) {
			t.Fatalf("err = %v, want %v", err, errUnitStoreApp)
		}
	})

	t.Run("advance_hash_save_error", func(t *testing.T) {
		h := newUnitHarness()
		h.digests.saveErr = errUnitHashSave
		h.blobs.openBody = &fakeReadCloser{data: []byte("data")}
		h.cipher.openStreamFn = func(_ [32]byte, _ [16]byte, r io.Reader) (ports.PlainBlob, error) {
			return &fakePlainBlob{
				header: []byte("H"),
				source: r,
				steps:  []fakePlainStep{{plain: []byte("chunk"), chunkIndex: 1, atBoundary: true}},
			}, nil
		}
		in := makeStreamInput(fileID, []byte("b"), nil, note.BigFileLimit+1, 5, "h")

		_, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, errUnitHashSave) {
			t.Fatalf("err = %v, want %v", err, errUnitHashSave)
		}
		if h.entries.writeCalls != 0 {
			t.Fatalf("writeCalls = %d, want 0 when Save fails", h.entries.writeCalls)
		}
	})

	t.Run("advance_keep_read_and_write_errors", func(t *testing.T) {
		h := newUnitHarness()
		h.blobs.openBody = &fakeReadCloser{data: []byte("data")}
		h.cipher.openStreamFn = func(_ [32]byte, _ [16]byte, r io.Reader) (ports.PlainBlob, error) {
			// Inject ReadDownloads failure only after findPosition succeeded.
			h.entries.readErr = errUnitReadEnt
			return &fakePlainBlob{
				header: []byte("H"),
				source: r,
				steps:  []fakePlainStep{{plain: []byte("chunk"), chunkIndex: 1, atBoundary: true}},
			}, nil
		}
		in := makeStreamInput(fileID, []byte("b"), nil, note.BigFileLimit+1, 5, "h")
		if _, err := h.use.Execute(t.Context(), in); !errors.Is(err, errUnitReadEnt) {
			t.Fatalf("keep read err = %v, want %v", err, errUnitReadEnt)
		}

		h2 := newUnitHarness()
		h2.entries.writeErr = errUnitWriteEnt
		h2.blobs.openBody = &fakeReadCloser{data: []byte("data")}
		h2.cipher.openStreamFn = func(_ [32]byte, _ [16]byte, r io.Reader) (ports.PlainBlob, error) {
			return &fakePlainBlob{
				header: []byte("H"),
				source: r,
				steps:  []fakePlainStep{{plain: []byte("chunk"), chunkIndex: 1, atBoundary: true}},
			}, nil
		}
		if _, err := h2.use.Execute(t.Context(), in); !errors.Is(err, errUnitWriteEnt) {
			t.Fatalf("keep write err = %v, want %v", err, errUnitWriteEnt)
		}
	})

	t.Run("read_error_before_first_chunk_does_not_keep_entry", func(t *testing.T) {
		h := newUnitHarness()
		h.blobs.openBody = &fakeReadCloser{data: []byte("data")}
		h.cipher.openStreamFn = func(_ [32]byte, _ [16]byte, r io.Reader) (ports.PlainBlob, error) {
			return &fakePlainBlob{
				header: []byte("H"),
				source: r,
				steps:  []fakePlainStep{{err: errUnitNetwork}},
			}, nil
		}
		in := makeStreamInput(fileID, []byte("b"), nil, note.BigFileLimit+1, 5, "h")

		gotName, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, errUnitNetwork) || gotName != stagedName {
			t.Fatalf("name=%q err=%v", gotName, err)
		}
		if h.entries.writeCalls != 0 {
			t.Fatalf("writeCalls = %d, want 0 when next == 0", h.entries.writeCalls)
		}
	})

	t.Run("read_error_after_chunk_keeps_progress_and_joins_keep_error", func(t *testing.T) {
		h := newUnitHarness()
		h.blobs.openBody = &fakeReadCloser{data: []byte("short")}
		h.cipher.openStreamFn = func(_ [32]byte, _ [16]byte, r io.Reader) (ports.PlainBlob, error) {
			return &fakePlainBlob{
				header: []byte("H"),
				source: r,
				steps: []fakePlainStep{
					{plain: []byte("c1"), stored: []byte("s1"), readFromSource: 2, chunkIndex: 1, atBoundary: true},
					{readFromSource: 10, err: transfer.ErrCannotOpenBlob},
				},
			}, nil
		}
		in := makeStreamInput(fileID, []byte("b"), nil, note.BigFileLimit+100, 20, "h")

		gotName, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, ErrIntegrity) || gotName != stagedName {
			t.Fatalf("name=%q err=%v, want io.ErrUnexpectedEOF", gotName, err)
		}
		// One write on advance(chunk 1), one write on keepStarted during settleReadFailure.
		if h.entries.writeCalls != 2 {
			t.Fatalf("writeCalls = %d, want 2", h.entries.writeCalls)
		}

		// Verify keepStarted error is joined with read error.
		h2 := newUnitHarness()
		h2.blobs.openBody = &fakeReadCloser{data: []byte("short")}
		h2.cipher.openStreamFn = func(_ [32]byte, _ [16]byte, r io.Reader) (ports.PlainBlob, error) {
			return &fakePlainBlob{
				header: []byte("H"),
				source: r,
				steps: []fakePlainStep{
					{plain: []byte("c1"), stored: []byte("s1"), chunkIndex: 1, atBoundary: true},
					{err: errUnitNetwork},
				},
			}, nil
		}
		// Fail the second write (inside keepStarted).
		origWrite := h2.entries
		step := 0
		h2.use.deps.Entries = &failingNthWriteEntries{inner: origWrite, failAt: 2, err: errUnitWriteEnt, count: &step}
		_, err = h2.use.Execute(t.Context(), in)
		if !errors.Is(err, errUnitNetwork) || !errors.Is(err, errUnitWriteEnt) {
			t.Fatalf("err = %v, want joined network and write errors", err)
		}
	})

	t.Run("integrity_read_error_does_not_keep_and_discards", func(t *testing.T) {
		h := newUnitHarness()
		h.blobs.openBody = &fakeReadCloser{data: []byte("not-ended")}
		h.cipher.openStreamFn = func(_ [32]byte, _ [16]byte, r io.Reader) (ports.PlainBlob, error) {
			return &fakePlainBlob{
				header: []byte("H"),
				source: r,
				steps: []fakePlainStep{
					{plain: []byte("c1"), stored: []byte("s1"), chunkIndex: 1, atBoundary: true},
					{err: transfer.ErrCannotOpenBlob},
				},
			}, nil
		}
		in := makeStreamInput(fileID, []byte("b"), nil, note.BigFileLimit+100, 20, "h")

		gotName, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, ErrIntegrity) || gotName != "" {
			t.Fatalf("name=%q err=%v, want empty name and ErrIntegrity", gotName, err)
		}
		if _, exists := h.host.storeFor(unitVault).files[stagedName]; exists {
			t.Fatal("staged file should be discarded on integrity failure")
		}
		if len(h.entries.byVault[unitVault]) != 0 {
			t.Fatalf("entries = %+v, want empty after discard", h.entries.byVault[unitVault])
		}
	})
}

type failingNthWriteEntries struct {
	inner  ports.DownloadEntries
	failAt int
	err    error
	count  *int
}

func (f *failingNthWriteEntries) ReadDownloads(ctx context.Context, id domain.VaultID) ([]transfer.DownloadEntry, error) {
	return f.inner.ReadDownloads(ctx, id)
}

func (f *failingNthWriteEntries) WriteDownloads(ctx context.Context, id domain.VaultID, entries []transfer.DownloadEntry) error {
	*f.count++
	if *f.count == f.failAt {
		return f.err
	}
	return f.inner.WriteDownloads(ctx, id, entries)
}

func TestStageStream_FinishChecksBlobHashAndPlainSize(t *testing.T) {
	fileID := makeFileID(0x81)
	stagedName := note.GetStoredName(fileID)
	header := []byte("HDR")
	plain := []byte("hello-world")
	stored := []byte("enc-hello")
	allStored := slices.Concat(header, stored)

	t.Run("blob_hash_mismatch_discards", func(t *testing.T) {
		h := newUnitHarness()
		h.blobs.openBody = &fakeReadCloser{data: allStored}
		h.cipher.openStreamFn = func(_ [32]byte, _ [16]byte, r io.Reader) (ports.PlainBlob, error) {
			return &fakePlainBlob{
				header: header,
				source: r,
				steps:  []fakePlainStep{{plain: plain, stored: stored, readFromSource: len(stored), chunkIndex: 1, atBoundary: true, err: io.EOF}},
			}, nil
		}
		in := makeStreamInput(fileID, []byte("b"), bytes.Repeat([]byte{0xaa}, 32), note.BigFileLimit+1, int64(len(plain)), note.Hash(plain))

		gotName, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, ErrIntegrity) || gotName != "" {
			t.Fatalf("name=%q err=%v, want empty name and ErrIntegrity", gotName, err)
		}
		if _, exists := h.host.storeFor(unitVault).files[stagedName]; exists {
			t.Fatal("staged file should be discarded on blob hash mismatch")
		}
	})

	t.Run("plain_size_mismatch_discards", func(t *testing.T) {
		h := newUnitHarness()
		h.blobs.openBody = &fakeReadCloser{data: allStored}
		h.cipher.openStreamFn = func(_ [32]byte, _ [16]byte, r io.Reader) (ports.PlainBlob, error) {
			return &fakePlainBlob{
				header: header,
				source: r,
				steps:  []fakePlainStep{{plain: plain, stored: stored, readFromSource: len(stored), chunkIndex: 1, atBoundary: true, err: io.EOF}},
			}, nil
		}
		in := makeStreamInput(fileID, []byte("b"), sha256Bytes(allStored), note.BigFileLimit+1, int64(len(plain))+1, note.Hash(plain))

		gotName, err := h.use.Execute(t.Context(), in)
		if !errors.Is(err, ErrIntegrity) || gotName != "" {
			t.Fatalf("name=%q err=%v, want empty name and ErrIntegrity", gotName, err)
		}
		if _, exists := h.host.storeFor(unitVault).files[stagedName]; exists {
			t.Fatal("staged file should be discarded on plain size mismatch")
		}
	})
}

func TestStageStream_RefusesAHeaderThatStopsParsing(t *testing.T) {
	cases := []struct {
		name         string
		validCalls   int
		wantOpenBlob int
	}{
		{name: "before_the_body_is_opened", validCalls: 1, wantOpenBlob: 0},
		{name: "before_the_chunks_are_copied", validCalls: 2, wantOpenBlob: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newUnitHarness()
			fileID := makeFileID(0x51)
			stagedName := note.GetStoredName(fileID)
			header := []byte("HDR-CORRUPT")
			h.host.storeFor(unitVault).files[stagedName] = []byte("12345")
			h.entries.byVault[unitVault] = []transfer.DownloadEntry{{
				FileID: fileID, BlobID: []byte("b"), Header: header, NextChunk: 1, StoredHashState: []byte("state"),
				StagedName: stagedName, MetaHash: "h",
			}}
			calls := 0
			h.cipher.offsetsFn = func(_ []byte, _ uint64) (int64, int64, bool) {
				calls++
				return 10, 5, calls <= tc.validCalls
			}
			h.blobs.openBody = &fakeReadCloser{data: []byte("suffix")}
			h.cipher.openStreamFromFn = func(_ [32]byte, _ [16]byte, _ []byte, _ uint64, _ int64, r io.Reader) (ports.PlainBlob, error) {
				return &fakePlainBlob{header: header, source: r, steps: []fakePlainStep{{plain: []byte("x"), err: io.EOF}}}, nil
			}
			in := makeStreamInput(fileID, []byte("b"), nil, note.BigFileLimit+10, 20, "h")

			_, err := h.use.Execute(t.Context(), in)

			if !errors.Is(err, ErrIntegrity) {
				t.Fatalf("error = %v, want ErrIntegrity", err)
			}
			if h.blobs.openCalls != tc.wantOpenBlob {
				t.Fatalf("OpenBlob calls = %d, want %d", h.blobs.openCalls, tc.wantOpenBlob)
			}
			if got := h.host.storeFor(unitVault).appendCalls; len(got) != 0 {
				t.Fatalf("appended %v, want nothing after a header that does not parse", got)
			}
		})
	}
}
