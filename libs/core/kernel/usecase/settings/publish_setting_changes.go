package settings

import (
	"sync"

	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/port/connectionport"
)

// ChangeBroker keeps the readers of the setting changes and the values they were last told.
type ChangeBroker interface {
	// Join adds a reader. isFirst is true for the first reader, which starts the watch of the file and passes
	// the values and the stop function of the watch to Start.
	Join() (changes <-chan []settingsdomain.Setting, leave func(), isFirst bool)
	Start(values settingsdomain.Values, stop func())
	// IsActive reports whether a reader waits for changes.
	IsActive() bool
	// Publish delivers every setting of now that differs from the values the readers were last told.
	Publish(now settingsdomain.Values)
}

// FileWatcher calls changed after the file at path was saved, and returns the function that ends the watch. A
// failure to watch goes to report.
type FileWatcher interface {
	WatchFile(path string, report func(error), changed func()) (stop func())
}

// PublishSettingChanges tells the readers of the settings which settings changed. A nil broker delivers
// nothing, and neither does a settings file whose path cannot be found: the error goes to report.
type PublishSettingChanges struct {
	mu          sync.Mutex
	broker      ChangeBroker
	watcher     FileWatcher
	detected    connectionport.DetectedConnections
	list        *ListSettingValues
	getPath     func() (string, error)
	addDetected func(settingsdomain.Values)
	report      func(error)
}

// PublishDeps is what PublishSettingChanges needs besides the settings it lists. addDetected adds the
// connections the providers detected to the values read.
type PublishDeps struct {
	Broker      ChangeBroker
	Watcher     FileWatcher
	Detected    connectionport.DetectedConnections
	GetPath     func() (string, error)
	AddDetected func(settingsdomain.Values)
	Report      func(error)
}

// NewPublishSettingChanges returns the use case over list.
func NewPublishSettingChanges(list *ListSettingValues, deps PublishDeps) *PublishSettingChanges {
	return &PublishSettingChanges{
		broker: deps.Broker, watcher: deps.Watcher, detected: deps.Detected, list: list,
		getPath: deps.GetPath, addDetected: deps.AddDetected, report: deps.Report,
	}
}

// Subscribe starts delivering to a new reader. The first reader starts the watch of the file, and a refresh that
// the watch triggers waits until the broker holds the values the first reader read. The returned
// function stops the delivery and closes the channel.
func (u *PublishSettingChanges) Subscribe() (<-chan []settingsdomain.Setting, func()) {
	if u.broker == nil {
		return createClosedChanges()
	}
	path, err := u.getPath()
	if err != nil {
		u.report(err)
		return createClosedChanges()
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	changes, leave, isFirst := u.broker.Join()
	if !isFirst {
		return changes, leave
	}
	stopFile := u.watcher.WatchFile(path, u.report, u.Refresh)
	stopDetected := u.watchDetected()
	stop := func() {
		stopFile()
		stopDetected()
	}
	values, err := u.read()
	if err != nil {
		u.report(err)
		values = u.getInitial()
	}
	u.broker.Start(values, stop)
	return changes, leave
}

func (u *PublishSettingChanges) watchDetected() func() {
	if u.detected == nil {
		return func() {}
	}
	detectedChanges, stopWatch := u.detected.WatchChanges()
	if detectedChanges != nil {
		go func() {
			for range detectedChanges {
				u.Refresh()
			}
		}()
	}
	return stopWatch
}

// Refresh delivers every setting that differs from what the readers were last told. Reading the settings and
// telling the broker are one step: refreshes do not overlap, so the readers get the values in the order they were read.
func (u *PublishSettingChanges) Refresh() {
	if u.broker == nil {
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if !u.broker.IsActive() {
		return
	}
	now, err := u.read()
	if err != nil {
		u.report(err)
		return
	}
	u.broker.Publish(now)
}

func (u *PublishSettingChanges) read() (settingsdomain.Values, error) {
	values, err := u.list.Execute()
	u.addDetected(values)
	return values, err
}

func (u *PublishSettingChanges) getInitial() settingsdomain.Values {
	values, err := u.list.ListDefaults()
	if err != nil {
		u.report(err)
	}
	return values
}

func createClosedChanges() (<-chan []settingsdomain.Setting, func()) {
	closed := make(chan []settingsdomain.Setting)
	close(closed)
	return closed, func() {}
}
