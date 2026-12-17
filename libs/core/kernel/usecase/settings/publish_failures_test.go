package settings_test

import (
	"errors"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/port/connectionport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
)

// detectedFeed is the connections the providers detected, reduced to the signal of a change and the end of its watch.
type detectedFeed struct {
	connectionport.DetectedConnections
	changes chan struct{}
	stopped int
}

func (d *detectedFeed) WatchChanges() (<-chan struct{}, func()) {
	return d.changes, func() {
		d.stopped++
		close(d.changes)
	}
}

type feedScene struct {
	file     *memoryFile
	broker   *changeBroker
	watcher  *countingWatcher
	detected *detectedFeed
	reported []error
	deps     settings.PublishDeps
}

func newFeedScene() *feedScene {
	s := &feedScene{
		file:     &memoryFile{current: stored{values: map[string]any{themeKey: "a"}}},
		broker:   newChangeBroker(),
		watcher:  &countingWatcher{},
		detected: &detectedFeed{changes: make(chan struct{})},
	}
	s.deps = settings.PublishDeps{
		Broker: s.broker, Watcher: s.watcher, Detected: s.detected,
		GetPath:     func() (string, error) { return "settings.json", nil },
		AddDetected: func(settingsdomain.Values) {},
		Report:      func(err error) { s.reported = append(s.reported, err) },
	}
	return s
}

func (s *feedScene) setTheme(theme string) {
	s.file.mu.Lock()
	defer s.file.mu.Unlock()
	s.file.current = stored{values: map[string]any{themeKey: theme}}
}

func (s *feedScene) newFeed(defaults settings.Defaults) *settings.PublishSettingChanges {
	if defaults == nil {
		defaults = s.file.GetDefaults
	}
	list := settings.NewListSettingValues(jsonCodec{}, s.file.ReadChecked, defaults, appDeclarations{{Key: "appearance.theme"}}, pluginInfos{})
	return settings.NewPublishSettingChanges(list, s.deps)
}

func isClosed(changes <-chan []settingsdomain.Setting) bool {
	select {
	case _, isOpen := <-changes:
		return !isOpen
	default:
		return false
	}
}

func TestAFeedWithNoBrokerDeliversNothing(t *testing.T) {
	s := newFeedScene()
	s.deps.Broker = nil
	feed := s.newFeed(nil)

	changes, leave := feed.Subscribe()
	feed.Refresh()
	leave()

	if !isClosed(changes) || s.watcher.started.Load() != 0 {
		t.Errorf("the changes are open or a watch started (%d)", s.watcher.started.Load())
	}
}

func TestARefreshWithNoReaderReadsNothing(t *testing.T) {
	s := newFeedScene()
	s.file.failure = errRead

	s.newFeed(nil).Refresh()

	if len(s.reported) != 0 {
		t.Errorf("the reports are %v, want none: no reader asked for the file", s.reported)
	}
}

func TestAFeedWhoseFileCannotBeFoundReportsItAndDeliversNothing(t *testing.T) {
	s := newFeedScene()
	s.deps.GetPath = func() (string, error) { return "", errRead }

	changes, leave := s.newFeed(nil).Subscribe()
	leave()

	if !isClosed(changes) || s.watcher.started.Load() != 0 {
		t.Errorf("the changes are open or a watch started (%d)", s.watcher.started.Load())
	}
	if len(s.reported) != 1 || !errors.Is(s.reported[0], errRead) {
		t.Errorf("the reports are %v, want the missing path", s.reported)
	}
}

func TestTheSecondReaderStartsNoWatchAndTheLastOneStopsBoth(t *testing.T) {
	s := newFeedScene()
	feed := s.newFeed(nil)

	_, leaveFirst := feed.Subscribe()
	_, leaveSecond := feed.Subscribe()
	leaveFirst()
	leaveSecond()

	if s.watcher.started.Load() != 1 || s.watcher.stopped.Load() != 1 || s.detected.stopped != 1 {
		t.Errorf("file watches started %d and stopped %d, detected watches stopped %d, want 1 each",
			s.watcher.started.Load(), s.watcher.stopped.Load(), s.detected.stopped)
	}
}

func TestTheDetectedConnectionsAreAddedToTheValuesRead(t *testing.T) {
	s := newFeedScene()
	s.deps.AddDetected = func(values settingsdomain.Values) { values["connections"] = `[{"id":"local"}]` }

	_, leave := s.newFeed(nil).Subscribe()
	defer leave()

	if got := s.broker.values["connections"]; got != `[{"id":"local"}]` {
		t.Errorf("the connections are %q, want the detected one", got)
	}
}

