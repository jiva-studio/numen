package share_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/identity"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/chaintest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
)

// readerRevokeWorld is a folder shared with Anna, who reads it on a laptop and a phone, and with Bo.
type readerRevokeWorld struct {
	*world
	laptop   *synctest.Computer
	phone    *synctest.Computer
	received synctest.ReceivedShare
}

func newReaderRevokeWorld(t *testing.T) *readerRevokeWorld {
	t.Helper()
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	owner := synctest.NewFirstComputer(t, server, clock, string(owned), stacktest.NewWords(t))
	owner.Connect(t, owned)
	w := &world{server: server, clock: clock, owner: owner, reader: synctest.NewReaderComputer(t, server, clock, "Reader")}
	words := stacktest.NewWords(t)
	laptop := synctest.NewFirstComputer(t, w.server, w.clock, "Laptop", words)
	phone := synctest.NewSecondComputer(t, w.server, w.clock, "Phone", words, laptop)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	w.shareFolder(t)
	w.syncOwner(t)
	anna := w.addReader(t, laptop, "Anna")
	w.addReader(t, w.reader, "Bo")
	received, err := laptop.AcceptInvitation(t.Context(), anna.Text)
	if err != nil {
		t.Fatal(err)
	}
	return &readerRevokeWorld{world: w, laptop: laptop, phone: phone, received: received}
}

func (w *readerRevokeWorld) readShareID(t *testing.T) []byte {
	t.Helper()
	roots, err := w.owner.ShareDeps().Reader.Execute(t.Context(), owned)
	if err != nil || len(roots) != 1 {
		t.Fatalf("shares = %+v, error = %v, want the one share", roots, err)
	}
	return roots[0].ID
}

func (w *readerRevokeWorld) readKinds(t *testing.T) []syncv1.ShareLogKind {
	t.Helper()
	page, err := w.owner.Cloud.GetShareLog(t.Context(), w.readShareID(t), 0)
	if err != nil {
		t.Fatal(err)
	}
	kinds := make([]syncv1.ShareLogKind, len(page.GetEntries()))
	for i, entry := range page.GetEntries() {
		kinds[i] = entry.GetKind()
	}
	return kinds
}

func revokePhone(t *testing.T, laptop, phone *synctest.Computer) {
	t.Helper()
	if _, err := chaintest.AdoptChain(t.Context(), laptop); err != nil {
		t.Fatal(err)
	}
	if err := laptop.Fake.RevokeDevice(phone.GetDeviceSignKey(t)); err != nil {
		t.Fatal(err)
	}
	if published, err := chaintest.PublishChain(t.Context(), laptop); err != nil || !published {
		t.Fatalf("published = %v, error = %v, want the revoke of the phone published", published, err)
	}
}

func readRoot(t *testing.T, c *synctest.Computer) []byte {
	t.Helper()
	own, err := c.Account.GetPublicIdentity(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	chain, err := identity.ParseChain(own.Chain)
	if err != nil {
		t.Fatal(err)
	}
	return chain.Root().Sign
}

func TestSyncVault_RotatesTheKeyOfAShareWhoseReaderRevokedADeviceAndTheRevokedDeviceCannotOpenIt(t *testing.T) {
	w := newReaderRevokeWorld(t)
	phoneKeys, err := w.phone.Fake.GetAccountKeys()
	if err != nil {
		t.Fatal(err)
	}
	revokePhone(t, w.laptop, w.phone)

	w.syncOwner(t)

	kinds := w.readKinds(t)
	if len(kinds) == 0 || kinds[len(kinds)-1] != syncv1.ShareLogKind_SHARE_LOG_KIND_ROTATE {
		t.Fatalf("log kinds = %v, want a ROTATE at the head", kinds)
	}
	page, err := w.laptop.Cloud.GetShareLog(t.Context(), w.readShareID(t), 0)
	if err != nil || page.GetReaderSeal() == nil {
		t.Fatalf("log = %+v, error = %v, want the seal of Anna", page, err)
	}
	seal := page.GetReaderSeal()
	openWithPhone := func(_ context.Context, boxContext, sealed []byte) ([]byte, error) {
		return phoneKeys.OpenSealedBox(accountprotocol.SignInPluginID, boxContext, sealed)
	}
	if _, err := domainshare.OpenSeal(t.Context(), openWithPhone, w.readShareID(t), readRoot(t, w.laptop), seal.GetEpoch(), seal.GetSealed()); err == nil {
		t.Error("the keys of the revoked phone open the seal of the rotated key")
	}
	w.owner.WriteNote(owned, "Food/Bread.md", "flour")
	w.syncOwner(t)
	if err := w.laptop.Sync(t.Context(), w.received.VaultID); err != nil {
		t.Fatalf("pass of the laptop: %v", err)
	}
	if got, ok := w.laptop.ReadNote(w.received.VaultID, "Bread.md"); !ok || got != "flour" {
		t.Errorf("Bread.md on the laptop = %q (%v), want flour", got, ok)
	}
}

// unreachableChains is a server that answers no read of the chains of the readers.
type unreachableChains struct{}

func (unreachableChains) GetReaderChains(context.Context, []byte, [][]byte) (domainshare.ReaderChains, error) {
	return domainshare.ReaderChains{}, errors.New("the server is unreachable")
}
