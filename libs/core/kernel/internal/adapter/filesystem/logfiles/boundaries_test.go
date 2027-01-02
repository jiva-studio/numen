package logfiles

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
)

func TestDailyLogReservesSpaceForTheLimitRecord(t *testing.T) {
	day := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	entry := logs.Entry{Time: day, Level: logs.LevelInfo, Source: logs.SourceCore, Message: "note saved"}
	line, err := encodeLine(entry)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name      string
		remaining int
		canWrite  bool
	}{
		{"exact fit", len(line), true},
		{"one byte short", len(line) - 1, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "numen-2026-11-20.jsonl")
			size := (50 << 20) - 1024 - test.remaining
			createSizedLog(t, path, size, "\n")
			store := NewFiles(dir)
			written, err := store.WriteEntry(entry)
			if err != nil || written != test.canWrite {
				t.Fatalf("WriteEntry = %t, %v, want %t", written, err, test.canWrite)
			}
			marked, err := isLimitRecordLast(path)
			if err != nil || marked == test.canWrite {
				t.Fatalf("limit marker = %t, %v, want %t", marked, err, !test.canWrite)
			}
			if written, err := store.WriteEntry(entry); err != nil || written {
				t.Fatalf("write after the limit = %t, %v", written, err)
			}
			if marked, err := isLimitRecordLast(path); err != nil || !marked {
				t.Fatalf("last record after the limit = %t, %v", marked, err)
			}
		})
	}
}

func TestDailyLogChecksForAnEarlierLimitMarkerPastTheThreshold(t *testing.T) {
	day := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	entry := logs.Entry{Time: day, Level: logs.LevelInfo, Source: logs.SourceCore, Message: "note saved"}
	line, err := encodeLine(entry)
	if err != nil {
		t.Fatal(err)
	}
	marker, err := encodeLine(logs.Entry{Time: day, Level: logs.LevelWarning, Source: logs.SourceCore, Message: LimitReachedMessage})
	if err != nil {
		t.Fatal(err)
	}
	threshold := (50 << 20) - 1024 - (2 << 20)
	for _, extra := range []int{0, 1} {
		dir := t.TempDir()
		path := filepath.Join(dir, "numen-2026-11-20.jsonl")
		size := threshold - len(line) + extra
		createSizedLog(t, path, size, "\n"+string(marker))
		written, err := NewFiles(dir).WriteEntry(entry)
		if err != nil || written != (extra == 0) {
			t.Fatalf("at threshold + %d: WriteEntry = %t, %v", extra, written, err)
		}
	}
}

func createSizedLog(t *testing.T, path string, size int, end string) {
	t.Helper()
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, int64(size-len(end))); err != nil {
		t.Fatal(err)
	}
	if err := appendLine(path, []byte(end)); err != nil {
		t.Fatal(err)
	}
}

func TestReadTailReturnsOnlyTheLast512Bytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log.jsonl")
	want := strings.Repeat("a", 511) + "\n"
	if err := os.WriteFile(path, []byte("first\n"+want), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readTail(path)
	if err != nil || string(got) != want {
		t.Fatalf("readTail returned %d bytes, %v", len(got), err)
	}
}

