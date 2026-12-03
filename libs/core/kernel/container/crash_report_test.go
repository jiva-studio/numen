package container

import (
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
	record := openRecordLog(index, logsusecase.NewEntries(), func() logs.Level { return logs.LevelInfo }, timer)
	var reported []error
	reportCrash(index, record, func(err error) { reported = append(reported, err) })
	return index, now, reported
}

func getCrashPath(index string) string {
	return filepath.Join(filepath.Dir(index), "logs", "crash.txt")
}

func TestCrashOfAnEarlierRunBecomesOneErrorInTheLog(t *testing.T) {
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

	reportCrash(index, openRecordLog(index, logsusecase.NewEntries(), func() logs.Level { return logs.LevelInfo }, GetClock(NewResources())), func(err error) { t.Error(err) })
	again, err := logfiles.NewBesideIndex(index).ReadRecent(now, 10)
	if err != nil || len(again) != 1 {
		t.Errorf("second start: %v, entries: %+v", err, again)
	}
}

func TestStartWithoutAnEarlierCrashRecordsNothing(t *testing.T) {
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
	index := filepath.Join(t.TempDir(), "index.db")
	if err := os.MkdirAll(getCrashPath(index), 0o700); err != nil {
		t.Fatal(err)
	}
	var reported []error
	record := openRecordLog(index, logsusecase.NewEntries(), func() logs.Level { return logs.LevelInfo }, GetClock(NewResources()))
	reportCrash(index, record, func(err error) { reported = append(reported, err) })
	if len(reported) != 1 {
		t.Errorf("reported = %v", reported)
	}
}

func TestLongCrashTextIsTruncated(t *testing.T) {
	long := earlierCrash + strings.Repeat("created by main.watch in goroutine 1\n", logsusecase.MaxCrashTextBytes/16)
	index, now, reported := startWithCrashFile(t, long)
	if len(reported) != 0 {
		t.Fatalf("reported = %v", reported)
	}
	entries, err := logfiles.NewBesideIndex(index).ReadRecent(now, 10)
	if err != nil || len(entries) != 1 {
		t.Fatalf("read logs: %v, entries: %d", err, len(entries))
	}
	if got := len(entries[0].Message); got != len(logsusecase.CrashMessage)+2+logsusecase.MaxCrashTextBytes || !strings.Contains(entries[0].Message, "panic: assignment") {
		t.Errorf("message length = %d", got)
	}
}

func reportCrash(indexPath string, record *logsusecase.Record, handleError func(error)) {
	if err := logsusecase.NewReportCrash(crashfile.NewBesideIndex(indexPath), record).Execute(); err != nil {
		handleError(err)
	}
}
