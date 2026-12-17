package fetchfile

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"slices"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchfile/fill"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchfile/head"
)

// fillCount records what a fill reports of its progress.
type fillCount struct {
	mu     sync.Mutex
	total  int64
	bytes  []int64
	staged bool
}

func (c *fillCount) SetBytes(n int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bytes = append(c.bytes, n)
}

func (c *fillCount) SetTotal(n int64) { c.total = n }
func (c *fillCount) MarkStaged()      { c.staged = true }

// partStore fails the reads of the names in readErr.
type partStore struct {
	*fakeStore
	readErr map[string]error
}

func (s *partStore) Read(ctx context.Context, name string) ([]byte, error) {
	if err, isSet := s.readErr[name]; isSet {
		return nil, err
	}
	return s.fakeStore.Read(ctx, name)
}

type partHost struct {
	*fakeFetchHost
	store ports.Store
}

func (h *partHost) Store(domain.VaultID) ports.Store { return h.store }

// brokenBlobs serves the blob from data; its first stream ends at breakAt with breakErr and closes with closeErr, or with the end of the stream
// when breakErr is nil and isCut is set for every stream.
type brokenBlobs struct {
	*fakeBlobs
	mu       sync.Mutex
	data     []byte
	breakAt  int
	breakErr error
	isCut    bool
	closeErr error
	opens    []int64
}

func (b *brokenBlobs) OpenBlob(_ context.Context, _, _ []byte, from int64) (io.ReadCloser, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.opens = append(b.opens, from)
	rest := b.data[from:]
	if b.isCut || (len(b.opens) == 1 && b.breakErr != nil) {
		rest = b.data[from:b.breakAt]
	}
	if len(b.opens) == 1 && b.breakErr != nil {
		return &brokenBody{Reader: io.MultiReader(bytes.NewReader(rest), &failedReader{err: b.breakErr}), err: b.closeErr}, nil
	}
	return io.NopCloser(bytes.NewReader(rest)), nil
}

type failedReader struct{ err error }

func (r *failedReader) Read([]byte) (int, error) { return 0, r.err }

type brokenBody struct {
	io.Reader
	err error
}

func (b *brokenBody) Close() error { return b.err }

func (h *fetchHarness) newFill() *fill.Fill {
	d := h.deps
	read := head.NewReadHead(head.Deps{Revisions: d.Revisions, Format: d.Format, Metas: syncformat.New(), Shares: d.Shares, Identity: d.Identity, Chain: d.Chain})
	return fill.NewFill(fill.Deps{Stage: d.Stage, Opener: d.Opener, Blobs: d.Blobs, Crypto: d.Crypto, Host: d.Host, State: d.State, Head: read})
}

func (h *fetchHarness) fill(t *testing.T, path string) (*fillCount, error) {
	t.Helper()
	count := &fillCount{}
	return count, h.newFill().Execute(t.Context(), count, testFetchVault, path)
}

func (h *fetchHarness) useStore(readErr map[string]error) {
	h.deps.Host = &partHost{fakeFetchHost: &fakeFetchHost{files: h.files, absent: h.absent, store: h.store}, store: &partStore{fakeStore: h.store, readErr: readErr}}
}

func (h *fetchHarness) useBlobs(blobs *brokenBlobs) {
	blobs.fakeBlobs = h.blobs
	h.deps.Blobs = blobs
}

func (h *fetchHarness) recordWithHead(path string, plain []byte) transfer.FileRecord {
	sum := sha256.Sum256(plain)
	return transfer.FileRecord{
		FileID: h.fileID, Path: path, BaseHash: note.Hash(plain), BlobID: h.blobID, BlobHash: sum[:], BlobSize: uint64(len(plain)),
		SealedKey: slices.Clone(h.fileKey[:]), Size: int64(len(plain)), Kind: note.KindBinary, Version: 1,
	}
}

func TestFill_UsesTheHeadOfTheRecord(t *testing.T) {
	plain := []byte("lecture slides")
	h := newFetchHarness(t, "Slides.pdf", plain)
	h.state.records = []transfer.FileRecord{h.recordWithHead("Slides.pdf", plain)}

	if _, err := h.fill(t, "Slides.pdf"); err != nil {
		t.Fatal(err)
	}
	if h.revisions.calls != 0 || string(h.absent.filled["Slides.pdf"]) != string(plain) {
		t.Errorf("server asked %d times, filled %q, want the slides from the record", h.revisions.calls, h.absent.filled["Slides.pdf"])
	}
}

