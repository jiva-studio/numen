package share_test

import (
	"slices"
	"testing"

	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/chaincourier"
	usecase "github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share"
)

// ownerRevokeWorld is a folder the owner shares from a laptop with Bo; the owner also signed in on a phone.
type ownerRevokeWorld struct {
	*world
	ownerWords []string
	phone      *synctest.Computer
	received   synctest.ReceivedShare
}

func newOwnerRevokeWorld(t *testing.T) *ownerRevokeWorld {
	t.Helper()
	clock := synctest.NewClock(synctest.GetStart())
	server := synctest.NewServer(t, clock)
	ownerWords := synctest.NewWords(t)
	owner := synctest.NewFirstComputer(t, server, clock, string(owned), ownerWords)
	owner.Connect(t, owned)
	w := &world{server: server, clock: clock, owner: owner, reader: synctest.NewReaderComputer(t, server, clock, "Bo")}
	phone := synctest.NewSecondComputer(t, server, clock, "Phone", ownerWords)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	w.shareFolder(t)
	w.syncOwner(t)
	bo := w.addReader(t, w.reader, "Bo")
	received, err := w.reader.AcceptInvitation(t.Context(), bo.Text)
	if err != nil {
		t.Fatal(err)
	}
	return &ownerRevokeWorld{world: w, ownerWords: ownerWords, phone: phone, received: received}
}

func (w *ownerRevokeWorld) readShareLog(t *testing.T, folder string) (*syncv1.GetShareLogResponse, []byte) {
	t.Helper()
	roots, err := usecase.NewReadShares(w.owner.ShareDeps()).Execute(t.Context(), owned)
	if err != nil {
		t.Fatal(err)
	}
	root, isFound := domainshare.FindRoot(roots, folder)
	if !isFound {
		t.Fatalf("shares = %+v, want the share of %s", roots, folder)
	}
	page, err := w.owner.Cloud.GetShareLog(t.Context(), root.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	return page, root.ID
}

func (w *ownerRevokeWorld) readLogKinds(t *testing.T, folder string) []syncv1.ShareLogKind {
	t.Helper()
	page, _ := w.readShareLog(t, folder)
	kinds := make([]syncv1.ShareLogKind, len(page.GetEntries()))
	for i, entry := range page.GetEntries() {
		kinds[i] = entry.GetKind()
	}
	return kinds
}

func TestSyncVault_RotatesTheKeyOfTheSharedFolderAfterTheOwnerRevokesTheirPhone(t *testing.T) {
	w := newOwnerRevokeWorld(t)
	revokePhone(t, w.owner, w.phone)
	w.owner.WriteNote(owned, "Food/Bread.md", "flour")

	w.syncOwner(t)

	page, shareID := w.readShareLog(t, folder)
	entries := page.GetEntries()
	head := entries[len(entries)-1]
	if head.GetKind() != syncv1.ShareLogKind_SHARE_LOG_KIND_ROTATE || head.GetEpoch() != 1 {
		t.Fatalf("log head = %v at epoch %d, want a ROTATE at epoch 1", head.GetKind(), head.GetEpoch())
	}
	phoneCrypto := w.phone.ShareDeps().Crypto
	if _, err := phoneCrypto.OpenData(t.Context(), domainshare.GetOwnerBodyContext(shareID, 1), entries[0].GetEncOwnerBody()); err != nil {
		t.Fatalf("the phone cannot open the key of epoch 0 it held before the revoke: %v", err)
	}
	if _, err := phoneCrypto.OpenData(t.Context(), domainshare.GetOwnerBodyContext(shareID, head.GetVersion()), head.GetEncOwnerBody()); err == nil {
		t.Error("the revoked phone opens the key of the rotation")
	}
	var epochs []uint32
	for _, stored := range w.heads(t) {
		if len(stored.GetRevision().GetShareRootId()) == 16 {
			epochs = append(epochs, stored.GetRevision().GetEpoch())
		}
	}
	slices.Sort(epochs)
	if !slices.Equal(epochs, []uint32{0, 1}) {
		t.Errorf("epochs of the share revisions = %v, want Soup.md at 0 and Bread.md at 1", epochs)
	}
	if err := w.reader.Sync(t.Context(), w.received.VaultID); err != nil {
		t.Fatalf("pass of Bo: %v", err)
	}
	if got, ok := w.reader.ReadNote(w.received.VaultID, "Bread.md"); !ok || got != "flour" {
		t.Errorf("Bread.md for Bo = %q (%v), want flour", got, ok)
	}
}

func TestSyncVault_TwoComputersOfTheOwnerRotateOnceAfterTheOwnerRevokesTheirPhone(t *testing.T) {
	w := newOwnerRevokeWorld(t)
	tablet := synctest.NewSecondComputer(t, w.server, w.clock, string(owned), w.ownerWords)
	tablet.ConnectExisting(t, owned, w.owner.Link(t, owned).RemoteVaultID)
	revokePhone(t, w.owner, w.phone)
	if _, err := chaincourier.NewAdopt(tablet.ChainDeps()).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if err := tablet.Sync(t.Context(), owned); err != nil {
		t.Fatalf("pass of the tablet: %v", err)
	}
	w.syncOwner(t)

	if got := countRotations(w.readLogKinds(t, folder)); got != 1 {
		t.Errorf("%d rotations, want 1", got)
	}
}

func TestAddReader_AnOwnerThatHasNotSyncedSinceRevokingTheirPhoneRotatesFirst(t *testing.T) {
	w := newOwnerRevokeWorld(t)
	revokePhone(t, w.owner, w.phone)
	other := synctest.NewReaderComputer(t, w.server, w.clock, "Chandra")

	w.addReader(t, other, "Chandra")

	kinds := w.readLogKinds(t, folder)
	want := []syncv1.ShareLogKind{syncv1.ShareLogKind_SHARE_LOG_KIND_ROTATE, syncv1.ShareLogKind_SHARE_LOG_KIND_ADD_READER}
	if len(kinds) < 2 || kinds[len(kinds)-2] != want[0] || kinds[len(kinds)-1] != want[1] {
		t.Errorf("log kinds = %v, want it to end with %v", kinds, want)
	}
}

func TestSyncVault_DoesNotRotateAFolderSharedAfterTheOwnerRevokedTheirPhone(t *testing.T) {
	w := newOwnerRevokeWorld(t)
	revokePhone(t, w.owner, w.phone)
	w.syncOwner(t)
	w.owner.WriteNote(owned, "Tea/Green.md", "leaves")
	w.syncOwner(t)
	if err := w.owner.CreateShare(t.Context(), owned, "Tea"); err != nil {
		t.Fatal(err)
	}

	w.syncOwner(t)
	w.syncOwner(t)

	if got := countRotations(w.readLogKinds(t, "Tea")); got != 0 {
		t.Errorf("%d rotations of Tea, want none", got)
	}
	if got := countRotations(w.readLogKinds(t, folder)); got != 1 {
		t.Errorf("%d rotations of %s, want 1", got, folder)
	}
}