func TestAFileThatCannotBeReadAtTheStartBeginsFromTheDefaults(t *testing.T) {
	s := newFeedScene()
	s.file.failure = errRead
	feed := s.newFeed(func() settings.StoredSettings { return stored{values: map[string]any{themeKey: "default"}} })

	changes, leave := feed.Subscribe()
	defer leave()

	if got := s.broker.values[key("app", "appearance", "theme")]; got != `"default"` {
		t.Errorf("the broker started with the theme %q, want the default", got)
	}
	if len(s.reported) != 1 || !errors.Is(s.reported[0], errRead) {
		t.Errorf("the reports are %v, want the unreadable file", s.reported)
	}
	s.file.failure = nil
	s.watcher.save()
	waitForTheme(t, changes, `"a"`)
}

func TestDefaultsThatCannotBeListedAreReported(t *testing.T) {
	s := newFeedScene()
	s.file.failure = errRead
	feed := s.newFeed(func() settings.StoredSettings { return connectionsUnreadable{stored{values: map[string]any{}}} })

	_, leave := feed.Subscribe()
	defer leave()

	if len(s.reported) != 2 || s.broker.values == nil {
		t.Errorf("the reports are %v and the broker holds %v, want both failures and the defaults", s.reported, s.broker.values)
	}
}

func TestARefreshOfAFileThatCannotBeReadIsReportedAndDeliversNothing(t *testing.T) {
	s := newFeedScene()
	changes, leave := s.newFeed(nil).Subscribe()
	defer leave()
	s.setTheme("b")
	s.file.failure = errRead

	s.watcher.save()

	if len(s.reported) != 1 || !errors.Is(s.reported[0], errRead) {
		t.Errorf("the reports are %v, want the unreadable file", s.reported)
	}
	select {
	case batch := <-changes:
		t.Errorf("the reader got %v", batch)
	default:
	}
}

func TestEveryChangeOfTheDetectedConnectionsRefreshesTheReaders(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newFeedScene()
		changes, leave := s.newFeed(nil).Subscribe()
		defer leave()

		for _, theme := range []string{"b", "c"} {
			s.setTheme(theme)
			s.detected.changes <- struct{}{}
			synctest.Wait()

			select {
			case batch := <-changes:
				if len(batch) != 1 || batch[0].JSON != `"`+theme+`"` {
					t.Errorf("the batch is %v, want the theme %s", batch, theme)
				}
			default:
				t.Errorf("the reader got no change to the theme %s", theme)
			}
		}
	})
}

// The last reader to leave returns after the refresh that a change of the detected connections started has
// ended, so nothing reads the settings after the readers left.
func TestLeavingWaitsForTheRefreshOfTheDetectedConnections(t *testing.T) {
	file := &themeFile{memoryFile: &memoryFile{}, theme: "a"}
	detected := &detectedFeed{changes: make(chan struct{})}
	list := settings.NewListSettingValues(jsonCodec{}, file.ReadChecked, file.GetDefaults, appDeclarations{{Key: "appearance.theme"}}, pluginInfos{})
	feed := settings.NewPublishSettingChanges(list, settings.PublishDeps{
		Broker: newChangeBroker(), Watcher: &countingWatcher{}, Detected: detected,
		GetPath: func() (string, error) { return "settings.json", nil }, AddDetected: func(settingsdomain.Values) {}, Report: func(error) {},
	})
	_, leave := feed.Subscribe()
	entered, release := make(chan struct{}), make(chan struct{})
	var read atomic.Bool
	file.fileMu.Lock()
	file.onRead = func() {
		close(entered)
		<-release
		read.Store(true)
	}
	file.fileMu.Unlock()
	detected.changes <- struct{}{}
	<-entered

	left := make(chan bool)
	go func() {
		leave()
		left <- read.Load()
	}()
	waitForLeaveWaiting(t)
	close(release)

	if !<-left {
		t.Error("the reader left while a refresh read the settings")
	}
}

// waitForLeaveWaiting returns once the end of the watch of the detected connections waits for the refresh it
// started. A wait on a channel marks nothing a test can receive, so the stacks of the goroutines are read.
func waitForLeaveWaiting(t *testing.T) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for !isLeaveWaiting() {
		select {
		case <-ticker.C:
		case <-deadline:
			t.Fatal("leaving did not wait for the refresh of the detected connections")
		}
	}
}

func isLeaveWaiting() bool {
	stacks := make([]byte, 1<<20)
	stacks = stacks[:runtime.Stack(stacks, true)]
	for one := range strings.SplitSeq(string(stacks), "\n\n") {
		header, frames, _ := strings.Cut(one, "\n")
		if strings.Contains(header, "[chan receive") && strings.HasPrefix(frames, "github.com/jiva-studio/numen/libs/core/kernel/usecase/settings.(*PublishSettingChanges).watchDetected.func2(") {
			return true
		}
	}
	return false
}
