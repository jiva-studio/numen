package downloadwire

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchfile"
)

type stubAbsent struct {
	ports.Absent
	files       []host.AbsentFile
	listErr     error
	listCalls   int
	evictedPath string
	evictedHash string
	evictErr    error
}

func (a *stubAbsent) ListAbsentFiles(context.Context) ([]host.AbsentFile, error) {
	a.listCalls++
	return a.files, a.listErr
}

func (a *stubAbsent) EvictFile(_ context.Context, path, expectedHash string) error {
	a.evictedPath = path
	a.evictedHash = expectedHash
	return a.evictErr
}

type stubFiles struct {
	ports.Files
	statErr error
}

func (f *stubFiles) StatFile(context.Context, string) (domain.FileStat, error) {
	return domain.FileStat{}, f.statErr
}

type stubStore struct {
	ports.Store
	data map[string][]byte
}

func (s *stubStore) Read(_ context.Context, name string) ([]byte, error) {
	if raw, ok := s.data[name]; ok {
		return append([]byte(nil), raw...), nil
	}
	return nil, host.ErrNotExist
}

func (s *stubStore) Delete(_ context.Context, name string) error {
	delete(s.data, name)
	return nil
}

type stubHost struct {
	ports.Host
	vaults    []domain.Vault
	vaultsErr error
	absent    map[domain.VaultID]*stubAbsent
	files     map[domain.VaultID]*stubFiles
	stores    map[domain.VaultID]*stubStore
}

func (h *stubHost) GetVaults(context.Context) ([]domain.Vault, error) {
	return h.vaults, h.vaultsErr
}

func (h *stubHost) GetAbsent(id domain.VaultID) ports.Absent {
	if a, ok := h.absent[id]; ok {
		return a
	}
	return &stubAbsent{}
}

func (h *stubHost) GetFiles(id domain.VaultID) ports.Files {
	if f, ok := h.files[id]; ok {
		return f
	}
	return &stubFiles{}
}

func (h *stubHost) Store(id domain.VaultID) ports.Store {
	if s, ok := h.stores[id]; ok {
		return s
	}
	return &stubStore{data: map[string][]byte{}}
}

type stubState struct {
	ports.Links
	ports.Records
	links      map[domain.VaultID]vaultlink.Link
	records    map[domain.VaultID][]transfer.FileRecord
	recordsErr error
}

func (s *stubState) ReadLink(_ context.Context, id domain.VaultID) (vaultlink.Link, error) {
	return s.links[id], nil
}

func (s *stubState) ReadRecords(_ context.Context, id domain.VaultID) ([]transfer.FileRecord, error) {
	if s.recordsErr != nil {
		return nil, s.recordsErr
	}
	return s.records[id], nil
}

type stubDownloadEntries struct {
	mu      sync.Mutex
	entries map[domain.VaultID][]transfer.DownloadEntry
	errs    map[domain.VaultID]error
}

func (e *stubDownloadEntries) ReadDownloads(_ context.Context, id domain.VaultID) ([]transfer.DownloadEntry, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.errs[id]; err != nil {
		return nil, err
	}
	return e.entries[id], nil
}

func (e *stubDownloadEntries) WriteDownloads(context.Context, domain.VaultID, []transfer.DownloadEntry) error {
	return nil
}

func (e *stubDownloadEntries) setEntries(id domain.VaultID, list []transfer.DownloadEntry, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.entries[id] = list
	e.errs[id] = err
}

type stubCrypto struct {
	ports.Crypto
	key []byte
}

func (c *stubCrypto) OpenData(context.Context, []byte, []byte) ([]byte, error) {
	return c.key, nil
}

type stubIdentity struct {
	ports.Identity
	id session.Identity
}

func (i *stubIdentity) GetPublicIdentity(context.Context) (session.Identity, error) {
	return i.id, nil
}

type stubChain struct {
	ports.Chain
	chain []byte
}

func (c *stubChain) GetAccountChain(context.Context) ([]byte, error) {
	return c.chain, nil
}

type stubRevisions struct {
	page note.RevisionPage
}

func (r *stubRevisions) GetPage(context.Context, []byte, uint64, uint32) (note.RevisionPage, error) {
	return r.page, nil
}

type stubRevisionFormat struct {
	validSig []byte
}

func (stubRevisionFormat) CheckRevision(*note.Revision) error { return nil }

