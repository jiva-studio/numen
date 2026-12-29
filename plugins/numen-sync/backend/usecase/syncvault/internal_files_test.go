package syncvault

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

func TestRun_ReturnsTheFailureOfTheDeclaredFilesAfterThePassOfTheNotes(t *testing.T) {
	f := newPassFixture(t)
	const internal = ".numen/demo/atlas.db"
	refused := errors.New("the storage is full")
	f.addSmallFile(internal, []byte("atlas"))
	f.files.Stats[internal] = f.transfers.Ranges[internal].Stat
	f.internal.Changes.Changes = []transfer.Change{{Path: internal, Hash: "h", Size: 5}}
	f.commit.Err = refused

	err := f.use.run(t.Context(), f.p)

	if !errors.Is(err, refused) {
		t.Fatalf("run() err = %v, want %v", err, refused)
	}
	status, err := f.progress.ReadStatus(t.Context(), f.p.id)
	if err != nil || !status.LastSyncedAt.Equal(f.clock.Time) {
		t.Errorf("status = %+v, %v, want the pass of the notes kept", status, err)
	}
}
