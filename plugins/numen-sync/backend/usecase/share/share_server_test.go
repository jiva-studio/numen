package share_test

import (
	"bytes"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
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
