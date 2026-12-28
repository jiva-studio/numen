package download

import (
	"bytes"
	"context"
	"errors"
	"io"
	"runtime"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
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
				t.Errorf("GetBlobPart args = (%x, %x), want (%x, %x)", h.blobs.lastGetVault, h.blobs.lastGetBlob, in.RemoteID, in.BlobID)
			}
			if want := [2]int64{0, int64(len(blob))}; h.blobs.lastGetRange != want {
				t.Errorf("GetBlobPart start and size = %v, want the whole blob %v", h.blobs.lastGetRange, want)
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

func (u *DownloadFile) countTurns() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return len(u.files)
}

func TestDownloadFile_RunsOneDownloadOfAFileAtATime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		u := newUnitHarness().use
		fileID := makeFileID(0x51)
		leaveFirst, err := u.takeTurn(t.Context(), unitVault, fileID)
		if err != nil {
			t.Fatal(err)
		}
		acquired := make(chan func())
		go func() {
			leave, err := u.takeTurn(t.Context(), unitVault, fileID)
			if err != nil {
				t.Error(err)
			}
			acquired <- leave
		}()
		synctest.Wait()
		select {
		case <-acquired:
			t.Fatal("a second download took the turn of the file while the first blocked it")
		default:
		}

		leaveFirst()
		leaveSecond := <-acquired

		if got := u.countTurns(); got != 1 {
			t.Errorf("turns = %d while the second download holds its turn, want 1", got)
		}
		leaveSecond()
		if got := u.countTurns(); got != 0 {
			t.Errorf("turns = %d after both downloads ended, want none", got)
		}
	})
}

func TestDownloadFile_ForgetsTheTurnOfADownloadThatEnded(t *testing.T) {
	t.Parallel()
	h := newUnitHarness()
	in := makeWholeInput([]byte("sealed"), []byte("plain"))
	h.blobs.getBlobData, h.cipher.openPlain = []byte("sealed"), []byte("plain")

	if _, err := h.use.Execute(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	if err := h.use.Discard(t.Context(), unitVault, in.FileID); err != nil {
		t.Fatal(err)
	}

	if got := h.use.countTurns(); got != 0 {
		t.Errorf("turns = %d after the downloads ended, want none", got)
	}
}

func TestDownloadFile_ReturnsWhenTheContextEndsWhileAnotherDownloadOfTheFileRuns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newUnitHarness()
		in := makeWholeInput([]byte("sealed"), []byte("plain"))
		leave, err := h.use.takeTurn(t.Context(), unitVault, in.FileID)
		if err != nil {
			t.Fatal(err)
		}
		defer leave()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		_, executeErr := h.use.Execute(ctx, in)
		discardErr := h.use.Discard(ctx, unitVault, in.FileID)

		if !errors.Is(executeErr, context.Canceled) || !errors.Is(discardErr, context.Canceled) {
			t.Errorf("Execute = %v and Discard = %v, want both canceled", executeErr, discardErr)
		}
		if h.blobs.getBlobCalls != 0 || len(h.host.storeFor(unitVault).deleteCalls) != 0 {
			t.Errorf("blob reads = %d and deletes = %v, want none", h.blobs.getBlobCalls, h.host.storeFor(unitVault).deleteCalls)
		}
	})
}

func TestStageWhole_CountsTheBytesOfTheBlobOfACountedDownload(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		blob      []byte
		isCounted bool
		want      []int64
	}{
		{name: "a counted blob of one byte", blob: []byte("x"), isCounted: true, want: []int64{1}},
		{name: "a counted empty blob", blob: []byte{}, isCounted: true, want: nil},
		{name: "a blob not counted", blob: []byte("x"), isCounted: false, want: nil},
		{name: "a counted blob with no progress", blob: []byte("x"), isCounted: true, want: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newUnitHarness()
			progress := &countedProgress{}
			if tc.name != "a counted blob with no progress" {
				h.use.deps.Progress = progress
			}
			in := makeWholeInput(tc.blob, []byte("plain"))
			in.IsCounted = tc.isCounted
			h.blobs.getBlobData, h.cipher.openPlain = tc.blob, []byte("plain")

			if _, err := h.use.Execute(t.Context(), in); err != nil {
				t.Fatal(err)
			}

			if !slices.Equal(progress.moved, tc.want) {
				t.Errorf("counts = %v, want %v", progress.moved, tc.want)
			}
		})
	}
}

