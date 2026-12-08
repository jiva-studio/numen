package commit

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

func TestCommitRemovals_WritesTheTombstoneAtTheNewestEpochOfTheVault(t *testing.T) {
	t.Parallel()
	h := newMoveHarness()
	h.vault.Later = []transfer.EpochKey{{Epoch: 1, Key: [32]byte{9}}, {Epoch: 2, Key: [32]byte{8}}}

	if _, err := h.removals.Execute(t.Context(), transfer.RemoveInput{Vault: h.vault, Records: []transfer.FileRecord{sampleRecord(7, "gone/note.md")}}); err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}

	if epoch := h.revisions.calls[0].revisions[0].Epoch; epoch != 2 {
		t.Errorf("tombstone epoch = %d, want 2: the server refuses a revision below the highest epoch of the vault", epoch)
	}
}
