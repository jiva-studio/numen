package index

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestHistoryEntryMigrationMakesTheFilesUnreadAndKeepsTheirStates(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "index.db")
	raw := openRawDB(t, path)
	steps, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range steps {
		if step.version >= 16 {
			break
		}
		if err := apply(ctx, raw, step); err != nil {
			t.Fatal(err)
		}
	}
	const uid = "01JHEAT0000000000000000000"
	const fixture = `
	INSERT INTO history (vault_id, kind, path, path_before, hash_before, hash_after, caller, change_set, time, ulid, file)
	VALUES ('01REMOVED', 'write', 'Heat.md', '', '', '', '', '', 5, '` + uid + `', 'history/a.db');
	INSERT INTO history_file (vault_id, name, size, modified, last_time, is_current) VALUES
	    ('01AGAIN', 'history/a.db', 10, 7, 5, 0),
	    ('01AGAIN', 'history/b.db', 20, 8, 6, 1),
	    ('01AGAIN', 'history/damaged.db', 30, 9, 0, 0);`
	if _, err := raw.ExecContext(ctx, fixture); err != nil {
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

	files := db.Vaults().HistoryFiles()
	states, err := files.ListFiles(ctx, "01AGAIN")
	if err != nil {
		t.Fatal(err)
	}
	at := func(nanos int64) time.Time { return time.Unix(0, nanos).UTC() }
	want := []historydomain.FileState{
		{Name: "history/a.db", Size: 10, ModTime: at(-1), LastTime: at(5)},
		{Name: "history/b.db", Size: 20, ModTime: at(-1), LastTime: at(6), IsCurrent: true},
		{Name: "history/damaged.db", Size: 30, ModTime: at(9)},
	}
	if !slices.Equal(states, want) {
		t.Errorf("the states are %+v, want %+v", states, want)
	}

	entry := historydomain.SharedEntry{UID: uid, Entry: historydomain.Entry{Kind: historydomain.KindWrite, Path: "Heat.md", Time: at(5)}}
	for range 2 {
		if err := files.AddShared(ctx, "01AGAIN", "history/a.db", []historydomain.SharedEntry{entry}); err != nil {
			t.Fatal(err)
		}
	}
	for _, vaultID := range []domain.VaultID{"01REMOVED", "01AGAIN"} {
		entries, err := db.Vaults().History().ListFileEntries(ctx, vaultID, "Heat.md")
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 {
			t.Errorf("the vault %s has %d entries of Heat.md, want one", vaultID, len(entries))
		}
	}
}
