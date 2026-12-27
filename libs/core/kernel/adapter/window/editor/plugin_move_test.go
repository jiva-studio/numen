package editor_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
)

// Numen Sync files a note another device renamed through the file calls of the plugin vault. The window
// receives both paths, so a view that shows the note stays on it.
func TestWatchVaultChanges_ReportsTheNoteAPluginMovesAsAFile(t *testing.T) {
	t.Parallel()
	f := openTwoVaultsWith(t, container.Config.OpenEditor)
	changes := openChanges(t, f.client)
	access := container.GetPluginEndpoint(f.cfg.Endpoints).GetPluginVault()

	if _, err := access.Ops.MoveFile(t.Context(), entropy, "Disorder.md", nil); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(f.installation.GetCurrentVault().Path, "Disorder.md")); err != nil {
		t.Fatalf("the moved note: %v", err)
	}
	select {
	case moves := <-receiveMoves(changes):
		if len(moves) != 1 || moves[0].GetFrom() != entropy || moves[0].GetTo() != "Disorder.md" {
			t.Errorf("the reported moves = %v, want %s to Disorder.md", moves, entropy)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("no change reports the move of %s to Disorder.md", entropy)
	}
}

func receiveMoves(changes *connect.ServerStreamForClient[v1.WatchVaultChangesResponse]) <-chan []*v1.MoveResult {
	reported := make(chan []*v1.MoveResult, 1)
	go func() {
		for changes.Receive() {
			if moves := changes.Msg().GetMoves(); len(moves) > 0 {
				reported <- moves
				return
			}
		}
	}()
	return reported
}
