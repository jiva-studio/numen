package download

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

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
	// A download under 32 MiB appends its bytes once, at its end, and keeps no position on the way.
	if len(h.host.storeFor(unitVault).appendCalls) != 1 {
		t.Fatalf("appendCalls = %+v, want 1", h.host.storeFor(unitVault).appendCalls)
	}
	if h.entries.writeCalls != 0 {
		t.Fatalf("writeCalls = %d, want 0", h.entries.writeCalls)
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

// manualClock is a clock the plain bytes of a download move: each read sets the time it names.
type manualClock struct {
	start time.Time
	now   time.Time
}

func (c *manualClock) Now() time.Time                            { return c.now }
func (c *manualClock) Wait(context.Context, time.Duration) error { return nil }

// countedProgress keeps each count of bytes a download brought down.
type countedProgress struct {
	moved []int64
}

func (p *countedProgress) AddPendingBytes(domain.VaultID, int64) {}

func (p *countedProgress) AddMovedBytes(_ domain.VaultID, n int64) { p.moved = append(p.moved, n) }

func (p *countedProgress) GetMovedBytes(domain.VaultID) (int64, int64) { return 0, 0 }

func (p *countedProgress) getTotal() int64 {
	var total int64
	for _, n := range p.moved {
		total += n
	}
	return total
}

// plainStep is one read of the plain bytes of a stored blob: the bytes, whether they end a chunk and which chunk is
// next then, the time on the clock after the read, and the failure of the read.
type plainStep struct {
	plain    []byte
	boundary bool
	chunk    uint64
	at       time.Duration
	err      error
}

// scriptedPlain gives the plain bytes of its steps, takes as many stored bytes from the body as each step has plain
// bytes, and hands those to the stored sink. It keeps the size of each buffer it is given.
type scriptedPlain struct {
	header   []byte
	source   io.Reader
	sink     io.Writer
	clock    *manualClock
	steps    []plainStep
	chunk    uint64
	boundary bool
	buffers  []int
}

func (p *scriptedPlain) Read(buf []byte) (int, error) {
	p.buffers = append(p.buffers, len(buf))
	if len(p.steps) == 0 {
		return 0, io.EOF
	}
	step := p.steps[0]
	p.steps = p.steps[1:]
	if p.clock != nil {
		p.clock.now = p.clock.start.Add(step.at)
	}
	stored := make([]byte, len(step.plain))
	if _, err := io.ReadFull(p.source, stored); err != nil {
		return 0, err
	}
	if _, err := p.sink.Write(stored); err != nil {
		return 0, err
	}
	p.chunk, p.boundary = step.chunk, step.boundary
	return copy(buf, step.plain), step.err
}

func (p *scriptedPlain) GetHeader() []byte         { return slices.Clone(p.header) }
func (p *scriptedPlain) GetChunkIndex() uint64     { return p.chunk }
func (p *scriptedPlain) IsAtChunkBoundary() bool   { return p.boundary }
func (p *scriptedPlain) SetStoredSink(w io.Writer) { p.sink = w }

// streamRig is a download of a big file whose stored bytes are its header and then its plain bytes as they are.
type streamRig struct {
	h        *unitHarness
	clock    *manualClock
	progress *countedProgress
	plain    *scriptedPlain
	in       transfer.DownloadInput
}

const streamHeader = "HEADER"

func newStreamRig(steps ...plainStep) *streamRig {
	h := newUnitHarness()
	clock := &manualClock{start: time.Unix(1_800_000_000, 0), now: time.Unix(1_800_000_000, 0)}
	progress := &countedProgress{}
	h.use = NewDownloadFile(Deps{
		Blobs: h.blobs, Cipher: h.cipher, Entries: h.entries, Records: h.records, Host: h.host, Digests: h.digests,
		Clock: clock, Progress: progress,
	})
	var plain []byte
	for _, step := range steps {
		plain = append(plain, step.plain...)
	}
	stored := slices.Concat([]byte(streamHeader), plain)
	rig := &streamRig{
		h: h, clock: clock, progress: progress,
		plain: &scriptedPlain{header: []byte(streamHeader), clock: clock, steps: steps},
		in:    makeStreamInput(makeFileID(0x41), []byte("blob-video"), sha256Bytes(stored), note.BigFileLimit+1, int64(len(plain)), note.Hash(plain)),
	}
	rig.in.IsCounted = true
	h.blobs.openBody = &fakeReadCloser{data: plain}
	h.cipher.openStreamFn = func(_ [32]byte, _ [16]byte, r io.Reader) (ports.PlainBlob, error) {
		rig.plain.source = r
		return rig.plain, nil
	}
	return rig
}

func (r *streamRig) execute(t *testing.T) error {
	t.Helper()
	_, err := r.h.use.Execute(t.Context(), r.in)
	return err
}

func (r *streamRig) readStagedBytes() []byte {
	return r.h.host.storeFor(unitVault).files[note.GetStoredName(r.in.FileID)]
}

func (r *streamRig) getSavedChunks() []uint64 {
	var chunks []uint64
	for _, stored := range r.h.entries.written {
		for _, e := range stored {
			if bytes.Equal(e.FileID, r.in.FileID) {
				chunks = append(chunks, e.NextChunk)
			}
		}
	}
	return chunks
}

func repeatByte(b byte, n int) []byte { return bytes.Repeat([]byte{b}, n) }

func TestStageStream_ReadsThePlainBytesInBuffersOfOneMebibyteAndEightBytes(t *testing.T) {
	t.Parallel()
	rig := newStreamRig(plainStep{plain: []byte("frame")})

	if err := rig.execute(t); err != nil {
		t.Fatal(err)
	}

	for _, size := range rig.plain.buffers {
		if size != 1<<20+8 {
			t.Fatalf("buffer sizes = %v, want each of %d bytes", rig.plain.buffers, 1<<20+8)
		}
	}
}

func TestStageStream_KeepsThePositionAtTheFirstChunkThatEnds32MiB(t *testing.T) {
	t.Parallel()
	mebibyte := repeatByte(7, 1<<20)
	steps := make([]plainStep, 33)
	for i := range steps {
		steps[i] = plainStep{plain: mebibyte, boundary: true, chunk: uint64(i + 1)}
	}
	rig := newStreamRig(steps...)

	if err := rig.execute(t); err != nil {
		t.Fatal(err)
	}

	if got := rig.getSavedChunks(); !slices.Equal(got, []uint64{32}) {
		t.Errorf("positions stored at chunks %v, want only at chunk 32", got)
	}
}

func TestStageStream_KeepsThePositionTwoSecondsAfterTheLastSave(t *testing.T) {
	t.Parallel()
	rig := newStreamRig(
		plainStep{plain: []byte("frame-1"), boundary: true, chunk: 1, at: 1500 * time.Millisecond},
		plainStep{plain: []byte("frame-2"), boundary: true, chunk: 2, at: 2 * time.Second},
		plainStep{plain: []byte("frame-3"), boundary: true, chunk: 3, at: 2 * time.Second},
		plainStep{plain: []byte("frame-4"), boundary: true, chunk: 4, at: 3999 * time.Millisecond},
	)

	if err := rig.execute(t); err != nil {
		t.Fatal(err)
	}

	if got := rig.getSavedChunks(); !slices.Equal(got, []uint64{2}) {
		t.Errorf("positions stored at chunks %v, want only at chunk 2", got)
	}
	if got := string(rig.readStagedBytes()); got != "frame-1frame-2frame-3frame-4" {
		t.Errorf("staged bytes = %q, want the four frames once", got)
	}
}

func TestStageStream_KeepsThePositionOfTheLastWholeChunkWhenTheBodyBreaks(t *testing.T) {
	t.Parallel()
	rig := newStreamRig(
		plainStep{plain: []byte("frame-1"), boundary: true, chunk: 1, at: 2 * time.Second},
		plainStep{plain: []byte("frame-2"), boundary: true, chunk: 2, at: 2 * time.Second},
		plainStep{plain: []byte("frag"), chunk: 2, at: 2 * time.Second, err: errUnitNetwork},
	)

	err := rig.execute(t)

	if !errors.Is(err, errUnitNetwork) {
		t.Fatalf("Execute = %v, want the failure of the body", err)
	}
	if got := rig.getSavedChunks(); !slices.Equal(got, []uint64{1, 2}) {
		t.Errorf("positions stored at chunks %v, want 1 and then 2", got)
	}
	if got := string(rig.readStagedBytes()); got != "frame-1frame-2" {
		t.Errorf("staged bytes = %q, want the bytes of the two whole chunks", got)
	}
}

func TestStageStream_StagesNoMoreBytesWhenTheBodyBreaksInsideTheChunkAfterASavedPosition(t *testing.T) {
	t.Parallel()
	rig := newStreamRig(
		plainStep{plain: []byte("frame-1"), boundary: true, chunk: 1, at: 2 * time.Second},
		plainStep{plain: []byte("frag"), chunk: 1, at: 2 * time.Second, err: errUnitNetwork},
	)

	if err := rig.execute(t); !errors.Is(err, errUnitNetwork) {
		t.Fatalf("Execute = %v, want the failure of the body", err)
	}

	if got := string(rig.readStagedBytes()); got != "frame-1" {
		t.Errorf("staged bytes = %q, want the bytes of the whole chunk alone", got)
	}
	if got := rig.getSavedChunks(); !slices.Equal(got, []uint64{1, 1}) {
		t.Errorf("positions stored at chunks %v, want chunk 1 twice", got)
	}
}

func TestStageStream_KeepsNothingWhenTheBodyBreaksBeforeTheFirstWholeChunk(t *testing.T) {
	t.Parallel()
	for name, first := range map[string]plainStep{
		"a read of no bytes at a boundary": {boundary: true, chunk: 5},
		"bytes inside a chunk":             {plain: []byte("frag"), chunk: 3},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rig := newStreamRig(first, plainStep{plain: []byte("more"), err: errUnitNetwork})

			if err := rig.execute(t); !errors.Is(err, errUnitNetwork) {
				t.Fatalf("Execute = %v, want the failure of the body", err)
			}

			if got := rig.getSavedChunks(); len(got) != 0 {
				t.Errorf("positions stored at chunks %v, want none", got)
			}
		})
	}
}

