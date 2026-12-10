package download

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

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
	if _, exists := h.use.vaults[unitVault].held["a.part"]; exists {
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

	if firstLock.entries.TryLock() {
		firstLock.entries.Unlock()
		t.Fatal("vault mutex was not locked by lockEntries")
	}

	unlock1()

	if !firstLock.entries.TryLock() {
		t.Fatal("vault mutex was not released by unlock")
	}
	firstLock.entries.Unlock()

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
