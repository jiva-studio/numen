package localchanges

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

func TestDetectMovesFindsACaseOnlyRename(t *testing.T) {
	df := newDetectFixture()
	record := makeDetectRecord(1, "Notes/Plan.md", "buy milk")
	df.state.sightings["Notes/plan.md"] = makeSettledSnapshot(df.clock.now, "buy milk")
	// On APFS and NTFS a stat of the old name finds the renamed file and answers with the asked name.
	df.files.stats["Notes/Plan.md"] = domain.FileStat{Path: "Notes/Plan.md", Size: record.Size}
	df.files.stats["Notes/plan.md"] = domain.FileStat{Path: "Notes/plan.md", Size: record.Size}
	in := transfer.ScanInput{VaultID: "v1", Records: []transfer.FileRecord{record}}

	found, err := df.uc.Execute(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	df.clock.now = df.clock.now.Add(df.delay)
	waited, err := df.uc.Execute(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}

	if len(found.Moves) != 1 || found.Moves[0].Record.Path != "Notes/Plan.md" || found.Moves[0].To != "Notes/plan.md" {
		t.Errorf("moves = %+v, want Notes/Plan.md moved to Notes/plan.md", found.Moves)
	}
	if len(waited.Moves) != 1 || len(waited.Removals) != 0 {
		t.Errorf("after the delay moves = %+v, removals = %+v, want the move and no removal", waited.Moves, waited.Removals)
	}
}

func TestDetectMovesFindsNoMoveBetweenTwoFilesWhoseNamesDifferOnlyInCase(t *testing.T) {
	df := newDetectFixture()
	record := makeDetectRecord(1, "Notes/Plan.md", "buy milk")
	df.state.sightings["Notes/Plan.md"] = makeSettledSnapshot(df.clock.now, "buy milk")
	df.state.sightings["Notes/plan.md"] = makeSettledSnapshot(df.clock.now, "buy milk")
	df.files.stats["Notes/Plan.md"] = domain.FileStat{Path: "Notes/Plan.md", Size: record.Size}
	df.files.stats["Notes/plan.md"] = domain.FileStat{Path: "Notes/plan.md", Size: record.Size}

	found, err := df.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Records: []transfer.FileRecord{record}})
	if err != nil {
		t.Fatal(err)
	}

	if len(found.Moves) != 0 || len(found.Removals) != 0 {
		t.Errorf("moves = %+v, removals = %+v, want neither while both files are on disk", found.Moves, found.Removals)
	}
}
