package share_test

// The tests of this file need the sync server that keeps one seal for each active reader (numen-cloud, share log v2
// of numen#3074); a server of the format before refuses their entries.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/ownstacktest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/accountdata"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/session"
	usecase "github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/errorwire"
)

const manyReaders = 100

type joinedReader struct {
	computer    *synctest.Computer
	vault       domain.VaultID
	fingerprint string
}

// joinReaders adds count readers, each on a computer of its own, to the shared folder and has each accept its invitation.
func (w *world) joinReaders(t *testing.T, count int) []joinedReader {
	t.Helper()
	readers := make([]joinedReader, 0, count)
	for i := range count {
		label := fmt.Sprintf("Reader %03d", i)
		computer := synctest.NewReaderComputer(t, w.server, w.clock, label)
		invitation := w.addReader(t, computer, label)
		received, err := computer.AcceptInvitation(t.Context(), invitation.Text)
		if err != nil {
			t.Fatalf("%s accepts the invitation: %v", label, err)
		}
		readers = append(readers, joinedReader{computer: computer, vault: received.VaultID, fingerprint: invitation.ReaderFingerprint})
	}
	return readers
}

func (w *world) readShareID(t *testing.T) []byte {
	t.Helper()
	roots, err := usecase.NewReadShares(w.owner.ShareDeps()).Execute(t.Context(), owned)
	if err != nil || len(roots) != 1 {
		t.Fatalf("shares of the owner = %d, error = %v, want one", len(roots), err)
	}
	return roots[0].ID
}

func (w *world) writeSharedNote(t *testing.T, notes map[string]string, name, text string) {
	t.Helper()
	w.owner.WriteNote(owned, "Food/"+name, text)
	w.syncOwner(t)
	notes[name] = text
}

func checkNotes(t *testing.T, who string, reader joinedReader, notes map[string]string) {
	t.Helper()
	if err := reader.computer.Sync(t.Context(), reader.vault); err != nil {
		t.Fatalf("pass of %s: %v", who, err)
	}
	for path, want := range notes {
		if got, ok := reader.computer.ReadNote(reader.vault, path); !ok || got != want {
			t.Errorf("%s on %s = %q (%v), want %q", path, who, got, ok, want)
		}
	}
}

// getSpread returns how many entries are of the kind, and the difference between the largest and the smallest of
// their owner bodies and of their counted sizes.
func getSpread(sizes []ownstacktest.ShareEntrySize, kind share.LogKind) (count, ownerBody, counted int) {
	var bodies, totals []int
	for _, size := range sizes {
		if share.LogKind(size.Kind) == kind {
			bodies, totals = append(bodies, size.OwnerBody), append(totals, size.Counted)
		}
	}
	if len(bodies) == 0 {
		return 0, 0, 0
	}
	return len(bodies), slices.Max(bodies) - slices.Min(bodies), slices.Max(totals) - slices.Min(totals)
}

func TestRemoveReader_RemovesAHundredReadersOneByOneWithEntriesOfOneSize(t *testing.T) {
	own := ownstacktest.Get(t)
	w := newWorld(t)
	notes := map[string]string{}
	w.writeSharedNote(t, notes, "Soup.md", "carrots")
	w.shareFolder(t)
	w.syncOwner(t)
	readers := w.joinReaders(t, manyReaders)

	for i, removed := range readers {
		if err := w.owner.RemoveReader(t.Context(), owned, folder, removed.fingerprint); err != nil {
			t.Fatalf("removal of reader %d of %d: %v", i+1, len(readers), err)
		}
		name := fmt.Sprintf("Note %03d.md", i)
		w.writeSharedNote(t, notes, name, fmt.Sprintf("written after %d removals", i+1))
		if err := removed.computer.Sync(t.Context(), removed.vault); !errors.Is(err, share.ErrEnded) {
			t.Errorf("pass of removed reader %d: error = %v, want ErrEnded", i, err)
		}
		if _, ok := removed.computer.ReadNote(removed.vault, name); ok {
			t.Errorf("removed reader %d got %s, written after its removal", i, name)
		}
		if i+1 < len(readers) {
			checkNotes(t, fmt.Sprintf("reader %d after %d removals", i+1, i+1), readers[i+1], notes)
		}
	}

	sizes := own.ReadShareEntrySizes(t, w.readShareID(t))
	for kind, want := range map[share.LogKind]int{share.LogAddReader: manyReaders, share.LogRemoveReader: manyReaders} {
		count, ownerBody, counted := getSpread(sizes, kind)
		if count != want || ownerBody > 0 || counted > 0 {
			t.Errorf("%d entries of kind %d whose owner bodies differ by %d bytes and whole sizes by %d, want %d of one size", count, kind, ownerBody, counted, want)
		}
	}
}