func TestStageStream_AcceptsPlainReadsOfOneByte(t *testing.T) {
	t.Parallel()
	rig := newStreamRig(plainStep{plain: []byte("a")}, plainStep{plain: []byte("b")}, plainStep{plain: []byte("c")})

	if err := rig.execute(t); err != nil || string(rig.readStagedBytes()) != "abc" {
		t.Errorf("Execute = %v with %q staged, want abc", err, rig.readStagedBytes())
	}
}

func TestStageStream_KeepsNoPositionOfABodyThatDoesNotOpen(t *testing.T) {
	t.Parallel()
	rig := newStreamRig(
		plainStep{plain: []byte("frame-1"), boundary: true, chunk: 1},
		plainStep{plain: []byte("frame-2"), err: transfer.ErrCannotOpenBlob},
	)

	err := rig.execute(t)

	if !errors.Is(err, ErrIntegrity) {
		t.Fatalf("Execute = %v, want ErrIntegrity", err)
	}
	if got := rig.getSavedChunks(); len(got) != 0 {
		t.Errorf("positions stored at chunks %v, want none for a body that does not open", got)
	}
}

func TestStageStream_ReturnsTheFailureToStageTheBytesOfASavedPosition(t *testing.T) {
	t.Parallel()
	rig := newStreamRig(
		plainStep{plain: []byte("frame-1"), boundary: true, chunk: 1, at: 2 * time.Second},
		plainStep{plain: []byte("frame-2")},
	)
	store := rig.h.host.storeFor(unitVault)
	store.appendErr, store.appendErrAt = errUnitStoreApp, 1

	if err := rig.execute(t); !errors.Is(err, errUnitStoreApp) {
		t.Errorf("Execute = %v, want the failure to stage the bytes", err)
	}
}

