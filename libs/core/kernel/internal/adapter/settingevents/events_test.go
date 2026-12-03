package settingevents_test

import (
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/settingevents"
)

func join(events *settingevents.Events, values settings.Values) (<-chan []settings.Setting, func()) {
	changes, leave, isFirst := events.Join()
	if isFirst {
		events.Start(values, func() {})
	}
	return changes, leave
}

func receive(t *testing.T, changes <-chan []settings.Setting) []settings.Setting {
	t.Helper()
	select {
	case batch := <-changes:
		return batch
	case <-time.After(2 * time.Second):
		t.Fatal("no batch arrived")
		return nil
	}
}

func TestPublishDeliversOnlyTheSettingsWhoseValueDiffers(t *testing.T) {
	events := settingevents.New()
	changes, leave := join(events, settings.Values{"a\x00x": "1", "a\x00y": "2"})
	defer leave()

	events.Publish(settings.Values{"a\x00x": "1", "a\x00y": "3"})

	batch := receive(t, changes)
	if len(batch) != 1 || !slices.Equal(batch[0].Path, []string{"a", "y"}) || batch[0].JSON != "3" {
		t.Errorf("the batch is %v", batch)
	}
}

func TestAReaderThatLeftHasItsChannelClosed(t *testing.T) {
	events := settingevents.New()
	changes, leave := join(events, settings.Values{})

	leave()
	leave()

	select {
	case _, open := <-changes:
		if open {
			t.Error("the channel delivered after the reader left")
		}
	case <-time.After(time.Second):
		t.Error("the channel stayed open")
	}
}

func TestASettingWithNoValueIsReportedAsNull(t *testing.T) {
	events := settingevents.New()
	changes, leave := join(events, settings.Values{"a\x00x": "1"})
	defer leave()

	events.Publish(settings.Values{})

	batch := receive(t, changes)
	if len(batch) != 1 || !slices.Equal(batch[0].Path, []string{"a", "x"}) || batch[0].JSON != "null" {
		t.Errorf("the batch is %v", batch)
	}
}

func TestOnlyTheFirstReaderStartsTheWatchAndTheLastOneStopsIt(t *testing.T) {
	events := settingevents.New()
	stopped := 0
	_, first, isFirst := events.Join()
	if !isFirst {
		t.Fatal("the first reader is not first")
	}
	events.Start(settings.Values{}, func() { stopped++ })
	_, second, isSecondFirst := events.Join()
	if isSecondFirst {
		t.Error("the second reader is first")
	}

	first()
	if stopped != 0 || !events.IsActive() {
		t.Errorf("the watch stopped with a reader left: stopped %d", stopped)
	}
	second()
	if stopped != 1 || events.IsActive() {
		t.Errorf("the watch did not stop after the last reader: stopped %d", stopped)
	}
}
