package sharepull

import (
	"bytes"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
)

func TestPullShare_PlacesTheOtherNotesWhenOneBlobIsMissing(t *testing.T) {
	t.Parallel()
	h := newPullHarness(t)
	missing := bytes.Repeat([]byte{0xb1}, 16)
	c1 := h.makeShareChange(t, 1, bytes.Repeat([]byte{1}, 16), missing, "Lecture notes.md", []byte("gita"), 1, 0, h.epochKey0)
	c2 := h.makeShareChange(t, 2, bytes.Repeat([]byte{2}, 16), bytes.Repeat([]byte{0xb2}, 16), "Plan.md", []byte("tea"), 1, 0, h.epochKey0)
	h.shares.blobErrBy[hex.EncodeToString(missing)] = note.ErrNoBlob
	h.shares.pages = []note.SharePage{{Changes: []*note.SharedRevision{c1, c2}, NextSeq: 2}}

	_, err := h.uc.Execute(t.Context(), testPullVault)

	if !errors.Is(err, note.ErrNoBlob) {
		t.Errorf("error = %v, want the missing blob reported", err)
	}
	if string(h.files.Data["Plan.md"]) != "tea" {
		t.Errorf("Plan.md = %q, want the note placed", h.files.Data["Plan.md"])
	}
	if _, ok := h.files.Data["Lecture notes.md"]; ok {
		t.Error("the note with the missing blob was placed")
	}
}
