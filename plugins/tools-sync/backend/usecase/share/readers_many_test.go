package share_test

// The tests of this file need the sync server that keeps one seal for each active reader (numen-cloud, share log v2
// of numen#3074); a server of the format before refuses their entries.

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
)

func TestRemoveReader_RemovesAReaderOfAFolderWithTwentyReaders(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	w.shareFolder(t)
	w.syncOwner(t)
	first := w.addReader(t, w.reader, "Reader 00")
	for i := 1; i < 19; i++ {
		w.addReader(t, synctest.NewReaderComputer(t, w.server, w.clock, fmt.Sprintf("Reader %02d", i)), fmt.Sprintf("Reader %02d", i))
	}
	last := synctest.NewReaderComputer(t, w.server, w.clock, "Reader 19")
	lastInvitation := w.addReader(t, last, "Reader 19")
	removed, err := w.reader.AcceptInvitation(t.Context(), first.Text)
	if err != nil {
		t.Fatal(err)
	}
	kept, err := last.AcceptInvitation(t.Context(), lastInvitation.Text)
	if err != nil {
		t.Fatal(err)
	}

	if err := w.owner.RemoveReader(t.Context(), owned, folder, first.ReaderFingerprint); err != nil {
		t.Fatalf("the removal of a reader of a folder with 20 readers: %v", err)
	}
	w.owner.WriteNote(owned, "Food/Bread.md", "flour")
	w.syncOwner(t)

	if err := last.Sync(t.Context(), kept.VaultID); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{"Soup.md": "carrots", "Bread.md": "flour"} {
		if got, ok := last.ReadNote(kept.VaultID, path); !ok || got != want {
			t.Errorf("%s on the reader that stays = %q (%v), want %q", path, got, ok, want)
		}
	}
	if err := w.reader.Sync(t.Context(), removed.VaultID); !errors.Is(err, share.ErrEnded) {
		t.Errorf("pass of the removed reader: error = %v, want ErrEnded", err)
	}
	if _, ok := w.reader.ReadNote(removed.VaultID, "Bread.md"); ok {
		t.Error("the removed reader got a note written after its removal")
	}
}

func TestAcceptInvitation_AReaderAddedAfterThirtyRemovalsReadsTheNotesOfEveryEpoch(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	w.shareFolder(t)
	w.syncOwner(t)
	passing := synctest.NewReaderComputer(t, w.server, w.clock, "Passing")
	for range 30 {
		invitation := w.addReader(t, passing, "Passing")
		if err := w.owner.RemoveReader(t.Context(), owned, folder, invitation.ReaderFingerprint); err != nil {
			t.Fatal(err)
		}
	}
	w.owner.WriteNote(owned, "Food/Bread.md", "flour")
	w.syncOwner(t)

	received, err := w.reader.AcceptInvitation(t.Context(), w.addReader(t, w.reader, "Anna").Text)

	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{"Soup.md": "carrots", "Bread.md": "flour"} {
		if got, ok := w.reader.ReadNote(received.VaultID, path); !ok || got != want {
			t.Errorf("%s on the new reader = %q (%v), want %q", path, got, ok, want)
		}
	}
}

func TestGetShare_ASecondComputerOfTheOwnerListsEveryReaderAndRemovesOne(t *testing.T) {
	words := synctest.NewWords(t)
	clock := synctest.NewClock(synctest.GetStart())
	server := synctest.NewServer(t, clock)
	first := synctest.NewFirstComputer(t, server, clock, string(owned), words)
	first.Connect(t, owned)
	if err := first.CreateShare(t.Context(), owned, folder); err != nil {
		t.Fatal(err)
	}
	var invitations []synctest.ShareInvitation
	for _, label := range []string{"Anna", "Bo"} {
		code, err := synctest.NewReaderComputer(t, server, clock, label).GetReaderCode(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		invitation, err := first.AddReader(t.Context(), owned, folder, code.Code, label, false)
		if err != nil {
			t.Fatal(err)
		}
		invitations = append(invitations, invitation)
	}
	if err := first.RemoveReader(t.Context(), owned, folder, invitations[0].ReaderFingerprint); err != nil {
		t.Fatal(err)
	}
	second := synctest.NewSecondComputer(t, server, clock, "Copy", words)
	second.ConnectExisting(t, "Copy", first.Link(t, owned).RemoteVaultID)
	if err := second.Sync(t.Context(), "Copy"); err != nil {
		t.Fatal(err)
	}

	state, err := second.GetShare(t.Context(), "Copy", folder)
	if err != nil || len(state.Readers) != 2 {
		t.Fatalf("share on the second computer = %+v, error = %v, want Anna and Bo listed", state, err)
	}
	for _, reader := range state.Readers {
		if want := map[string]string{"Anna": "removed", "Bo": "active"}[reader.Label]; reader.State != want {
			t.Errorf("%s is %s on the second computer, want %s", reader.Label, reader.State, want)
		}
	}
	if err := second.RemoveReader(t.Context(), "Copy", folder, invitations[1].ReaderFingerprint); err != nil {
		t.Fatalf("the removal from the second computer: %v", err)
	}
	after, err := first.GetShare(t.Context(), owned, folder)
	if err != nil || len(after.Readers) != 2 || after.Readers[0].State != "removed" || after.Readers[1].State != "removed" {
		t.Errorf("share on the first computer = %+v, error = %v, want both readers removed", after, err)
	}
}