func (stubRevisionFormat) GetRevisionID(rev *note.Revision) [32]byte {
	var id [32]byte
	if rev != nil {
		id[0] = byte(rev.FileVersion)
	}
	return id
}

func (stubRevisionFormat) GetRevisionMessage(*note.Revision) []byte { return []byte("msg") }

func (stubRevisionFormat) CheckPage(int, uint64, uint64, bool) error { return nil }

func (f stubRevisionFormat) VerifySignature(_, sig, _ []byte) bool {
	return bytes.Equal(sig, f.validSig)
}

type stubBlobs struct {
	ports.BlobReader
	started chan struct{}
	release chan error
}

func (b *stubBlobs) OpenBlob(ctx context.Context, _, _ []byte, _ int64) (io.ReadCloser, error) {
	select {
	case b.started <- struct{}{}:
	default:
	}
	select {
	case err := <-b.release:
		return nil, err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

type stubStager struct {
	started chan struct{}
	release chan error
}

func (s *stubStager) Execute(ctx context.Context, _ transfer.DownloadInput) (string, error) {
	select {
	case s.started <- struct{}{}:
	default:
	}
	select {
	case err := <-s.release:
		return "", err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (s *stubStager) Forget(context.Context, domain.VaultID, []byte) error { return nil }

func (s *stubStager) Hold(domain.VaultID, string) func() { return func() {} }

func createFetchFixture(t *testing.T, vaultID domain.VaultID, filePath string, fileSize int64, blobSize uint64, partialBytes []byte) (*Downloads, *stubDownloadEntries, *stubBlobs, *stubStager) {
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
	chain, err := identity.NewChain(recovery, keys, time.Unix(1_700_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	device, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	chain, err = chain.AppendDevice(recovery, device.Public(), "Laptop", time.Unix(1_700_000_100, 0))
	if err != nil {
		t.Fatal(err)
	}

	remoteID := bytes.Repeat([]byte{0x1a}, 16)
	fileID := bytes.Repeat([]byte{0x2b}, 16)
	blobID := bytes.Repeat([]byte{0x3c}, 16)
	validSig := bytes.Repeat([]byte{0x4d}, 64)
	var vaultKey [32]byte
	copy(vaultKey[:], bytes.Repeat([]byte{0x5e}, 32))

	sealedMeta, err := note.SealMeta(rand.Reader, vaultKey, remoteID, fileID, note.Meta{
		Path: filePath,
		Size: fileSize,
		Hash: "hash-file",
		Key:  bytes.Repeat([]byte{0x6f}, 32),
		Kind: note.KindMarkdown,
	})
	if err != nil {
		t.Fatal(err)
	}
	rev := &note.Revision{
		VaultID:       remoteID,
		FileID:        fileID,
		BlobID:        blobID,
		BlobHash:      bytes.Repeat([]byte{0x7a}, 32),
		BlobSize:      blobSize,
		EncryptedMeta: sealedMeta,
		AuthorKey:     device.Public().Sign,
		Signature:     validSig,
		FileVersion:   1,
	}
	revID := stubRevisionFormat{validSig: validSig}.GetRevisionID(rev)

	storeData := map[string][]byte{}
	if len(partialBytes) > 0 {
		storeData[note.GetFetchPartName(blobID)] = partialBytes
	}

	h := &stubHost{
		absent: map[domain.VaultID]*stubAbsent{
			vaultID: {files: []host.AbsentFile{{Path: filePath, Size: fileSize, Hash: "hash-file"}}},
		},
		stores: map[domain.VaultID]*stubStore{
			vaultID: {data: storeData},
		},
	}
	st := &stubState{
		links: map[domain.VaultID]vaultlink.Link{
			vaultID: {RemoteVaultID: hex.EncodeToString(remoteID), SealedKey: []byte("sealed")},
		},
		records: map[domain.VaultID][]transfer.FileRecord{
			vaultID: {{FileID: fileID, Path: filePath, BaseHash: "hash-file"}},
		},
	}
	entries := &stubDownloadEntries{
		entries: map[domain.VaultID][]transfer.DownloadEntry{},
		errs:    map[domain.VaultID]error{},
	}
	blobs := &stubBlobs{started: make(chan struct{}, 1), release: make(chan error, 1)}
	stager := &stubStager{started: make(chan struct{}, 1), release: make(chan error, 1)}

	d := New(Deps{
		Fetch: fetchfile.Deps{
			Stage:     stager,
			Revisions: &stubRevisions{page: note.RevisionPage{Changes: []*note.StoredRevision{{Revision: rev, ID: revID[:], Seq: 1}}}},
			Format:    stubRevisionFormat{validSig: validSig},
			Blobs:     blobs,
			Crypto:    &stubCrypto{key: vaultKey[:]},
			Host:      h,
			State:     st,
			Identity:  &stubIdentity{id: session.Identity{Chain: chain.Bytes(), DeviceSignKey: device.Public().Sign}},
			Chain:     &stubChain{chain: chain.Bytes()},
		},
		Entries: entries,
		GetReceivedBytes: func(_ []byte, nextChunk uint64) int64 {
			return int64(nextChunk) * 100
		},
	})
	return d, entries, blobs, stager
}

func TestDownloads_CloseAndFetchAndDropDelegation(t *testing.T) {
	t.Parallel()
	const vaultID domain.VaultID = "vault-a"
	absent := &stubAbsent{}
	h := &stubHost{
		absent: map[domain.VaultID]*stubAbsent{vaultID: absent},
		files:  map[domain.VaultID]*stubFiles{vaultID: {}},
	}
	st := &stubState{
		records: map[domain.VaultID][]transfer.FileRecord{
			vaultID: {{Path: "Books/Guide.pdf", BaseHash: "base-hash-1"}},
		},
	}
	d := New(Deps{
		Fetch:   fetchfile.Deps{Host: h, State: st},
		Entries: &stubDownloadEntries{},
	})

	// FetchFile when file is already present succeeds without downloading.
	if _, err := d.FetchFile(t.Context(), api.FetchFileRequest{VaultID: string(vaultID), Path: "Books/Guide.pdf"}); err != nil {
		t.Fatalf("FetchFile(present) error = %v", err)
	}

	// DropDownload delegates to dropdownload and calls EvictFile with record's BaseHash.
	if _, err := d.DropDownload(t.Context(), api.DropDownloadRequest{VaultID: string(vaultID), Path: "Books/Guide.pdf"}); err != nil {
		t.Fatalf("DropDownload() error = %v", err)
	}
	if absent.evictedPath != "Books/Guide.pdf" || absent.evictedHash != "base-hash-1" {
		t.Errorf("EvictFile = (%q, %q), want (Books/Guide.pdf, base-hash-1)", absent.evictedPath, absent.evictedHash)
	}

	// DropDownload propagates error for unknown file.
	if _, err := d.DropDownload(t.Context(), api.DropDownloadRequest{VaultID: string(vaultID), Path: "Missing.pdf"}); !errors.Is(err, host.ErrNotExist) {
		t.Errorf("DropDownload(missing) = %v, want ErrNotExist", err)
	}

	// Close stops new FetchFile calls with fetchfile.ErrClosed.
	d.Close()
	if _, err := d.FetchFile(t.Context(), api.FetchFileRequest{VaultID: string(vaultID), Path: "Books/Guide.pdf"}); !errors.Is(err, fetchfile.ErrClosed) {
		t.Errorf("FetchFile(after Close) = %v, want fetchfile.ErrClosed", err)
	}
}

func TestDownloads_GetDownloads(t *testing.T) {
	t.Parallel()
	const (
		vaultEmpty domain.VaultID = "vault-empty"
		vaultA     domain.VaultID = "vault-a"
		vaultB     domain.VaultID = "vault-b"
	)

	t.Run("aggregates across vaults and skips absent lookup when vault has no entries", func(t *testing.T) {
		absentEmpty := &stubAbsent{}
		absentA := &stubAbsent{files: []host.AbsentFile{{Path: "a.bin", Size: 1000}}}
		absentB := &stubAbsent{files: []host.AbsentFile{{Path: "b.bin", Size: 2500}}}
		h := &stubHost{
			vaults: []domain.Vault{{ID: vaultEmpty}, {ID: vaultA}, {ID: vaultB}},
			absent: map[domain.VaultID]*stubAbsent{
				vaultEmpty: absentEmpty,
				vaultA:     absentA,
				vaultB:     absentB,
			},
		}
		entries := &stubDownloadEntries{
			entries: map[domain.VaultID][]transfer.DownloadEntry{
				vaultEmpty: nil,
				vaultA: {
					{Path: "a.bin", Header: []byte("hdr-a"), NextChunk: 3},
					{Path: "unlisted.bin", Header: []byte("hdr-u"), NextChunk: 1},
				},
				vaultB: {
					{Path: "b.bin", Header: []byte("hdr-b"), NextChunk: 5},
				},
			},
			errs: map[domain.VaultID]error{},
		}
		d := New(Deps{
			Fetch:   fetchfile.Deps{Host: h},
			Entries: entries,
			GetReceivedBytes: func(header []byte, nextChunk uint64) int64 {
				return int64(len(header))*10 + int64(nextChunk)*100
			},
		})

		got, err := d.GetDownloads(t.Context(), api.GetDownloadsRequest{})
		if err != nil {
			t.Fatalf("GetDownloads() error = %v", err)
		}
		if absentEmpty.listCalls != 0 {
			t.Errorf("empty vault ListAbsentFiles calls = %d, want 0", absentEmpty.listCalls)
		}
		want := []api.Download{
			{VaultID: string(vaultA), Path: "a.bin", Bytes: 350, Total: 1000},
			{VaultID: string(vaultA), Path: "unlisted.bin", Bytes: 150, Total: 0},
			{VaultID: string(vaultB), Path: "b.bin", Bytes: 550, Total: 2500},
		}
		if len(got.Downloads) != len(want) {
			t.Fatalf("Downloads = %+v, want %+v", got.Downloads, want)
		}
		for i := range want {
			if got.Downloads[i] != want[i] {
				t.Errorf("Downloads[%d] = %+v, want %+v", i, got.Downloads[i], want[i])
			}
		}
	})

	t.Run("error branches", func(t *testing.T) {
		vaultErr := errors.New("vaults failed")
		d := New(Deps{Fetch: fetchfile.Deps{Host: &stubHost{vaultsErr: vaultErr}}})
		if resp, err := d.GetDownloads(t.Context(), api.GetDownloadsRequest{}); !errors.Is(err, vaultErr) || resp.Downloads != nil {
			t.Errorf("GetVaults error = (%+v, %v), want nil, %v", resp, err, vaultErr)
		}

		readErr := errors.New("read downloads failed")
		d2 := New(Deps{
			Fetch:   fetchfile.Deps{Host: &stubHost{vaults: []domain.Vault{{ID: vaultA}}}},
			Entries: &stubDownloadEntries{errs: map[domain.VaultID]error{vaultA: readErr}},
		})
		if resp, err := d2.GetDownloads(t.Context(), api.GetDownloadsRequest{}); !errors.Is(err, readErr) || resp.Downloads != nil {
			t.Errorf("ReadDownloads error = (%+v, %v), want nil, %v", resp, err, readErr)
		}

		absentErr := errors.New("list absent failed")
		d3 := New(Deps{
			Fetch: fetchfile.Deps{Host: &stubHost{
				vaults: []domain.Vault{{ID: vaultA}},
				absent: map[domain.VaultID]*stubAbsent{vaultA: {listErr: absentErr}},
			}},
			Entries: &stubDownloadEntries{
				entries: map[domain.VaultID][]transfer.DownloadEntry{vaultA: {{Path: "a.bin"}}},
				errs:    map[domain.VaultID]error{},
			},
		})
		if resp, err := d3.GetDownloads(t.Context(), api.GetDownloadsRequest{}); !errors.Is(err, absentErr) || resp.Downloads != nil {
			t.Errorf("ListAbsentFiles error = (%+v, %v), want nil, %v", resp, err, absentErr)
		}
	})
}

func TestDownloads_GetFetchProgress_DirectRunningDownload(t *testing.T) {
	t.Parallel()
	const (
		vaultID  domain.VaultID = "vault-direct"
		filePath string         = "Notes/Small.pdf"
	)
	partial := bytes.Repeat([]byte{0x01}, 120)
	d, _, blobs, _ := createFetchFixture(t, vaultID, filePath, 500, 400, partial)

	// Before starting, progress is not known.
	got, err := d.GetFetchProgress(t.Context(), api.GetFetchProgressRequest{VaultID: string(vaultID), Path: filePath})
	if err != nil || got != (api.GetFetchProgressResponse{IsKnown: false, BytesDone: 0, BytesTotal: 0}) {
		t.Fatalf("before start: got %+v, %v", got, err)
	}

	finished := make(chan error, 1)
	go func() {
		_, fetchErr := d.FetchFile(t.Context(), api.FetchFileRequest{VaultID: string(vaultID), Path: filePath})
		finished <- fetchErr
	}()

	<-blobs.started

	got, err = d.GetFetchProgress(t.Context(), api.GetFetchProgressRequest{VaultID: string(vaultID), Path: filePath})
	if err != nil {
		t.Fatalf("GetFetchProgress(running) error = %v", err)
	}
	want := api.GetFetchProgressResponse{IsKnown: true, BytesDone: 120, BytesTotal: 500}
	if got != want {
		t.Errorf("GetFetchProgress(running) = %+v, want %+v", got, want)
	}

	// Another path is not known.
	other, err := d.GetFetchProgress(t.Context(), api.GetFetchProgressRequest{VaultID: string(vaultID), Path: "Other.pdf"})
	if err != nil || other.IsKnown {
		t.Errorf("GetFetchProgress(other) = %+v, %v, want unknown", other, err)
	}

	stopErr := errors.New("stop fetch")
	blobs.release <- stopErr
	if err := <-finished; !errors.Is(err, stopErr) {
		t.Errorf("FetchFile finished with %v, want %v", err, stopErr)
	}
}

func TestDownloads_GetFetchProgress_StagedRunningDownload(t *testing.T) {
	t.Parallel()
	const (
		vaultID  domain.VaultID = "vault-staged"
		filePath string         = "Books/Large.pdf"
	)
	d, entries, _, stager := createFetchFixture(t, vaultID, filePath, 500, note.BigFileLimit+100, nil)

	finished := make(chan error, 1)
	go func() {
		_, fetchErr := d.FetchFile(t.Context(), api.FetchFileRequest{VaultID: string(vaultID), Path: filePath})
		finished <- fetchErr
	}()

	<-stager.started

	// Case 1: matching staged entry with bytes below total (3 * 100 = 300 < 500).
	entries.setEntries(vaultID, []transfer.DownloadEntry{
		{Path: "Books/Other.pdf", NextChunk: 9},
		{Path: filePath, NextChunk: 3},
	}, nil)
	got, err := d.GetFetchProgress(t.Context(), api.GetFetchProgressRequest{VaultID: string(vaultID), Path: filePath})
	if err != nil || got != (api.GetFetchProgressResponse{IsKnown: true, BytesDone: 300, BytesTotal: 500}) {
		t.Errorf("staged below total = (%+v, %v), want {true, 300, 500}, nil", got, err)
	}

	// Case 2: staged bytes exceed total (8 * 100 = 800 > 500) -> clamped to total (500).
	entries.setEntries(vaultID, []transfer.DownloadEntry{{Path: filePath, NextChunk: 8}}, nil)
	got, err = d.GetFetchProgress(t.Context(), api.GetFetchProgressRequest{VaultID: string(vaultID), Path: filePath})
	if err != nil || got != (api.GetFetchProgressResponse{IsKnown: true, BytesDone: 500, BytesTotal: 500}) {
		t.Errorf("staged clamped = (%+v, %v), want {true, 500, 500}, nil", got, err)
	}

	// Case 3: no matching entry in ReadDownloads -> 0 bytes.
	entries.setEntries(vaultID, []transfer.DownloadEntry{{Path: "Books/Other.pdf", NextChunk: 2}}, nil)
	got, err = d.GetFetchProgress(t.Context(), api.GetFetchProgressRequest{VaultID: string(vaultID), Path: filePath})
	if err != nil || got != (api.GetFetchProgressResponse{IsKnown: true, BytesDone: 0, BytesTotal: 500}) {
		t.Errorf("staged missing entry = (%+v, %v), want {true, 0, 500}, nil", got, err)
	}

	// Case 4: ReadDownloads returns error -> returns IsKnown: false and error.
	readErr := errors.New("staged entries read failed")
	entries.setEntries(vaultID, nil, readErr)
	got, err = d.GetFetchProgress(t.Context(), api.GetFetchProgressRequest{VaultID: string(vaultID), Path: filePath})
	if !errors.Is(err, readErr) || got != (api.GetFetchProgressResponse{IsKnown: false, BytesDone: 0, BytesTotal: 0}) {
		t.Errorf("staged error = (%+v, %v), want zero, %v", got, err, readErr)
	}

	stopErr := errors.New("stop staged")
	stager.release <- stopErr
	if err := <-finished; !errors.Is(err, stopErr) {
		t.Errorf("FetchFile finished with %v, want %v", err, stopErr)
	}
}
