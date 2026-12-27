package renames_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/pulltest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/renames"
)

func makeRecord(id byte, filePath string) transfer.FileRecord {
	return transfer.FileRecord{FileID: pulltest.MakeFileID(id), Path: filePath}
}

func TestFind_LooksForTheMovedFilesOnce(t *testing.T) {
	list, plan := makeRecord(1, "Shopping list.md"), makeRecord(2, "Plan.md")
	finder := &pulltest.Moves{Paths: map[string]string{"Shopping list.md": "Groceries.md"}}
	moved := renames.New(finder, pulltest.Vault, transfer.NewTable([]transfer.FileRecord{list, plan}))

	if to, isMoved, err := moved.Find(t.Context(), list); to != "Groceries.md" || !isMoved || err != nil {
		t.Errorf("Find(list) = (%q, %v, %v), want Groceries.md", to, isMoved, err)
	}
	if to, isMoved, err := moved.Find(t.Context(), plan); to != "" || isMoved || err != nil {
		t.Errorf("Find(plan) = (%q, %v, %v), want no move", to, isMoved, err)
	}
	if finder.Calls != 1 {
		t.Errorf("searches = %d, want 1", finder.Calls)
	}
}

func TestFind_ForgetsAMoveOnceTheRecordHasAnotherPath(t *testing.T) {
	list := makeRecord(1, "Shopping list.md")
	finder := &pulltest.Moves{Paths: map[string]string{"Shopping list.md": "Groceries.md"}}
	moved := renames.New(finder, pulltest.Vault, transfer.NewTable([]transfer.FileRecord{list}))
	if _, isMoved, err := moved.Find(t.Context(), list); !isMoved || err != nil {
		t.Fatalf("Find() = (%v, %v), want a move", isMoved, err)
	}

	if to, isMoved, err := moved.Find(t.Context(), makeRecord(1, "Food.md")); isMoved || err != nil {
		t.Errorf("Find() = (%q, %v, %v), want no move for a record at another path", to, isMoved, err)
	}
}

func TestFind_IgnoresAMoveToThePathOfAnotherRecord(t *testing.T) {
	list := makeRecord(1, "Shopping list.md")
	table := transfer.NewTable([]transfer.FileRecord{list})
	moved := renames.New(&pulltest.Moves{Paths: map[string]string{"Shopping list.md": "Groceries.md"}}, pulltest.Vault, table)
	table.Set(makeRecord(2, "groceries.md"))

	if to, isMoved, err := moved.Find(t.Context(), list); isMoved || err != nil {
		t.Errorf("Find() = (%q, %v, %v), want no move onto the file of another record", to, isMoved, err)
	}
}

func TestFind_ReturnsTheErrorOfTheSearch(t *testing.T) {
	wantErr := errors.New("read the feed")
	list := makeRecord(1, "Shopping list.md")
	moved := renames.New(&pulltest.Moves{Err: wantErr}, pulltest.Vault, transfer.NewTable([]transfer.FileRecord{list}))

	if _, _, err := moved.Find(t.Context(), list); !errors.Is(err, wantErr) {
		t.Errorf("Find() = %v, want %v", err, wantErr)
	}
}
