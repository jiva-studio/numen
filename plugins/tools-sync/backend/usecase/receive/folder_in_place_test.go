package receive_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/pull/report"
)

func TestPullShare_AFileWhereTheReaderHasAFolderIsSkippedAndTheRestIsApplied(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	received := w.receive(t, w.reader, w.shareWith(t, w.reader, "Anna"))
	// The in-memory vault of the test has no folders; the host answers a folder at a path with ErrNotANote.
	w.reader.Vaults.With(received.VaultID).Refuse("Projects", host.ErrNotANote)
	w.owner.WriteNote(owned, "Food/Projects", "project list")
	w.syncOwner(t)
	w.owner.WriteNote(owned, "Food/Bread.md", "flour")
	w.syncOwner(t)

	err := w.reader.Sync(t.Context(), received.VaultID)

	if err != nil {
		t.Errorf("pass of the reader: %v, want none", err)
	}
	wantNote(t, w.reader, received.VaultID, "Bread.md", "flour")
	key := healthkey.Create(report.KeyUnsaved, string(received.VaultID))
	items := w.reader.Health.List()
	at := slices.IndexFunc(items, func(item health.Item) bool { return item.Key == key })
	if at < 0 || !strings.Contains(items[at].Detail, "Projects") {
		t.Errorf("health items = %+v, want %s naming Projects", items, key)
	}
}
