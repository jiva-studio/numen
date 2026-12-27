package container

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/logfiles"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
)

func TestBackgroundErrorIsRecordedAndReported(t *testing.T) {
	t.Parallel()
	index := filepath.Join(t.TempDir(), "index.db")
	problem := errors.New("watcher stopped")
	var reported []error
	res := NewResources()
	res.ErrorHandler = func(err error) { reported = append(reported, err) }
	getErrorHandler(index, res)(problem)
	entries, err := logfiles.NewBesideIndex(index).ReadRecent(GetClock(res).Now(), 10)
	if err != nil || len(entries) != 1 {
		t.Fatalf("read logs: %v, entries: %v", err, entries)
	}
	if entries[0].Level != logs.LevelError || entries[0].Message != "Background operation failed" || entries[0].Properties["error"] != `"watcher stopped"` {
		t.Errorf("entry = %+v", entries[0])
	}
	if len(reported) != 1 || !errors.Is(reported[0], problem) {
		t.Errorf("reported = %v", reported)
	}
}

func TestDependencyLogRecordsOnlyTerminalStates(t *testing.T) {
	t.Parallel()
	var entries []logs.Entry
	record := func(entry logs.Entry) { entries = append(entries, entry) }
	supervision.RecordDependencyStatus(record, "model", plugin.DependencyStatus{State: plugin.DependencyStateProvisioning})
	supervision.RecordDependencyStatus(record, "model", plugin.DependencyStatus{State: plugin.DependencyStateFailed, Error: "checksum mismatch"})
	supervision.RecordDependencyStatus(record, "model", plugin.DependencyStatus{State: plugin.DependencyStateReady})
	if len(entries) != 2 {
		t.Fatalf("entries = %v", entries)
	}
	if entries[0].Level != logs.LevelError || entries[0].Properties["dependency"] != `"model"` || entries[0].Properties["error"] != `"checksum mismatch"` {
		t.Errorf("failure = %+v", entries[0])
	}
	if entries[1].Level != logs.LevelInfo || entries[1].Message != "Plugin dependency ready" {
		t.Errorf("ready = %+v", entries[1])
	}
}

func TestBackgroundLogWriteFailureIsReportedWithoutRecursion(t *testing.T) {
	t.Parallel()
	parent := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(parent, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	problem := errors.New("watcher stopped")
	var reported []error
	res := NewResources()
	res.ErrorHandler = func(err error) { reported = append(reported, err) }
	getErrorHandler(filepath.Join(parent, "index.db"), res)(problem)
	if len(reported) != 2 || !errors.Is(reported[1], problem) {
		t.Errorf("reported = %v", reported)
	}
}

func TestNewErrorLogWritesTheStartFailureToTheLogFile(t *testing.T) {
	t.Parallel()
	index := filepath.Join(t.TempDir(), "index.db")
	res := NewResources()
	NewErrorLog(Config{Paths: Paths{IndexPath: index}}, res, "Numen could not start")(errors.New("the settings file is not valid JSON"))
	entries, err := logfiles.NewBesideIndex(index).ReadRecent(GetClock(res).Now(), 10)
	if err != nil || len(entries) != 1 {
		t.Fatalf("read logs: %v, entries: %v", err, entries)
	}
	if entries[0].Level != logs.LevelError || entries[0].Message != "Numen could not start" || entries[0].Properties["error"] != `"the settings file is not valid JSON"` {
		t.Errorf("entry = %+v", entries[0])
	}
}
