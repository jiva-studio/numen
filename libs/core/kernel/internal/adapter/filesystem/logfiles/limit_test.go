package logfiles_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/logfiles"
)

func getLimitDay() time.Time {
	return time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
}

func writeBlankLines(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.WriteFile(path, bytes.Repeat([]byte("\n"), size), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeRecords(t *testing.T, store *logfiles.Files, count int) {
	t.Helper()
	for i := range count {
		entry := logs.Entry{
			Time:    getLimitDay().Add(time.Duration(i) * time.Second),
			Level:   logs.LevelInfo,
			Source:  logs.SourceCore,
			Message: "note saved " + strconv.Itoa(i),
		}
		if err := store.WriteEntry(entry); err != nil {
			t.Fatal(err)
		}
	}
}

func getLimitRecords(t *testing.T, store *logfiles.Files) []logs.Entry {
	t.Helper()
	recent, err := store.ReadRecent(getLimitDay(), 1000)
	if err != nil {
		t.Fatal(err)
	}
	var found []logs.Entry
	for _, entry := range recent {
		if entry.Message == logfiles.LimitReachedMessage {
			found = append(found, entry)
		}
	}
	return found
}

func TestWriteEntryWritesOneLimitRecordAndDropsLaterRecordsOfTheDay(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "numen-2026-11-20.jsonl")
	writeBlankLines(t, path, logfiles.MaxDailyFileBytes-4096)
	store := logfiles.NewFiles(dir)

	writeRecords(t, store, 200)

	marks := getLimitRecords(t, store)
	if len(marks) != 1 {
		t.Fatalf("limit records = %d, want 1", len(marks))
	}
	if marks[0].Level != logs.LevelWarning || marks[0].Properties["limitBytes"] != strconv.Itoa(logfiles.MaxDailyFileBytes) {
		t.Errorf("limit record = %+v, want a warning with limitBytes %d", marks[0], logfiles.MaxDailyFileBytes)
	}
	recent, err := store.ReadRecent(getLimitDay(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) != 1 || recent[0].Message != logfiles.LimitReachedMessage {
		t.Errorf("last record = %+v, want the limit record", recent)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() > logfiles.MaxDailyFileBytes {
		t.Errorf("file size = %d, want at most %d", info.Size(), logfiles.MaxDailyFileBytes)
	}
}

func TestWriteEntryOnAFileThatAlreadyHasTheLimitRecordWritesNoSecondOne(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "numen-2026-11-20.jsonl")
	writeBlankLines(t, path, logfiles.MaxDailyFileBytes-4096)
	writeRecords(t, logfiles.NewFiles(dir), 200)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	restarted := logfiles.NewFiles(dir)
	writeRecords(t, restarted, 5)

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Errorf("the file changed after the restart: %d bytes, then %d", len(before), len(after))
	}
	if marks := getLimitRecords(t, restarted); len(marks) != 1 {
		t.Errorf("limit records = %d, want 1", len(marks))
	}
}

func TestWriteEntryStartsANewDayWithoutTheLimit(t *testing.T) {
	dir := t.TempDir()
	writeBlankLines(t, filepath.Join(dir, "numen-2026-11-20.jsonl"), logfiles.MaxDailyFileBytes-4096)
	store := logfiles.NewFiles(dir)
	writeRecords(t, store, 200)

	next := getLimitDay().AddDate(0, 0, 1)
	if err := store.WriteEntry(logs.Entry{Time: next, Level: logs.LevelInfo, Source: logs.SourceCore, Message: "vault opened"}); err != nil {
		t.Fatal(err)
	}

	recent, err := store.ReadRecent(next, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) != 1 || recent[0].Message != "vault opened" {
		t.Errorf("records of the next day = %+v, want only the written one", recent)
	}
}

func TestWriteEntryDropsShortRecordsAfterALongOneReachedTheLimit(t *testing.T) {
	dir := t.TempDir()
	writeBlankLines(t, filepath.Join(dir, "numen-2026-11-20.jsonl"), logfiles.MaxDailyFileBytes-3000)
	store := logfiles.NewFiles(dir)
	long := logs.Entry{
		Time:       getLimitDay(),
		Level:      logs.LevelInfo,
		Source:     logs.SourceCore,
		Message:    "note indexed",
		Properties: map[string]string{"text": strconv.Quote(strings.Repeat("a", 4000))},
	}
	if err := store.WriteEntry(long); err != nil {
		t.Fatal(err)
	}

	writeRecords(t, store, 5)

	recent, err := store.ReadRecent(getLimitDay(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) != 1 || recent[0].Message != logfiles.LimitReachedMessage {
		t.Errorf("last record = %+v, want the limit record", recent)
	}
}

func TestWriteEntryOfASecondStoreAfterALongRecordReachedTheLimitAppendsNothing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "numen-2026-11-20.jsonl")
	writeBlankLines(t, path, logfiles.MaxDailyFileBytes-3000)
	long := logs.Entry{
		Time:       getLimitDay(),
		Level:      logs.LevelInfo,
		Source:     logs.SourceCore,
		Message:    "note indexed",
		Properties: map[string]string{"text": strconv.Quote(strings.Repeat("a", 4000))},
	}
	if err := logfiles.NewFiles(dir).WriteEntry(long); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	writeRecords(t, logfiles.NewFiles(dir), 5)

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Errorf("the second store appended %d bytes after the limit record", len(after)-len(before))
	}
}
