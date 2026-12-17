package version

import (
	"runtime"
	"runtime/debug"
	"testing"
	"time"
)

func TestGetBuildFromRecordedSettings(t *testing.T) {
	info := &debug.BuildInfo{Settings: []debug.BuildSetting{
		{Key: "-tags", Value: "production,numen_debug"},
		{Key: "vcs.revision", Value: "3f2c1ab9d0e4"},
		{Key: "vcs.time", Value: "2026-12-03T10:00:00Z"},
		{Key: "vcs.modified", Value: "true"},
	}}
	got := getBuild(info)
	if got.Version != version || got.Commit != "3f2c1ab9d0e4" || !got.CommittedAt.Equal(time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)) || !got.IsModified || !got.IsDebug {
		t.Errorf("build = %+v", got)
	}
	if got.OS != runtime.GOOS || got.Arch != runtime.GOARCH || got.Go != runtime.Version() {
		t.Errorf("system = %s %s %s", got.OS, got.Arch, got.Go)
	}
}

func TestGetBuildWithoutRecordedCommit(t *testing.T) {
	got := getBuild(&debug.BuildInfo{Settings: []debug.BuildSetting{{Key: "-tags", Value: "production"}, {Key: "vcs.modified", Value: "false"}}})
	if got.Commit != "unknown" || !got.CommittedAt.IsZero() || got.IsModified || got.IsDebug {
		t.Errorf("build = %+v", got)
	}
	if none := getBuild(nil); none.Commit != "unknown" || none.OS != runtime.GOOS {
		t.Errorf("build without info = %+v", none)
	}
}

// The build of the running binary names the version, the system it runs on and the toolchain that made it.
func TestGetBuildDescribesTheRunningBinary(t *testing.T) {
	got := GetBuild()
	if got.Version != version || got.OS != runtime.GOOS || got.Arch != runtime.GOARCH || got.Go != runtime.Version() {
		t.Errorf("build = %+v", got)
	}
}
