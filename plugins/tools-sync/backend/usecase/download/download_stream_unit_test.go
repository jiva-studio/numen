package download

import (
	"bytes"
	"io"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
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
