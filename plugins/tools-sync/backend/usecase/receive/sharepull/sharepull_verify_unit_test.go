package sharepull

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/receivetest"
)

func TestPullShare_PaginationAndCheckPage(t *testing.T) {
	t.Parallel()

	t.Run("multi page advances cursor and applies both pages", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.links.link.ServerSeq = 5
		c1 := h.makeShareChange(t, 6, bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{0xa1}, 16), "First.md", []byte("one"), 1, 0, h.epochKey0)
		c2 := h.makeShareChange(t, 10, bytes.Repeat([]byte{2}, 16), bytes.Repeat([]byte{0xa2}, 16), "Second.md", []byte("two"), 1, 0, h.epochKey0)
		h.shares.pages = []note.SharePage{
			{Changes: []*note.SharedRevision{c1}, NextSeq: 6, HasMore: true},
			{Changes: []*note.SharedRevision{c2}, NextSeq: 10, HasMore: false},
		}

		res, err := h.uc.Execute(t.Context(), testPullVault)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !slices.Equal(res.Applied, []string{"First.md", "Second.md"}) {
			t.Fatalf("Applied = %v, want [First.md Second.md]", res.Applied)
		}
		if !slices.Equal(h.shares.pageSinces, []uint64{5, 6}) {
			t.Fatalf("pageSinces = %v, want [5 6]", h.shares.pageSinces)
		}
		if !slices.Equal(h.revFormat.CheckPages, []int{1}) || !slices.Equal(h.revFormat.CheckSinces, []uint64{5}) || !slices.Equal(h.revFormat.CheckNexts, []uint64{6}) {
			t.Fatalf("CheckPage calls = (%v, %v, %v), want ([1], [5], [6])", h.revFormat.CheckPages, h.revFormat.CheckSinces, h.revFormat.CheckNexts)
		}
		if h.links.link.ServerSeq != 10 {
			t.Fatalf("ServerSeq = %d, want 10", h.links.link.ServerSeq)
		}
	})

	t.Run("checkPage error stops pagination", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.links.link.ServerSeq = 5
		h.shares.pages = []note.SharePage{
			{Changes: nil, NextSeq: 5, HasMore: true},
		}
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, note.ErrPageStuck) {
			t.Fatalf("err = %v, want %v", err, note.ErrPageStuck)
		}
	})

	t.Run("save writeRecords error propagates", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		h.records.WriteErr = errFakePullBoom
		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, errFakePullBoom) {
			t.Fatalf("err = %v, want %v", err, errFakePullBoom)
		}
	})

	t.Run("rate limited stops page and holds seq minus one", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		b1 := bytes.Repeat([]byte{0xb1}, 16)
		b2 := bytes.Repeat([]byte{0xb2}, 16)
		c1 := h.makeShareChange(t, 10, bytes.Repeat([]byte{1}, 16), b1, "A.md", []byte("a"), 1, 0, h.epochKey0)
		c2 := h.makeShareChange(t, 11, bytes.Repeat([]byte{2}, 16), b2, "B.md", []byte("b"), 1, 0, h.epochKey0)
		h.shares.blobErrBy[hex.EncodeToString(b2)] = domainshare.RateLimitedError{RetryAfter: 5 * time.Second}
		h.shares.pages = []note.SharePage{
			{Changes: []*note.SharedRevision{c1, c2}, NextSeq: 20, HasMore: true},
		}

		res, err := h.uc.Execute(t.Context(), testPullVault)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !slices.Equal(res.Applied, []string{"A.md"}) {
			t.Fatalf("Applied = %v, want [A.md]", res.Applied)
		}
		if h.links.link.ServerSeq != 10 {
			t.Fatalf("ServerSeq = %d, want 10 (held at 11-1)", h.links.link.ServerSeq)
		}
		if h.shares.pageCalls != 1 {
			t.Fatalf("pageCalls = %d, want 1", h.shares.pageCalls)
		}
	})
}

