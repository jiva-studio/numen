package cloud

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
)

func TestShares_ReadsAShareWithTheMostReadersAsAFullFolder(t *testing.T) {
	t.Parallel()
	refusal := fmt.Errorf("rpc: %w", syncprotocol.ShareFullError{MaxReaders: 10_000})
	client := &stubShareClient{appendErr: refusal}
	entry := &share.LogEntry{Kind: share.LogAddReader}

	committed, err := NewShares(client, &stubShareBlobReader{}).AppendLogEntry(t.Context(), entry, nil)

	if committed || !errors.Is(err, share.ErrShareFull) || errors.Is(err, share.ErrReaderNotAdded) || !errors.Is(err, refusal) {
		t.Errorf("AppendLogEntry() = %v, %v, want ErrShareFull over the refusal and not ErrReaderNotAdded", committed, err)
	}
	if got, want := share.ErrShareFull.Error(), "the folder has the most readers (10,000)"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}

func TestShares_ReadsAFullShareLogAsTooManySharingChanges(t *testing.T) {
	t.Parallel()
	for _, bound := range []string{"share_entries", "share_bytes", "account_entries", "account_bytes"} {
		refusal := fmt.Errorf("rpc: %w", syncprotocol.LogFullError{Bound: bound})
		client := &stubShareClient{appendErr: refusal}
		entry := &share.LogEntry{Kind: share.LogRotate}

		committed, err := NewShares(client, &stubShareBlobReader{}).AppendLogEntry(t.Context(), entry, nil)

		if committed || !errors.Is(err, share.ErrShareLogFull) || !errors.Is(err, refusal) {
			t.Errorf("%s: AppendLogEntry() = %v, %v, want ErrShareLogFull over the refusal", bound, committed, err)
		}
	}
	want := "this folder has had too many sharing changes; stop sharing it and share it again"
	if got := share.ErrShareLogFull.Error(); got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}
