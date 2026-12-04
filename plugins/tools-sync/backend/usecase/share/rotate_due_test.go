package share_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	usecase "github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault"
)

// readerRevokeWorld is a folder shared with Anna, who reads it on a laptop and a phone, and with Bo.
type readerRevokeWorld struct {
	*world
	ownerWords []string
	words      []string
	laptop     *synctest.Computer
	phone      *synctest.Computer
	received   synctest.ReceivedShare
	bo         synctest.ShareInvitation
}

func newReaderRevokeWorld(t *testing.T) *readerRevokeWorld {
	t.Helper()
	clock := synctest.NewClock(synctest.GetStart())
	server := synctest.NewServer(t, clock)
	ownerWords := synctest.NewWords(t)
	owner := synctest.NewFirstComputer(t, server, clock, string(owned), ownerWords)
	owner.Connect(t, owned)
	w := &world{server: server, clock: clock, owner: owner, reader: synctest.NewReaderComputer(t, server, clock, "Reader")}
	words := synctest.NewWords(t)
	laptop := synctest.NewFirstComputer(t, w.server, w.clock, "Laptop", words)
	phone := synctest.NewSecondComputer(t, w.server, w.clock, "Phone", words)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	w.shareFolder(t)
	w.syncOwner(t)
	anna := w.addReader(t, laptop, "Anna")
	bo := w.addReader(t, w.reader, "Bo")
	received, err := laptop.AcceptInvitation(t.Context(), anna.Text)
	if err != nil {
		t.Fatal(err)
	}
	return &readerRevokeWorld{world: w, ownerWords: ownerWords, words: words, laptop: laptop, phone: phone, received: received, bo: bo}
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

func countRotations(kinds []syncv1.ShareLogKind) int {
	count := 0
	for _, kind := range kinds {
		if kind == syncv1.ShareLogKind_SHARE_LOG_KIND_ROTATE {
			count++
		}
	}
	return count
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
		return phoneKeys.OpenSealedBox(syncprotocol.SignInPluginID, boxContext, sealed)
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

func TestSyncVault_UsesTheRotatedKeyForTheNextNoteOfTheOwnerAfterAReaderRevoke(t *testing.T) {
	w := newReaderRevokeWorld(t)
	revokePhone(t, w.laptop, w.phone)
	w.owner.WriteNote(owned, "Food/Bread.md", "flour")

	w.syncOwner(t)

	var epochs []uint32
	for _, head := range w.heads(t) {
		if len(head.GetRevision().GetShareRootId()) == 16 {
			epochs = append(epochs, head.GetRevision().GetEpoch())
		}
	}
	slices.Sort(epochs)
	if !slices.Equal(epochs, []uint32{0, 1}) {
		t.Errorf("epochs of the share revisions = %v, want Soup.md at 0 and Bread.md at 1", epochs)
	}
	if got := countRotations(w.readKinds(t)); got != 1 {
		t.Errorf("%d rotations, want 1", got)
	}
}

func TestAddReader_AnOwnerThatHasNotSyncedSinceAReaderRevokedADeviceRotatesFirst(t *testing.T) {
	w := newReaderRevokeWorld(t)
	revokePhone(t, w.laptop, w.phone)
	other := synctest.NewReaderComputer(t, w.server, w.clock, "Other")

	w.addReader(t, other, "Chandra")

	kinds := w.readKinds(t)
	want := []syncv1.ShareLogKind{syncv1.ShareLogKind_SHARE_LOG_KIND_ROTATE, syncv1.ShareLogKind_SHARE_LOG_KIND_ADD_READER}
	if len(kinds) < 2 || kinds[len(kinds)-2] != want[0] || kinds[len(kinds)-1] != want[1] {
		t.Errorf("log kinds = %v, want it to end with %v", kinds, want)
	}
}

func TestSyncVault_TwoComputersOfTheOwnerRotateOnce(t *testing.T) {
	w := newReaderRevokeWorld(t)
	second := synctest.NewSecondComputer(t, w.server, w.clock, string(owned), w.ownerWords)
	second.ConnectExisting(t, owned, w.owner.Link(t, owned).RemoteVaultID)
	revokePhone(t, w.laptop, w.phone)

	w.syncOwner(t)
	if err := second.Sync(t.Context(), owned); err != nil {
		t.Fatalf("pass of the second computer: %v", err)
	}

	if got := countRotations(w.readKinds(t)); got != 1 {
		t.Errorf("%d rotations, want 1", got)
	}
}

func TestSyncVault_TwoRevokesBeforeTheOwnerSyncsGiveOneRotation(t *testing.T) {
	w := newReaderRevokeWorld(t)
	tablet := synctest.NewSecondComputer(t, w.server, w.clock, "Tablet", w.words)
	revokePhone(t, w.laptop, w.phone)
	revokePhone(t, w.laptop, tablet)

	w.syncOwner(t)

	if got := countRotations(w.readKinds(t)); got != 1 {
		t.Errorf("%d rotations, want 1", got)
	}
}

func TestSyncVault_AShareWhoseKeyChangedSinceTheRevokeIsNotRotatedAgain(t *testing.T) {
	w := newReaderRevokeWorld(t)
	revokePhone(t, w.laptop, w.phone)
	if err := w.owner.RemoveReader(t.Context(), owned, folder, w.bo.ReaderFingerprint); err != nil {
		t.Fatal(err)
	}

	w.syncOwner(t)

	kinds := w.readKinds(t)
	if got := countRotations(kinds); got != 0 || kinds[len(kinds)-1] != syncv1.ShareLogKind_SHARE_LOG_KIND_REMOVE_READER {
		t.Errorf("log kinds = %v, want the removal at the head and no rotation", kinds)
	}
}

// unreachableChains is a server that answers no read of the chains of the readers.
type unreachableChains struct{}

func (unreachableChains) GetReaderChains(context.Context, []byte, [][]byte) (domainshare.ReaderChains, error) {
	return domainshare.ReaderChains{}, errors.New("the server is unreachable")
}

func TestSyncVault_SendsNoNoteAndReportsAWarningWhileTheChainsOfTheReadersCannotBeRead(t *testing.T) {
	w := newReaderRevokeWorld(t)
	revokePhone(t, w.laptop, w.phone)
	w.owner.WriteNote(owned, "Food/Bread.md", "flour")
	deps := w.owner.WireDeps()
	deps.ReaderChains = unreachableChains{}
	before := len(w.heads(t))
	warning := syncvault.GetRotationPendingText([]string{folder})

	err := assembly.NewSyncVault(deps).Execute(t.Context(), owned)

	if err != nil {
		t.Errorf("pass = %v, want the warning alone", err)
	}
	if got := len(w.heads(t)); got != before {
		t.Errorf("%d files on the server, want %d: Bread.md waits for the rotation", got, before)
	}
	if !w.owner.HasItem(warning) {
		t.Errorf("health = %+v, want %q", w.owner.Health.List(), warning)
	}
	w.syncOwner(t)
	if got := countRotations(w.readKinds(t)); got != 1 {
		t.Errorf("%d rotations once the chains are read, want 1", got)
	}
	if w.owner.HasItem(warning) {
		t.Errorf("the warning %q stays after the rotation", warning)
	}
}

// racingCommits is a server at which, once, another computer of the owner changes the share just before the notes arrive.
type racingCommits struct {
	synctest.Revisions
	rival  func()
	isDone bool
}

func (r *racingCommits) CommitRevisions(ctx context.Context, vaultID []byte, revisions []*syncv1.Revision) (*syncv1.CommitRevisionsResponse, error) {
	if !r.isDone {
		r.isDone = true
		r.rival()
	}
	return r.Revisions.CommitRevisions(ctx, vaultID, revisions)
}

func TestSyncVault_RotatesBeforeSendingAgainWhenARemovalOnAnotherComputerLeftTheShareDue(t *testing.T) {
	w := newReaderRevokeWorld(t)
	second := synctest.NewSecondComputer(t, w.server, w.clock, string(owned), w.ownerWords)
	second.ConnectExisting(t, owned, w.owner.Link(t, owned).RemoteVaultID)
	if err := second.Sync(t.Context(), owned); err != nil {
		t.Fatalf("pass of the second computer: %v", err)
	}
	w.owner.WriteNote(owned, "Food/Bread.md", "flour")
	deps := w.owner.WireDeps()
	deps.Revisions = cloud.NewRevisions(&racingCommits{Revisions: w.owner.Cloud, rival: func() {
		revokePhone(t, w.laptop, w.phone)
		removal := second.ShareSources()
		removal.ReaderChains = unreachableChains{}
		if err := usecase.NewRemoveReader(assembly.NewSharing(removal)).Execute(t.Context(), owned, folder, w.bo.ReaderFingerprint); err != nil {
			t.Fatalf("removal on the second computer: %v", err)
		}
	}})

	if err := assembly.NewSyncVault(deps).Execute(t.Context(), owned); err != nil {
		t.Fatalf("pass of the owner: %v", err)
	}

	for _, head := range w.heads(t) {
		if len(head.GetRevision().GetShareRootId()) == 16 && head.GetRevision().GetEpoch() == 1 {
			t.Errorf("a note was sent under epoch 1, the key the removal sealed to the box of the revoked phone")
		}
	}
	if kinds := w.readKinds(t); kinds[len(kinds)-1] != syncv1.ShareLogKind_SHARE_LOG_KIND_ROTATE {
		t.Errorf("log kinds = %v, want a ROTATE after the removal", kinds)
	}
}
