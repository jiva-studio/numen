package logfiles_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/logfiles"
)

func TestWriteEntryAppendsDailyJSONLAndReadRecentReturnsTail(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	store := logfiles.NewFiles(dir)
	day := time.Date(2026, 11, 18, 14, 30, 0, 0, time.UTC)

	first := logs.Entry{
		Time:       day,
		Level:      logs.LevelInfo,
		Source:     logs.SourceCore,
		Message:    "vault opened",
		Properties: map[string]string{"vault": `"Test"`},
	}
	second := logs.Entry{
		Time:       day.Add(time.Second),
		Level:      logs.LevelDebug,
		Source:     "sql",
		Message:    "SQL query",
		Properties: map[string]string{"sql": `"SELECT 1"`, "durationMs": "0.5"},
	}

	if written, err := store.WriteEntry(first); err != nil || !written {
		t.Fatalf("WriteEntry(first) = (%v, %v), want (true, nil)", written, err)
	}
	if written, err := store.WriteEntry(second); err != nil || !written {
		t.Fatalf("WriteEntry(second) = (%v, %v), want (true, nil)", written, err)
	}

	if _, err := os.Stat(filepath.Join(dir, "numen-2026-11-18.jsonl")); err != nil {
		t.Fatalf("daily file was not written: %v", err)
	}

	if none, err := store.ReadRecent(day, 0); err != nil || none != nil {
		t.Errorf("ReadRecent(0) = %+v, %v, want nothing", none, err)
	}
	if both, err := store.ReadRecent(day, 2); err != nil || len(both) != 2 || both[0].Message != "vault opened" {
		t.Errorf("ReadRecent(2) = %+v, %v, want both entries in order", both, err)
	}
	recent, err := store.ReadRecent(day, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) != 1 || recent[0].Message != "SQL query" || recent[0].Properties["sql"] != `"SELECT 1"` {
		t.Errorf("recent = %+v, want only the last entry", recent)
	}
}

func TestWriteEntryPrunesDailyFilesOlderThanRetentionWindow(t *testing.T) {
	dir := t.TempDir()
	expiredPath := filepath.Join(dir, "numen-2026-10-01.jsonl")
	remaining := []string{
		"numen-2026-10-19.jsonl", "keep.txt", "other-2026-10-01.jsonl", "numen-2026-10-01.txt", "numen-not-a-date.jsonl",
	}
	for _, name := range append([]string{filepath.Base(expiredPath)}, remaining...) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const folder = "numen-2020-01-01.jsonl"
	if err := os.Mkdir(filepath.Join(dir, folder), 0o700); err != nil {
		t.Fatal(err)
	}

	store := logfiles.NewFiles(dir)
	today := time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC)
	if written, err := store.WriteEntry(logs.Entry{
		Time:    today,
		Level:   logs.LevelInfo,
		Source:  logs.SourceCore,
		Message: "started",
	}); err != nil || !written {
		t.Fatalf("WriteEntry = (%v, %v), want (true, nil)", written, err)
	}

	if _, err := os.Stat(expiredPath); !os.IsNotExist(err) {
		t.Errorf("expired file %s still exists", expiredPath)
	}
	for _, name := range append(remaining, folder) {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s was removed: %v", name, err)
		}
	}
}

func TestAStoreWithoutAFolderDiscardsEntries(t *testing.T) {
	day := time.Date(2026, 11, 18, 14, 30, 0, 0, time.UTC)
	for name, store := range map[string]*logfiles.Files{"nil": nil, "no index": logfiles.NewBesideIndex("")} {
		if written, err := store.WriteEntry(logs.Entry{Time: day, Message: "x"}); err != nil || written {
			t.Errorf("%s: WriteEntry = %v, %v, want false, nil", name, written, err)
		}
		if recent, err := store.ReadRecent(day, 10); err != nil || recent != nil {
			t.Errorf("%s: ReadRecent = %+v, %v, want nothing", name, recent, err)
		}
	}
}

func TestTheLogsFolderIsNextToTheIndex(t *testing.T) {
	dir := t.TempDir()
	day := time.Date(2026, 11, 18, 14, 30, 0, 0, time.UTC)
	store := logfiles.NewBesideIndex(filepath.Join(dir, "index.db"))
	if recent, err := store.ReadRecent(day, 5); err != nil || recent != nil {
		t.Errorf("ReadRecent of a day without a file = %+v, %v, want nothing", recent, err)
	}

	if _, err := store.WriteEntry(logs.Entry{Time: day, Level: logs.LevelInfo, Source: logs.SourceCore, Message: "started"}); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(dir, "logs", "numen-2026-11-18.jsonl")); err != nil {
		t.Errorf("the daily file is missing: %v", err)
	}
}

func TestAPropertyThatIsNotJSONIsStoredAsAQuotedText(t *testing.T) {
	store := logfiles.NewFiles(t.TempDir())
	day := time.Date(2026, 11, 18, 14, 30, 0, 0, time.UTC)
	if _, err := store.WriteEntry(logs.Entry{
		Time: day, Level: logs.LevelInfo, Source: logs.SourceCore, Message: "started",
		Properties: map[string]string{"num": "42", "plain": "hello world"},
	}); err != nil {
		t.Fatal(err)
	}

	recent, err := store.ReadRecent(day, 1)

	if err != nil || len(recent) != 1 {
		t.Fatalf("ReadRecent = %+v, %v, want one entry", recent, err)
	}
	if got := recent[0].Properties; got["num"] != "42" || got["plain"] != `"hello world"` {
		t.Errorf("properties = %v", got)
	}
}

func TestReadRecentSkipsLinesThatAreNotEntries(t *testing.T) {
	dir := t.TempDir()
	const lines = "\n  \nnot-json\n" +
		`{"time":"bad","message":"x"}` + "\n" +
		`{"time":"2026-11-18T10:00:00Z","level":"warn","source":"core","message":"ok"}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "numen-2026-11-18.jsonl"), []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}

	recent, err := logfiles.NewFiles(dir).ReadRecent(time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC), 5)

	if err != nil || len(recent) != 1 || recent[0].Message != "ok" || recent[0].Level != logs.LevelWarning {
		t.Errorf("ReadRecent = %+v, %v, want only the valid entry", recent, err)
	}
}
