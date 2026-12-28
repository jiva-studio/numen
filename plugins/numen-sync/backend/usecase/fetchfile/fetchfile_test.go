package fetchfile

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/fetchfile/fill"
)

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
		if !slices.Equal(h.blobs.openFroms, []int64{0}) {
			t.Fatalf("openFroms = %v, want one open from 0", h.blobs.openFroms)
		}
		if h.blobs.closeCount != 1 {
			t.Fatalf("closeCount = %d, want 1", h.blobs.closeCount)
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
		if err := h2.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, ErrNoRecord) {
			t.Fatalf("missing record: err = %v, want %v", err, ErrNoRecord)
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
