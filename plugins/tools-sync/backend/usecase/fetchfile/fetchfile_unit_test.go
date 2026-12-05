package fetchfile

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchfile/fill"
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
		if !slices.Equal(h.blobs.openFroms, []int64{0, fill.RangeSize}) {
			t.Fatalf("openFroms = %v, want [0 %d]", h.blobs.openFroms, fill.RangeSize)
		}
		if h.blobs.closeCount != 2 {
			t.Fatalf("closeCount = %d, want 2", h.blobs.closeCount)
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
		if err := h2.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, ErrNotAbsent) {
			t.Fatalf("missing record: err = %v, want %v", err, ErrNotAbsent)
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

func TestFetchFile_ReadHeadAuthorsAndMetaPaths(t *testing.T) {
	t.Parallel()

	t.Run("getAuthors errors", func(t *testing.T) {
		t.Parallel()
		h1 := newFetchHarness(t, "A.pdf", []byte("a"))
		h1.identity.err = errFakeFetchBoom
		if err := h1.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, errFakeFetchBoom) {
			t.Fatalf("identity err = %v, want %v", err, errFakeFetchBoom)
		}

		h2 := newFetchHarness(t, "A.pdf", []byte("a"))
		h2.chain.err = errFakeFetchBoom
		if err := h2.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, errFakeFetchBoom) {
			t.Fatalf("chain err = %v, want %v", err, errFakeFetchBoom)
		}

		h3 := newFetchHarness(t, "A.pdf", []byte("a"))
		other := newFakeFetchAccount(t)
		h3.chain.chain = other.chain.Bytes()
		if err := h3.uc.Execute(t.Context(), testFetchVault, "A.pdf"); err == nil {
			t.Fatal("expected error for untrusted account chain")
		}
	})

	t.Run("pagination skips nil, other files, and deleted revisions to find head on page two", func(t *testing.T) {
		t.Parallel()
		plain := []byte("page-two-content")
		h := newFetchHarness(t, "Two.pdf", plain)
		otherFile := h.makeStoredRevision(t, 1, bytes.Repeat([]byte{0x99}, 16), h.blobID, "Other.pdf", plain, uint64(len(plain)), 0, h.vaultKey)
		deletedSame := h.makeStoredRevision(t, 2, h.fileID, h.blobID, "Two.pdf", plain, uint64(len(plain)), 0, h.vaultKey)
		deletedSame.Revision.IsDeleted = true
		realHead := h.makeStoredRevision(t, 3, h.fileID, h.blobID, "Two.pdf", plain, uint64(len(plain)), 0, h.vaultKey)

		h.revisions.pages = []note.RevisionPage{
			{Changes: []*note.StoredRevision{nil, {Revision: nil}, otherFile, deletedSame}, NextSeq: 2, HasMore: true},
			{Changes: []*note.StoredRevision{realHead}, NextSeq: 3, HasMore: false},
		}

		if err := h.uc.Execute(t.Context(), testFetchVault, "Two.pdf"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !slices.Equal(h.revisions.sinceCalls, []uint64{0, 2}) {
			t.Fatalf("sinceCalls = %v, want [0 2]", h.revisions.sinceCalls)
		}
		if !slices.Equal(h.format.checkPages, []int{1}) {
			t.Fatalf("checkPages = %v, want [1]", h.format.checkPages)
		}
	})

	t.Run("GetPage error, CheckPage stuck, and missing head ErrHeadChanged", func(t *testing.T) {
		t.Parallel()
		h1 := newFetchHarness(t, "A.pdf", []byte("a"))
		h1.revisions.err = errFakeFetchBoom
		if err := h1.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, errFakeFetchBoom) {
			t.Fatalf("GetPage err = %v, want %v", err, errFakeFetchBoom)
		}

		h2 := newFetchHarness(t, "A.pdf", []byte("a"))
		h2.revisions.pages = []note.RevisionPage{{Changes: nil, NextSeq: 0, HasMore: true}}
		if err := h2.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, note.ErrPageStuck) {
			t.Fatalf("CheckPage err = %v, want %v", err, note.ErrPageStuck)
		}

		h3 := newFetchHarness(t, "A.pdf", []byte("a"))
		h3.revisions.pages = []note.RevisionPage{{Changes: nil, NextSeq: 1, HasMore: false}}
		if err := h3.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, ErrHeadChanged) {
			t.Fatalf("not found err = %v, want %v", err, ErrHeadChanged)
		}
	})

	t.Run("unverified revision, hash mismatch, short key, and unknown epoch", func(t *testing.T) {
		t.Parallel()
		plain := []byte("data")

		// Bad signature -> note.ErrUnverified.
		h1 := newFetchHarness(t, "A.pdf", plain)
		h1.revisions.pages[0].Changes[0].Revision.Signature[0] ^= 0xff
		if err := h1.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, note.ErrUnverified) {
			t.Fatalf("bad sig: err = %v, want %v", err, note.ErrUnverified)
		}

		// Meta hash != absent entry hash -> ErrHeadChanged.
		h2 := newFetchHarness(t, "A.pdf", plain)
		h2.absent.listed[0].Hash = note.Hash([]byte("different"))
		if err := h2.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, ErrHeadChanged) {
			t.Fatalf("hash mismatch: err = %v, want %v", err, ErrHeadChanged)
		}

		// Meta key wrong length -> ErrHeadChanged.
		h3 := newFetchHarness(t, "A.pdf", plain)
		badMeta := note.Meta{Path: "A.pdf", Size: int64(len(plain)), Hash: note.Hash(plain), Key: []byte{1, 2, 3}}
		encBad, err := syncformat.New().SealVaultMeta(rand.Reader, h3.vaultKey, h3.remoteID, h3.fileID, badMeta)
		if err != nil {
			t.Fatal(err)
		}
		rev3 := h3.revisions.pages[0].Changes[0].Revision
		rev3.EncryptedMeta = encBad
		rev3.Signature = fakeFetchSign(rev3.AuthorKey, h3.format.GetRevisionMessage(rev3))
		id3 := h3.format.GetRevisionID(rev3)
		h3.revisions.pages[0].Changes[0].ID = id3[:]
		if err := h3.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, ErrHeadChanged) {
			t.Fatalf("short key: err = %v, want %v", err, ErrHeadChanged)
		}

		// Unknown epoch -> ErrHeadChanged.
		h4 := newFetchHarness(t, "A.pdf", plain)
		h4.revisions.pages[0].Changes[0] = h4.makeStoredRevision(t, 1, h4.fileID, h4.blobID, "A.pdf", plain, uint64(len(plain)), 9, h4.vaultKey)
		if err := h4.uc.Execute(t.Context(), testFetchVault, "A.pdf"); !errors.Is(err, ErrHeadChanged) {
			t.Fatalf("unknown epoch: err = %v, want %v", err, ErrHeadChanged)
		}

		// Later epoch key in LaterKeys succeeds.
		h5 := newFetchHarness(t, "Later.pdf", plain)
		var epoch1Key [32]byte
		for i := range epoch1Key {
			epoch1Key[i] = byte(0xa0 + i)
		}
		h5.state.link.LaterKeys = []vaultlink.SealedKey{{Epoch: 1, Sealed: epoch1Key[:]}}
		h5.revisions.pages[0].Changes[0] = h5.makeStoredRevision(t, 1, h5.fileID, h5.blobID, "Later.pdf", plain, uint64(len(plain)), 1, epoch1Key)
		if err := h5.uc.Execute(t.Context(), testFetchVault, "Later.pdf"); err != nil {
			t.Fatalf("later epoch: unexpected error: %v", err)
		}
	})

	t.Run("shared revision opens via SharesReader and handles missing share or key", func(t *testing.T) {
		t.Parallel()
		plain := []byte("shared-file")
		shareID := bytes.Repeat([]byte{0x66}, 16)
		var shareKey [32]byte
		for i := range shareKey {
			shareKey[i] = byte(0x40 + i)
		}

		makeShared := func(t *testing.T, h *fetchHarness, epoch uint32) {
			t.Helper()
			meta := note.Meta{Path: "Shared.pdf", Size: int64(len(plain)), Hash: note.Hash(plain), Key: h.fileKey[:]}
			encMeta, err := syncformat.New().SealShareMeta(rand.Reader, shareKey, shareID, h.fileID, epoch, meta)
			if err != nil {
				t.Fatal(err)
			}
			blobSum := sha256.Sum256(plain)
			rev := &note.Revision{
				VaultID:       h.remoteID,
				FileID:        h.fileID,
				BlobID:        h.blobID,
				BlobHash:      blobSum[:],
				BlobSize:      uint64(len(plain)),
				EncryptedMeta: encMeta,
				ShareRootID:   shareID,
				Epoch:         epoch,
				AuthorKey:     h.account.device.Public().Sign,
				FileVersion:   1,
			}
			rev.Signature = fakeFetchSign(rev.AuthorKey, h.format.GetRevisionMessage(rev))
			id := h.format.GetRevisionID(rev)
			h.revisions.pages = []note.RevisionPage{{Changes: []*note.StoredRevision{{Revision: rev, ID: id[:], Seq: 1}}}}
		}

		// Happy path.
		h1 := newFetchHarness(t, "Shared.pdf", plain)
		makeShared(t, h1, 2)
		h1.shares.roots = []share.Root{{ID: shareID, Keys: share.Keys{{Epoch: 2, Key: shareKey[:]}}}}
		if err := h1.uc.Execute(t.Context(), testFetchVault, "Shared.pdf"); err != nil {
			t.Fatalf("shared happy: unexpected error: %v", err)
		}

		// Nil Shares dep -> ErrHeadChanged.
		h2 := newFetchHarness(t, "Shared.pdf", plain)
		makeShared(t, h2, 2)
		h2.deps.Shares = nil
		h2.uc = newFetchFile(h2.deps)
		if err := h2.uc.Execute(t.Context(), testFetchVault, "Shared.pdf"); !errors.Is(err, ErrHeadChanged) {
			t.Fatalf("nil shares: err = %v, want %v", err, ErrHeadChanged)
		}

		// Shares.Execute error propagates.
		h3 := newFetchHarness(t, "Shared.pdf", plain)
		makeShared(t, h3, 2)
		h3.shares.err = errFakeFetchBoom
		if err := h3.uc.Execute(t.Context(), testFetchVault, "Shared.pdf"); !errors.Is(err, errFakeFetchBoom) {
			t.Fatalf("shares err = %v, want %v", err, errFakeFetchBoom)
		}

		// Share root not found -> ErrHeadChanged.
		h4 := newFetchHarness(t, "Shared.pdf", plain)
		makeShared(t, h4, 2)
		h4.shares.roots = nil
		if err := h4.uc.Execute(t.Context(), testFetchVault, "Shared.pdf"); !errors.Is(err, ErrHeadChanged) {
			t.Fatalf("root missing: err = %v, want %v", err, ErrHeadChanged)
		}

		// Share epoch key not found -> ErrHeadChanged.
		h5 := newFetchHarness(t, "Shared.pdf", plain)
		makeShared(t, h5, 2)
		h5.shares.roots = []share.Root{{ID: shareID, Keys: share.Keys{{Epoch: 0, Key: shareKey[:]}}}}
		if err := h5.uc.Execute(t.Context(), testFetchVault, "Shared.pdf"); !errors.Is(err, ErrHeadChanged) {
			t.Fatalf("epoch missing: err = %v, want %v", err, ErrHeadChanged)
		}
	})
}
