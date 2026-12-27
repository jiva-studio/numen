package settings_test

import (
	"os"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
)

func TestTheHistoryKeepsTheDefaultLimitsOfTheDeclaration(t *testing.T) {
	t.Parallel()
	want := historydomain.Limits{Size: 500 << 20, MergeWindow: 10 * time.Second, MaxContentSize: 1 << 20}

	file := settings.DefaultFile()
	if got := file.Sections.GetHistoryLimits(); got != want {
		t.Errorf("the default limits are %+v, want %+v", got, want)
	}
}

func TestTheHistoryKeepsTheLimitsTheFileSets(t *testing.T) {
	t.Parallel()
	cfg, err := openAt(write(t, `{"app": {"history": {"size": 200, "days": 30, "mergeSeconds": 60, "maxNoteSize": 4}}}`))
	if err != nil {
		t.Fatal(err)
	}
	want := historydomain.Limits{Size: 200 << 20, Age: 30 * 24 * time.Hour, MergeWindow: time.Minute, MaxContentSize: 4 << 20}

	if got := cfg.Sections.GetHistoryLimits(); got != want {
		t.Errorf("the limits are %+v, want %+v", got, want)
	}
}

func TestAHistoryLimitOutsideItsBoundsKeepsTheDefault(t *testing.T) {
	t.Parallel()
	cfg, err := openAt(write(t, `{"app": {"history": {"days": -1, "maxNoteSize": 4}}}`))
	if err != nil {
		t.Fatal(err)
	}
	settings.NewCheck(declaredSettings, installedThemes).DropInvalid(&cfg)

	got := cfg.Sections.GetHistoryLimits()
	if got.Age != 0 || got.MaxContentSize != 4<<20 {
		t.Errorf("the limits are %+v, want no age and notes up to 4 MB", got)
	}
	if !hasNotice(cfg.Header.Notices, "history.days") {
		t.Errorf("the notices are %q", cfg.Header.Notices)
	}
}

func openHistoryLimits(t *testing.T, body string, size int64) (*settings.HistoryLimits, string, *[]error) {
	t.Helper()
	path := write(t, body)
	store := settings.NewStore(settings.NewFiles(), func() (string, error) { return path, nil }, declaredSettings, installedThemes)
	var reported []error
	return settings.NewHistoryLimits(store, size, func(err error) { reported = append(reported, err) }), path, &reported
}

func TestTheHistoryLimitsFollowAnEditOfTheFile(t *testing.T) {
	t.Parallel()
	limits, path, _ := openHistoryLimits(t, `{"app": {"history": {"mergeSeconds": 60}}}`, 0)
	if got := limits.GetLimits().MergeWindow; got != time.Minute {
		t.Fatalf("the merge window is %v, want the minute the file sets", got)
	}

	if err := os.WriteFile(path, []byte(`{"app": {"history": {"mergeSeconds": 5, "days": 7}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	later := time.Date(2040, time.January, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}

	got := limits.GetLimits()
	if got.MergeWindow != 5*time.Second || got.Age != 7*24*time.Hour {
		t.Errorf("after the edit the limits are %+v, want a window of 5 s and an age of 7 days", got)
	}
}

func TestTheHistoryLimitsKeepTheSizeGivenOverTheFile(t *testing.T) {
	t.Parallel()
	limits, _, _ := openHistoryLimits(t, `{"app": {"history": {"size": 200}}}`, 100<<20)

	if got := limits.GetLimits().Size; got != 100<<20 {
		t.Errorf("the size is %d, want the 100 MB given", got)
	}
}

func TestTheHistoryLimitsOfAnUnreadableFileAreTheDefaults(t *testing.T) {
	t.Parallel()
	limits, _, reported := openHistoryLimits(t, `{"app": `, 0)
	want := historydomain.Limits{Size: 500 << 20, MergeWindow: 10 * time.Second, MaxContentSize: 1 << 20}

	if got := limits.GetLimits(); got != want {
		t.Errorf("the limits are %+v, want the defaults %+v", got, want)
	}
	if len(*reported) != 1 {
		t.Errorf("reported %v, want the unreadable file once", *reported)
	}
}
