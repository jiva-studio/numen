package receive_test

import (
	"context"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/sharepull"
)

// limitedShares is the share service of a server that limits the downloads of the share.
type limitedShares struct{ ports.ShareReader }

func (limitedShares) GetShareBlob(_ context.Context, _, _ []byte) ([]byte, error) {
	return nil, share.RateLimitedError{RetryAfter: time.Minute}
}

func TestPullShare_StopsOnDownloadLimitAndPullsNoteOnNextPass(t *testing.T) {
	w := newWorld(t)
	w.owner.WriteNote(owned, "Food/Soup.md", "carrots")
	w.syncOwner(t)
	received := w.receive(t, w.reader, w.shareWith(t, w.reader, "Anna"))
	w.owner.WriteNote(owned, "Food/Bread.md", "flour")
	w.syncOwner(t)
	limited := w.reader.ReceiveDeps()
	limited.Pull.Shares = limitedShares{ShareReader: limited.Pull.Shares}

	result, err := sharepull.NewPullShare(limited.Pull).Execute(t.Context(), received.VaultID)

	if err != nil {
		t.Fatalf("a limited download is no failure of the pass: %v", err)
	}
	if len(result.Applied) != 0 {
		t.Errorf("applied %v while the server limited the downloads, want nothing", result.Applied)
	}
	wantNoNote(t, w.reader, received.VaultID, "Bread.md")
	if err := w.reader.Sync(t.Context(), received.VaultID); err != nil {
		t.Fatal(err)
	}
	wantNote(t, w.reader, received.VaultID, "Bread.md", "flour")
}
