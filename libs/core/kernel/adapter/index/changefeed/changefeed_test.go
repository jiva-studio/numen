package changefeed_test

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/changefeed"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/sqlwrite"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const testVaultID domain.VaultID = "01VAULTCHANGEFEED000000000"

func openTestDB(t *testing.T) (*sql.DB, int64) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "index.db")
	idx, err := index.Open(t.Context(), path, index.DisableSync())
	if err != nil {
		t.Fatal(err)
	}
	if err := idx.Vaults().Repository().Register(t.Context(), testVaultID); err != nil {
		t.Fatal(err)
	}
	if err := idx.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	var vaultRowID int64
	if err := db.QueryRowContext(t.Context(), `SELECT id FROM vaults WHERE identifier = ?`, string(testVaultID)).Scan(&vaultRowID); err != nil {
		t.Fatal(err)
	}
	return db, vaultRowID
}

func insertSource(t *testing.T, db *sql.DB, vaultRowID int64, path, hash string, size, modifiedAt int64) int64 {
	t.Helper()
	var id int64
	err := db.QueryRowContext(
		t.Context(),
		`INSERT INTO sources (vault_id, path, kind, content_hash, size, modified_at) VALUES (?, ?, 'note', ?, ?, ?) RETURNING id`,
		vaultRowID, path, hash, size, modifiedAt,
	).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func insertNote(t *testing.T, db *sql.DB, vaultRowID, sourceID int64, noteType string) {
	t.Helper()
	if _, err := db.ExecContext(
		t.Context(),
		`INSERT INTO notes (source_id, vault_id, folded_name, title, type) VALUES (?, ?, 'a', 'Title', ?)`,
		sourceID, vaultRowID, noteType,
	); err != nil {
		t.Fatal(err)
	}
}

func TestChangesPublishesToMatchingWatchersAndHandlers(t *testing.T) {
	var nilChanges *changefeed.Changes
	nilChanges.SetPublishHandler(func() {})
	nilChanges.Publish(testVaultID)

	var c changefeed.Changes
	c.SetPublishHandler(nil)

	var globalCount, aCount, bCount int
	c.SetPublishHandler(func() { globalCount++ })
	stopA := c.Watch("vault-a", func() { aCount++ })
	stopB := c.Watch("vault-b", func() { bCount++ })
	defer stopB()

	c.Publish("vault-a")
	if globalCount != 1 || aCount != 1 || bCount != 0 {
		t.Fatalf("after first publish: global=%d a=%d b=%d", globalCount, aCount, bCount)
	}

	stopA()
	c.Publish("vault-a")
	if globalCount != 2 || aCount != 1 || bCount != 0 {
		t.Fatalf("after unsubscribe: global=%d a=%d b=%d", globalCount, aCount, bCount)
	}
}

func TestFeedLifecycleAndTrim(t *testing.T) {
	db, vaultRowID := openTestDB(t)
	feed := changefeed.NewFeed(db)

	// Unknown vault returns zero head.
	head, err := feed.GetHead(t.Context(), "unknown-vault")
	if err != nil {
		t.Fatal(err)
	}
	if head.Cursor.FeedID != "" || head.Cursor.Seq != 0 || head.TrimmedSeq != 0 {
		t.Fatalf("unexpected head for unknown vault: %+v", head)
	}

	// ReadState when path absent.
	var missingState changefeed.State
	if err := sqlwrite.RunInTransaction(t.Context(), db, func(tx *sqlwrite.Transaction) error {
		var err error
		missingState, err = changefeed.ReadState(t.Context(), tx, vaultRowID, "notes/a.md")
		if err != nil {
			return err
		}
		// RecordSaved on absent path is a no-op.
		return changefeed.RecordSaved(t.Context(), tx, vaultRowID, "notes/a.md", missingState)
	}); err != nil {
		t.Fatal(err)
	}
	if missingState.IsFound {
		t.Fatalf("expected missing state, got %+v", missingState)
	}

	// Insert source + note and record addition via RecordSaved.
	srcID := insertSource(t, db, vaultRowID, "notes/a.md", "hash1", 100, 1000)
	insertNote(t, db, vaultRowID, srcID, "article")

	var afterAdd changefeed.State
	if err := sqlwrite.RunInTransaction(t.Context(), db, func(tx *sqlwrite.Transaction) error {
		if err := changefeed.RecordSaved(t.Context(), tx, vaultRowID, "notes/a.md", missingState); err != nil {
			return err
		}
		var err error
		afterAdd, err = changefeed.ReadState(t.Context(), tx, vaultRowID, "notes/a.md")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !afterAdd.IsFound || afterAdd.ID != srcID || afterAdd.NoteType != "article" {
		t.Fatalf("unexpected state after add: %+v", afterAdd)
	}

	head, err = feed.GetHead(t.Context(), testVaultID)
	if err != nil {
		t.Fatal(err)
	}
	if head.Cursor.FeedID == "" || head.Cursor.Seq != 1 {
		t.Fatalf("unexpected head after add: %+v", head)
	}

	// Unchanged save (including empty-hash transition) does not advance seq.
	if err := sqlwrite.RunInTransaction(t.Context(), db, func(tx *sqlwrite.Transaction) error {
		return changefeed.RecordSaved(t.Context(), tx, vaultRowID, "notes/a.md", afterAdd)
	}); err != nil {
		t.Fatal(err)
	}
	head, err = feed.GetHead(t.Context(), testVaultID)
	if err != nil || head.Cursor.Seq != 1 {
		t.Fatalf("unchanged save moved seq: %+v, %v", head, err)
	}

	// Update hash and note type, then RecordSaved -> EventFileChanged with previous NoteType.
	if _, err := db.ExecContext(t.Context(), `UPDATE sources SET content_hash = 'hash2', size = 200 WHERE id = ?`, srcID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), `UPDATE notes SET type = 'book' WHERE source_id = ?`, srcID); err != nil {
		t.Fatal(err)
	}
	if err := sqlwrite.RunInTransaction(t.Context(), db, func(tx *sqlwrite.Transaction) error {
		return changefeed.RecordSaved(t.Context(), tx, vaultRowID, "notes/a.md", afterAdd)
	}); err != nil {
		t.Fatal(err)
	}

	changes, err := feed.ListFileChanges(t.Context(), testVaultID, []string{manifest.EventFileAdded, manifest.EventFileChanged}, 0, 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 2 {
		t.Fatalf("expected 2 changes, got %d: %+v", len(changes), changes)
	}
	if changes[0].Event != manifest.EventFileAdded || changes[0].Hash != "hash2" || changes[0].Size != 200 {
		t.Fatalf("change[0] = %+v, want the added file with its latest hash and size", changes[0])
	}
	if changes[1].Event != manifest.EventFileChanged || changes[1].Hash != "hash2" || changes[1].Size != 200 {
		t.Fatalf("unexpected change[1]: %+v", changes[1])
	}

	files, err := feed.ListChangedFiles(t.Context(), testVaultID, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatalf("expected changed files, got none")
	}

	// RecordRemoved replaces prior events of the source with EventFileRemoved.
	if err := sqlwrite.RunInTransaction(t.Context(), db, func(tx *sqlwrite.Transaction) error {
		return changefeed.RecordRemoved(t.Context(), tx, vaultRowID, srcID)
	}); err != nil {
		t.Fatal(err)
	}

	removed, err := feed.ListFileChanges(t.Context(), testVaultID, []string{manifest.EventFileRemoved}, 0, 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 1 || removed[0].Event != manifest.EventFileRemoved || removed[0].Path != "notes/a.md" {
		t.Fatalf("unexpected removed changes: %+v", removed)
	}

	// Backdate removal change_time so Trim removes it deterministically.
	if _, err := db.ExecContext(t.Context(), `UPDATE file_changes SET change_time = 0 WHERE event = ?`, manifest.EventFileRemoved); err != nil {
		t.Fatal(err)
	}
	if err := changefeed.Trim(t.Context(), db, time.Hour); err != nil {
		t.Fatal(err)
	}

	headAfterTrim, err := feed.GetHead(t.Context(), testVaultID)
	if err != nil {
		t.Fatal(err)
	}
	if headAfterTrim.TrimmedSeq < removed[0].Seq {
		t.Fatalf("expected TrimmedSeq >= %d, got %+v", removed[0].Seq, headAfterTrim)
	}
	remaining, err := feed.ListFileChanges(t.Context(), testVaultID, []string{manifest.EventFileRemoved}, 0, 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 0 {
		t.Fatalf("expected 0 removals after trim, got %+v", remaining)
	}
}

func TestFeedErrorsOnClosedDB(t *testing.T) {
	db, _ := openTestDB(t)
	feed := changefeed.NewFeed(db)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := feed.GetHead(t.Context(), testVaultID); err == nil {
		t.Error("GetHead on closed db returned nil")
	}
	if _, err := feed.ListFileChanges(t.Context(), testVaultID, []string{manifest.EventFileAdded}, 0, 10, 10); err == nil {
		t.Error("ListFileChanges on closed db returned nil")
	}
	if _, err := feed.ListChangedFiles(t.Context(), testVaultID, 0, 10); err == nil {
		t.Error("ListChangedFiles on closed db returned nil")
	}
	if err := changefeed.Trim(t.Context(), db, time.Hour); err == nil {
		t.Error("Trim on closed db returned nil")
	}
}