// secondReadFails reads the downloads once and fails each read after.
type secondReadFails struct {
	*fakeEntries
	reads int
}

func (e *secondReadFails) ReadDownloads(ctx context.Context, id domain.VaultID) ([]transfer.DownloadEntry, error) {
	e.reads++
	if e.reads > 1 {
		return nil, errUnitReadEnt
	}
	return e.fakeEntries.ReadDownloads(ctx, id)
}

func TestStageStream_ReturnsTheFailureToReadTheDownloadsWhenItKeepsAPosition(t *testing.T) {
	t.Parallel()
	rig := newStreamRig(
		plainStep{plain: []byte("frame-1"), boundary: true, chunk: 1, at: 2 * time.Second},
		plainStep{plain: []byte("frame-2")},
	)
	entries := &secondReadFails{fakeEntries: rig.h.entries}
	rig.h.use.deps.Entries = entries

	if err := rig.execute(t); !errors.Is(err, errUnitReadEnt) {
		t.Errorf("Execute = %v, want the failure to read the downloads", err)
	}
	if entries.writeCalls != 0 {
		t.Errorf("downloads stored %d times, want none", entries.writeCalls)
	}
}

func TestStageStream_StagesTheBytesInAppendsOfOneMebibyte(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		tail int
		want []int
	}{
		{tail: 0, want: []int{1 << 20, 1 << 20}},
		{tail: 5, want: []int{1 << 20, 1 << 20, 5}},
	} {
		t.Run(fmt.Sprintf("2 MiB and %d bytes", tc.tail), func(t *testing.T) {
			t.Parallel()
			steps := []plainStep{{plain: repeatByte(1, 1<<20)}, {plain: repeatByte(2, 1<<20)}}
			if tc.tail > 0 {
				steps = append(steps, plainStep{plain: repeatByte(3, tc.tail)})
			}
			rig := newStreamRig(steps...)
			store := rig.h.host.storeFor(unitVault)
			store.appendErr, store.appendErrAt = errUnitStoreApp, len(tc.want)+1

			if err := rig.execute(t); err != nil {
				t.Fatal(err)
			}

			var lengths []int
			for _, call := range store.appendCalls {
				lengths = append(lengths, call.length)
			}
			if !slices.Equal(lengths, tc.want) {
				t.Errorf("appends = %v, want %v", lengths, tc.want)
			}
		})
	}
}

