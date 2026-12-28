package fill

import (
	"bytes"
	"encoding/hex"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

var (
	errFakeRead   = errors.New("fake read failure")
	errFakeDelete = errors.New("fake delete failure")
	errFakeFill   = errors.New("fake fill failure")
)

func TestFill_UsesTheHeadOfTheRecord(t *testing.T) {
	plain := []byte("lecture slides")
	h := newFillHarness("Slides.pdf", plain)
	h.state.records = []transfer.FileRecord{h.recordWithHead("Slides.pdf", plain)}

	if _, err := h.fill(t, "Slides.pdf"); err != nil {
		t.Fatal(err)
	}
	if h.head.calls != 0 || string(h.absent.filled["Slides.pdf"]) != string(plain) {
		t.Errorf("server asked %d times, filled %q, want the slides from the record", h.head.calls, h.absent.filled["Slides.pdf"])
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
			h := newFillHarness("Slides.pdf", plain)
			record := h.recordWithHead("Slides.pdf", plain)
			tt.change(&record)
			h.state.records = []transfer.FileRecord{record}

			if _, err := h.fill(t, "Slides.pdf"); err != nil {
				t.Fatal(err)
			}
			if h.head.calls != 1 || len(h.blobs.opens) != 1 || string(h.absent.filled["Slides.pdf"]) != string(plain) {
				t.Errorf("server asked %d times, blob opened %d times, filled %q, want the head of the server read once",
					h.head.calls, len(h.blobs.opens), h.absent.filled["Slides.pdf"])
			}
		})
	}
}

func TestFill_ReturnsTheErrorOfReadingTheHead(t *testing.T) {
	h := newFillHarness("Slides.pdf", []byte("lecture slides"))
	h.head.err = errFakeRead

	if _, err := h.fill(t, "Slides.pdf"); !errors.Is(err, errFakeRead) {
		t.Errorf("fill = %v, want %v", err, errFakeRead)
	}
	if len(h.blobs.opens) != 0 || len(h.absent.filled) != 0 {
		t.Errorf("blob opened %d times, filled %v, want nothing downloaded", len(h.blobs.opens), h.absent.filled)
	}
}

func TestFill_ReadsTheBlobInRangesOfAMebibyte(t *testing.T) {
	plain := bytes.Repeat([]byte("talk "), 524288+52428)
	h := newFillHarness("Talk.mp3", plain)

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
	h := newFillHarness("Slides.pdf", []byte("abc"))
	h.store.files[note.GetFetchPartName(h.blobID)] = []byte("ab")

	count, err := h.fill(t, "Slides.pdf")

	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(count.bytes, []int64{2, 3}) || !slices.Equal(h.blobs.opens, []int64{2}) {
		t.Errorf("bytes reported = %v, opened from %v, want [2 3] from 2", count.bytes, h.blobs.opens)
	}
}

func TestFill_ReadsNoMoreOfTheStreamThanTheBlobSize(t *testing.T) {
	h := newFillHarness("Slides.pdf", []byte("abc"))
	h.store.files[note.GetFetchPartName(h.blobID)] = []byte("ab")
	h.blobs.data = []byte("abcdef")

	if _, err := h.fill(t, "Slides.pdf"); err != nil {
		t.Fatal(err)
	}
	if got := string(h.absent.filled["Slides.pdf"]); got != "abc" {
		t.Errorf("filled = %q, want abc", got)
	}
}

func TestFill_FillsAFileOfOneByte(t *testing.T) {
	h := newFillHarness("Dot.txt", []byte("."))

	count, err := h.fill(t, "Dot.txt")

	if err != nil || !slices.Equal(count.bytes, []int64{0, 1}) {
		t.Errorf("fill = (%v, bytes %v), want the byte and [0 1]", err, count.bytes)
	}
}

func TestFill_KeepsThePartOfABlobTheServerEndedEarly(t *testing.T) {
	h := newFillHarness("Slides.pdf", []byte("abcdef"))
	h.blobs.breakAt, h.blobs.isCut = 3, true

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
	h := newFillHarness("Slides.pdf", []byte("abc"))
	h.blobs.isCut = true

	count, err := h.fill(t, "Slides.pdf")

	if !errors.Is(err, note.ErrCorruptBlob) || !slices.Equal(count.bytes, []int64{0}) {
		t.Errorf("fill = (%v, bytes %v), want a corrupt blob and [0]", err, count.bytes)
	}
}

