package note_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

func TestIsBlobFailure(t *testing.T) {
	if !note.IsBlobFailure(note.ErrNoBlob) || !note.IsBlobFailure(note.ErrCorruptBlob) {
		t.Errorf("a missing or corrupt blob is not a blob failure")
	}
	if note.IsBlobFailure(errors.New("other")) || note.IsBlobFailure(nil) {
		t.Errorf("IsBlobFailure(other/nil) = true, want false")
	}
	if note.IsBlobFailure(transfer.ErrBlobMissing) {
		t.Fatal("a failed streamed download allows the pull to continue")
	}
}
