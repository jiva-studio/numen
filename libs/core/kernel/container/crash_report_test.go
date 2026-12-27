package container

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/crashfile"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/logfiles"
	logsusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/logs"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

const earlierCrash = "panic: assignment to entry in nil map\n\ngoroutine 42 [running]:\nmain.indexVault()\n"

func startWithCrashFile(t *testing.T, crash string) (string, time.Time, []error) {
	t.Helper()
	index := filepath.Join(t.TempDir(), "index.db")
	if crash != "" {
		if err := os.MkdirAll(filepath.Join(filepath.Dir(index), "logs"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(getCrashPath(index), []byte(crash), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	timer := GetClock(NewResources())
	now := timer.Now()
	record := openRecordLog(index, logfiles.NewEntries(), func() logs.Level { return logs.LevelInfo }, timer)
	var reported []error
	reportCrash(index, record, func(err error) { reported = append(reported, err) })
	return index, now, reported
}

func getCrashPath(index string) string {
	return filepath.Join(filepath.Dir(index), "logs", "crash.txt")
}

func TestCrashOfAnEarlierRunBecomesOneErrorInTheLog(t *testing.T) {
	t.Parallel()
	index, now, reported := startWithCrashFile(t, earlierCrash)
	if len(reported) != 0 {
		t.Fatalf("reported = %v", reported)
	}
	entries, err := logfiles.NewBesideIndex(index).ReadRecent(now, 10)
	if err != nil || len(entries) != 1 {
		t.Fatalf("read logs: %v, entries: %+v", err, entries)
	}
	entry := entries[0]
	if entry.Level != logs.LevelError || !strings.HasPrefix(entry.Message, logsusecase.CrashMessage) || !strings.Contains(entry.Message, strings.TrimSpace(earlierCrash)) {
		t.Errorf("entry = %+v", entry)
	}
	if entry.Properties["crashedAt"] == "" {
		t.Errorf("properties = %v, want crashedAt", entry.Properties)
	}
	left, err := os.ReadFile(getCrashPath(index))
	if err != nil || len(left) != 0 {
		t.Errorf("crash file after the report = %q, %v; want empty", left, err)
	}

	reportCrash(index, openRecordLog(index, logfiles.NewEntries(), func() logs.Level { return logs.LevelInfo }, GetClock(NewResources())), func(err error) { t.Error(err) })
	again, err := logfiles.NewBesideIndex(index).ReadRecent(now, 10)
	if err != nil || len(again) != 1 {
		t.Errorf("second start: %v, entries: %+v", err, again)
	}
}

func TestStartWithoutAnEarlierCrashRecordsNothing(t *testing.T) {
	t.Parallel()
	index, now, reported := startWithCrashFile(t, "")
	if len(reported) != 0 {
		t.Fatalf("reported = %v", reported)
	}
	entries, err := logfiles.NewBesideIndex(index).ReadRecent(now, 10)
	if err != nil || len(entries) != 0 {
		t.Errorf("read logs: %v, entries: %+v", err, entries)
	}
}

func TestUnreadableCrashFileIsReported(t *testing.T) {
	t.Parallel()
	index := filepath.Join(t.TempDir(), "index.db")
	if err := os.MkdirAll(getCrashPath(index), 0o700); err != nil {
		t.Fatal(err)
	}
	var reported []error
	record := openRecordLog(index, logfiles.NewEntries(), func() logs.Level { return logs.LevelInfo }, GetClock(NewResources()))
	reportCrash(index, record, func(err error) { reported = append(reported, err) })
	if len(reported) != 1 {
		t.Errorf("reported = %v", reported)
	}
}

func TestLongCrashTextIsTruncated(t *testing.T) {
	t.Parallel()
	long := earlierCrash + strings.Repeat("created by main.watch in goroutine 1\n", logs.MaxCrashTextBytes/16)
	index, now, reported := startWithCrashFile(t, long)
	if len(reported) != 0 {
		t.Fatalf("reported = %v", reported)
	}
	entries, err := logfiles.NewBesideIndex(index).ReadRecent(now, 10)
	if err != nil || len(entries) != 1 {
		t.Fatalf("read logs: %v, entries: %d", err, len(entries))
	}
	if got := len(entries[0].Message); got != len(logsusecase.CrashMessage)+2+logs.MaxCrashTextBytes || !strings.Contains(entries[0].Message, "panic: assignment") {
		t.Errorf("message length = %d", got)
	}
}

func TestReportCrashKeepsCrashFileOnFullDailyLog(t *testing.T) {
	t.Parallel()
	index := filepath.Join(t.TempDir(), "index.db")
	logsDir := filepath.Join(filepath.Dir(index), "logs")
	if err := os.MkdirAll(logsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	dailyPath := filepath.Join(logsDir, "numen-2026-11-20.jsonl")
	if err := os.WriteFile(dailyPath, bytes.Repeat([]byte("\n"), logfiles.MaxDailyFileBytes-512), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(getCrashPath(index), []byte(earlierCrash), 0o600); err != nil {
		t.Fatal(err)
	}

	var reported []error
	recordToday := logsusecase.NewRecord(logfiles.NewEntries(), logfiles.NewBesideIndex(index), func() logs.Level { return logs.LevelInfo }, fixedClock{now: day})
	reportCrash(index, recordToday, func(err error) { reported = append(reported, err) })
	if len(reported) != 0 {
		t.Fatalf("reported = %v, want empty", reported)
	}

	kept, err := os.ReadFile(getCrashPath(index))
	if err != nil {
		t.Fatal(err)
	}
	if string(kept) != earlierCrash {
		t.Fatalf("crash file on full day = %q, want %q", kept, earlierCrash)
	}

	nextDay := day.AddDate(0, 0, 1)
	recordTomorrow := logsusecase.NewRecord(logfiles.NewEntries(), logfiles.NewBesideIndex(index), func() logs.Level { return logs.LevelInfo }, fixedClock{now: nextDay})
	reportCrash(index, recordTomorrow, func(err error) { reported = append(reported, err) })
	if len(reported) != 0 {
		t.Fatalf("reported on next day = %v, want empty", reported)
	}

	entries, err := logfiles.NewBesideIndex(index).ReadRecent(nextDay, 10)
	if err != nil || len(entries) != 1 || !strings.HasPrefix(entries[0].Message, logsusecase.CrashMessage) {
		t.Fatalf("next day entries = %+v, err = %v", entries, err)
	}
	cleared, err := os.ReadFile(getCrashPath(index))
	if err != nil || len(cleared) != 0 {
		t.Errorf("crash file after next day report = %q, %v; want empty", cleared, err)
	}
}

func reportCrash(indexPath string, record *logsusecase.Record, handleError func(error)) {
	if err := logsusecase.NewReportCrash(crashfile.NewBesideIndex(indexPath), record).Execute(); err != nil {
		handleError(err)
	}
}
