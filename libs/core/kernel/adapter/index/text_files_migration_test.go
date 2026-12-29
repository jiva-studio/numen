package index

import (
	"fmt"
	"maps"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/changefeed"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/filechange"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

func TestTextFilesMigrationReportsEachTextToMakeAgainAndNoRecording(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := openRawDB(t, filepath.Join(t.TempDir(), "index.db"))
	defer testsupport.Close(t, db)
	steps, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range steps {
		if step.version >= 15 {
			break
		}
		if err := apply(ctx, db, step); err != nil {
			t.Fatal(err)
		}
	}
	const fixture = `
	INSERT INTO vaults (id, identifier) VALUES (1, 'garden');
	INSERT INTO change_feeds (vault_id, feed_id, last_seq) VALUES (1, 'feed', 3);
	INSERT INTO sources (id, vault_id, path, kind, size, modified_at) VALUES
	    (1, 1, 'Beds.epub', 'file', 10, 0), (2, 1, 'Pond.png', 'file', 10, 0), (3, 1, 'Talk.md', 'note', 10, 0),
	    (4, 1, 'Birds.mp3', 'file', 10, 0), (5, 1, 'Scan.pdf', 'file', 10, 0);
	INSERT INTO notes (source_id, vault_id, folded_name, title, type) VALUES (3, 1, 'talk', 'Talk', 'link');
	INSERT INTO file_changes (vault_id, source_id, event, seq, change_time, path) VALUES (1, 1, 'file.changed', 3, 1, 'Beds.epub');
	INSERT INTO text_versions (vault, path, plugin_id, key, source_version_id, source_property_key, kind, file, input_hash, text_hash, create_time) VALUES
	    ('garden', 'Beds.epub', 'org.example.reader', 'book', '', '', 'book-text', 'book.jsonl', 'aa', 'bb', 1),
	    ('garden', 'Birds.mp3', 'org.example.speech', 'speech', '', '', 'transcript', 'speech.jsonl', 'ab', 'bc', 1),
	    ('garden', 'Scan.pdf', 'org.example.ocr', 'pages', '', '', 'recognition', 'pages.jsonl', 'ac', 'bd', 1),
	    ('garden', 'Talk.md', 'org.example.importer', 'talk', '', 'url', 'transcript', 'talk.jsonl', '', 'cc', 1);`
	if _, err := db.ExecContext(ctx, fixture); err != nil {
		t.Fatal(err)
	}

	if err := migrate(ctx, db, "index.db"); err != nil {
		t.Fatal(err)
	}

	changes, err := changefeed.NewFeed(db).ListFileChanges(ctx, "garden", filechange.GetEvents(), 3, 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	events := map[string]string{}
	for _, one := range changes {
		events[one.Path] = one.Event + " " + fmt.Sprint(one.NoteTypes)
	}
	want := map[string]string{"Beds.epub": "file.changed []", "Scan.pdf": "file.changed []", "Talk.md": "note.frontmatterChanged [link]"}
	if !maps.Equal(events, want) {
		t.Errorf("after the migration the feed has %v, want %v", events, want)
	}
}