func TestPullShare_VerificationAndRollbackChecks(t *testing.T) {
	t.Parallel()

	t.Run("unverified revisions counted and skipped", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		stranger := receivetest.NewPerson(t)

		// 1. Bad meta hash length.
		cBadMetaLen := h.makeShareChange(t, 1, bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{1}, 16), "A.md", []byte("a"), 1, 0, h.epochKey0)
		cBadMetaLen.MetaHash = []byte{1, 2, 3}

		// 2. Meta hash mismatch when HasLeft is false.
		cMetaMismatch := h.makeShareChange(t, 2, bytes.Repeat([]byte{2}, 16), bytes.Repeat([]byte{2}, 16), "B.md", []byte("b"), 1, 0, h.epochKey0)
		cMetaMismatch.MetaHash = bytes.Repeat([]byte{0xff}, 32)

		// 3. Wrong signature length.
		cShortSig := h.makeShareChange(t, 3, bytes.Repeat([]byte{3}, 16), bytes.Repeat([]byte{3}, 16), "C.md", []byte("c"), 1, 0, h.epochKey0)
		cShortSig.Stored.Revision.Signature = []byte{1, 2, 3}

		// 4. Wrong stored ID.
		cWrongID := h.makeShareChange(t, 4, bytes.Repeat([]byte{4}, 16), bytes.Repeat([]byte{4}, 16), "D.md", []byte("d"), 1, 0, h.epochKey0)
		cWrongID.Stored.ID = bytes.Repeat([]byte{0xee}, 32)

		// 5. Untrusted author.
		cUntrusted := h.makeShareChange(t, 5, bytes.Repeat([]byte{5}, 16), bytes.Repeat([]byte{5}, 16), "E.md", []byte("e"), 1, 0, h.epochKey0)
		cUntrusted.Stored.Revision.AuthorKey = stranger.Device.Public().Sign
		mh5 := [32]byte(cUntrusted.MetaHash)
		cUntrusted.Stored.Revision.Signature = receivetest.Sign(cUntrusted.Stored.Revision.AuthorKey, h.revFormat.GetShareRevisionMessage(cUntrusted.Stored.Revision, mh5))
		id5 := h.revFormat.GetShareRevisionID(cUntrusted.Stored.Revision, mh5)
		cUntrusted.Stored.ID = id5[:]

		// 6. Wrong vault ID.
		cWrongVault := h.makeShareChange(t, 6, bytes.Repeat([]byte{6}, 16), bytes.Repeat([]byte{6}, 16), "F.md", []byte("f"), 1, 0, h.epochKey0)
		cWrongVault.Stored.Revision.VaultID = bytes.Repeat([]byte{0x99}, 16)
		mh6 := [32]byte(cWrongVault.MetaHash)
		cWrongVault.Stored.Revision.Signature = receivetest.Sign(cWrongVault.Stored.Revision.AuthorKey, h.revFormat.GetShareRevisionMessage(cWrongVault.Stored.Revision, mh6))
		id6 := h.revFormat.GetShareRevisionID(cWrongVault.Stored.Revision, mh6)
		cWrongVault.Stored.ID = id6[:]

		// 7. Invalid signature bytes.
		cBadSig := h.makeShareChange(t, 7, bytes.Repeat([]byte{7}, 16), bytes.Repeat([]byte{7}, 16), "G.md", []byte("g"), 1, 0, h.epochKey0)
		cBadSig.Stored.Revision.Signature[0] ^= 0xff

		// 8. Membership mismatch: HasLeft false with other ShareRootID.
		cWrongShare := h.makeShareChange(t, 8, bytes.Repeat([]byte{8}, 16), bytes.Repeat([]byte{8}, 16), "H.md", []byte("h"), 1, 0, h.epochKey0)
		cWrongShare.Stored.Revision.ShareRootID = bytes.Repeat([]byte{0x77}, 16)
		mh8 := [32]byte(cWrongShare.MetaHash)
		cWrongShare.Stored.Revision.Signature = receivetest.Sign(cWrongShare.Stored.Revision.AuthorKey, h.revFormat.GetShareRevisionMessage(cWrongShare.Stored.Revision, mh8))
		id8 := h.revFormat.GetShareRevisionID(cWrongShare.Stored.Revision, mh8)
		cWrongShare.Stored.ID = id8[:]

		// 9. Membership mismatch: HasLeft true with matching ShareRootID.
		cLeftOfShare := h.makeRemovalChange(9, bytes.Repeat([]byte{9}, 16), 1, true)
		cLeftOfShare.Stored.Revision.ShareRootID = h.shareID
		mh9 := [32]byte(cLeftOfShare.MetaHash)
		cLeftOfShare.Stored.Revision.Signature = receivetest.Sign(cLeftOfShare.Stored.Revision.AuthorKey, h.revFormat.GetShareRevisionMessage(cLeftOfShare.Stored.Revision, mh9))
		id9 := h.revFormat.GetShareRevisionID(cLeftOfShare.Stored.Revision, mh9)
		cLeftOfShare.Stored.ID = id9[:]

		// 10. CheckShareRevision error (nil change).
		var cNil *note.SharedRevision

		h.shares.pages = []note.SharePage{
			{
				Changes: []*note.SharedRevision{
					cBadMetaLen, cMetaMismatch, cShortSig, cWrongID, cUntrusted,
					cWrongVault, cBadSig, cWrongShare, cLeftOfShare, cNil,
				},
				NextSeq: 10,
			},
		}

		res, err := h.uc.Execute(t.Context(), testPullVault)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Unverified != 10 {
			t.Fatalf("Unverified = %d, want 10", res.Unverified)
		}
		if len(res.Applied) != 0 {
			t.Fatalf("Applied = %v, want empty", res.Applied)
		}
	})

	t.Run("epoch above share log returns ErrRolledBack", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		cFuture := h.makeShareChange(t, 1, bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{1}, 16), "Future.md", []byte("x"), 1, 1, h.epochKey0)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{cFuture}, NextSeq: 1}}

		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, domainshare.ErrRolledBack) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrRolledBack)
		}
	})

	t.Run("regressed file version returns ErrRolledBack", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		fileID := bytes.Repeat([]byte{1}, 16)
		h.links.link.Received.RecordRevision(fileID, bytes.Repeat([]byte{0xaa}, 32), 3)
		cOld := h.makeShareChange(t, 1, fileID, bytes.Repeat([]byte{1}, 16), "Old.md", []byte("x"), 2, 0, h.epochKey0)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{cOld}, NextSeq: 1}}

		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, domainshare.ErrRolledBack) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrRolledBack)
		}
	})

	t.Run("same version with different revision id returns ErrRolledBack", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		fileID := bytes.Repeat([]byte{1}, 16)
		h.links.link.Received.RecordRevision(fileID, bytes.Repeat([]byte{0xbb}, 32), 3)
		cOther := h.makeShareChange(t, 1, fileID, bytes.Repeat([]byte{1}, 16), "Other.md", []byte("x"), 3, 0, h.epochKey0)
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{cOther}, NextSeq: 1}}

		_, err := h.uc.Execute(t.Context(), testPullVault)
		if !errors.Is(err, domainshare.ErrRolledBack) {
			t.Fatalf("err = %v, want %v", err, domainshare.ErrRolledBack)
		}
	})
}

