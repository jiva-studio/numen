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
