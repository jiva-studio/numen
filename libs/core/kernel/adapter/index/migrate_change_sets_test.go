package index

import (
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

func TestTheHistoryOfAnIndexAtVersionNineIsListedByChangeSet(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "index.db")
	raw := openRawDB(t, path)
	available, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range available {
		if step.version > 9 {
			break
		}
		if err := apply(ctx, raw, step); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := raw.ExecContext(ctx, `INSERT INTO history
		(vault_id, kind, path, path_before, hash_before, hash_after, caller, run, time)
		VALUES ('01KEPT', 'write', 'Heat.md', '', 'a', 'b', '', '01RUN', 1)`); err != nil {
		t.Fatal(err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer testsupport.Close(t, db)

	entries, err := db.Vaults().History().ListChangeSetEntries(ctx, "01KEPT", "01RUN")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Path != "Heat.md" || entries[0].RevertsChangeSet != "" || entries[0].IsReverted {
		t.Errorf("the history of the index of version 9 reads %+v", entries)
	}
}