func TestReadTailReturnsAnEntireShortFileAndReportsReadFailures(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "log.jsonl")
	if err := os.WriteFile(path, []byte("short"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := readTail(path); err != nil || string(got) != "short" {
		t.Errorf("short tail = %q, %v", got, err)
	}
	if _, err := readTail(dir); err == nil {
		t.Error("reading a directory as a log tail succeeded")
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := readLast(file, 512); !errors.Is(err, fs.ErrClosed) {
		t.Errorf("closed file = %v, want fs.ErrClosed", err)
	}
}

func TestAFullDayRemainsFullAfterItsFileDisappears(t *testing.T) {
	day := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	entry := logs.Entry{Time: day, Message: "note saved"}
	for _, hasMarker := range []bool{false, true} {
		dir := t.TempDir()
		path := filepath.Join(dir, "numen-2026-11-20.jsonl")
		end := "\n"
		if hasMarker {
			marker, err := encodeLine(logs.Entry{Time: day, Message: LimitReachedMessage})
			if err != nil {
				t.Fatal(err)
			}
			end += string(marker)
		}
		createSizedLog(t, path, MaxDailyFileBytes-limitRecordBytes, end)
		store := NewFiles(dir)
		if written, err := store.WriteEntry(entry); err != nil || written {
			t.Fatalf("first full day write = %t, %v", written, err)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if written, err := store.WriteEntry(entry); err != nil || written {
			t.Errorf("second full day write = %t, %v, want false and nil", written, err)
		}
	}
}

func TestTheDailyLimitRecordUsesTheRejectedEntryTimeInUTC(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "numen-2026-11-19.jsonl")
	createSizedLog(t, path, MaxDailyFileBytes-limitRecordBytes, "\n")
	instant := time.Date(2026, 11, 20, 1, 30, 0, 123, time.FixedZone("UTC+2", 2*60*60))
	if written, err := NewFiles(dir).WriteEntry(logs.Entry{Time: instant, Message: "note saved"}); err != nil || written {
		t.Fatalf("write beyond the limit = %t, %v, want false and nil", written, err)
	}
	tail, err := readTail(path)
	if err != nil {
		t.Fatal(err)
	}
	_, line, _ := strings.Cut(string(tail), "\n")
	entries := decodeRecentLines([]byte(line), 1)
	if len(entries) != 1 || entries[0].Message != LimitReachedMessage || !entries[0].Time.Equal(instant) || entries[0].Time.Location() != time.UTC {
		t.Errorf("limit record = %+v, want the rejected entry time %v", entries, instant.UTC())
	}
}

func TestAppendLineReportsOpenFailures(t *testing.T) {
	dir := t.TempDir()
	if err := appendLine(filepath.Join(dir, "missing", "log.jsonl"), []byte("line\n")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("append to missing folder = %v, want fs.ErrNotExist", err)
	}
}

func TestAStoreWithoutAFolderIgnoresALocalDailyLog(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	day := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	if written, err := NewFiles(dir).WriteEntry(logs.Entry{Time: day, Message: "local"}); err != nil || !written {
		t.Fatalf("local write = %t, %v", written, err)
	}
	if got, err := NewFiles("").ReadRecent(day, 1); err != nil || got != nil {
		t.Errorf("discarding store = %+v, %v, want nil", got, err)
	}
}

func TestPruningPreservesTheFirstDayAndSkipsUnavailableDirectories(t *testing.T) {
	dir := t.TempDir()
	store := NewFiles(dir)
	cutoff := time.Date(2026, 11, 20, 23, 59, 59, 999999999, time.UTC)
	path := filepath.Join(dir, "numen-2026-11-20.jsonl")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	store.pruneOlderThanLocked(cutoff)
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	NewFiles(filepath.Join(dir, "missing")).pruneOlderThanLocked(cutoff)
}

func TestEmptyPropertiesAreOmittedOnDiskAndInMemory(t *testing.T) {
	if got := encodeProperties(nil); got != nil {
		t.Errorf("encoded properties = %#v, want nil", got)
	}
	lines := []byte(`{"time":"2026-11-20T10:00:00Z","message":"ok"}` + "\n")
	if entries := decodeRecentLines(lines, 1); len(entries) != 1 || entries[0].Properties != nil {
		t.Errorf("decoded entries = %#v, want one entry with nil properties", entries)
	}
}

func TestRecentLinesAcceptARecordJustBelowOneMiB(t *testing.T) {
	const prefix = `{"time":"2026-11-20T10:00:00Z","message":"`
	const suffix = "\"}\n"
	raw := []byte(prefix + strings.Repeat("a", (1<<20)-len(prefix)-len(suffix)) + suffix)
	if got := decodeRecentLines(raw, 1); len(got) != 1 {
		t.Errorf("decoded %d records, want one", len(got))
	}
	oversized := []byte(prefix + strings.Repeat("a", (1<<20)-len(prefix)-len(suffix)+1) + suffix)
	if got := decodeRecentLines(oversized, 1); len(got) != 0 {
		t.Errorf("decoded %d oversized records, want none", len(got))
	}
}

func TestALimitMessageWithInvalidFieldsIsNotALimitRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log.jsonl")
	raw := `{"message":"` + LimitReachedMessage + `","source":42}` + "\n"
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	if marked, err := isLimitRecordLast(path); err != nil || marked {
		t.Errorf("invalid record = %t, %v, want false and nil", marked, err)
	}
}

func TestOnlyCompleteDailyLogNamesHaveADate(t *testing.T) {
	for _, name := range []string{"2026-11-20.jsonl", "numen-2026-11-20"} {
		if day, ok := parseFileNameDate(name); ok || !day.IsZero() {
			t.Errorf("%q = %v, %t, want no date", name, day, ok)
		}
	}
}

func TestReadRecentRejectsAnUnreadableLogAndSkipsZeroLimit(t *testing.T) {
	dir := t.TempDir()
	day := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	path := filepath.Join(dir, "numen-2026-11-20.jsonl")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	store := NewFiles(dir)
	for _, limit := range []int{-1, 0} {
		if entries, err := store.ReadRecent(day, limit); err != nil || entries != nil {
			t.Fatalf("ReadRecent(%d) = %+v, %v", limit, entries, err)
		}
	}
	entries, err := store.ReadRecent(day, 1)
	pathErr, ok := errors.AsType[*fs.PathError](err)
	if entries != nil || !ok || pathErr.Path != path {
		t.Fatalf("reading a directory as a log: %+v, %v", entries, err)
	}
	if written, err := store.WriteEntry(logs.Entry{Time: day, Message: "test"}); err == nil || written {
		t.Fatalf("writing to a directory: %t, %v", written, err)
	}
}

func TestWriteEntryReportsDirectoryCreationFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "logs")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	written, err := NewFiles(path).WriteEntry(logs.Entry{Time: time.Unix(0, 0), Message: "test"})
	pathErr, ok := errors.AsType[*fs.PathError](err)
	if written || !ok || pathErr.Path != path {
		t.Fatalf("creating a directory over a file: %t, %v", written, err)
	}
}

func TestWriteEntryPrunesOncePerUTCDay(t *testing.T) {
	dir := t.TempDir()
	store := NewFiles(dir)
	entry := logs.Entry{Time: time.Date(2026, 11, 20, 23, 59, 0, 0, time.UTC), Message: "test"}
	if written, err := store.WriteEntry(entry); err != nil || !written {
		t.Fatalf("first write: %t, %v", written, err)
	}
	path := filepath.Join(dir, "numen-2026-10-21.jsonl")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if written, err := store.WriteEntry(entry); err != nil || !written {
		t.Fatalf("second write: %t, %v", written, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	entry.Time = entry.Time.Add(time.Minute)
	if written, err := store.WriteEntry(entry); err != nil || !written {
		t.Fatalf("next day: %t, %v", written, err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expired file: %v", err)
	}
}
