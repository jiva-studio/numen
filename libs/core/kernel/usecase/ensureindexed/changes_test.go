package ensureindexed_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/ensureindexed"
)

func isSignaled(line <-chan struct{}) bool {
	select {
	case _, isOpen := <-line:
		return isOpen
	default:
		return false
	}
}

func TestAChangeIsReportedToEverySubscriber(t *testing.T) {
	changes := &ensureindexed.Changes{}
	first, stopFirst := changes.Subscribe()
	defer stopFirst()
	second, stopSecond := changes.Subscribe()
	defer stopSecond()

	changes.ReportChange()

	if !isSignaled(first) || !isSignaled(second) {
		t.Fatal("a subscriber was not told of the change")
	}
}

func TestChangesNotReceivedYetAreMergedIntoOne(t *testing.T) {
	changes := &ensureindexed.Changes{}
	line, stop := changes.Subscribe()
	defer stop()

	changes.ReportChange()
	changes.ReportChange()

	if !isSignaled(line) || isSignaled(line) {
		t.Fatal("two changes not received yet were not one signal")
	}
}

func TestAStoppedSubscriptionIsClosedAndReceivesNoChange(t *testing.T) {
	changes := &ensureindexed.Changes{}
	line, stop := changes.Subscribe()
	kept, stopKept := changes.Subscribe()
	defer stopKept()

	stop()
	stop()
	changes.ReportChange()

	select {
	case _, isOpen := <-line:
		if isOpen {
			t.Error("the stopped subscription received a change")
		}
	default:
		t.Error("the stopped subscription is open")
	}
	if !isSignaled(kept) {
		t.Error("the subscription that was kept was not told of the change")
	}
}
