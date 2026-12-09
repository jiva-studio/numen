package signincount_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/session/signincount"
)

func isClosed(done <-chan struct{}) bool {
	select {
	case <-done:
		return true
	default:
		return false
	}
}

func TestCount_ClosesTheChannelOfACountOnceMoreSignInsSucceeded(t *testing.T) {
	t.Parallel()
	count := signincount.NewCount()
	before := count.WatchSignIn(0)

	count.AddSignIn()

	if !isClosed(before) || count.CountSignIns() != 1 {
		t.Errorf("after one sign-in the channel of 0 is closed: %v, count = %d, want closed and 1", isClosed(before), count.CountSignIns())
	}
	if !isClosed(count.WatchSignIn(0)) {
		t.Error("the channel of 0 taken after a sign-in is open, want it closed: one sign-in is past it")
	}
	if isClosed(count.WatchSignIn(1)) {
		t.Error("the channel of 1 is closed before a second sign-in")
	}
}
