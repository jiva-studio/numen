package share_test

import (
	"bytes"
	"errors"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/chaintest"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/rotatevaultkeys"
	usecase "github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/share"
)

const (
	owned  domain.VaultID = "Test"
	folder string         = "Food"
)

type world struct {
	server *synctest.Server
	clock  *synctest.Clock
	owner  *synctest.Computer
	reader *synctest.Computer
}

func newWorld(t *testing.T) *world {
	t.Helper()
	clock := synctest.NewClock(synctest.GetStart())
	server := synctest.NewServer(t, clock)
	owner := synctest.NewFirstComputer(t, server, clock, string(owned), synctest.NewWords(t))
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

func (w *world) heads(t *testing.T) map[string]*syncv1.StoredRevision {
	t.Helper()
	heads := map[string]*syncv1.StoredRevision{}
	for _, head := range w.owner.ReadChanges(t, w.owner.GetRemoteID(t, owned)) {
		heads[string(head.GetRevision().GetFileId())] = head
	}
	return heads
}

func (w *world) addReader(t *testing.T, reader *synctest.Computer, label string) synctest.ShareInvitation {
	t.Helper()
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

func (w *world) shareFolder(t *testing.T) {
	t.Helper()
	if err := w.owner.CreateShare(t.Context(), owned, folder); err != nil {
		t.Fatal(err)
	}
}

func TestCreateShare_RewrapsOnlyFilesInFolderAndReusesBlobs(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.owner.WriteNote(owned, "Food/Dinner/Stew.md", "beef")
	w.owner.WriteNote(owned, "Plans/Trip.md", "Lisbon")
	w.syncOwner(t)
	before := w.heads(t)

	w.shareFolder(t)
	w.syncOwner(t)

	shared, other := 0, 0
	for id, head := range w.heads(t) {
		revision := head.GetRevision()
		if len(revision.GetShareRootId()) == 0 {
			other++
			if !bytes.Equal(head.GetRevId(), before[id].GetRevId()) {
				t.Error("a file outside the folder got a new revision")
			}
			continue
		}
		shared++
		if revision.GetEpoch() != 0 || !bytes.Equal(revision.GetBlobId(), before[id].GetRevision().GetBlobId()) ||
			!bytes.Equal(revision.GetBlobHash(), before[id].GetRevision().GetBlobHash()) {
			t.Errorf("share revision = %v, want epoch 0 and the blob of the vault revision", revision)
		}
		if !bytes.Equal(revision.GetParentRev(), before[id].GetRevId()) {
			t.Error("the share revision does not have the vault revision as its parent")
		}
	}
	if shared != 2 || other != 1 {
		t.Errorf("%d share revisions and %d others, want 2 and 1", shared, other)
	}
}

func TestCreateShare_PreservesOwnerFilesAndNextPassWritesNothing(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	w.shareFolder(t)
	w.syncOwner(t)
	heads := w.heads(t)

	w.syncOwner(t)

	if got, ok := w.owner.ReadNote(owned, "Food/Soup.md"); !ok || got != "carrots" {
		t.Errorf("note of the owner = %q (%v), want carrots", got, ok)
	}
	for id, head := range w.heads(t) {
		if !bytes.Equal(head.GetRevId(), heads[id].GetRevId()) {
			t.Error("a pass over a shared vault made a new revision with nothing changed")
		}
	}
}

func TestCreateShare_HidesThePathAboveTheFolderFromTheServer(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	w.shareFolder(t)
	w.syncOwner(t)

	for _, head := range w.heads(t) {
		if bytes.Contains(head.GetRevision().GetEncMeta(), []byte("Soup")) || bytes.Contains(head.GetRevision().GetEncMeta(), []byte("Food")) {
			t.Error("the enc_meta of a share revision shows a path")
		}
	}
	if bytes.Contains(w.owner.ReadStoredBlobs(t), []byte("carrots")) {
		t.Error("the server holds a plain text")
	}
}

func TestCreateShare_RejectsFolderContainingSharedFolderOnSecondComputer(t *testing.T) {
	words := synctest.NewWords(t)
	clock := synctest.NewClock(synctest.GetStart())
	server := synctest.NewServer(t, clock)
	first := synctest.NewFirstComputer(t, server, clock, string(owned), words)
	first.Connect(t, owned)
	second := synctest.NewSecondComputer(t, server, clock, "Copy", words, first)
	second.ConnectExisting(t, "Copy", first.Link(t, owned).RemoteVaultID)
	if err := first.CreateShare(t.Context(), owned, "Life/Food"); err != nil {
		t.Fatal(err)
	}
	if err := second.Sync(t.Context(), "Copy"); err != nil {
		t.Fatal(err)
	}

	if err := second.CreateShare(t.Context(), "Copy", "Life"); !errors.Is(err, share.ErrHoldsShare) {
		t.Errorf("error = %v, want ErrHoldsShare", err)
	}
}

func TestFileAddedToFolderAfterShareIsCommittedAsShareRevisionAtCurrentEpoch(t *testing.T) {
	w := newWorld(t)
	w.shareFolder(t)
	w.owner.WriteNote(owned, "Food/Bread.md", "flour")
	w.owner.WriteNote(owned, "Plans/Trip.md", "Lisbon")

	w.syncOwner(t)

	var shared, plain int
	for _, head := range w.heads(t) {
		if len(head.GetRevision().GetShareRootId()) == 16 {
			shared++
		} else {
			plain++
		}
	}
	if shared != 1 || plain != 1 {
		t.Errorf("%d share revisions and %d plain ones, want one of each", shared, plain)
	}
}

func TestRemoveReader_RotatesTheEpochAndTheNextRevisionOfTheOwnerCarriesIt(t *testing.T) {
	w := newWorld(t)
	w.shareFolder(t)
	first := w.addReader(t, w.reader, "Anna")
	other := synctest.NewReaderComputer(t, w.server, w.clock, "Other")
	w.addReader(t, other, "Bo")

	if err := w.owner.RemoveReader(t.Context(), owned, folder, first.ReaderFingerprint); err != nil {
		t.Fatal(err)
	}
	w.owner.WriteNote(owned, "Food/Bread.md", "flour")
	w.syncOwner(t)

	state, err := w.owner.GetShare(t.Context(), owned, folder)
	if err != nil || len(state.Readers) != 2 {
		t.Fatalf("share = %+v, error = %v, want both readers listed", state, err)
	}
	var epochs []uint32
	for _, head := range w.heads(t) {
		if len(head.GetRevision().GetShareRootId()) == 16 {
			epochs = append(epochs, head.GetRevision().GetEpoch())
		}
	}
	if len(epochs) != 1 || epochs[0] != 1 {
		t.Errorf("epochs of the share revisions = %v, want [1]", epochs)
	}
	if got := w.server.CountCalls(syncv1connect.ShareServiceAppendShareLogEntryProcedure); got < 4 {
		t.Errorf("%d log entries appended, want CREATE, two ADD_READER and REMOVE_READER", got)
	}
}

func TestStopShare_MakesLaterRevisionsOfTheFolderPlainVaultRevisions(t *testing.T) {
	w := newWorld(t)
	w.shareFolder(t)
	w.addReader(t, w.reader, "Anna")

	if err := w.owner.StopShare(t.Context(), owned, folder); err != nil {
		t.Fatal(err)
	}
	w.owner.WriteNote(owned, "Food/Bread.md", "flour")
	w.syncOwner(t)

	for _, head := range w.heads(t) {
		if len(head.GetRevision().GetShareRootId()) != 0 {
			t.Error("a revision after the share stopped names the share")
		}
	}
	state, err := w.owner.GetShare(t.Context(), owned, folder)
	if err != nil || state.State != "notShared" {
		t.Errorf("share = %+v, error = %v, want notShared", state, err)
	}
}

func TestCreateShare_SharesTheWholeVaultAndAReaderReadsEveryFile(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.owner.WriteNote(owned, "Plans/Trip.md", "Lisbon")
	w.owner.WriteNote(owned, "Top.md", "root note")
	w.syncOwner(t)
	if err := w.owner.CreateShare(t.Context(), owned, ""); err != nil {
		t.Fatal(err)
	}
	w.syncOwner(t)
	code, err := w.reader.GetReaderCode(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := w.owner.AddReader(t.Context(), owned, "", code.Code, "Anna", false)
	if err != nil {
		t.Fatal(err)
	}

	received, err := w.reader.AcceptInvitation(t.Context(), invitation.Text)
	if err != nil {
		t.Fatal(err)
	}

	for path, want := range map[string]string{"Food/Soup.md": "carrots", "Plans/Trip.md": "Lisbon", "Top.md": "root note"} {
		if got, ok := w.reader.ReadNote(received.VaultID, path); !ok || got != want {
			t.Errorf("%s on the reader = %q (%v), want %q", path, got, ok, want)
		}
	}
	listed, err := w.reader.ListReceived(t.Context())
	if err != nil || len(listed) != 1 || listed[0].Name != string(owned) {
		t.Errorf("received = %+v, %v, want one vault named after the shared vault", listed, err)
	}
}

func TestCreateShare_RefusesAFolderWhileTheWholeVaultIsShared(t *testing.T) {
	w := newWorld(t)
	if err := w.owner.CreateShare(t.Context(), owned, ""); err != nil {
		t.Fatal(err)
	}

	for name, at := range map[string]string{"a folder": "Food", "the root again": "."} {
		if err := w.owner.CreateShare(t.Context(), owned, at); !errors.Is(err, share.ErrInsideShare) {
			t.Errorf("%s: error = %v, want ErrInsideShare", name, err)
		}
	}
}

func TestCreateShare_RewrapsAFileSealedAtALaterEpochOfTheVault(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	if _, err := chaintest.AdoptChain(t.Context(), w.owner); err != nil {
		t.Fatal(err)
	}
	if err := w.owner.Fake.AdvanceEpoch(); err != nil {
		t.Fatal(err)
	}
	if published, err := chaintest.PublishChain(t.Context(), w.owner); err != nil || !published {
		t.Fatalf("published = %v, error = %v, want the chain of the epoch published", published, err)
	}
	if rotated, err := rotatevaultkeys.NewRotateVaultKeys(w.owner.RotateDeps()).Execute(t.Context()); err != nil || rotated != 1 {
		t.Fatalf("rotated = %d, error = %v, want the vault rotated", rotated, err)
	}
	w.owner.WriteNote(owned, "Food/Milk.md", "milk")
	w.syncOwner(t)

	w.shareFolder(t)
	w.syncOwner(t)

	shared := 0
	for _, head := range w.heads(t) {
		if len(head.GetRevision().GetShareRootId()) > 0 {
			shared++
		}
	}
	if shared != 2 {
		t.Errorf("%d share revisions, want 2: the file of epoch 0 and the file of epoch 1", shared)
	}
}

func TestCreateShare_AFileMovedInsideTheFolderStaysInTheShare(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	w.shareFolder(t)
	w.syncOwner(t)
	if _, err := w.owner.Vaults.With(owned).MoveFile(t.Context(), "Food/Soup.md", "Food/Dinner/Soup.md", nil); err != nil {
		t.Fatal(err)
	}

	w.syncOwner(t)

	heads := w.heads(t)
	if len(heads) != 1 {
		t.Fatalf("%d files on the server, want 1", len(heads))
	}
	for _, head := range heads {
		if len(head.GetRevision().GetShareRootId()) == 0 {
			t.Error("the file moved inside the shared folder left the share")
		}
	}
}

func TestCreateShare_SignsNoRewrapOfARevisionWithABadSignature(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	sources := w.owner.ShareSources()
	sources.Revisions = cloud.NewRevisions(synctest.ForgedSignatures{Revisions: w.owner.Cloud})

	if err := usecase.NewCreateShare(sources.NewShareDeps()).Execute(t.Context(), owned, folder); err != nil {
		t.Fatal(err)
	}

	for _, head := range w.heads(t) {
		if len(head.GetRevision().GetShareRootId()) > 0 {
			t.Error("the owner signed a share revision over a revision with a bad signature")
		}
	}
}
