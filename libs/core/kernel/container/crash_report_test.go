package container

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/logfiles"
	logsusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/logs"
)

func TestCrashOfAnEarlierRunBecomesOneErrorInTheLog(t *testing.T) {
	t.Parallel()
	const crash = "panic: assignment to entry in nil map"
	index := filepath.Join(t.TempDir(), "index.db")
	crashPath := filepath.Join(filepath.Dir(index), "logs", "crash.txt")
	if err := os.MkdirAll(filepath.Dir(crashPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(crashPath, []byte(crash), 0o600); err != nil {
		t.Fatal(err)
	}
	res := NewResources()

	for range 2 {
		if err := (Config{Paths: Paths{IndexPath: index}}).OpenCrashReport(res).Report.Execute(); err != nil {
			t.Fatal(err)
		}
	}

	entries, err := logfiles.NewBesideIndex(index).ReadRecent(GetClock(res).Now(), 10)
	if err != nil || len(entries) != 1 {
		t.Fatalf("read logs: %v, entries: %+v", err, entries)
	}
	if got := entries[0]; got.Level != logs.LevelError || !strings.HasPrefix(got.Message, logsusecase.CrashMessage) || !strings.Contains(got.Message, crash) {
		t.Errorf("entry = %+v", got)
	}
	if left, err := os.ReadFile(crashPath); err != nil || len(left) != 0 {
		t.Errorf("the crash file has %q (%v), want nothing", left, err)
	}
}