func TestStageStream_CountsEachStoredByteOfTheBody(t *testing.T) {
	t.Parallel()
	rig := newStreamRig(plainStep{plain: []byte("frame-1"), boundary: true, chunk: 1}, plainStep{plain: []byte("frame-22")})

	if err := rig.execute(t); err != nil {
		t.Fatal(err)
	}

	if got := rig.progress.getTotal(); got != 15 {
		t.Errorf("bytes counted = %d (%v), want the 15 the body gave", got, rig.progress.moved)
	}
}

func (r *streamRig) keepResumable(savedPlain []byte) {
	stored := slices.Concat([]byte(streamHeader), savedPlain)
	r.h.host.storeFor(unitVault).files[note.GetStoredName(r.in.FileID)] = slices.Clone(savedPlain)
	r.h.entries.byVault[unitVault] = []transfer.DownloadEntry{{
		FileID: r.in.FileID, Path: r.in.Path, BlobID: r.in.BlobID, Header: []byte(streamHeader), NextChunk: 1,
		StoredHashState: stored, StagedName: note.GetStoredName(r.in.FileID), MetaHash: r.in.Hash, HeadRev: r.in.HeadRev,
	}}
	r.h.cipher.offsetsFn = func(_ []byte, next uint64) (int64, int64, bool) {
		if next == 1 {
			return int64(len(stored)), int64(len(savedPlain)), true
		}
		return 0, 0, true
	}
	r.h.cipher.openStreamFromFn = func(_ [32]byte, _ [16]byte, _ []byte, _ uint64, _ int64, body io.Reader) (ports.PlainBlob, error) {
		r.plain.source = body
		return r.plain, nil
	}
}

