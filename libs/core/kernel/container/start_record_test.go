package container

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/logfiles"
)

func TestStartWritesOneRecordNamingTheBuild(t *testing.T) {
	t.Parallel()
	index := filepath.Join(t.TempDir(), "index.db")
	res := NewResources()
	build := logs.Build{
		Version: "2026.12.3 (build 412, commit 3f2c1ab)", Commit: "3f2c1ab9d0e4", CommittedAt: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC),
		OS: "darwin", Arch: "arm64", Go: "go1.26.11",
	}
	Config{Paths: Paths{IndexPath: index}}.RecordStart(res, build)
	entries, err := logfiles.NewBesideIndex(index).ReadRecent(GetClock(res).Now(), 10)
	if err != nil || len(entries) != 1 {
		t.Fatalf("read logs: %v, entries: %v", err, entries)
	}
	got := entries[0]
	if got.Level != logs.LevelInfo || got.Message != "Numen started" {
		t.Errorf("entry = %+v", got)
	}
	want := map[string]string{
		"version": `"2026.12.3 (build 412, commit 3f2c1ab)"`, "commit": `"3f2c1ab9d0e4"`, "commitTime": `"2026-12-03T10:00:00Z"`,
		"modified": "false", "os": `"darwin"`, "arch": `"arm64"`, "go": `"go1.26.11"`, "debugBuild": "false",
	}
	for key, value := range want {
		if got.Properties[key] != value {
			t.Errorf("property %s = %s, want %s", key, got.Properties[key], value)
		}
	}
}

func TestStartWithoutResourcesWritesNothing(t *testing.T) {
	t.Parallel()
	index := filepath.Join(t.TempDir(), "index.db")
	Config{Paths: Paths{IndexPath: index}}.RecordStart(nil, logs.Build{Version: "1.0.0"})
	entries, err := logfiles.NewBesideIndex(index).ReadRecent(GetClock(NewResources()).Now(), 10)
	if err != nil || len(entries) != 0 {
		t.Fatalf("read logs: %v, entries: %v", err, entries)
	}
}
