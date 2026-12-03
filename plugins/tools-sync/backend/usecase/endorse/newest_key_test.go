package endorse_test

import (
	"bytes"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/chaincourier"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/endorse"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/rotatevaultkeys"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share"
)

const (
	desk    domain.VaultID = "Desk vault"
	food                   = "Food"
	soup                   = "Food/Soup.md"
	recipes                = "Recipes.md"
	errand                 = "Errands.md"
)

// rotateVaultKeys moves the account keys of the laptop to a new epoch, publishes the chain and gives the vault a key of that epoch. It
// returns the epoch of the new vault key.
func (a *account) rotateVaultKeys(t *testing.T) uint32 {
	t.Helper()
	if err := a.laptop.Fake.AdvanceEpoch(); err != nil {
		t.Fatal(err)
	}
	a.publishWithoutEndorsing(t)
	if rotated, err := rotatevaultkeys.NewRotateVaultKeys(a.laptop.RotateDeps()).Execute(t.Context()); err != nil || rotated != 1 {
		t.Fatalf("rotated = %d, error = %v, want the vault rotated", rotated, err)
	}
	own, err := a.laptop.Account.GetPublicIdentity(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return own.KeyEpoch
}

// revokeAndEndorse revokes the device on the laptop, endorses its heads through the use case and publishes the revoke.
func (a *account) revokeAndEndorse(t *testing.T, revoked *synctest.Computer) {
	t.Helper()
	if _, err := chaincourier.NewAdopt(a.laptop.ChainDeps()).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := a.laptop.Fake.RevokeDevice(revoked.Fake.Public().DeviceSignKey); err != nil {
		t.Fatal(err)
	}
	if err := endorse.NewEndorse(a.laptop.EndorseDeps()).Execute(t.Context(), [][]byte{revoked.Fake.Public().DeviceSignKey}); err != nil {
		t.Fatalf("endorse: %v, want every head of the revoked device endorsed", err)
	}
	a.publishWithoutEndorsing(t)
}

// writeOnLaptop writes the note on the laptop and syncs it, so the vault holds a revision at the epoch of the newest key of the laptop.
func (a *account) writeOnLaptop(t *testing.T, path, text string) {
	t.Helper()
	a.laptop.WriteNote(laptop, path, text)
	if err := a.laptop.Sync(t.Context(), laptop); err != nil {
		t.Fatalf("pass of the laptop: %v", err)
	}
}

func (a *account) syncPhone(t *testing.T) {
	t.Helper()
	if err := a.phone.Sync(t.Context(), phone); err != nil {
		t.Fatalf("pass of the phone: %v", err)
	}
}

// joinLate makes a new computer of the account that connects the remote vault after the revoke and syncs it.
func (a *account) joinLate(t *testing.T, remoteID string) *synctest.Computer {
	t.Helper()
	late := synctest.NewSecondComputer(t, a.server, a.clock, string(desk), a.words)
	late.ConnectExisting(t, desk, remoteID)
	if err := late.Sync(t.Context(), desk); err != nil {
		t.Fatal(err)
	}
	if late.HasItemKey(healthkey.Create("unverified-changes", string(desk))) {
		t.Error("the new computer says some changes could not be verified")
	}
	return late
}

func (a *account) readHeads(t *testing.T, remote []byte) map[string]*syncv1.Revision {
	t.Helper()
	key := a.laptop.GetVaultKey(t, laptop)
	heads := map[string]*syncv1.Revision{}
	for _, head := range a.laptop.ReadChanges(t, remote) {
		revision := head.GetRevision()
		if revision.GetDeleted() || len(revision.GetShareRootId()) > 0 {
			heads[string(revision.GetFileId())] = revision
			continue
		}
		heads[synctest.OpenMeta(t, key, revision).Path] = revision
	}
	return heads
}

func TestEndorse_SealsTheHeadsOfTheRevokedPhoneUnderTheNewestVaultKeyAfterARotation(t *testing.T) {
	a := newAccount(t)
	a.phone.WriteNote(phone, errand, "post office")
	a.syncPhone(t)
	a.phone.Vaults.With(phone).Remove(errand)
	a.syncPhone(t)
	a.clock.Advance(synctest.RemovalDelay)
	a.syncPhone(t)
	if !slices.ContainsFunc(a.heads(t), func(head *syncv1.StoredRevision) bool { return head.GetRevision().GetDeleted() }) {
		t.Fatalf("no removal on the server, want the removal of %s by the phone", errand)
	}
	newest := a.rotateVaultKeys(t)
	a.writeOnLaptop(t, recipes, "pancakes")

	a.revokeAndEndorse(t, a.phone)

	laptopKey := a.laptop.Fake.Public().DeviceSignKey
	heads := a.laptop.ReadChanges(t, a.laptop.GetRemoteID(t, laptop))
	deleted := 0
	for _, head := range heads {
		revision := head.GetRevision()
		if !bytes.Equal(revision.GetAuthorDeviceSignKey(), laptopKey) {
			t.Errorf("a head (deleted %v) is by %x, want the laptop", revision.GetDeleted(), revision.GetAuthorDeviceSignKey())
		}
		if revision.GetEpoch() != newest {
			t.Errorf("a head (deleted %v) is at epoch %d, want the newest epoch %d", revision.GetDeleted(), revision.GetEpoch(), newest)
		}
		if revision.GetDeleted() {
			deleted++
		}
	}
	if len(heads) != 3 || deleted != 1 {
		t.Errorf("%d heads with %d removed, want the list, the recipes and the removed errands", len(heads), deleted)
	}
	late := a.joinLate(t, a.laptop.Link(t, laptop).RemoteVaultID)
	for path, want := range map[string]string{list: "milk", recipes: "pancakes"} {
		if text, isThere := late.ReadNote(desk, path); !isThere || text != want {
			t.Errorf("%s on the new computer = %q (%v), want %q", path, text, isThere, want)
		}
	}
	if _, isThere := late.ReadNote(desk, errand); isThere {
		t.Errorf("%s is on the new computer, want it removed as the phone removed it", errand)
	}
}

func TestEndorse_ASecondRevokeAfterTheVaultKeysRotatedCompletes(t *testing.T) {
	a := newAccount(t)
	tabletComputer := synctest.NewSecondComputer(t, a.server, a.clock, string(tablet), a.words)
	a.revokeAndEndorse(t, tabletComputer)
	if rotated, err := rotatevaultkeys.NewRotateVaultKeys(a.laptop.RotateDeps()).Execute(t.Context()); err != nil || rotated != 1 {
		t.Fatalf("rotated = %d, error = %v, want the vault rotated after the first revoke", rotated, err)
	}
	a.writeOnLaptop(t, recipes, "pancakes")

	a.revokeAndEndorse(t, a.phone)

	late := a.joinLate(t, a.laptop.Link(t, laptop).RemoteVaultID)
	if text, isThere := late.ReadNote(desk, list); !isThere || text != "milk" {
		t.Errorf("the new computer reads %q (%v), want the list of the revoked phone", text, isThere)
	}
}

func TestEndorse_AVaultOfTheCatalogThatTheLaptopDoesNotConnectKeepsTheFilesOfTheRevokedPhone(t *testing.T) {
	a := newAccount(t)
	creator := synctest.NewSecondComputer(t, a.server, a.clock, string(tablet), a.words)
	creator.Connect(t, tablet)
	remoteID := creator.Link(t, tablet).RemoteVaultID
	a.phone.AddVault(t, "Trip vault")
	a.phone.ConnectExisting(t, "Trip vault", remoteID)
	a.phone.WriteNote("Trip vault", "Packing list.md", "passport")
	if err := a.phone.Sync(t.Context(), "Trip vault"); err != nil {
		t.Fatal(err)
	}

	a.revokeAndEndorse(t, a.phone)

	remote := creator.GetRemoteID(t, tablet)
	laptopKey := a.laptop.Fake.Public().DeviceSignKey
	for _, head := range a.laptop.ReadChanges(t, remote) {
		if !bytes.Equal(head.GetRevision().GetAuthorDeviceSignKey(), laptopKey) {
			t.Errorf("a head of the vault the laptop does not connect is by %x, want the laptop", head.GetRevision().GetAuthorDeviceSignKey())
		}
	}
	late := a.joinLate(t, remoteID)
	if text, isThere := late.ReadNote(desk, "Packing list.md"); !isThere || text != "passport" {
		t.Errorf("the new computer reads %q (%v), want the packing list of the revoked phone", text, isThere)
	}
}

func TestEndorse_SealsAShareFileOfTheRevokedPhoneUnderTheCurrentShareKeyAfterTheShareRotated(t *testing.T) {
	a := newAccount(t)
	if err := a.laptop.CreateShare(t.Context(), laptop, food); err != nil {
		t.Fatal(err)
	}
	a.phone.WriteNote(phone, soup, "carrots")
	a.syncPhone(t)
	anna, bo := synctest.NewReaderComputer(t, a.server, a.clock, "Anna"), synctest.NewReaderComputer(t, a.server, a.clock, "Bo")
	removed := a.invite(t, anna, "Anna")
	kept := a.invite(t, bo, "Bo")
	if err := a.laptop.RemoveReader(t.Context(), laptop, food, removed.ReaderFingerprint); err != nil {
		t.Fatal(err)
	}

	a.revokeAndEndorse(t, a.phone)

	roots, err := share.NewReadShares(a.laptop.ShareDeps()).Execute(t.Context(), laptop)
	if err != nil || len(roots) != 1 || roots[0].Epoch == 0 {
		t.Fatalf("shares = %+v, error = %v, want the share of the food at a rotated epoch", roots, err)
	}
	for _, revision := range a.readHeads(t, a.laptop.GetRemoteID(t, laptop)) {
		if bytes.Equal(revision.GetShareRootId(), roots[0].ID) && revision.GetEpoch() != roots[0].Epoch {
			t.Errorf("the soup of the share is at epoch %d, want the current epoch of the share %d", revision.GetEpoch(), roots[0].Epoch)
		}
	}
	received, err := bo.AcceptInvitation(t.Context(), kept.Text)
	if err != nil {
		t.Fatal(err)
	}
	if text, isThere := bo.ReadNote(received.VaultID, "Soup.md"); !isThere || text != "carrots" {
		t.Errorf("Soup.md on the reader = %q (%v), want the soup of the revoked phone", text, isThere)
	}
}

func TestEndorse_AFileOfAClosedShareDoesNotStopTheRevoke(t *testing.T) {
	a := newAccount(t)
	if err := a.laptop.CreateShare(t.Context(), laptop, food); err != nil {
		t.Fatal(err)
	}
	a.phone.WriteNote(phone, soup, "carrots")
	a.syncPhone(t)
	if err := a.laptop.StopShare(t.Context(), laptop, food); err != nil {
		t.Fatal(err)
	}

	a.revokeAndEndorse(t, a.phone)

	if revision, isThere := a.readHeads(t, a.laptop.GetRemoteID(t, laptop))[list]; !isThere ||
		!bytes.Equal(revision.GetAuthorDeviceSignKey(), a.laptop.Fake.Public().DeviceSignKey) {
		t.Errorf("the list of the vault is not endorsed by the laptop (head there %v)", isThere)
	}
}

func (a *account) invite(t *testing.T, reader *synctest.Computer, label string) synctest.ShareInvitation {
	t.Helper()
	code, err := reader.GetReaderCode(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := a.laptop.AddReader(t.Context(), laptop, food, code.Code, label, false)
	if err != nil {
		t.Fatal(err)
	}
	return invitation
}
