package settings_test

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
)

func TestTheHistoryKeepsTheDefaultLimitsOfTheDeclaration(t *testing.T) {
	want := historydomain.Limits{Size: 500 << 20, MergeWindow: 10 * time.Second, MaxContentSize: 1 << 20}

	file := settings.DefaultFile()
	if got := file.History.GetLimits(); got != want {
		t.Errorf("the default limits are %+v, want %+v", got, want)
	}
}

func TestTheHistoryKeepsTheLimitsTheFileSets(t *testing.T) {
	cfg, err := openAt(write(t, `{"app": {"history": {"size": 200, "days": 30, "mergeSeconds": 60, "maxNoteSize": 4}}}`))
	if err != nil {
		t.Fatal(err)
	}
	want := historydomain.Limits{Size: 200 << 20, Age: 30 * 24 * time.Hour, MergeWindow: time.Minute, MaxContentSize: 4 << 20}

	if got := cfg.History.GetLimits(); got != want {
		t.Errorf("the limits are %+v, want %+v", got, want)
	}
}

func TestAHistoryLimitOutsideItsBoundsKeepsTheDefault(t *testing.T) {
	cfg, err := openAt(write(t, `{"app": {"history": {"days": -1, "maxNoteSize": 4}}}`))
	if err != nil {
		t.Fatal(err)
	}
	settings.NewCheck(declaredSettings, installedThemes).DropInvalid(&cfg)

	got := cfg.History.GetLimits()
	if got.Age != 0 || got.MaxContentSize != 4<<20 {
		t.Errorf("the limits are %+v, want no age and notes up to 4 MB", got)
	}
	if !hasNotice(cfg.Header.Notices, "history.days") {
		t.Errorf("the notices are %q", cfg.Header.Notices)
	}
}
