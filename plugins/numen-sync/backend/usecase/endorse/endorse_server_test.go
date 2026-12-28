package endorse_test

import (
	"bytes"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/chaintest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/rotatevaultkeys"
)

const (
	laptop domain.VaultID = "Laptop vault"
	phone  domain.VaultID = "Phone vault"
	tablet domain.VaultID = "Tablet vault"
	list                  = "Shopping list.md"
)

// account is a person with a laptop and a phone that share one synced vault, where the phone wrote the shopping list.
type account struct {
	server *stacktest.Server
	clock  *stacktest.Clock
	words  []string
	laptop *synctest.Computer
	phone  *synctest.Computer
}

func newAccount(t *testing.T) *account {
	t.Helper()
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	words := stacktest.NewWords(t)
	a := &account{server: server, clock: clock, words: words}
	a.laptop = synctest.NewFirstComputer(t, server, clock, string(laptop), words)
	a.laptop.Connect(t, laptop)
	a.phone = synctest.NewSecondComputer(t, server, clock, string(phone), words, a.laptop)
	a.laptop.RotateVaultKeys(t)
	a.phone.ConnectExisting(t, phone, a.laptop.Link(t, laptop).RemoteVaultID)
	a.phone.WriteNote(phone, list, "milk")
	if err := a.phone.Sync(t.Context(), phone); err != nil {
		t.Fatal(err)
	}
	if err := a.laptop.Sync(t.Context(), laptop); err != nil {
		t.Fatal(err)
	}
	if text, isThere := a.laptop.ReadNote(laptop, list); !isThere || text != "milk" {
		t.Fatalf("the laptop reads %q (%v) before the revoke, want what the phone wrote", text, isThere)
	}
	return a
}

func (a *account) revokePhone(t *testing.T) {
	t.Helper()
	if err := a.laptop.Fake.RevokeDevice(a.phone.Fake.Public().DeviceSignKey); err != nil {
		t.Fatal(err)
	}
}

func (a *account) publishWithoutEndorsing(t *testing.T) {
	t.Helper()
	pending, err := a.laptop.Client.GetChainPublish(t.Context())
	if err != nil || !pending.IsPending {
		t.Fatalf("GetChainPublish() = %+v, %v, want the revoke pending", pending, err)
	}
	if _, err := chaintest.AppendChain(t.Context(), a.laptop, pending.Chain); err != nil {
		t.Fatal(err)
	}
	if err := a.laptop.Client.PutChainPublished(t.Context(), true, nil); err != nil {
		t.Fatal(err)
	}
}

func (a *account) publish(t *testing.T) {
	t.Helper()
	if published, err := chaintest.PublishChain(t.Context(), a.laptop); err != nil || !published {
		t.Fatalf("published = %v, error = %v, want the revoke published", published, err)
	}
}

func (a *account) heads(t *testing.T) []*syncv1.StoredRevision {
	t.Helper()
	remote := a.laptop.GetRemoteID(t, laptop)
	return a.laptop.ReadChanges(t, remote)
}

func TestEndorse_ADeviceThatJoinsAfterTheRevokeStillReadsTheNotesTheRevokedPhoneWrote(t *testing.T) {
	a := newAccount(t)
	a.revokePhone(t)
	a.publish(t)
	late := synctest.NewSecondComputer(t, a.server, a.clock, string(tablet), a.words, a.laptop)
	late.ConnectExisting(t, tablet, a.laptop.Link(t, laptop).RemoteVaultID)

	if err := late.Sync(t.Context(), tablet); err != nil {
		t.Fatal(err)
	}

	if text, isThere := late.ReadNote(tablet, list); !isThere || text != "milk" {
		t.Errorf("the new device reads %q (%v), want the list of the revoked phone", text, isThere)
	}
	if late.HasItemKey(healthkey.Create("unverified-changes", string(tablet))) {
		t.Error("the new device says some changes could not be verified")
	}
	a.laptop.WriteNote(laptop, list, "milk and eggs")
	if err := a.laptop.Sync(t.Context(), laptop); err != nil {
		t.Fatal(err)
	}
	if err := late.Sync(t.Context(), tablet); err != nil {
		t.Fatal(err)
	}
	if text, _ := late.ReadNote(tablet, list); text != "milk and eggs" {
		t.Errorf("the new device reads %q after the edit of the laptop, want the edit", text)
	}
}

func TestEndorse_ARevokedDevicesUnendorsedNoteIsNotTaken(t *testing.T) {
	a := newAccount(t)
	a.revokePhone(t)
	a.publishWithoutEndorsing(t)
	late := synctest.NewSecondComputer(t, a.server, a.clock, string(tablet), a.words, a.laptop)
	late.ConnectExisting(t, tablet, a.laptop.Link(t, laptop).RemoteVaultID)
	if err := late.Sync(t.Context(), tablet); err != nil {
		t.Fatal(err)
	}

	if text, isThere := late.ReadNote(tablet, list); isThere {
		t.Errorf("the new device downloaded %q written by the revoked phone that nobody endorsed", text)
	}
	if !late.HasItemKey(healthkey.Create("unverified-changes", string(tablet))) {
		t.Error("the new device does not say that changes could not be verified")
	}
}

const desk domain.VaultID = "Desk vault"

const (
	food    = "Food"
	soup    = "Food/Soup.md"
	recipes = "Recipes.md"
	errand  = "Errands.md"
)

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

func (a *account) revokeAndEndorse(t *testing.T, revoked *synctest.Computer) {
	t.Helper()
	if _, err := chaintest.AdoptChain(t.Context(), a.laptop); err != nil {
		t.Fatal(err)
	}
	if err := a.laptop.Fake.RevokeDevice(revoked.Fake.Public().DeviceSignKey); err != nil {
		t.Fatal(err)
	}
	a.publish(t)
}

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

func (a *account) joinLate(t *testing.T, remoteID string) *synctest.Computer {
	t.Helper()
	late := synctest.NewSecondComputer(t, a.server, a.clock, string(desk), a.words, a.laptop)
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
	heads := map[string]*syncv1.Revision{}
	for _, head := range a.laptop.ReadChanges(t, remote) {
		revision := head.GetRevision()
		if revision.GetDeleted() || len(revision.GetShareRootId()) > 0 {
			heads[string(revision.GetFileId())] = revision
			continue
		}
		heads[stacktest.OpenMeta(t, a.laptop.GetKeyOf(t, laptop, revision), revision).Path] = revision
	}
	return heads
}

func TestEndorse_SealsTheHeadsOfTheRevokedPhoneWithTheNewestVaultKeyAfterARotation(t *testing.T) {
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
	tabletComputer := synctest.NewSecondComputer(t, a.server, a.clock, string(tablet), a.words, a.laptop, a.phone)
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
	creator := synctest.NewSecondComputer(t, a.server, a.clock, string(tablet), a.words, a.laptop, a.phone)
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

func TestEndorse_SealsAShareFileOfTheRevokedPhoneWithTheCurrentShareKeyAfterTheShareRotated(t *testing.T) {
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

	roots, err := a.laptop.ShareDeps().Reader.Execute(t.Context(), laptop)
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
