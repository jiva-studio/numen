package localchanges

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

func TestDetectMovesFindsACaseOnlyRename(t *testing.T) {
	df := newDetectFixture()
	record := makeDetectRecord(1, "Notes/Plan.md", "buy milk")
	df.state.sightings["Notes/plan.md"] = makeSettledSnapshot(df.clock.now, "buy milk")
	// On APFS and NTFS a stat of the old name finds the renamed file and answers with the asked name.
	df.files.stats["Notes/Plan.md"] = domain.FileStat{Path: "Notes/Plan.md", Size: record.Size}
	df.files.stats["Notes/plan.md"] = domain.FileStat{Path: "Notes/plan.md", Size: record.Size}
	in := transfer.ScanInput{VaultID: "v1", Records: []transfer.FileRecord{record}}

	found, err := df.uc.Execute(t.Context(), in, df.state.sightings)
	if err != nil {
		t.Fatal(err)
	}
	df.clock.now = df.clock.now.Add(df.delay)
	waited, err := df.uc.Execute(t.Context(), in, df.state.sightings)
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

	found, err := df.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Records: []transfer.FileRecord{record}}, df.state.sightings)
	if err != nil {
		t.Fatal(err)
	}

	if len(found.Moves) != 0 || len(found.Removals) != 0 {
		t.Errorf("moves = %+v, removals = %+v, want neither while both files are on disk", found.Moves, found.Removals)
	}
}

func TestDetectMovesFindsNoRemovalForAnAbsentFileWhenAFileWithItsNameInAnotherCaseAppears(t *testing.T) {
	df := newDetectFixture()
	record := makeDetectRecord(1, "Notes/Plan.md", "buy milk")
	df.absent.files = []host.AbsentFile{{Path: "Notes/Plan.md", Hash: record.BaseHash, Size: record.Size}}
	df.files.statErr["Notes/Plan.md"] = host.ErrFileAbsent
	df.state.sightings["Notes/plan.md"] = makeSettledSnapshot(df.clock.now, "call the bank")
	df.files.stats["Notes/plan.md"] = domain.FileStat{Path: "Notes/plan.md", Size: int64(len("call the bank"))}
	in := transfer.ScanInput{VaultID: "v1", Records: []transfer.FileRecord{record}}

	if _, err := df.uc.Execute(t.Context(), in, df.state.sightings); err != nil {
		t.Fatal(err)
	}
	df.clock.now = df.clock.now.Add(df.delay)
	waited, err := df.uc.Execute(t.Context(), in, df.state.sightings)
	if err != nil {
		t.Fatal(err)
	}

	if len(waited.Moves) != 0 || len(waited.Removals) != 0 {
		t.Errorf("after the delay moves = %+v, removals = %+v, want neither for a file the vault lists as absent", waited.Moves, waited.Removals)
	}
}

func TestDetectMovesFindsNoRemovalForAnIgnoredFileWhenAFileWithItsNameInAnotherCaseAppears(t *testing.T) {
	df := newDetectFixture()
	record := makeDetectRecord(1, "Notes/Plan.md", "buy milk")
	df.files.statErr["Notes/Plan.md"] = host.ErrNotANote
	df.state.sightings["Notes/plan.md"] = makeSettledSnapshot(df.clock.now, "call the bank")
	df.files.stats["Notes/plan.md"] = domain.FileStat{Path: "Notes/plan.md", Size: int64(len("call the bank"))}
	in := transfer.ScanInput{VaultID: "v1", Records: []transfer.FileRecord{record}}

	if _, err := df.uc.Execute(t.Context(), in, df.state.sightings); err != nil {
		t.Fatal(err)
	}
	df.clock.now = df.clock.now.Add(df.delay)
	waited, err := df.uc.Execute(t.Context(), in, df.state.sightings)
	if err != nil {
		t.Fatal(err)
	}

	if len(waited.Moves) != 0 || len(waited.Removals) != 0 {
		t.Errorf("after the delay moves = %+v, removals = %+v, want neither for a file the vault ignores", waited.Moves, waited.Removals)
	}
}

func TestDetectMovesFindsTheCaseOnlyRenamesOfFilesWithOneContent(t *testing.T) {
	df := newDetectFixture()
	records := []transfer.FileRecord{makeDetectRecord(1, "Notes/Plan.md", "buy milk"), makeDetectRecord(2, "Notes/Copy.md", "buy milk")}
	for _, path := range []string{"notes/Plan.md", "notes/Copy.md"} {
		df.state.sightings[path] = makeSettledSnapshot(df.clock.now, "buy milk")
	}

	found, err := df.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Records: records}, df.state.sightings)
	if err != nil {
		t.Fatal(err)
	}

	if len(found.Moves) != 2 || len(found.Removals) != 0 {
		t.Fatalf("moves = %+v, removals = %+v, want two moves", found.Moves, found.Removals)
	}
	for i, want := range []string{"Notes/Copy.md", "Notes/Plan.md"} {
		if move := found.Moves[i]; move.Record.Path != want || move.To != "n"+want[1:] {
			t.Errorf("move = %s to %s, want %s to n%s", move.Record.Path, move.To, want, want[1:])
		}
	}
}
