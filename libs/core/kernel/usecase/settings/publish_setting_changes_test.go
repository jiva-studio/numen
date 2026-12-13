package settings_test

import (
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
)

const themeKey = "app.appearance.theme"

// themeFile is a settings file with one setting. Each read answers the theme as it is when the read starts, and
// then waits for onRead, so a test can change the file while a read is under way.
type themeFile struct {
	*memoryFile
	fileMu sync.Mutex
	theme  string
	onRead func()
}

func (f *themeFile) setTheme(theme string) {
	f.fileMu.Lock()
	defer f.fileMu.Unlock()
	f.theme = theme
}

func (f *themeFile) ReadChecked() (settings.StoredSettings, error) {
	f.fileMu.Lock()
	read := stored{values: map[string]any{themeKey: f.theme}}
	onRead := f.onRead
	f.fileMu.Unlock()
	if onRead != nil {
		onRead()
	}
	return read, nil
}

// changeBroker keeps the values the readers were last told, as the broker of the kernel does, and records
// the watches that run.
type changeBroker struct {
	mu      sync.Mutex
	readers map[chan []settingsdomain.Setting]struct{}
	values  settingsdomain.Values
	stop    func()
}

func newChangeBroker() *changeBroker {
	return &changeBroker{readers: map[chan []settingsdomain.Setting]struct{}{}}
}

func (b *changeBroker) Join() (<-chan []settingsdomain.Setting, func(), bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	reader := make(chan []settingsdomain.Setting, 16)
	isFirst := len(b.readers) == 0
	b.readers[reader] = struct{}{}
	return reader, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		delete(b.readers, reader)
		if len(b.readers) == 0 && b.stop != nil {
			b.stop()
			b.stop, b.values = nil, nil
		}
	}, isFirst
}

func (b *changeBroker) Start(values settingsdomain.Values, stop func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.readers) == 0 {
		stop()
		return
	}
	b.values, b.stop = values, stop
}

func (b *changeBroker) IsActive() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.values != nil
}

func (b *changeBroker) Publish(now settingsdomain.Values) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.values == nil {
		return
	}
	var batch []settingsdomain.Setting
	for key, after := range now {
		if b.values[key] != after {
			batch = append(batch, settingsdomain.Setting{Path: settingsdomain.SplitPath(key), JSON: after})
		}
	}
	b.values = now
	if len(batch) == 0 {
		return
	}
	for reader := range b.readers {
		reader <- batch
	}
}

// countingWatcher counts the watches that were started and stopped, and keeps the function the file calls on a save.
type countingWatcher struct {
	started, stopped atomic.Int32
	mu               sync.Mutex
	changed          func()
}

func (w *countingWatcher) WatchFile(_ string, _ func(error), changed func()) func() {
	w.started.Add(1)
	w.mu.Lock()
	w.changed = changed
	w.mu.Unlock()
	return func() { w.stopped.Add(1) }
}

func (w *countingWatcher) save() {
	w.mu.Lock()
	changed := w.changed
	w.mu.Unlock()
	changed()
}

func newThemeFeed(file *themeFile, broker *changeBroker, watcher *countingWatcher) *settings.PublishSettingChanges {
	list := settings.NewListSettingValues(jsonCodec{}, file.ReadChecked, file.GetDefaults, appDeclarations{{Key: "appearance.theme"}}, pluginInfos{})
	return settings.NewPublishSettingChanges(list, settings.PublishDeps{
		Broker: broker, Watcher: watcher, GetPath: func() (string, error) { return "settings.json", nil },
		AddDetected: func(settingsdomain.Values) {}, Report: func(error) {},
	})
}

func waitForTheme(t *testing.T, changes <-chan []settingsdomain.Setting, want string) {
	t.Helper()
	select {
	case batch := <-changes:
		if len(batch) != 1 || batch[0].JSON != want {
			t.Fatalf("batch = %v, want the theme %s", batch, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("the reader got no change to the theme %s", want)
	}
}

// waitForWaitingRefresh returns once a goroutine waits in Refresh for the lock a subscription holds. A wait on a lock
// marks nothing a test can receive, so the stacks of the goroutines are read.
func waitForWaitingRefresh(t *testing.T) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for !isRefreshWaiting() {
		select {
		case <-ticker.C:
		case <-deadline:
			t.Fatal("no refresh waited for the lock of the subscription")
		}
	}
}

func isRefreshWaiting() bool {
	stacks := make([]byte, 1<<20)
	stacks = stacks[:runtime.Stack(stacks, true)]
	for _, one := range strings.Split(string(stacks), "\n\n") {
		if strings.Contains(one, "(*PublishSettingChanges).Refresh") && strings.Contains(one, "Mutex).lockSlow") {
			return true
		}
	}
	return false
}

// Two refreshes that overlap read and publish one after the other, so a reader is never told an older value after
// a newer one.
func TestRefreshesDoNotOverlap(t *testing.T) {
	file := &themeFile{memoryFile: &memoryFile{}, theme: "a"}
	broker, watcher := newChangeBroker(), &countingWatcher{}
	feed := newThemeFeed(file, broker, watcher)
	changes, leave := feed.Subscribe()
	defer leave()

	var reading, longest atomic.Int32
	entered, release := make(chan struct{}, 2), make(chan struct{})
	file.onRead = func() {
		now := reading.Add(1)
		for longest.Load() < now {
			longest.Store(now)
		}
		entered <- struct{}{}
		<-release
		reading.Add(-1)
	}
	file.setTheme("b")
	var done sync.WaitGroup
	for range 2 {
		done.Go(feed.Refresh)
	}
	<-entered
	select {
	case <-entered:
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	done.Wait()

	if got := longest.Load(); got != 1 {
		t.Errorf("%d refreshes read the settings at once, want 1", got)
	}
	waitForTheme(t, changes, `"b"`)
}

// A save that happens after the first reader read the file and before the broker started is delivered once the
// broker holds the values that were read.
func TestASaveBetweenTheFirstReadAndTheStartIsDelivered(t *testing.T) {
	file := &themeFile{memoryFile: &memoryFile{}, theme: "a"}
	broker, watcher := newChangeBroker(), &countingWatcher{}
	feed := newThemeFeed(file, broker, watcher)
	read, release := make(chan struct{}), make(chan struct{})
	file.onRead = func() { close(read); <-release }
	var changes <-chan []settingsdomain.Setting
	subscribed := make(chan struct{})
	go func() {
		var leave func()
		changes, leave = feed.Subscribe()
		defer leave()
		close(subscribed)
		<-release
	}()

	<-read
	file.setTheme("b")
	file.onRead = nil
	saved := make(chan struct{})
	go func() { watcher.save(); close(saved) }()
	waitForWaitingRefresh(t)
	release <- struct{}{}
	<-subscribed
	<-saved

	waitForTheme(t, changes, `"b"`)
	close(release)
}

// Readers that subscribe and unsubscribe at the same time stop every watch they started.
func TestConcurrentSubscribesStopEveryWatchTheyStart(t *testing.T) {
	file := &themeFile{memoryFile: &memoryFile{}, theme: "a"}
	broker, watcher := newChangeBroker(), &countingWatcher{}
	feed := newThemeFeed(file, broker, watcher)

	var done sync.WaitGroup
	for range 32 {
		done.Go(func() {
			_, leave := feed.Subscribe()
			leave()
		})
	}
	done.Wait()

	if started, stopped := watcher.started.Load(), watcher.stopped.Load(); started != stopped {
		t.Errorf("%d watches started, %d stopped", started, stopped)
	}
}
