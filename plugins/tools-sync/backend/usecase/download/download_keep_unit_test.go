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
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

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
