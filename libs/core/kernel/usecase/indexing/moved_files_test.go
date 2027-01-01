package indexing_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/filechange"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/textstore"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion/textversiontest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const entropyNote = "---\nid: 01JF8ZQ3WG4E7NTRPY5B2KD6CA\n---\n\n# Entropy\n\nThe heat death of the universe.\n"

func getFeedSeq(t *testing.T, db *scanIndex, v domain.Vault) int64 {
	t.Helper()
	head, err := db.Feed().Files().GetHead(t.Context(), v.ID)
	if err != nil {
		t.Fatal(err)
	}
	return head.Cursor.Seq
}

func listChangesAfter(t *testing.T, db *scanIndex, v domain.Vault, after int64) []filechange.Change {
	t.Helper()
	changes, err := db.Feed().Files().ListFileChanges(t.Context(), v.ID, filechange.GetEvents(), after, getFeedSeq(t, db, v), 1000)
	if err != nil {
		t.Fatal(err)
	}
	return changes
}

func getChangeLines(changes []filechange.Change) []string {
	out := make([]string, 0, len(changes))
	for _, one := range changes {
		out = append(out, one.Path+" "+one.Event)
	}
	slices.Sort(out)
	return out
}

func getNoteSourceID(t *testing.T, db *scanIndex, v domain.Vault, path string) filechange.SourceID {
	t.Helper()
	for _, one := range listChangesAfter(t, db, v, 0) {
		if one.Path == path {
			return one.SourceID
		}
	}
	t.Fatalf("the feed holds no change of %s", path)
	return 0
}

