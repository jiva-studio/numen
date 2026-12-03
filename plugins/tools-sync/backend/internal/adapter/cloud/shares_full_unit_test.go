package cloud

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
)

func newWellFormedEntry(kind share.LogKind) (*share.LogEntry, []*share.MemberSeal) {
	entry := &share.LogEntry{
		ShareRootID: bytes.Repeat([]byte{0x01}, 16), PrevHash: bytes.Repeat([]byte{0x03}, 32), AuthorKey: bytes.Repeat([]byte{0x05}, 32),
		Version: 2, Epoch: 1, Kind: kind, Signature: bytes.Repeat([]byte{0x07}, 64),
	}
	if kind == share.LogAddReader {
		entry.SubjectKey = bytes.Repeat([]byte{0x04}, 32)
		return entry, []*share.MemberSeal{{ReaderKey: entry.SubjectKey, Sealed: []byte("sealed-key")}}
	}
	entry.PrevKeySeal, entry.KeyCommitment = []byte("prev-key"), bytes.Repeat([]byte{0x08}, 32)
	return entry, nil
}

func TestShares_ReadsAShareWithTheMostReadersAsAFullFolder(t *testing.T) {
	t.Parallel()
	refusal := fmt.Errorf("rpc: %w", syncprotocol.ShareFullError{MaxReaders: 10_000})
	client := &stubShareClient{appendErr: refusal}
	entry, seals := newWellFormedEntry(share.LogAddReader)

	committed, err := NewShares(client, &stubShareBlobReader{}).AppendLogEntry(t.Context(), entry, seals, 0)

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
		entry, seals := newWellFormedEntry(share.LogRotate)

		committed, err := NewShares(client, &stubShareBlobReader{}).AppendLogEntry(t.Context(), entry, seals, 0)

		if committed || !errors.Is(err, share.ErrShareLogFull) || !errors.Is(err, refusal) {
			t.Errorf("%s: AppendLogEntry() = %v, %v, want ErrShareLogFull over the refusal", bound, committed, err)
		}
	}
	want := "this folder has had too many sharing changes; stop sharing it and share it again"
	if got := share.ErrShareLogFull.Error(); got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}
