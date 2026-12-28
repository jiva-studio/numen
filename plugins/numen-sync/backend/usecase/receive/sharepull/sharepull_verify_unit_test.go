package sharepull

import (
	"bytes"
	"encoding/hex"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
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

	t.Run("counts and skips the changes that do not verify or do not open", func(t *testing.T) {
		t.Parallel()
		h := newPullHarness(t)
		badSignature := h.makeShareChange(t, 1, bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{1}, 16), "A.md", []byte("a"), 1, 0, h.epochKey0)
		badSignature.Stored.Revision.Signature[0] ^= 0xff
		otherKey := h.makeShareChange(t, 2, bytes.Repeat([]byte{2}, 16), bytes.Repeat([]byte{2}, 16), "B.md", []byte("b"), 1, 0, [32]byte{0x77})
		h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{badSignature, otherKey, nil}, NextSeq: 2}}

		res, err := h.uc.Execute(t.Context(), testPullVault)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Unverified != 3 || len(res.Applied) != 0 {
			t.Fatalf("Unverified = %d with %v applied, want 3 and none", res.Unverified, res.Applied)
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
