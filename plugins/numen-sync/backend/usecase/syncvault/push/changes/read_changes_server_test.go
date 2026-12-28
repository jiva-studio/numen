package changes_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/localchanges"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/push/changes"
)

type countingSightings struct {
	ports.Sightings
	reads int
}

func (c *countingSightings) ReadSightings(ctx context.Context, id domain.VaultID) (map[string]note.FileSnapshot, error) {
	c.reads++
	return c.Sightings.ReadSightings(ctx, id)
}

func TestReadChanges_ReadsSightingsOncePerExecution(t *testing.T) {
	const vaultID = domain.VaultID("Test")
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	c := synctest.NewFirstComputer(t, server, clock, string(vaultID), stacktest.NewWords(t))
	c.Connect(t, vaultID)

	movedContent := "pdf bytes"
	editedContent := "updated note"
	records := []transfer.FileRecord{
		{
			FileID:   bytes.Repeat([]byte{1}, 16),
			Path:     "Papers/Report.pdf",
			BaseHash: note.Hash([]byte(movedContent)),
			HeadRev:  []byte{1},
			Size:     int64(len(movedContent)),
			Kind:     note.GetKind("Papers/Report.pdf"),
		},
		{
			FileID:   bytes.Repeat([]byte{2}, 16),
			Path:     "Notes/Diary.md",
			BaseHash: note.Hash([]byte("original note")),
			HeadRev:  []byte{2},
			Size:     int64(len("original note")),
			Kind:     note.GetKind("Notes/Diary.md"),
		},
	}
	if err := c.State.WriteRecords(t.Context(), vaultID, records); err != nil {
		t.Fatal(err)
	}
	c.WriteNote(vaultID, "Papers/Archived report.pdf", movedContent)
	c.WriteNote(vaultID, "Notes/Diary.md", editedContent)
	clock.Advance(time.Minute)

	counter := &countingSightings{Sightings: c.State}
	scanDeps := c.LocalChangesDeps()
	scanDeps.State = counter
	uc := changes.NewReadChanges(changes.Deps{
		State:  c.State,
		Scan:   localchanges.NewScanLocalChanges(scanDeps),
		Detect: localchanges.NewDetectMoves(c.DetectDeps()),
	})

	found, err := uc.Execute(t.Context(), vaultID, transfer.ScanMode{IsSettlingListed: false, IsUnreadableRefused: false})
	if err != nil {
		t.Fatalf("Execute() err = %v", err)
	}
	if counter.reads != 1 {
		t.Errorf("ReadSightings calls = %d, want 1", counter.reads)
	}
	if len(found.Changes) != 2 {
		t.Errorf("changes = %+v, want 2 changed files", found.Changes)
	}
	if len(found.Scan.Moves) != 1 || found.Scan.Moves[0].Record.Path != "Papers/Report.pdf" || found.Scan.Moves[0].To != "Papers/Archived report.pdf" {
		t.Errorf("moves = %+v, want Papers/Report.pdf -> Papers/Archived report.pdf", found.Scan.Moves)
	}
}
