package download

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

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
