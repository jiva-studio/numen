package share_test

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/identity"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/chaintest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
)

func TestAcceptInvitation_AReaderRestoredFromTheWordsOpensTheSealOfItsEarlierBox(t *testing.T) {
	w := newWorld(t)
	words := stacktest.NewWords(t)
	reader := synctest.NewFirstComputer(t, w.server, w.clock, "Reader", words)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	w.shareFolder(t)
	w.syncOwner(t)
	invitation := w.addReader(t, reader, "Anna")
	restored := synctest.NewSecondComputer(t, w.server, w.clock, "Restored", words, reader)

	received, err := restored.AcceptInvitation(t.Context(), invitation.Text)

	if err != nil {
		t.Fatalf("the restored device could not take the share: %v", err)
	}
	if got, ok := restored.ReadNote(received.VaultID, "Soup.md"); !ok || got != "carrots" {
		t.Errorf("the note on the restored device = %q (%v), want carrots", got, ok)
	}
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

func TestRemoveReader_SealsTheNextKeyToTheBoxOfAReaderThatRevokedADeviceAndNotToTheRevokedOne(t *testing.T) {
	w := newWorld(t)
	words := stacktest.NewWords(t)
	laptop := synctest.NewFirstComputer(t, w.server, w.clock, "Laptop", words)
	phone := synctest.NewSecondComputer(t, w.server, w.clock, "Phone", words, laptop)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	w.shareFolder(t)
	w.syncOwner(t)
	invitation := w.addReader(t, laptop, "Anna")
	bo := w.addReader(t, w.reader, "Bo")
	received, err := laptop.AcceptInvitation(t.Context(), invitation.Text)
	if err != nil {
		t.Fatal(err)
	}
	phoneKeys, err := phone.Fake.GetAccountKeys()
	if err != nil {
		t.Fatal(err)
	}
	revokePhone(t, laptop, phone)

	if err := w.owner.RemoveReader(t.Context(), owned, folder, bo.ReaderFingerprint); err != nil {
		t.Fatal(err)
	}

	roots, err := w.owner.ShareDeps().Reader.Execute(t.Context(), owned)
	if err != nil || len(roots) != 1 {
		t.Fatalf("shares = %+v, error = %v, want the one share", roots, err)
	}
	page, err := laptop.Cloud.GetShareLog(t.Context(), roots[0].ID, 0)
	if err != nil || page.GetReaderSeal() == nil {
		t.Fatalf("log = %+v, error = %v, want the seal of Anna", page, err)
	}
	seal := page.GetReaderSeal()
	openWithPhone := func(_ context.Context, boxContext, sealed []byte) ([]byte, error) {
		return phoneKeys.OpenSealedBox(accountprotocol.SignInPluginID, boxContext, sealed)
	}
	if _, err := domainshare.OpenSeal(t.Context(), openWithPhone, roots[0].ID, readRoot(t, laptop), seal.GetEpoch(), seal.GetSealed()); err == nil {
		t.Error("the keys of the revoked phone open the seal of the next epoch, want it sealed to the box of the laptop only")
	}
	w.owner.WriteNote(owned, "Food/Bread.md", "flour")
	w.syncOwner(t)
	if err := laptop.Sync(t.Context(), received.VaultID); err != nil {
		t.Fatalf("pass of the laptop: %v", err)
	}
	if got, ok := laptop.ReadNote(received.VaultID, "Bread.md"); !ok || got != "flour" {
		t.Errorf("Bread.md on the laptop = %q (%v), want flour", got, ok)
	}
}
