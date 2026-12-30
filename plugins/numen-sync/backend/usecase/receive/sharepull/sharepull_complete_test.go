package sharepull

import (
	"bytes"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

func TestPullShare_IsCompleteOnlyWhenEveryChangeWasReadAndApplied(t *testing.T) {
	t.Parallel()
	soupID, soupBlob := bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{0xc1}, 16)
	soup := []byte("Lentil soup: lentils, onion, cumin.")
	for name, tc := range map[string]struct {
		set  func(h *pullHarness)
		want bool
	}{
		"every change was applied": {set: func(*pullHarness) {}, want: true},
		"a file of the share was deleted here": {set: func(h *pullHarness) {
			h.shares.pages = nil
			h.records.Records = []transfer.FileRecord{newPulledRecord(soupID, "Soup.md", note.Hash(soup), bytes.Repeat([]byte{0x11}, 32))}
		}, want: true},
		"the share was listed again": {set: func(h *pullHarness) {
			h.shares.pages = append([]note.SharePage{{NextSeq: 1, IsReset: true}}, h.shares.pages...)
		}, want: true},
		"the server stopped a download": {set: func(h *pullHarness) {
			h.shares.blobErr = domainshare.RateLimitedError{RetryAfter: time.Minute}
		}},
		"the server stopped the new listing": {set: func(h *pullHarness) {
			h.shares.pages = append([]note.SharePage{{NextSeq: 1, IsReset: true}}, h.shares.pages...)
			h.shares.blobErr = domainshare.RateLimitedError{RetryAfter: time.Minute}
		}},
		"a body is missing": {set: func(h *pullHarness) {
			h.shares.blobErrBy[hex.EncodeToString(soupBlob)] = note.ErrNoBlob
		}},
		"the next page failed": {set: func(h *pullHarness) {
			h.shares.pages[0].HasMore = true
			h.shares.pageErr, h.shares.pageErrAt = errFakePullBoom, 2
		}},
		"a file was edited here": {set: func(h *pullHarness) {
			h.files.Data["Soup.md"] = []byte("Lentil soup with my own notes.")
		}},
		"a change does not verify": {set: func(h *pullHarness) {
			h.shares.pages[0].Changes[0].Stored.Revision.Signature = bytes.Repeat([]byte{0xff}, 64)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newPullHarness(t)
			change := h.makeShareChange(t, 1, soupID, soupBlob, "Soup.md", soup, 1, 0, h.epochKey0)
			h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{change}, NextSeq: 1}}
			tc.set(h)

			result, err := h.uc.Execute(t.Context(), testPullVault)
			if err != nil && !errors.Is(err, note.ErrNoBlob) && !errors.Is(err, errFakePullBoom) {
				t.Fatal(err)
			}

			if result.IsComplete != tc.want {
				t.Errorf("IsComplete = %v, want %v", result.IsComplete, tc.want)
			}
		})
	}
}