func TestStageStream_ResumesFromASavedPosition(t *testing.T) {
	t.Parallel()
	stored := []byte("frame-1")
	rig := newStreamRig(plainStep{plain: []byte("frame-2")})
	rig.in.Hash, rig.in.Size = note.Hash([]byte("frame-1frame-2")), 14
	rig.in.BlobHash = sha256Bytes(slices.Concat([]byte(streamHeader), []byte("frame-1frame-2")))
	rig.keepResumable(stored)

	if err := rig.execute(t); err != nil {
		t.Fatal(err)
	}

	if rig.h.cipher.openStreamFromCalls != 1 || string(rig.readStagedBytes()) != "frame-1frame-2" {
		t.Errorf("resumed %d times with %q staged, want once with both frames", rig.h.cipher.openStreamFromCalls, rig.readStagedBytes())
	}
	if got, want := rig.progress.getTotal(), int64(len(streamHeader)+14); got != want {
		t.Errorf("bytes counted = %d (%v), want %d: the stored bytes and those the body gave", got, rig.progress.moved, want)
	}
}

func TestStageStream_KeepsTheStagedBytesOfASavedPositionWhenTheBodyBreaksAgain(t *testing.T) {
	t.Parallel()
	stored := []byte("frame-1")
	rig := newStreamRig(plainStep{plain: []byte("frag")}, plainStep{plain: []byte("ment"), err: errUnitNetwork})
	rig.keepResumable(stored)

	if err := rig.execute(t); !errors.Is(err, errUnitNetwork) {
		t.Fatalf("Execute = %v, want the failure of the body", err)
	}

	if got := string(rig.readStagedBytes()); got != "frame-1" {
		t.Errorf("staged bytes = %q, want the stored chunk alone", got)
	}
}

func TestStageStream_StartsAgainFromAPositionOfAnotherDownload(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(r *streamRig, e *transfer.DownloadEntry){
		"another blob":       func(_ *streamRig, e *transfer.DownloadEntry) { e.BlobID = []byte("blob-before") },
		"another plain hash": func(_ *streamRig, e *transfer.DownloadEntry) { e.MetaHash = note.Hash([]byte("before")) },
		"no chunk acquired": func(r *streamRig, e *transfer.DownloadEntry) {
			e.NextChunk = 0
			r.h.host.storeFor(unitVault).files[e.StagedName] = nil
		},
		"a header unreadable": func(_ *streamRig, e *transfer.DownloadEntry) { e.Header = []byte("broken") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rig := newStreamRig(plainStep{plain: []byte("frame-1")})
			rig.keepResumable([]byte("frame-0"))
			change(rig, &rig.h.entries.byVault[unitVault][0])
			offsets := rig.h.cipher.offsetsFn
			rig.h.cipher.offsetsFn = func(header []byte, next uint64) (int64, int64, bool) {
				if bytes.Equal(header, []byte("broken")) {
					return 0, int64(len("frame-0")), false
				}
				return offsets(header, next)
			}

			if err := rig.execute(t); err != nil {
				t.Fatal(err)
			}

			if rig.h.cipher.openStreamCalls != 1 || rig.h.cipher.openStreamFromCalls != 0 || string(rig.readStagedBytes()) != "frame-1" {
				t.Errorf("new opens %d, resumed opens %d, staged %q, want one new download of frame-1",
					rig.h.cipher.openStreamCalls, rig.h.cipher.openStreamFromCalls, rig.readStagedBytes())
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
		wantLen := uint64(note.BigFileLimit + 1)
		// Use a reader that reports wantLen bytes read and EOF via byteCounter directly in stageBody.
		body := &byteCounter{source: &fakeReadCloser{}, count: int64(wantLen), want: int64(wantLen), isEnded: true}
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
		// The position after chunk 1 is kept once, when the read fails.
		if h.entries.writeCalls != 1 {
			t.Fatalf("writeCalls = %d, want 1", h.entries.writeCalls)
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
		// Fail the first write, the one inside keepStarted.
		origWrite := h2.entries
		step := 0
		h2.use.deps.Entries = &failingNthWriteEntries{inner: origWrite, failAt: 1, err: errUnitWriteEnt, count: &step}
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