func TestRotateKey_EachOfAHundredReadersReadsTheNotesOfBothEpochs(t *testing.T) {
	w := newWorld(t)
	notes := map[string]string{}
	w.writeSharedNote(t, notes, "Soup.md", "carrots")
	w.shareFolder(t)
	w.syncOwner(t)
	readers := w.joinReaders(t, manyReaders)

	if err := usecase.RotateKey(t.Context(), w.owner.ShareDeps(), owned, folder); err != nil {
		t.Fatalf("rotation of the key of a folder with %d readers: %v", manyReaders, err)
	}
	w.writeSharedNote(t, notes, "Bread.md", "flour")

	for i, reader := range readers {
		checkNotes(t, fmt.Sprintf("reader %d", i), reader, notes)
	}
}

func TestAcceptInvitation_AReaderAddedAfterThreeHundredRemovalsReadsTheNotesOfEveryEpoch(t *testing.T) {
	w := newWorld(t)
	notes := map[string]string{}
	w.writeSharedNote(t, notes, "Soup.md", "carrots")
	w.shareFolder(t)
	w.syncOwner(t)
	passing := synctest.NewReaderComputer(t, w.server, w.clock, "Passing")
	for i := range 300 {
		invitation := w.addReader(t, passing, "Passing")
		if err := w.owner.RemoveReader(t.Context(), owned, folder, invitation.ReaderFingerprint); err != nil {
			t.Fatalf("removal %d: %v", i+1, err)
		}
		if (i+1)%100 == 0 {
			w.writeSharedNote(t, notes, fmt.Sprintf("Note %d.md", i+1), fmt.Sprintf("written after %d removals", i+1))
		}
	}

	received, err := w.reader.AcceptInvitation(t.Context(), w.addReader(t, w.reader, "Anna").Text)

	if err != nil {
		t.Fatal(err)
	}
	for path, want := range notes {
		if got, ok := w.reader.ReadNote(received.VaultID, path); !ok || got != want {
			t.Errorf("%s on the new reader = %q (%v), want %q", path, got, ok, want)
		}
	}
}

func TestAddReader_NamesTheMostReadersWhenTheServerRefusesAFullFolder(t *testing.T) {
	own := ownstacktest.Get(t)
	w := newWorld(t)
	w.shareFolder(t)
	w.addReader(t, w.reader, "Anna")
	own.AddMembers(t, w.readShareID(t), 9_999)
	code, err := synctest.NewReaderComputer(t, w.server, w.clock, "Bo").GetReaderCode(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	_, err = w.owner.AddReader(t.Context(), owned, folder, code.Code, "Bo", false)

	if !errors.Is(err, share.ErrShareFull) || errorwire.GetText(err) != "The folder has the most readers (10,000)" {
		t.Errorf("error = %v, text = %q, want ErrShareFull and its text", err, errorwire.GetText(err))
	}
}

func TestRemoveReader_RemovesAReaderWhoseAccountIsDeleted(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	w.shareFolder(t)
	w.syncOwner(t)
	gone := w.addReader(t, w.reader, "Anna")
	stays := synctest.NewReaderComputer(t, w.server, w.clock, "Bo")
	kept, err := stays.AcceptInvitation(t.Context(), w.addReader(t, stays, "Bo").Text)
	if err != nil {
		t.Fatal(err)
	}
	keep := session.NewKeep(session.Deps{
		Identity: w.reader.Account, Server: w.reader.Sessions, Health: w.reader.NewHealth(), Clock: w.reader.Clock,
		Jitter: synctest.NewJitter(1), Report: func(context.Context, error) {},
	})
	deletion := accountdata.Deps{Identity: w.reader.Account, Challenges: w.reader.Sessions, Account: w.reader.Cloud, Deletion: keep}
	if err := accountdata.NewDeleteCloudData(deletion).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if err := w.owner.RemoveReader(t.Context(), owned, folder, gone.ReaderFingerprint); err != nil {
		t.Fatalf("removal of a reader whose account is deleted: %v", err)
	}
	w.owner.WriteNote(owned, "Food/Bread.md", "flour")
	w.syncOwner(t)

	state, err := w.owner.GetShare(t.Context(), owned, folder)
	if err != nil || len(state.Readers) != 2 || state.Readers[0].State != "removed" {
		t.Errorf("share = %+v, error = %v, want Anna removed", state, err)
	}
	checkNotes(t, "Bo", joinedReader{computer: stays, vault: kept.VaultID, fingerprint: ""}, map[string]string{"Soup.md": "carrots", "Bread.md": "flour"})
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
