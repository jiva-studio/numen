package index

import (
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
)

func chunksOf(t *testing.T, db *DB, vault domain.Vault, path string) []int64 {
	t.Helper()
	return rowsOf(t, db,
		`SELECT c.id FROM chunks c JOIN sources s ON s.id = c.source_id
		 WHERE s.vault_id = (SELECT id FROM vaults WHERE identifier = ?) AND s.path = ?
		 ORDER BY c.id`, vault.ID, path)
}

func getPathsUnder(t *testing.T, db *DB, vault domain.Vault, path string) []string {
	t.Helper()

	found, err := db.Chunks().Sources().GetSourcesUnder(t.Context(), vault.ID, path)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(found))
	for _, ref := range found {
		out = append(out, ref.Path)
	}
	return out
}

// A failure in moving text versions rolls back the source move and does not
// publish the change feed.
func TestMoveSourcesRollsBackWhenVersionMoveFails(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	v := getFirstVault()
	saveNamedNote(t, db, v, "physics/Entropy.md", "Entropy")
	err := db.Vaults().TextVersions().SaveVersion(t.Context(), v.ID, text.Record{
		Version: domain.TextVersion{
			Path: "physics/Entropy.md", PluginID: "p.one", Key: "k", Kind: "transcript", File: "k.text.gz", InputHash: "s", TextHash: "h",
			CreateTime: time.Date(2026, 4, 2, 10, 0, 0, 0, time.UTC),
		},
		Root: text.Root{Size: 3, Hash: "s"},
	})
	if err != nil {
		t.Fatal(err)
	}

	notifications := 0
	t.Cleanup(db.Feed().Changes().Watch(v.ID, func() { notifications++ }))

	_, err = db.write.ExecContext(
		t.Context(),
		`CREATE TRIGGER fail_version_move BEFORE UPDATE ON text_versions
		 BEGIN SELECT RAISE(ABORT, 'version move failed'); END`,
	)
	if err != nil {
		t.Fatal(err)
	}

	err = db.Chunks().Sources().MoveSources(t.Context(), v.ID, "physics", "science/physics")
	if err == nil {
		t.Fatal("MoveSources succeeded despite failing text_versions trigger")
	}

	if got := getPathsUnder(t, db, v, "physics"); !slices.Equal(got, []string{"physics/Entropy.md"}) {
		t.Errorf("old path holds %v, want [physics/Entropy.md]", got)
	}
	if got := getPathsUnder(t, db, v, "science/physics"); len(got) != 0 {
		t.Errorf("new path holds %v, want empty", got)
	}
	oldVersions, err := db.Vaults().TextVersions().ListVersionsUnder(t.Context(), v.ID, "physics/Entropy.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(oldVersions) != 1 {
		t.Errorf("old path has %d versions, want 1", len(oldVersions))
	}
	newVersions, err := db.Vaults().TextVersions().ListVersionsUnder(t.Context(), v.ID, "science/physics/Entropy.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(newVersions) != 0 {
		t.Errorf("new path has %d versions, want 0", len(newVersions))
	}
	if notifications != 0 {
		t.Errorf("feed published %d times on rolled-back move, want 0", notifications)
	}

	if _, err := db.write.ExecContext(t.Context(), `DROP TRIGGER fail_version_move`); err != nil {
		t.Fatal(err)
	}
	if err := db.Chunks().Sources().MoveSources(t.Context(), v.ID, "physics", "science/physics"); err != nil {
		t.Fatalf("MoveSources after dropping trigger: %v", err)
	}
	if got := getPathsUnder(t, db, v, "science/physics"); !slices.Equal(got, []string{"science/physics/Entropy.md"}) {
		t.Errorf("new path holds %v, want [science/physics/Entropy.md]", got)
	}
	movedVersions, err := db.Vaults().TextVersions().ListVersionsUnder(t.Context(), v.ID, "science/physics/Entropy.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(movedVersions) != 1 {
		t.Errorf("new path has %d versions after move, want 1", len(movedVersions))
	}
	if notifications != 1 {
		t.Errorf("feed published %d times after committed move, want 1", notifications)
	}
}
