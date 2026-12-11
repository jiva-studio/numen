package localchanges_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/localchanges"
)

func newDiskComputer(t *testing.T, files map[string]string) *synctest.Computer {
	t.Helper()
	clock := synctest.NewClock(synctest.GetStart())
	server := synctest.NewServer(t, clock)
	return synctest.NewComputer(t, server, clock, hosttest.CreateOnDisk(t, string(vault), files))
}

func detectWithError(t *testing.T, c *synctest.Computer, records []transfer.FileRecord) (transfer.Scan, error) {
	t.Helper()
	in := transfer.ScanInput{VaultID: vault, Bases: getBases(records), Records: records}
	_, seen, err := localchanges.NewScanLocalChanges(c.LocalChangesDeps()).Execute(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	return localchanges.NewDetectMoves(c.DetectDeps()).Execute(t.Context(), in, seen)
}

func TestDetectMoves_ListsAFileReplacedByAFolderOfItsNameAsRemovedOnceTheDelayPassed(t *testing.T) {
	c := newDiskComputer(t, map[string]string{"Projects/Plan.md": "tea"})
	records := []transfer.FileRecord{newRecord(1, "Projects", "project list")}

	first, firstErr := detectWithError(t, c, records)
	c.Clock.Advance(synctest.RemovalDelay)
	waited, waitedErr := detectWithError(t, c, records)

	if firstErr != nil || waitedErr != nil {
		t.Fatalf("errors = %v and %v, want none for a folder where the file was", firstErr, waitedErr)
	}
	if len(first.Removals) != 0 {
		t.Errorf("removals at the first look = %v, want none before the delay", getRemovedPaths(first))
	}
	if paths := getRemovedPaths(waited); len(paths) != 1 || paths[0] != "Projects" {
		t.Errorf("removals after the delay = %v, want [Projects]", paths)
	}
}

func TestDetectMoves_ListsNoRemovalForAFileTheVaultNowIgnores(t *testing.T) {
	c := newComputer(t)
	c.WriteNote(vault, ".Projects/Plan.md", "tea")
	records := []transfer.FileRecord{newRecord(1, ".Projects/Plan.md", "tea")}

	first, firstErr := detectWithError(t, c, records)
	c.Clock.Advance(synctest.RemovalDelay)
	waited, waitedErr := detectWithError(t, c, records)

	if firstErr != nil || waitedErr != nil {
		t.Fatalf("errors = %v and %v, want none for a file the vault ignores", firstErr, waitedErr)
	}
	if len(first.Removals) != 0 || len(waited.Removals) != 0 || len(waited.Moves) != 0 {
		t.Errorf("removals = %v and %v, moves = %+v, want none: the file is still on disk", getRemovedPaths(first), getRemovedPaths(waited), waited.Moves)
	}
	if text, isThere := c.ReadNote(vault, ".Projects/Plan.md"); !isThere || text != "tea" {
		t.Errorf("the ignored file = %q (there: %v), want it left as it was", text, isThere)
	}
}
