package receive_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
)

func TestAcceptInvitation_TheReaderAddedAgainStillOpensANoteOfTheEpochBeforeItsRemoval(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	first := w.shareWith(t, w.reader, "Anna")
	received := w.receive(t, w.reader, first)
	if err := w.owner.RemoveReader(t.Context(), owned, folder, first.ReaderFingerprint); err != nil {
		t.Fatal(err)
	}
	if err := w.reader.Sync(t.Context(), received.VaultID); !errors.Is(err, share.ErrEnded) {
		t.Fatalf("pass of the removed reader: error = %v, want ErrEnded", err)
	}
	w.reader.Vaults.With(received.VaultID).Remove("Soup.md")
	code, err := w.reader.GetReaderCode(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	again, err := w.owner.AddReader(t.Context(), owned, folder, code.Code, "Anna", false)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := w.reader.AcceptInvitation(t.Context(), again.Text); err != nil {
		t.Fatal(err)
	}

	if got := w.reader.Link(t, received.VaultID).Received.Epoch; got != 1 {
		t.Errorf("epoch = %d, want 1: the removal started it", got)
	}
	wantNote(t, w.reader, received.VaultID, "Soup.md", "carrots")
}
