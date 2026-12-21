package history_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/history"
)

// settingsFile is the numen.json the limits are read from, which the test edits.
type settingsFile struct {
	mergeWindow atomic.Int64
	reads       atomic.Int32
}

func (f *settingsFile) ReadLimits() historydomain.Limits {
	f.reads.Add(1)
	return historydomain.Limits{Size: 500 << 20, MergeWindow: time.Duration(f.mergeWindow.Load()), MaxContentSize: 1 << 20}
}

// settingsFeed delivers the changes the test sends.
type settingsFeed struct {
	changes chan []settingsdomain.Setting
}

func (f settingsFeed) Subscribe() (<-chan []settingsdomain.Setting, func()) {
	return f.changes, func() {}
}

func openFollowLimits(t *testing.T) (*history.FollowLimits, *settingsFile, settingsFeed) {
	t.Helper()
	file := &settingsFile{}
	file.mergeWindow.Store(int64(10 * time.Second))
	feed := settingsFeed{changes: make(chan []settingsdomain.Setting)}
	return history.NewFollowLimits(file, feed), file, feed
}

func runFollowLimits(t *testing.T, follow *history.FollowLimits) {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	var running sync.WaitGroup
	t.Cleanup(func() {
		stop()
		running.Wait()
	})
	running.Go(func() { follow.Execute(ctx) })
}

func TestTheLimitsOfTheSettingsApplyWithoutFollowingChanges(t *testing.T) {
	follow, file, _ := openFollowLimits(t)
	file.mergeWindow.Store(int64(time.Minute))

	if got := follow.GetLimits().MergeWindow; got != time.Minute {
		t.Errorf("the merge window is %v, want the minute the settings set", got)
	}
}

func TestAChangedHistorySettingAppliesWithoutARestart(t *testing.T) {
	follow, file, feed := openFollowLimits(t)
	runFollowLimits(t, follow)
	testsupport.WaitFor(t, func() bool { return file.reads.Load() > 0 })

	file.mergeWindow.Store(int64(time.Minute))
	feed.changes <- []settingsdomain.Setting{{Path: []string{"app", "history", "mergeSeconds"}, JSON: "60"}}

	testsupport.WaitFor(t, func() bool { return follow.GetLimits().MergeWindow == time.Minute })
}

func TestAChangeOfAnotherSettingKeepsTheLimits(t *testing.T) {
	follow, file, feed := openFollowLimits(t)
	runFollowLimits(t, follow)
	testsupport.WaitFor(t, func() bool { return file.reads.Load() > 0 })
	reads := file.reads.Load()

	feed.changes <- []settingsdomain.Setting{{Path: []string{"app", "appearance", "theme"}, JSON: `"preset:numen"`}}
	feed.changes <- []settingsdomain.Setting{{Path: []string{"app", "history", "days"}, JSON: "30"}}

	testsupport.WaitFor(t, func() bool { return file.reads.Load() > reads })
	if got := file.reads.Load(); got != reads+1 {
		t.Errorf("the settings were read %d times after a change of the theme and one of the history, want once", got-reads)
	}
}