func TestFill_AsksTheServerForTheHeadMissingFromTheRecord(t *testing.T) {
	plain := []byte("lecture slides")
	tests := []struct {
		name   string
		change func(record *transfer.FileRecord)
	}{
		{name: "another hash", change: func(record *transfer.FileRecord) { record.BaseHash = note.Hash([]byte("old slides")) }},
		{name: "no blob", change: func(record *transfer.FileRecord) { record.BlobID = nil }},
		{name: "no blob hash", change: func(record *transfer.FileRecord) { record.BlobHash = nil }},
		{name: "no blob size", change: func(record *transfer.FileRecord) { record.BlobSize = 0 }},
		{name: "a key of 16 bytes", change: func(record *transfer.FileRecord) { record.SealedKey = record.SealedKey[:16] }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newFetchHarness(t, "Slides.pdf", plain)
			record := h.recordWithHead("Slides.pdf", plain)
			tt.change(&record)
			h.state.records = []transfer.FileRecord{record}

			if _, err := h.fill(t, "Slides.pdf"); err != nil {
				t.Fatal(err)
			}
			if h.revisions.calls != 1 || len(h.blobs.openFroms) != 1 || string(h.absent.filled["Slides.pdf"]) != string(plain) {
				t.Errorf("server asked %d times, blob opened %d times, filled %q, want the head of the server read once",
					h.revisions.calls, len(h.blobs.openFroms), h.absent.filled["Slides.pdf"])
			}
		})
	}
}

func TestFill_ReadsTheBlobInRangesOfAMebibyte(t *testing.T) {
	plain := bytes.Repeat([]byte("talk "), 524288+52428)
	h := newFetchHarness(t, "Talk.mp3", plain)

	count, err := h.fill(t, "Talk.mp3")

	if err != nil {
		t.Fatal(err)
	}
	if want := []int64{0, 1 << 20, 2 << 20, int64(len(plain))}; !slices.Equal(count.bytes, want) {
		t.Errorf("bytes reported = %v, want %v", count.bytes, want)
	}
	if count.total != int64(len(plain)) {
		t.Errorf("total = %d, want %d", count.total, len(plain))
	}
}

func TestFill_ResumesFromTheStoredPart(t *testing.T) {
	h := newFetchHarness(t, "Slides.pdf", []byte("abc"))
	h.store.files[note.GetFetchPartName(h.blobID)] = []byte("ab")

	count, err := h.fill(t, "Slides.pdf")

	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(count.bytes, []int64{2, 3}) || !slices.Equal(h.blobs.openFroms, []int64{2}) {
		t.Errorf("bytes reported = %v, opened from %v, want [2 3] from 2", count.bytes, h.blobs.openFroms)
	}
}

func TestFill_ReadsNoMoreOfTheStreamThanTheBlobSize(t *testing.T) {
	h := newFetchHarness(t, "Slides.pdf", []byte("abc"))
	h.store.files[note.GetFetchPartName(h.blobID)] = []byte("ab")
	h.blobs.data[hex.EncodeToString(h.blobID)] = []byte("abcdef")

	if _, err := h.fill(t, "Slides.pdf"); err != nil {
		t.Fatal(err)
	}
	if got := string(h.absent.filled["Slides.pdf"]); got != "abc" {
		t.Errorf("filled = %q, want abc", got)
	}
}

func TestFill_FillsAFileOfOneByte(t *testing.T) {
	h := newFetchHarness(t, "Dot.txt", []byte("."))

	count, err := h.fill(t, "Dot.txt")

	if err != nil || !slices.Equal(count.bytes, []int64{0, 1}) {
		t.Errorf("fill = (%v, bytes %v), want the byte and [0 1]", err, count.bytes)
	}
}

