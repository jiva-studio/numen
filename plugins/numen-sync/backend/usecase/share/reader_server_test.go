package share_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/blobseal"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/ownstacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/receive/shareverify"
	usecase "github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/errorwire"
)

const manyReaders = 100

// reader is a device of another account, signed in to the server of the owner, with no subscription.
type reader struct {
	c      *stacktest.Session
	device *stacktest.Device
	shares *cloud.Shares
}

func (o *owner) newReader(t *testing.T) *reader {
	t.Helper()
	return o.newReaderOn(t, stacktest.NewDevice(t))
}

func (o *owner) newReaderOn(t *testing.T, device *stacktest.Device) *reader {
	t.Helper()
	c := stacktest.NewSession(o.c.Server, o.c.Clock, device)
	if err := c.SignIn(t.Context()); err != nil {
		t.Fatal(err)
	}
	return &reader{c: c, device: device, shares: cloud.NewShares(c.Cloud, c.Cloud)}
}

func (r *reader) readChain(t *testing.T) []byte {
	t.Helper()
	public, err := r.device.GetPublicIdentity(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return public.Chain
}

func (r *reader) getInput(t *testing.T, label string) usecase.AddReaderInput {
	t.Helper()
	return usecase.AddReaderInput{VaultID: owned, Folder: folder, Code: domainshare.NewReaderCode(r.readChain(t)), Label: label, IsConfirmed: false}
}

func (r *reader) getRoot(t *testing.T) []byte {
	t.Helper()
	chain, err := identity.ParseChain(r.readChain(t))
	if err != nil {
		t.Fatal(err)
	}
	return chain.Root().Sign
}

func (r *reader) follow(t *testing.T, invitation usecase.ReaderInvitation) (domainshare.Position, error) {
	t.Helper()
	parsed, err := domainshare.ParseInvitation(invitation.Text)
	if err != nil {
		t.Fatal(err)
	}
	page, err := r.shares.GetLog(t.Context(), parsed.ShareRootID, 0)
	if err != nil {
		return domainshare.Position{}, err
	}
	authors, err := trust.NewOwnerAuthors(parsed.OwnerChain, page.OwnerChain)
	if err != nil {
		t.Fatal(err)
	}
	follower := domainshare.NewFollower(domainshare.Rules{
		ShareRootID: parsed.ShareRootID, Reader: r.getRoot(t), Authors: authors, Open: r.device.OpenBox, Codec: syncformat.New(), Format: cloud.ShareFormat{},
		LogID: trust.GetShareLogID(parsed.ShareRootID),
	}, domainshare.Position{})
	err = follower.Follow(t.Context(), page.Entries, page.Seal)
	return follower.GetPosition(), err
}

func (r *reader) checkKeys(t *testing.T, label string, invitation usecase.ReaderInvitation, root domainshare.Root) {
	t.Helper()
	position, err := r.follow(t, invitation)
	if err != nil {
		t.Fatalf("%s reads the share log: %v", label, err)
	}
	for epoch := range root.Epoch + 1 {
		want, isKnown := root.Keys.Get(epoch)
		if got, isOpened := position.Keys.Get(epoch); !isKnown || !isOpened || got != want {
			t.Errorf("%s has the key of epoch %d: %v, want the key of the owner", label, epoch, isOpened)
		}
	}
}

func (r *reader) newVerifier(t *testing.T, o *owner, invitation usecase.ReaderInvitation) *shareverify.Verifier {
	t.Helper()
	parsed, err := domainshare.ParseInvitation(invitation.Text)
	if err != nil {
		t.Fatal(err)
	}
	authors, err := trust.NewOwnerAuthors(parsed.OwnerChain, parsed.OwnerChain)
	if err != nil {
		t.Fatal(err)
	}
	position, err := r.follow(t, invitation)
	if err != nil {
		t.Fatal(err)
	}
	return shareverify.NewVerifier(cloud.RevisionFormat{}, syncformat.New(), shareverify.Share{
		RootID: parsed.ShareRootID, VaultID: o.vault.ID, Epoch: position.Epoch, Authors: authors, Keys: position.Keys,
	})
}

func getSpread(sizes []ownstacktest.ShareEntrySize, kind domainshare.LogKind) (count, ownerBody, counted int) {
	var bodies, totals []int
	for _, size := range sizes {
		if domainshare.LogKind(checkedint.ClampInt32(size.Kind)) == kind {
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
	o := newOwner(t)
	readers, invitations := make([]*reader, manyReaders), make([]usecase.ReaderInvitation, manyReaders)
	for i := range readers {
		readers[i] = o.newReader(t)
		invitations[i] = o.addReader(t, readers[i], fmt.Sprintf("Reader %03d", i))
	}

	for i := range readers {
		o.removeReader(t, invitations[i].Fingerprint)
		position, err := readers[i].follow(t, invitations[i])
		if _, isOpened := position.Keys.Get(o.readRoot(t).Epoch); err != nil || !position.IsEnded || isOpened {
			t.Errorf("removed reader %d: ended = %v, opens the new key = %v, error = %v, want the end and no key", i, position.IsEnded, isOpened, err)
		}
		if i+1 < len(readers) {
			readers[i+1].checkKeys(t, fmt.Sprintf("reader %d after %d removals", i+1, i+1), invitations[i+1], o.readRoot(t))
		}
	}

	sizes := own.ReadShareEntrySizes(t, o.readRoot(t).ID)
	for _, kind := range []domainshare.LogKind{domainshare.LogAddReader, domainshare.LogRemoveReader} {
		count, ownerBody, counted := getSpread(sizes, kind)
		if count != manyReaders || ownerBody > 0 || counted > 0 {
			t.Errorf("%d entries of kind %d whose owner bodies differ by %d bytes and whole sizes by %d, want %d of one size", count, kind, ownerBody, counted, manyReaders)
		}
	}
}

func TestAddReader_AReaderAddedAfterThreeHundredRemovalsOpensTheKeyOfEveryEpoch(t *testing.T) {
	o := newOwner(t)
	passing := o.newReader(t)
	for range 300 {
		o.removeReader(t, o.addReader(t, passing, "Passing").Fingerprint)
	}
	anna := o.newReader(t)

	invitation := o.addReader(t, anna, "Anna")

	root := o.readRoot(t)
	if root.Epoch != 300 {
		t.Fatalf("epoch = %d, want 300 after 300 removals", root.Epoch)
	}
	anna.checkKeys(t, "Anna", invitation, root)
}

func TestAddReader_NamesTheMostReadersWhenTheServerRefusesAFullFolder(t *testing.T) {
	own := ownstacktest.Get(t)
	o := newOwner(t)
	o.addReader(t, o.newReader(t), "Anna")
	own.AddMembers(t, o.readRoot(t).ID, 9_999)

	_, err := usecase.NewAddReader(o.deps).Execute(t.Context(), o.newReader(t).getInput(t, "Bo"))

	if _, text := errorwire.NewFailures().Describe(t.Context(), "add-reader", err); !errors.Is(err, domainshare.ErrShareFull) || text != "The folder has the most readers (10,000)" {
		t.Errorf("error = %v, text = %q, want ErrShareFull and its text", err, text)
	}
}

func TestRemoveReader_RemovesAReaderWhoseAccountIsDeleted(t *testing.T) {
	o := newOwner(t)
	anna, bo := o.newReader(t), o.newReader(t)
	annaInvitation, boInvitation := o.addReader(t, anna, "Anna"), o.addReader(t, bo, "Bo")
	if err := anna.c.DeleteAccount(t.Context()); err != nil {
		t.Fatal(err)
	}

	o.removeReader(t, annaInvitation.Fingerprint)

	root := o.readRoot(t)
	if _, isReader := root.FindReaderByFingerprint(annaInvitation.Fingerprint); isReader || root.CountActiveReaders() != 1 || root.Epoch != 1 {
		t.Errorf("share = epoch %d, readers %+v, want Anna removed at epoch 1", root.Epoch, root.Readers)
	}
	bo.checkKeys(t, "Bo", boInvitation, root)
}

func TestAddReader_AReaderAddedAgainOpensTheKeyOfTheEpochBeforeItsRemoval(t *testing.T) {
	o := newOwner(t)
	anna := o.newReader(t)
	o.removeReader(t, o.addReader(t, anna, "Anna").Fingerprint)

	again := o.addReader(t, anna, "Anna")

	root := o.readRoot(t)
	if root.Epoch != 1 {
		t.Fatalf("epoch = %d, want 1: the removal started it", root.Epoch)
	}
	anna.checkKeys(t, "Anna", again, root)
}

func TestRotateDueKey_RotatesAfterAReaderRevokedADeviceAndTheRevokedDeviceCannotOpenTheKey(t *testing.T) {
	o := newOwner(t)
	laptop := stacktest.NewDevice(t)
	phone := laptop.AddDevice(t)
	anna := o.newReaderOn(t, laptop)
	invitation := o.addReader(t, anna, "Anna")
	if root := o.readRoot(t); root.IsRotationDue() {
		t.Fatalf("share = %+v, want no rotation due before the revoke", root)
	}
	revoked := laptop.RevokeDevice(t, phone)
	if _, err := anna.c.AppendChain(t.Context(), revoked.Bytes()); err != nil {
		t.Fatal(err)
	}
	laptop.AdoptChain(t, revoked)

	hasRotated, err := usecase.NewRotateDueKey(o.deps).Execute(t.Context(), owned, o.readRoot(t))

	root := o.readRoot(t)
	if err != nil || !hasRotated || root.Epoch != 1 || root.IsRotationDue() {
		t.Fatalf("rotated = %v, error = %v, epoch = %d, want the one rotation to epoch 1", hasRotated, err, root.Epoch)
	}
	anna.checkKeys(t, "Anna on the laptop", invitation, root)
	page, err := anna.shares.GetLog(t.Context(), root.ID, 0)
	if err != nil || page.Seal == nil {
		t.Fatalf("log = %+v, error = %v, want the seal of Anna", page, err)
	}
	if _, err := domainshare.OpenSeal(t.Context(), phone.OpenBox, root.ID, anna.getRoot(t), page.Seal.Epoch, page.Seal.Sealed); err == nil {
		t.Error("the keys of the revoked phone open the seal of the rotated key")
	}
}

func TestAddReader_AddsAReaderToTheShareOfADeviceRevokedWithItsBoundary(t *testing.T) {
	o := newOwner(t)
	laptop, isDevice := o.c.Identity.(*stacktest.Device)
	if !isDevice {
		t.Fatalf("identity = %T, want a device", o.c.Identity)
	}
	phone := laptop.AddDevice(t)
	c := stacktest.NewSession(o.c.Server, o.c.Clock, phone)
	if err := c.SignIn(t.Context()); err != nil {
		t.Fatal(err)
	}
	second := newOwnerOf(t, c, o.vault)
	entries, root := c.ReadCatalog(t), second.readRoot(t)
	head := entries[len(entries)-1]
	revoked := phone.RevokeDevice(t, laptop,
		identity.LogPosition{Log: syncprotocol.GetCatalogLogID(), Version: head.GetVersion(), Hash: syncprotocol.GetCatalogEntryID(head)},
		identity.LogPosition{Log: trust.GetShareLogID(root.ID), Version: root.Version, Hash: root.HeadID})
	if _, err := c.AppendChain(t.Context(), revoked.Bytes()); err != nil {
		t.Fatal(err)
	}
	phone.AdoptChain(t, revoked)
	anna := o.newReader(t)

	invitation := second.addReader(t, anna, "Anna")

	anna.checkKeys(t, "Anna", invitation, second.readRoot(t))
}

func TestGetSharePage_AReaderWithoutASubscriptionOpensTheTextOfANoteOfTheOwner(t *testing.T) {
	o := newOwner(t)
	anna := o.newReader(t)
	invitation := o.addReader(t, anna, "Anna")
	root := o.readRoot(t)
	if outcome := o.commitNote(t, root, "Food/Bread.md"); outcome.Status != transfer.Committed {
		t.Fatalf("status = %v, want Committed", outcome.Status)
	}
	verifier := anna.newVerifier(t, o, invitation)

	page, err := anna.shares.GetSharePage(t.Context(), root.ID, 0, 0)

	if err != nil || len(page.Changes) != 1 {
		t.Fatalf("page = %+v, error = %v, want the change of the note", page, err)
	}
	if err := verifier.Verify(page.Changes[0]); err != nil {
		t.Fatal(err)
	}
	rev := page.Changes[0].Stored.Revision
	meta, isOpened := verifier.OpenMeta(rev)
	if !isOpened || meta.Path != "Bread.md" {
		t.Fatalf("metadata = %+v, opened = %v, want the path Bread.md in the folder", meta, isOpened)
	}
	blob, err := anna.shares.GetShareBlob(t.Context(), root.ID, rev.BlobID, checkedint.ClampUint64ToInt64(rev.BlobSize))
	if err != nil {
		t.Fatal(err)
	}
	if text, err := note.OpenStoredBlob(meta, rev.FileID, rev.BlobHash, blob, blobseal.New().Open); err != nil || string(text) != "flour" {
		t.Errorf("text = %q, error = %v, want flour", text, err)
	}
}
