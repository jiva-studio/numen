package settings_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
)

func TestEverySubscriberOfThePluginChangesIsSignaled(t *testing.T) {
	var changes settings.PluginChanges
	first, endFirst := changes.Subscribe()
	second, endSecond := changes.Subscribe()
	defer endSecond()

	changes.Signal()

	for name, signals := range map[string]<-chan struct{}{"first": first, "second": second} {
		select {
		case <-signals:
		default:
			t.Errorf("the %s subscriber got no signal", name)
		}
	}
	endFirst()
	changes.Signal()
	select {
	case <-second:
	default:
		t.Error("the second subscriber got no signal after the first ended")
	}
}

func TestSignalsBeforeASubscriberReadsArriveAsOne(t *testing.T) {
	var changes settings.PluginChanges
	signals, end := changes.Subscribe()
	defer end()

	changes.Signal()
	changes.Signal()

	<-signals
	select {
	case <-signals:
		t.Error("the subscriber got a second signal for the same wait")
	default:
	}
}