func TestFill_KeepsThePartOfABlobTheServerEndedEarly(t *testing.T) {
	h := newFetchHarness(t, "Slides.pdf", []byte("abcdef"))
	h.useBlobs(&brokenBlobs{data: []byte("abcdef"), breakAt: 3, isCut: true})

	count, err := h.fill(t, "Slides.pdf")

	if !errors.Is(err, note.ErrCorruptBlob) {
		t.Fatalf("fill err = %v, want %v", err, note.ErrCorruptBlob)
	}
	if part, err := h.store.Read(t.Context(), note.GetFetchPartName(h.blobID)); err != nil || string(part) != "abc" {
		t.Errorf("kept part = (%q, %v), want abc", part, err)
	}
	if !slices.Equal(count.bytes, []int64{0, 3}) {
		t.Errorf("bytes reported = %v, want [0 3]", count.bytes)
	}
}

func TestFill_ReportsNoBytesOfAStreamThatEndsAtOnce(t *testing.T) {
	h := newFetchHarness(t, "Slides.pdf", []byte("abc"))
	h.blobs.emptyEOF = true

	count, err := h.fill(t, "Slides.pdf")

	if !errors.Is(err, note.ErrCorruptBlob) || !slices.Equal(count.bytes, []int64{0}) {
		t.Errorf("fill = (%v, bytes %v), want a corrupt blob and [0]", err, count.bytes)
	}
}