func TestFill_KeepsTheBytesBeforeABreakForTheNextDownload(t *testing.T) {
	h := newFillHarness("Slides.pdf", []byte("abcdef"))
	reset := errors.New("the connection was reset")
	h.blobs.breakAt, h.blobs.breakErr = 3, reset

	if _, err := h.fill(t, "Slides.pdf"); !errors.Is(err, reset) || !slices.Equal(h.blobs.opens, []int64{0}) {
		t.Fatalf("fill err = %v, opened from %v, want %v after one stream from 0", err, h.blobs.opens, reset)
	}
	if _, err := h.fill(t, "Slides.pdf"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(h.blobs.opens, []int64{0, 3}) || string(h.absent.filled["Slides.pdf"]) != "abcdef" {
		t.Errorf("opened from %v, filled %q, want 0 then 3 and the whole file", h.blobs.opens, h.absent.filled["Slides.pdf"])
	}
}

func TestFill_ReturnsTheErrorOfReadingTheStoredPart(t *testing.T) {
	h := newFillHarness("Slides.pdf", []byte("abc"))
	h.store.readErr[note.GetFetchPartName(h.blobID)] = errFakeRead

	if _, err := h.fill(t, "Slides.pdf"); !errors.Is(err, errFakeRead) {
		t.Errorf("fill err = %v, want %v", err, errFakeRead)
	}
}

func TestFill_ReturnsTheErrorOfDroppingAPartLongerThanTheBlob(t *testing.T) {
	h := newFillHarness("Slides.pdf", []byte("abc"))
	part := note.GetFetchPartName(h.blobID)
	h.store.files[part] = []byte("abcdefgh")
	h.store.deleteErr[part] = errFakeDelete

	if _, err := h.fill(t, "Slides.pdf"); !errors.Is(err, errFakeDelete) {
		t.Errorf("fill err = %v, want %v", err, errFakeDelete)
	}
	if len(h.blobs.opens) != 0 {
		t.Errorf("blob opened from %v, want no read after the failed drop", h.blobs.opens)
	}
}

func TestFill_ReadsAFileOfTheBigLimitWithoutTheStager(t *testing.T) {
	plain := []byte("abc")
	h := newFillHarness("Film.mp4", plain)
	h.head.rev.BlobSize = note.BigFileLimit
	h.store.readErr[note.GetFetchPartName(h.blobID)] = errFakeRead

	if _, err := h.fill(t, "Film.mp4"); !errors.Is(err, errFakeRead) || h.stager.execCalls != 0 {
		t.Errorf("fill err = %v, stager calls = %d, want %v and no stager", err, h.stager.execCalls, errFakeRead)
	}
}

func TestFill_ForgetsTheStagedFileOnAHashMismatch(t *testing.T) {
	plain := []byte("large-stub")
	h := newFillHarness("Film.mp4", plain)
	h.head.rev.BlobSize = note.BigFileLimit + 1
	h.store.files[h.stager.stagedName] = slices.Clone(plain)
	h.absent.fillErr = host.ErrHashMismatch

	count, err := h.fill(t, "Film.mp4")

	_, isStaged := h.store.files[h.stager.stagedName]
	if !errors.Is(err, host.ErrHashMismatch) || h.stager.forgetCalls != 1 || isStaged || !count.staged {
		t.Errorf("fill err = %v, forgot %d, staged file kept %v, want the mismatch, one forget and the file deleted",
			err, h.stager.forgetCalls, isStaged)
	}
}

func TestFill_FillsTheListedFileOfThePath(t *testing.T) {
	plain := []byte("lecture slides")
	h := newFillHarness("Slides.pdf", plain)
	h.absent.listed = append([]host.AbsentFile{{Path: "Notes.pdf", Size: 99, Hash: note.Hash([]byte("notes"))}}, h.absent.listed...)
	other := transfer.FileRecord{FileID: bytes.Repeat([]byte{0x66}, 16), Path: "Notes.pdf"}
	h.state.records = []transfer.FileRecord{other, h.recordWithHead("Slides.pdf", plain)}

	count, err := h.fill(t, "Slides.pdf")

	if err != nil {
		t.Fatal(err)
	}
	if count.total != int64(len(plain)) || h.head.calls != 0 || string(h.absent.filled["Slides.pdf"]) != string(plain) {
		t.Errorf("total = %d, server asked %d times, filled %q, want the slides from their own record",
			count.total, h.head.calls, h.absent.filled["Slides.pdf"])
	}
}

func TestFill_ReturnsTheErrorOfAnUnreadableRemoteID(t *testing.T) {
	h := newFillHarness("Slides.pdf", []byte("abc"))
	h.state.link.RemoteVaultID = "abc"

	if _, err := h.fill(t, "Slides.pdf"); !errors.Is(err, hex.ErrLength) {
		t.Errorf("fill err = %v, want %v", err, hex.ErrLength)
	}
}

func TestFill_KeepsThePartOfABlobOfNoSize(t *testing.T) {
	h := newFillHarness("Zero.pdf", []byte("a"))
	h.head.rev.BlobSize = 0

	if _, err := h.fill(t, "Zero.pdf"); !errors.Is(err, note.ErrCorruptBlob) {
		t.Fatalf("fill err = %v, want %v", err, note.ErrCorruptBlob)
	}
	if slices.Contains(h.store.deleted, note.GetFetchPartName(h.blobID)) {
		t.Errorf("deleted = %v, want the part left alone", h.store.deleted)
	}
}

func TestFill_RefusesAFileNeitherListedNorRecorded(t *testing.T) {
	h := newFillHarness("Slides.pdf", []byte("abc"))
	h.absent.listed = nil
	h.state.records = []transfer.FileRecord{{FileID: h.fileID, Path: "Notes.pdf"}}
	h.files.Data["Slides.pdf"] = []byte("abc")

	if _, err := h.fill(t, "Slides.pdf"); !errors.Is(err, transfer.ErrNotAbsent) {
		t.Errorf("fill err = %v, want %v", err, transfer.ErrNotAbsent)
	}
}

func TestFill_ReturnsTheErrorOfFillingTheHeadOfTheRecord(t *testing.T) {
	plain := []byte("lecture slides")
	h := newFillHarness("Slides.pdf", plain)
	h.state.records = []transfer.FileRecord{h.recordWithHead("Slides.pdf", plain)}
	h.absent.fillErr = errFakeFill

	if _, err := h.fill(t, "Slides.pdf"); !errors.Is(err, errFakeFill) || h.head.calls != 0 {
		t.Errorf("fill err = %v, server asked %d times, want %v and no server read", err, h.head.calls, errFakeFill)
	}
}

func TestFill_AsksTheServerForTheHeadWhenTheBlobOfTheRecordIsMissing(t *testing.T) {
	plain := []byte("lecture slides")
	h := newFillHarness("Slides.pdf", plain)
	h.state.records = []transfer.FileRecord{h.recordWithHead("Slides.pdf", plain)}
	h.blobs.openErr = transfer.ErrBlobMissing

	if _, err := h.fill(t, "Slides.pdf"); err != nil {
		t.Fatal(err)
	}
	if h.head.calls != 1 || string(h.absent.filled["Slides.pdf"]) != string(plain) {
		t.Errorf("server asked %d times, filled %q, want the slides of the head of the server", h.head.calls, h.absent.filled["Slides.pdf"])
	}
}

func TestFill_ReturnsTheErrorOfClosingABrokenStream(t *testing.T) {
	h := newFillHarness("Slides.pdf", []byte("abc"))
	reset := errors.New("the connection was reset")
	closed := errors.New("the connection is already closed")
	h.blobs.breakErr, h.blobs.closeErr = reset, closed

	if _, err := h.fill(t, "Slides.pdf"); !errors.Is(err, reset) || !errors.Is(err, closed) {
		t.Errorf("fill err = %v, want %v and %v", err, reset, closed)
	}
}
