package receive_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
)

const (
	owned  domain.VaultID = "Test"
	folder string         = "Food"
)

type world struct {
	server *stacktest.Server
	clock  *stacktest.Clock
	owner  *synctest.Computer
	reader *synctest.Computer
}

func newWorld(t *testing.T) *world {
	t.Helper()
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	owner := synctest.NewFirstComputer(t, server, clock, string(owned), stacktest.NewWords(t))
	owner.Connect(t, owned)
	reader := synctest.NewReaderComputer(t, server, clock, "Reader")
	return &world{server: server, clock: clock, owner: owner, reader: reader}
}

func (w *world) syncOwner(t *testing.T) {
	t.Helper()
	if err := w.owner.Sync(t.Context(), owned); err != nil {
		t.Fatalf("pass of the owner: %v", err)
	}
}

func (w *world) shareWith(t *testing.T, reader *synctest.Computer, label string) synctest.ShareInvitation {
	t.Helper()
	state, err := w.owner.GetShare(t.Context(), owned, folder)
	if err != nil {
		t.Fatal(err)
	}
	if state.State == "notShared" {
		if err := w.owner.CreateShare(t.Context(), owned, folder); err != nil {
			t.Fatal(err)
		}
	}
	code, err := reader.GetReaderCode(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := w.owner.AddReader(t.Context(), owned, folder, code.Code, label, false)
	if err != nil {
		t.Fatal(err)
	}
	return invitation
}

func (w *world) receive(t *testing.T, reader *synctest.Computer, invitation synctest.ShareInvitation) synctest.ReceivedShare {
	t.Helper()
	received, err := reader.AcceptInvitation(t.Context(), invitation.Text)
	if err != nil {
		t.Fatal(err)
	}
	return received
}

func wantNote(t *testing.T, c *synctest.Computer, id domain.VaultID, path, text string) {
	t.Helper()
	if got, ok := c.ReadNote(id, path); !ok || got != text {
		t.Errorf("note %s = %q (there: %v), want %q", path, got, ok, text)
	}
}

func wantNoNote(t *testing.T, c *synctest.Computer, id domain.VaultID, path string) {
	t.Helper()
	if got, ok := c.ReadNote(id, path); ok {
		t.Errorf("note %s = %q, want no such note", path, got)
	}
}

func TestAcceptInvitation_MakesASeparateVaultWithTheNotesOfTheFolderAtItsRoot(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.owner.WriteNote(owned, "Food/Dinner/Stew.md", "beef")
	w.owner.WriteNote(owned, "Plans/Trip.md", "Lisbon")
	w.syncOwner(t)

	received := w.receive(t, w.reader, w.shareWith(t, w.reader, "Anna"))

	wantNote(t, w.reader, received.VaultID, "Soup.md", "carrots")
	wantNote(t, w.reader, received.VaultID, "Dinner/Stew.md", "beef")
	wantNoNote(t, w.reader, received.VaultID, "Plans/Trip.md")
	wantNoNote(t, w.reader, received.VaultID, "Food/Soup.md")
	if received.Name != "Food" {
		t.Errorf("name = %q, want Food: the last segment of the folder", received.Name)
	}
	if _, ok := w.reader.ReadNote("Reader", "Plans/Trip.md"); ok {
		t.Error("the notes outside the folder arrived in the own vault of the reader")
	}
}

func TestAcceptInvitation_KeepsTheFolderInTheVaultOfTheOwner(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)

	w.receive(t, w.reader, w.shareWith(t, w.reader, "Anna"))

	wantNote(t, w.owner, owned, "Food/Soup.md", "carrots")
}

func TestPullShare_MakesNoWriteCallAndNeverReadsTheRevisionOrBlobServicesOfTheOwner(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	received := w.receive(t, w.reader, w.shareWith(t, w.reader, "Anna"))
	procedures := []string{
		syncv1connect.RevisionServiceCommitRevisionsProcedure, syncv1connect.RevisionServiceGetChangesProcedure,
		syncv1connect.BlobServiceReserveBlobsProcedure, syncv1connect.BlobServiceGetBlobUrlsProcedure,
		syncv1connect.CatalogServiceAppendCatalogEntryProcedure, syncv1connect.ShareServiceAppendShareLogEntryProcedure,
	}
	before := make([]int, len(procedures))
	w.owner.WriteNote(owned, "Food/Bread.md", "flour")
	w.syncOwner(t)
	for i, procedure := range procedures {
		before[i] = w.server.CountCalls(procedure)
	}

	if err := w.reader.Sync(t.Context(), received.VaultID); err != nil {
		t.Fatal(err)
	}

	for i, procedure := range procedures {
		if got := w.server.CountCalls(procedure); got != before[i] {
			t.Errorf("%s ran %d times for a pass of the reader", procedure, got-before[i])
		}
	}
	if w.server.CountCalls(syncv1connect.ShareServiceGetShareChangesProcedure) == 0 {
		t.Error("the pass of the reader did not read the share feed")
	}
}

func TestPullShare_TheReaderThatRemainsReadsTheNewEpochAndALaterReaderReadsEveryEpoch(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	removed := w.shareWith(t, w.reader, "Anna")
	staying := synctest.NewReaderComputer(t, w.server, w.clock, "Staying")
	stayingInvitation := w.shareWith(t, staying, "Bo")
	stayingVault := w.receive(t, staying, stayingInvitation)
	if err := w.owner.RemoveReader(t.Context(), owned, folder, removed.ReaderFingerprint); err != nil {
		t.Fatal(err)
	}
	w.owner.WriteNote(owned, "Food/Bread.md", "flour")
	w.syncOwner(t)
	late := synctest.NewReaderComputer(t, w.server, w.clock, "Late")
	lateVault := w.receive(t, late, w.shareWith(t, late, "Cy"))

	if err := staying.Sync(t.Context(), stayingVault.VaultID); err != nil {
		t.Fatal(err)
	}

	wantNote(t, staying, stayingVault.VaultID, "Bread.md", "flour")
	wantNote(t, staying, stayingVault.VaultID, "Soup.md", "carrots")
	wantNote(t, late, lateVault.VaultID, "Bread.md", "flour")
	wantNote(t, late, lateVault.VaultID, "Soup.md", "carrots")
}

func TestPullShare_AReaderWithoutASubscriptionReadsTheFolderAndMakesNoWriteCall(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	received := w.receive(t, w.reader, w.shareWith(t, w.reader, "Anna"))
	wantNote(t, w.reader, received.VaultID, "Soup.md", "carrots")
	w.owner.WriteNote(owned, "Food/Bread.md", "flour")
	w.syncOwner(t)
	commits := w.server.CountCalls(syncv1connect.RevisionServiceCommitRevisionsProcedure)
	reserves := w.server.CountCalls(syncv1connect.BlobServiceReserveBlobsProcedure)

	if err := w.reader.Sync(t.Context(), received.VaultID); err != nil {
		t.Fatal(err)
	}

	wantNote(t, w.reader, received.VaultID, "Bread.md", "flour")
	if got := w.server.CountCalls(syncv1connect.RevisionServiceCommitRevisionsProcedure); got != commits {
		t.Errorf("the reader committed %d revisions, want none", got-commits)
	}
	if got := w.server.CountCalls(syncv1connect.BlobServiceReserveBlobsProcedure); got != reserves {
		t.Errorf("the reader reserved %d blobs, want none", got-reserves)
	}
	if w.reader.HasItemKey("subscription-needed") {
		t.Error("the health host of the reader asks for a subscription for a share it reads for free")
	}
}