func TestFill_OpensTheStreamAgainAfterABreak(t *testing.T) {
	h := newFetchHarness(t, "Slides.pdf", []byte("abcdef"))
	blobs := &brokenBlobs{data: []byte("abcdef"), breakAt: 3, breakErr: errors.New("the connection was reset")}
	h.useBlobs(blobs)

	if _, err := h.fill(t, "Slides.pdf"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(blobs.opens, []int64{0, 3}) || string(h.absent.filled["Slides.pdf"]) != "abcdef" {
		t.Errorf("opened from %v, filled %q, want 0 then 3 and the whole file", blobs.opens, h.absent.filled["Slides.pdf"])
	}
}

func TestFill_ReturnsTheErrorOfReadingTheStoredPart(t *testing.T) {
	h := newFetchHarness(t, "Slides.pdf", []byte("abc"))
	h.useStore(map[string]error{note.GetFetchPartName(h.blobID): errFakeRead})

	if _, err := h.fill(t, "Slides.pdf"); !errors.Is(err, errFakeRead) {
		t.Errorf("fill err = %v, want %v", err, errFakeRead)
	}
}

func TestFill_ReturnsTheErrorOfDroppingAPartLongerThanTheBlob(t *testing.T) {
	h := newFetchHarness(t, "Slides.pdf", []byte("abc"))
	part := note.GetFetchPartName(h.blobID)
	h.store.files[part] = []byte("abcdefgh")
	h.store.deleteErr[part] = errFakeDelete

	if _, err := h.fill(t, "Slides.pdf"); !errors.Is(err, errFakeDelete) {
		t.Errorf("fill err = %v, want %v", err, errFakeDelete)
	}
	if len(h.blobs.openFroms) != 0 {
		t.Errorf("blob opened from %v, want no read after the failed drop", h.blobs.openFroms)
	}
}

func TestFill_ReadsAFileOfTheBigLimitWithoutTheStager(t *testing.T) {
	plain := []byte("abc")
	h := newFetchHarness(t, "Film.mp4", plain)
	h.revisions.pages[0].Changes[0] = h.makeStoredRevision(t, 1, h.fileID, h.blobID, "Film.mp4", plain, note.BigFileLimit, 0, h.vaultKey)
	h.useStore(map[string]error{note.GetFetchPartName(h.blobID): errFakeRead})

	if _, err := h.fill(t, "Film.mp4"); !errors.Is(err, errFakeRead) || h.stager.execCalls != 0 {
		t.Errorf("fill err = %v, stager calls = %d, want %v and no stager", err, h.stager.execCalls, errFakeRead)
	}
}

func TestFill_ForgetsTheStagedFileOnAHashMismatch(t *testing.T) {
	plain := []byte("large-stub")
	h := newFetchHarness(t, "Film.mp4", plain)
	h.revisions.pages[0].Changes[0] = h.makeStoredRevision(t, 1, h.fileID, h.blobID, "Film.mp4", plain, uint64(note.BigFileLimit)+1, 0, h.vaultKey)
	h.store.files[h.stager.stagedName] = slices.Clone(plain)
	h.absent.fillErr = host.ErrHashMismatch

	count, err := h.fill(t, "Film.mp4")

	if !errors.Is(err, host.ErrHashMismatch) || h.stager.forgetCalls != 1 || h.store.has(h.stager.stagedName) || !count.staged {
		t.Errorf("fill err = %v, forgot %d, staged file kept %v, want the mismatch, one forget and the file deleted",
			err, h.stager.forgetCalls, h.store.has(h.stager.stagedName))
	}
}

func TestFill_FillsTheListedFileOfThePath(t *testing.T) {
	plain := []byte("lecture slides")
	h := newFetchHarness(t, "Slides.pdf", plain)
	h.absent.listed = append([]host.AbsentFile{{Path: "Notes.pdf", Size: 99, Hash: note.Hash([]byte("notes"))}}, h.absent.listed...)
	other := transfer.FileRecord{FileID: bytes.Repeat([]byte{0x66}, 16), Path: "Notes.pdf"}
	h.state.records = []transfer.FileRecord{other, h.recordWithHead("Slides.pdf", plain)}

	count, err := h.fill(t, "Slides.pdf")

	if err != nil {
		t.Fatal(err)
	}
	if count.total != int64(len(plain)) || h.revisions.calls != 0 || string(h.absent.filled["Slides.pdf"]) != string(plain) {
		t.Errorf("total = %d, server asked %d times, filled %q, want the slides from their own record",
			count.total, h.revisions.calls, h.absent.filled["Slides.pdf"])
	}
}

func TestFill_ReturnsTheErrorOfAnUnreadableRemoteID(t *testing.T) {
	h := newFetchHarness(t, "Slides.pdf", []byte("abc"))
	h.state.link.RemoteVaultID = "abc"

	if _, err := h.fill(t, "Slides.pdf"); !errors.Is(err, hex.ErrLength) {
		t.Errorf("fill err = %v, want %v", err, hex.ErrLength)
	}
}

func TestFill_KeepsThePartOfABlobOfNoSize(t *testing.T) {
	h := newFetchHarness(t, "Zero.pdf", []byte("a"))
	h.revisions.pages[0].Changes[0] = h.makeStoredRevision(t, 1, h.fileID, h.blobID, "Zero.pdf", []byte("a"), 0, 0, h.vaultKey)

	if _, err := h.fill(t, "Zero.pdf"); !errors.Is(err, note.ErrCorruptBlob) {
		t.Fatalf("fill err = %v, want %v", err, note.ErrCorruptBlob)
	}
	if slices.Contains(h.store.deleted, note.GetFetchPartName(h.blobID)) {
		t.Errorf("deleted = %v, want the part left alone", h.store.deleted)
	}
}

func TestFill_RefusesAFileNeitherListedNorRecorded(t *testing.T) {
	h := newFetchHarness(t, "Slides.pdf", []byte("abc"))
	h.absent.listed = nil
	h.state.records = []transfer.FileRecord{{FileID: h.fileID, Path: "Notes.pdf"}}
	h.files.present["Slides.pdf"] = domain.FileStat{Path: "Slides.pdf", Size: 3}

	if _, err := h.fill(t, "Slides.pdf"); !errors.Is(err, transfer.ErrNotAbsent) {
		t.Errorf("fill err = %v, want %v", err, transfer.ErrNotAbsent)
	}
}

func TestFill_ReturnsTheErrorOfFillingTheHeadOfTheRecord(t *testing.T) {
	plain := []byte("lecture slides")
	h := newFetchHarness(t, "Slides.pdf", plain)
	h.state.records = []transfer.FileRecord{h.recordWithHead("Slides.pdf", plain)}
	h.absent.fillErr = errFakeFill

	if _, err := h.fill(t, "Slides.pdf"); !errors.Is(err, errFakeFill) || h.revisions.calls != 0 {
		t.Errorf("fill err = %v, server asked %d times, want %v and no server read", err, h.revisions.calls, errFakeFill)
	}
}

func TestFill_ReturnsTheErrorOfClosingABrokenStream(t *testing.T) {
	h := newFetchHarness(t, "Slides.pdf", []byte("abc"))
	reset := errors.New("the connection was reset")
	closed := errors.New("the connection is already closed")
	h.useBlobs(&brokenBlobs{data: []byte("abc"), breakAt: 0, breakErr: reset, closeErr: closed})

	if _, err := h.fill(t, "Slides.pdf"); !errors.Is(err, reset) || !errors.Is(err, closed) {
		t.Errorf("fill err = %v, want %v and %v", err, reset, closed)
	}
}
