package logs_test

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
)

func TestStartEntryNamesTheBuild(t *testing.T) {
	entry := logs.CreateStartEntry(logs.Build{
		Version: "1.0.0", Commit: "3f2c1ab9d0e4", CommittedAt: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC), IsModified: true,
		OS: "windows", Arch: "amd64", Go: "go1.26.11", IsDebug: true,
	})
	if entry.Level != logs.LevelInfo || entry.Source != logs.SourceCore || entry.Message != "Numen started" {
		t.Errorf("entry = %+v", entry)
	}
	want := map[string]string{
		"version": `"1.0.0"`, "commit": `"3f2c1ab9d0e4"`, "commit_time": `"2026-12-03T10:00:00Z"`, "modified": "true",
		"os": `"windows"`, "arch": `"amd64"`, "go": `"go1.26.11"`, "debug_build": "true",
	}
	if len(entry.Properties) != len(want) {
		t.Errorf("properties = %v", entry.Properties)
	}
	for key, value := range want {
		if entry.Properties[key] != value {
			t.Errorf("property %s = %s, want %s", key, entry.Properties[key], value)
		}
	}
}

func TestStartEntryWithoutCommitTimeOmitsIt(t *testing.T) {
	entry := logs.CreateStartEntry(logs.Build{Version: "1.0.0", Commit: "unknown"})
	if _, ok := entry.Properties["commit_time"]; ok {
		t.Errorf("properties = %v", entry.Properties)
	}
}