func TestPullShare_OpenMetaRejections(t *testing.T) {
	t.Parallel()

	makeCustomMetaChange := func(t *testing.T, h *pullHarness, seq uint64, fileID []byte, encMeta []byte, epoch uint32) *note.SharedRevision {
		t.Helper()
		metaHash := domainshare.GetMetaHash(encMeta)
		rev := &note.Revision{
			VaultID:       h.vaultID,
			FileID:        fileID,
			BlobID:        bytes.Repeat([]byte{byte(seq & 0xff)}, 16),
			BlobHash:      bytes.Repeat([]byte{1}, 32),
			EncryptedMeta: encMeta,
			ShareRootID:   h.shareID,
			Epoch:         epoch,
			AuthorKey:     h.owner.Device.Public().Sign,
			FileVersion:   1,
		}
		rev.Signature = receivetest.Sign(rev.AuthorKey, h.revFormat.GetShareRevisionMessage(rev, metaHash))
		revID := h.revFormat.GetShareRevisionID(rev, metaHash)
		return &note.SharedRevision{
			Stored:   &note.StoredRevision{Revision: rev, ID: revID[:], Seq: seq},
			MetaHash: metaHash[:],
		}
	}

	h := newPullHarness(t)
	held, err := syncformat.New().EncodeKeys(domainshare.Keys{}.Add(0, h.epochKey0).Add(2, [32]byte{0x77}))
	if err != nil {
		t.Fatal(err)
	}
	h.links.link.Received.SealedKeys, h.links.link.Received.Epoch = held, 2

	// 1. Unknown epoch key (epoch 1 not in keys).
	cUnknownEpoch := makeCustomMetaChange(t, h, 1, bytes.Repeat([]byte{1}, 16), []byte("sealed"), 1)

	// 2. Corrupt encrypted meta under known epoch 0.
	cCorruptMeta := makeCustomMetaChange(t, h, 2, bytes.Repeat([]byte{2}, 16), []byte("not-valid-aead"), 0)

	// 3. Meta with wrong key length.
	encShortKey, err := syncformat.New().SealShareMeta(rand.Reader, h.epochKey0, h.shareID, bytes.Repeat([]byte{3}, 16), 0, note.Meta{
		Path: "Short.md", Hash: note.Hash([]byte("a")), Key: []byte{1, 2, 3},
	})
	if err != nil {
		t.Fatal(err)
	}
	cShortKey := makeCustomMetaChange(t, h, 3, bytes.Repeat([]byte{3}, 16), encShortKey, 0)

	// 4. Meta with invalid path (fails NormalizePath).
	encBadNorm, err := syncformat.New().SealShareMeta(rand.Reader, h.epochKey0, h.shareID, bytes.Repeat([]byte{4}, 16), 0, note.Meta{
		Path: "../escape.md", Hash: note.Hash([]byte("a")), Key: bytes.Repeat([]byte{4}, 32),
	})
	if err != nil {
		t.Fatal(err)
	}
	cBadNorm := makeCustomMetaChange(t, h, 4, bytes.Repeat([]byte{4}, 16), encBadNorm, 0)

	// 5. Meta with non-syncable path (passes NormalizePath, fails CheckRemotePath).
	encBadRemote, err := syncformat.New().SealShareMeta(rand.Reader, h.epochKey0, h.shareID, bytes.Repeat([]byte{5}, 16), 0, note.Meta{
		Path: ".numen/internal.md", Hash: note.Hash([]byte("a")), Key: bytes.Repeat([]byte{5}, 32),
	})
	if err != nil {
		t.Fatal(err)
	}
	cBadRemote := makeCustomMetaChange(t, h, 5, bytes.Repeat([]byte{5}, 16), encBadRemote, 0)

	h.shares.pages = []note.SharePage{
		{Changes: []*note.SharedRevision{cUnknownEpoch, cCorruptMeta, cShortKey, cBadNorm, cBadRemote}, NextSeq: 5},
	}

	res, err := h.uc.Execute(t.Context(), testPullVault)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Unverified != 5 {
		t.Fatalf("Unverified = %d, want 5", res.Unverified)
	}
}