func moveFile(t *testing.T, v domain.Vault, from, to string) {
	t.Helper()
	target := filepath.Join(v.Path, filepath.FromSlash(to))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(v.Path, filepath.FromSlash(from)), target); err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, v domain.Vault, path, content string) {
	t.Helper()
	target := filepath.Join(v.Path, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertOneMove(t *testing.T, db *scanIndex, v domain.Vault, after int64, to string, source filechange.SourceID) {
	t.Helper()
	changes := listChangesAfter(t, db, v, after)
	if got, want := getChangeLines(changes), []string{to + " file.moved"}; !slices.Equal(got, want) {
		t.Fatalf("the feed holds %v, want %v", got, want)
	}
	if changes[0].SourceID != source {
		t.Errorf("the moved note is source %d, want %d", changes[0].SourceID, source)
	}
}

func TestAScanFindsANoteMovedWhileTheAppWasOffByItsID(t *testing.T) {
	t.Parallel()
	v := vaulttest.NewVault(t, map[string]string{"physics/Entropy.md": entropyNote, "physics/Heat.md": "# Heat\n\nWarm air rises.\n"})
	db := openIndex(t)
	runScan(t, scanner(vaultreader.Readers{}, db), v)
	source, after := getNoteSourceID(t, db, v, "physics/Entropy.md"), getFeedSeq(t, db, v)

	moveFile(t, v, "physics/Entropy.md", "science/Entropy.md")
	res := runScan(t, scanner(vaultreader.Readers{}, db), v)

	assertOneMove(t, db, v, after, "science/Entropy.md", source)
	if res.Indexed != 0 || res.Removed != 0 || res.Unchanged != 2 {
		t.Errorf("the scan indexed %d, removed %d and skipped %d notes, want 0, 0 and 2", res.Indexed, res.Removed, res.Unchanged)
	}
}

func TestAScanFindsANoteWithoutIDMovedWhileTheAppWasOffByItsContent(t *testing.T) {
	t.Parallel()
	v := vaulttest.NewVault(t, map[string]string{"Inbox/Lecture.md": "# Lecture\n\nNotes on the second law.\n"})
	db := openIndex(t)
	runScan(t, scanner(vaultreader.Readers{}, db), v)
	source, after := getNoteSourceID(t, db, v, "Inbox/Lecture.md"), getFeedSeq(t, db, v)

	moveFile(t, v, "Inbox/Lecture.md", "Lectures/Lecture.md")
	runScan(t, scanner(vaultreader.Readers{}, db), v)

	assertOneMove(t, db, v, after, "Lectures/Lecture.md", source)
}

func TestAScanReportsANoteMovedAndEditedWhileTheAppWasOffAsMovedAndChanged(t *testing.T) {
	t.Parallel()
	v := vaulttest.NewVault(t, map[string]string{"physics/Entropy.md": entropyNote})
	db := openIndex(t)
	runScan(t, scanner(vaultreader.Readers{}, db), v)
	source, after := getNoteSourceID(t, db, v, "physics/Entropy.md"), getFeedSeq(t, db, v)

	if err := os.Remove(filepath.Join(v.Path, "physics", "Entropy.md")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, v, "science/Entropy.md", entropyNote+"\nEntropy never decreases in a closed system.\n")
	runScan(t, scanner(vaultreader.Readers{}, db), v)

	changes := listChangesAfter(t, db, v, after)
	want := []string{"science/Entropy.md file.changed", "science/Entropy.md file.indexed", "science/Entropy.md file.moved"}
	if got := getChangeLines(changes); !slices.Equal(got, want) {
		t.Fatalf("the feed holds %v, want %v", got, want)
	}
	for _, one := range changes {
		if one.SourceID != source {
			t.Errorf("%s is source %d, want %d", one.Event, one.SourceID, source)
		}
	}
}

func TestAScanKeepsTheTextVersionsOfALinkNoteMovedWhileTheAppWasOff(t *testing.T) {
	t.Parallel()
	v := vaulttest.NewVault(t, map[string]string{
		"Links/Talk.md": "---\nid: 01JF8ZQ3WG4E7NTRPY5B2KD6CB\nurl: https://example.org/talks/entropy\n---\n\n# Talk on entropy\n",
	})
	db := openIndex(t)
	runScan(t, scanner(vaultreader.Readers{}, db), v)
	texts := textstore.NewStores(db.DB, v)
	url := domain.TextSourceProperty{Key: "url", Value: "https://example.org/talks/entropy"}
	transcript := textversiontest.NewVersionsOfAnyPlugin(texts.Versions, texts.Files, texts.Readers, texts.Clock).PutPropertyText(
		t, v, "Links/Talk.md", url, "md.example.importer", "Heat flows downhill.",
	)

	moveFile(t, v, "Links/Talk.md", "Archive/Talk.md")
	runScan(t, scanner(vaultreader.Readers{}, db), v)

	if moved := texts.ListRecords(t, "Archive/Talk.md"); len(moved) != 1 || moved[0].Version.GetID() != transcript.GetID() {
		t.Errorf("the moved note has the text versions %+v, want its transcript", moved)
	}
	if left := texts.ListRecords(t, "Links/Talk.md"); len(left) != 0 {
		t.Errorf("the old path keeps the text versions %+v", left)
	}
}

func TestARefreshFindsANoteMovedOutsideTheAppByItsID(t *testing.T) {
	t.Parallel()
	refresh, db, v := newRefresh(t, map[string]string{"physics/Entropy.md": entropyNote})
	source, after := getNoteSourceID(t, db, v, "physics/Entropy.md"), getFeedSeq(t, db, v)

	moveFile(t, v, "physics/Entropy.md", "science/Entropy.md")
	if _, err := refresh.Execute(t.Context(), v, []string{"physics/Entropy.md", "science/Entropy.md"}); err != nil {
		t.Fatal(err)
	}

	assertOneMove(t, db, v, after, "science/Entropy.md", source)
}

func TestARefreshMovesNoFileWhoseContentTwoVanishedFilesShare(t *testing.T) {
	t.Parallel()
	refresh, db, v := newRefresh(t, map[string]string{"Index.md": "# Index\n"})
	const scan = "%PDF-1.7 scanned page of the lecture notes"
	for _, path := range []string{"scans/a.pdf", "scans/b.pdf"} {
		source := domain.Source{
			FileStat:    domain.FileStat{Path: path, Kind: domain.KindFile, Size: int64(len(scan)), ModTime: time.Date(2026, 4, 2, 10, 0, 0, 0, time.UTC)},
			ContentHash: domain.HashContent([]byte(scan)),
		}
		if err := db.Chunks().Sources().SaveSource(t.Context(), v.ID, source); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, v, "archive/c.pdf", scan)
	after := getFeedSeq(t, db, v)

	if _, err := refresh.Execute(t.Context(), v, []string{"scans/a.pdf", "scans/b.pdf", "archive/c.pdf"}); err != nil {
		t.Fatal(err)
	}

	for _, one := range listChangesAfter(t, db, v, after) {
		if one.Event == "file.moved" {
			t.Errorf("%s was taken for a move of a file whose content another vanished file shares", one.Path)
		}
	}
}

func TestAScanReportsANoteMovedAndEditedToTheSameSizeAndTimeAsMovedAndChanged(t *testing.T) {
	t.Parallel()
	v := vaulttest.NewVault(t, map[string]string{"physics/Entropy.md": entropyNote})
	db := openIndex(t)
	runScan(t, scanner(vaultreader.Readers{}, db), v)
	source, after := getNoteSourceID(t, db, v, "physics/Entropy.md"), getFeedSeq(t, db, v)
	old, err := os.Stat(filepath.Join(v.Path, "physics", "Entropy.md"))
	if err != nil {
		t.Fatal(err)
	}

	if err := os.Remove(filepath.Join(v.Path, "physics", "Entropy.md")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, v, "science/Entropy.md", strings.Replace(entropyNote, "heat death", "cold death", 1))
	if err := os.Chtimes(filepath.Join(v.Path, "science", "Entropy.md"), old.ModTime(), old.ModTime()); err != nil {
		t.Fatal(err)
	}
	runScan(t, scanner(vaultreader.Readers{}, db), v)

	changes := listChangesAfter(t, db, v, after)
	want := []string{"science/Entropy.md file.changed", "science/Entropy.md file.indexed", "science/Entropy.md file.moved"}
	if got := getChangeLines(changes); !slices.Equal(got, want) {
		t.Fatalf("the feed holds %v, want %v", got, want)
	}
	for _, one := range changes {
		if one.SourceID != source {
			t.Errorf("%s is source %d, want %d", one.Event, one.SourceID, source)
		}
	}
}

func TestARefreshReindexesANoteMovedAndEditedToTheSameSizeAndTime(t *testing.T) {
	t.Parallel()
	refresh, db, v := newRefresh(t, map[string]string{"physics/Entropy.md": entropyNote})
	source, after := getNoteSourceID(t, db, v, "physics/Entropy.md"), getFeedSeq(t, db, v)
	old, err := os.Stat(filepath.Join(v.Path, "physics", "Entropy.md"))
	if err != nil {
		t.Fatal(err)
	}

	if err := os.Remove(filepath.Join(v.Path, "physics", "Entropy.md")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, v, "science/Entropy.md", strings.Replace(entropyNote, "heat death", "cold death", 1))
	if err := os.Chtimes(filepath.Join(v.Path, "science", "Entropy.md"), old.ModTime(), old.ModTime()); err != nil {
		t.Fatal(err)
	}
	if _, err := refresh.Execute(t.Context(), v, []string{"physics/Entropy.md", "science/Entropy.md"}); err != nil {
		t.Fatal(err)
	}

	changes := listChangesAfter(t, db, v, after)
	want := []string{"science/Entropy.md file.changed", "science/Entropy.md file.indexed", "science/Entropy.md file.moved"}
	if got := getChangeLines(changes); !slices.Equal(got, want) {
		t.Fatalf("the feed holds %v, want %v", got, want)
	}
	for _, one := range changes {
		if one.SourceID != source {
			t.Errorf("%s is source %d, want %d", one.Event, one.SourceID, source)
		}
	}
}

func listIndexedPaths(t *testing.T, db *scanIndex, v domain.Vault) []string {
	t.Helper()
	stats, err := db.Notes().Queries().GetFileStats(t.Context(), v.ID)
	if err != nil {
		t.Fatal(err)
	}
	paths := make([]string, 0, len(stats))
	for path := range stats {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	return paths
}

func TestRefreshFollowsACaseOnlyRename(t *testing.T) {
	t.Parallel()
	refresh, db, v := newRefresh(t, map[string]string{
		"Entropy.md": entropyNote,
		"Index.md":   "# Index\n\nSee [[Entropy]].\n",
	})
	source, after := getNoteSourceID(t, db, v, "Entropy.md"), getFeedSeq(t, db, v)

	moveFile(t, v, "Entropy.md", "entropy.md")
	if _, err := os.Stat(filepath.Join(v.Path, "Entropy.md")); err != nil {
		t.Skip("the file system is case-sensitive: the old name is gone after the rename, which only a case-insensitive one (APFS, NTFS) keeps finding")
	}
	if _, err := refresh.Execute(t.Context(), v, []string{"Entropy.md", "entropy.md"}); err != nil {
		t.Fatal(err)
	}

	if got, want := listIndexedPaths(t, db, v), []string{"Index.md", "entropy.md"}; !slices.Equal(got, want) {
		t.Errorf("one note on disk, the index holds %v, want %v", got, want)
	}
	backlinks, err := db.Notes().Queries().ListBacklinks(t.Context(), v.ID, "entropy.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(backlinks) != 1 || backlinks[0].From != "Index.md" {
		t.Errorf("the renamed note has backlinks %+v, want the one from Index.md", backlinks)
	}
	assertOneMove(t, db, v, after, "entropy.md", source)
}

func TestRefreshKeepsTwoNotesThatDifferOnlyInCase(t *testing.T) {
	t.Parallel()
	refresh, db, v := newRefresh(t, map[string]string{"Entropy.md": entropyNote})
	if _, err := os.Stat(filepath.Join(v.Path, "entropy.md")); err == nil {
		t.Skip("the file system is case-insensitive: Entropy.md and entropy.md are one file there")
	}

	writeFile(t, v, "entropy.md", "# entropy\n\nA second note.\n")
	if _, err := refresh.Execute(t.Context(), v, []string{"entropy.md"}); err != nil {
		t.Fatal(err)
	}

	if got, want := listIndexedPaths(t, db, v), []string{"Entropy.md", "entropy.md"}; !slices.Equal(got, want) {
		t.Errorf("two notes on disk, the index holds %v, want %v", got, want)
	}
}
