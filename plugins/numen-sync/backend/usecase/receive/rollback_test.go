package receive_test

import (
	"context"
	"encoding/hex"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// olderChanges is a server that answers every read of the share changes with a page it served before.
type olderChanges struct {
	ports.ShareReader
	page note.SharePage
}

func (o olderChanges) GetSharePage(_ context.Context, _ []byte, _ uint64, _ uint32) (note.SharePage, error) {
	return o.page, nil
}

func (w *world) shareID(t *testing.T, id domain.VaultID) []byte {
	t.Helper()
	raw, err := hex.DecodeString(w.reader.Link(t, id).Received.ShareRootID)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func (w *world) pullWith(t *testing.T, id domain.VaultID, shares ports.ShareReader) error {
	t.Helper()
	group := w.reader.SyncDeps().ReceivedShares
	group.Shares = shares
	_, err := group.NewPullShare().Execute(t.Context(), id)
	return err
}

func TestPullShare_AcceptsTheSameRevisionServedAgain(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	received := w.receive(t, w.reader, w.shareWith(t, w.reader, "Anna"))
	page, err := w.reader.SyncDeps().ReceivedShares.Shares.GetSharePage(t.Context(), w.shareID(t, received.VaultID), 0, 0)
	if err != nil {
		t.Fatal(err)
	}

	if err := w.pullWith(t, received.VaultID, olderChanges{ShareReader: w.reader.SyncDeps().ReceivedShares.Shares, page: page}); err != nil {
		t.Errorf("a head served twice is no rollback: %v", err)
	}
}