func TestStageWhole_FailsTheIntegrityOfABlobThatDoesNotOpen(t *testing.T) {
	t.Parallel()
	h := newUnitHarness()
	in := makeWholeInput([]byte("sealed"), nil)
	h.blobs.getBlobData, h.cipher.openErr = []byte("sealed"), errUnitDecode

	_, err := h.use.Execute(t.Context(), in)

	if !errors.Is(err, ErrIntegrity) {
		t.Errorf("Execute = %v, want ErrIntegrity for an empty file whose blob does not open", err)
	}
	if _, isStaged := h.host.storeFor(unitVault).files[note.GetStoredName(in.FileID)]; isStaged {
		t.Error("the blob that does not open was staged")
	}
}

func TestStagePlain_StagesTheBytesInAppendsOfOneMebibyte(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		size int
		want []int
	}{
		{size: 0, want: []int{0}},
		{size: 2 << 20, want: []int{1 << 20, 1 << 20}},
		{size: 2<<20 + 5, want: []int{1 << 20, 1 << 20, 5}},
	} {
		h := newUnitHarness()
		store := h.host.storeFor(unitVault)
		store.appendErr, store.appendErrAt = errUnitStoreApp, len(tc.want)+1

		if _, err := h.use.StagePlain(t.Context(), unitVault, makeFileID(0x61), make([]byte, tc.size)); err != nil {
			t.Fatal(err)
		}

		var lengths []int
		for _, call := range store.appendCalls {
			lengths = append(lengths, call.length)
		}
		if !slices.Equal(lengths, tc.want) {
			t.Errorf("appends of %d bytes = %v, want %v", tc.size, lengths, tc.want)
		}
	}
}

// overlappingEntries lets the other goroutines run between the read and the write of a change.
type overlappingEntries struct {
	mu      sync.Mutex
	entries *fakeEntries
	onRead  func(id domain.VaultID)
}

func (e *overlappingEntries) ReadDownloads(ctx context.Context, id domain.VaultID) ([]transfer.DownloadEntry, error) {
	e.mu.Lock()
	read, err := e.entries.ReadDownloads(ctx, id)
	e.mu.Unlock()
	e.onRead(id)
	return read, err
}

func (e *overlappingEntries) WriteDownloads(ctx context.Context, id domain.VaultID, entries []transfer.DownloadEntry) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.entries.WriteDownloads(ctx, id, entries)
}

func TestForget_LosesNoChangeOfAnotherFileMadeAtOnce(t *testing.T) {
	h := newUnitHarness()
	const files = byte(40)
	for file := range files {
		h.entries.byVault[unitVault] = append(h.entries.byVault[unitVault], transfer.DownloadEntry{FileID: makeFileID(file)})
	}
	h.use.deps.Entries = &overlappingEntries{entries: h.entries, onRead: func(domain.VaultID) {
		for range 100 {
			runtime.Gosched()
		}
	}}

	var group sync.WaitGroup
	for file := range files {
		group.Go(func() {
			if err := h.use.Forget(t.Context(), unitVault, makeFileID(file)); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()

	if left := h.entries.byVault[unitVault]; len(left) != 0 {
		t.Errorf("%d entries are left, want none", len(left))
	}
}

func TestForget_DoesNotWaitForAChangeOfAnotherVault(t *testing.T) {
	h := newUnitHarness()
	fileID := makeFileID(1)
	h.entries.byVault[unitVault] = []transfer.DownloadEntry{{FileID: fileID}}
	h.entries.byVault[unitOtherVault] = []transfer.DownloadEntry{{FileID: fileID}}
	h.use.deps.Entries = &overlappingEntries{entries: h.entries, onRead: func(id domain.VaultID) {
		if id != unitVault {
			return
		}
		if err := h.use.Forget(t.Context(), unitOtherVault, fileID); err != nil {
			t.Error(err)
		}
	}}

	if err := h.use.Forget(t.Context(), unitVault, fileID); err != nil {
		t.Fatal(err)
	}

	if len(h.entries.byVault[unitVault]) != 0 || len(h.entries.byVault[unitOtherVault]) != 0 {
		t.Errorf("entries = %+v, want none in either vault", h.entries.byVault)
	}
}

func TestSweep_ReadsTheAbsentFilesWithoutLockingTheDownloads(t *testing.T) {
	h := newUnitHarness()
	h.host.storeFor(unitVault).files["fetch-0bad.part"] = []byte("coming in")
	h.entries.byVault[unitVault] = []transfer.DownloadEntry{{FileID: makeFileID(1)}}
	h.host.absentFor(unitVault).onList = func() {
		forgot := make(chan error, 1)
		go func() { forgot <- h.use.Forget(t.Context(), unitVault, makeFileID(1)) }()
		select {
		case err := <-forgot:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("Forget waits for the sweep while the list of absent files is read")
		}
	}

	if err := h.use.Sweep(t.Context(), unitVault); err != nil {
		t.Fatal(err)
	}

	if calls := h.host.absentFor(unitVault).listCalls; calls != 1 {
		t.Errorf("the absent files are listed %d times, want once", calls)
	}
}
