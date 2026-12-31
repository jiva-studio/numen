package index

import (
	"bytes"
	"path/filepath"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/historylog"
	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/historyobjects"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/shared/note/ulid"
)

func getTimePrefix(t *testing.T, at time.Time) string {
	t.Helper()
	id, err := ulid.NewGenerator(bytes.NewReader(make([]byte, 16))).NewID(at)
	if err != nil {
		t.Fatal(err)
	}
	return id[:10]
}

func TestEveryEntryOfTheHistoryHasAULIDOfItsTime(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "index.db")
	raw := openRawDB(t, path)
	available, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range available {
		if step.version > 11 {
			break
		}
		if err := apply(ctx, raw, step); err != nil {
			t.Fatal(err)
		}
	}
	clock := testsupport.NewClock()
	kept := clock.Now().Add(-24 * time.Hour)
	for _, note := range []string{"Heat.md", "Steam.md"} {
		if _, err := raw.ExecContext(ctx, `INSERT INTO history
			(vault_id, kind, path, path_before, hash_before, hash_after, caller, change_set, time)
			VALUES ('01KEPT', 'write', ?, '', 'a', 'b', '', '', ?)`, note, kept.UnixNano()); err != nil {
			t.Fatal(err)
		}
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer testsupport.Close(t, db)
	objects := historyobjects.New(filepath.Join(filepath.Dir(path), "history"), clock)
	recorder := historylog.NewRecorder(db.Vaults().History(), objects, clock, testsupport.NewEntropy(), testsupport.NewHistoryLimits())
	if err := recorder.Record(ctx, historydomain.Change{Vault: "01KEPT", Kind: historydomain.KindMove, Path: "Ice.md", PathBefore: "Cold.md"}); err != nil {
		t.Fatal(err)
	}

	seen := map[string]bool{}
	for _, c := range []struct {
		note string
		at   time.Time
	}{{"Heat.md", kept}, {"Steam.md", kept}, {"Ice.md", clock.Now()}} {
		var id string
		if err := db.write.QueryRowContext(ctx, `SELECT ulid FROM history WHERE path = ?`, c.note).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if !ulid.IsValid(id) || id[:10] != getTimePrefix(t, c.at) || seen[id] {
			t.Errorf("the entry of %s has the ULID %q", c.note, id)
		}
		seen[id] = true
	}
}
