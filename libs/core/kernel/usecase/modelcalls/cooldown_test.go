package modelcalls_test

import (
	"testing"
	"time"

	connectiondomain "github.com/jiva-studio/numen/libs/core/kernel/domain/connection"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/modelcalls/modelcalltest"
)

func callsToFirst(s *setup) int { return len(s.world.Provider.ListCallsTo(addressOne)) }

func TestARowSetAsideIsSkippedFor60SecondsWhenTheServiceGaveNoWait(t *testing.T) {
	s := newSetup(t, modelcalltest.CompleteOperation)
	s.world.Provider.Fail(addressOne, tryNext(connectiondomain.FailureReasonRateLimited, 0))
	s.attempt(t)

	s.world.Clock.Advance(59 * time.Second)
	s.attempt(t)
	if got := callsToFirst(s); got != 1 {
		t.Fatalf("the first row was called %d times within 59 s, want 1", got)
	}

	s.world.Clock.Advance(2 * time.Second)
	s.attempt(t)
	if got := callsToFirst(s); got != 2 {
		t.Errorf("the first row was called %d times after 61 s, want 2", got)
	}
}

func TestARejectedKeyOrAPaymentRequiredLastsUntilTheConnectionIsEdited(t *testing.T) {
	for _, reason := range []connectiondomain.FailureReason{connectiondomain.FailureReasonRejectedKey, connectiondomain.FailureReasonPaymentRequired} {
		s := newSetup(t, modelcalltest.CompleteOperation)
		s.world.Provider.Fail(addressOne, tryNext(reason, 0))
		s.attempt(t)

		s.world.Clock.Advance(30 * 24 * time.Hour)
		s.attempt(t)
		if got := callsToFirst(s); got != 1 {
			t.Fatalf("%v: the first row was called %d times a month later, want 1", reason, got)
		}

		s.world.Edit(t, s.one, "First, new key")
		result, err := s.complete(t)
		if err != nil || result.Text != "answer from "+addressOne {
			t.Errorf("%v: after the edit: %v, %v", reason, result, err)
		}
	}
}

func TestACooldownIsTrackedPerConnection(t *testing.T) {
	s := newSetup(t, modelcalltest.CompleteOperation)
	s.world.Provider.Fail(addressOne, tryNext(connectiondomain.FailureReasonRateLimited, 0))
	s.attempt(t)

	s.world.Provider.Fail(addressTwo, tryNext(connectiondomain.FailureReasonRateLimited, 0))
	_, err := s.complete(t)

	if err == nil || err.Error() != "First: rate limited; Second: rate limited" {
		t.Errorf("err = %v", err)
	}
	if got := len(s.world.Provider.ListCallsTo(addressTwo)); got != 2 {
		t.Errorf("the second row was called %d times, want 2", got)
	}
}

func TestACooldownIsSharedByEveryPluginThatUsesTheConnection(t *testing.T) {
	s := newSetup(t, modelcalltest.CompleteOperation)
	s.world.Rows.Set("md.example.other-consumer", modelcalltest.CompleteOperation, modelcalltest.CreateRow(s.one, "m"))
	s.world.Provider.Fail(addressOne, tryNext(connectiondomain.FailureReasonPaymentRequired, 0))
	s.attempt(t)

	_, err := s.callAs(t.Context(), "md.example.other-consumer", modelcalltest.CompleteOperation)

	if err == nil || err.Error() != "First: payment required" {
		t.Errorf("err = %v", err)
	}
	if got := callsToFirst(s); got != 1 {
		t.Errorf("the first row was called %d times, want 1", got)
	}
}

func TestAnUnavailableServiceIsTriedOnceMoreBeforeTheRowIsSetAside(t *testing.T) {
	s := newSetup(t, modelcalltest.CompleteOperation)
	s.world.Provider.Fail(addressOne, tryNext(connectiondomain.FailureReasonUnavailable, 0))

	result, err := s.complete(t)

	if err != nil || result.Text != "answer from "+addressOne || callsToFirst(s) != 2 {
		t.Errorf("Complete = %v, %v after %d calls, want the retry to answer", result, err, callsToFirst(s))
	}
	if got := s.world.Notices.List(); len(got) != 0 {
		t.Errorf("notices = %v after a retry that answered", got)
	}
}

func TestAServiceUnavailableTwiceSetsTheRowAside(t *testing.T) {
	s := newSetup(t, modelcalltest.CompleteOperation)
	s.world.Provider.Fail(addressOne, tryNext(connectiondomain.FailureReasonUnavailable, 0), tryNext(connectiondomain.FailureReasonUnavailable, 0))

	result, err := s.complete(t)

	if err != nil || result.Text != "answer from "+addressTwo || callsToFirst(s) != 2 {
		t.Errorf("Complete = %v, %v after %d calls, want two tries and then the next row", result, err, callsToFirst(s))
	}
}

func TestAReasonOtherThanAnUnavailableServiceIsNotRetried(t *testing.T) {
	for _, reason := range []connectiondomain.FailureReason{
		connectiondomain.FailureReasonRejectedKey, connectiondomain.FailureReasonPaymentRequired,
		connectiondomain.FailureReasonRateLimited,
	} {
		s := newSetup(t, modelcalltest.CompleteOperation)
		s.world.Provider.FailAlways(addressOne, tryNext(reason, 0))

		s.attempt(t)

		if got := callsToFirst(s); got != 1 {
			t.Errorf("%v: the first row was called %d times, want 1", reason, got)
		}
	}
}

func TestARowSetAsideAfterARetryStartsItsCooldown(t *testing.T) {
	s := newSetup(t, modelcalltest.CompleteOperation)
	s.world.Provider.FailAlways(addressOne, tryNext(connectiondomain.FailureReasonUnavailable, 0))
	s.attempt(t)

	s.attempt(t)

	if got := callsToFirst(s); got != 2 {
		t.Errorf("the first row was called %d times, want 2 (one call and its retry)", got)
	}
}

func TestAnUnavailableConnectionIsAskedAgainWhenThePluginHasNoOther(t *testing.T) {
	s := newSetup(t, modelcalltest.CompleteOperation)
	s.world.Rows.Set(consumerID, modelcalltest.CompleteOperation, modelcalltest.CreateRow(s.one, "m"))
	s.world.Provider.Fail(addressOne, tryNext(connectiondomain.FailureReasonUnavailable, 0), tryNext(connectiondomain.FailureReasonUnavailable, 0))
	if _, err := s.complete(t); err == nil || err.Error() != "First: unavailable" {
		t.Fatalf("err = %v, want the connection unavailable", err)
	}

	result, err := s.complete(t)

	if err != nil || result.Text != "answer from "+addressOne {
		t.Errorf("Complete = %v, %v, want the connection asked again at once", result, err)
	}
}

func TestAnUnavailableConnectionIsAskedAfterEveryOtherRowFailed(t *testing.T) {
	s := newSetup(t, modelcalltest.CompleteOperation)
	s.world.Provider.Fail(addressOne, tryNext(connectiondomain.FailureReasonUnavailable, 0), tryNext(connectiondomain.FailureReasonUnavailable, 0))
	s.attempt(t)
	s.world.Provider.FailAlways(addressTwo, tryNext(connectiondomain.FailureReasonRateLimited, 0))

	result, err := s.complete(t)

	if err != nil || result.Text != "answer from "+addressOne {
		t.Errorf("Complete = %v, %v, want the first connection asked after the second failed", result, err)
	}
	if got := len(s.world.Provider.ListCallsTo(addressTwo)); got != 2 {
		t.Errorf("the second row was called %d times, want 2", got)
	}
}

func TestAConnectionOfTwoRowsThatIsStillUnavailableIsAskedForOneOfThem(t *testing.T) {
	s := newSetup(t, modelcalltest.CompleteOperation)
	s.world.Rows.Set(consumerID, modelcalltest.CompleteOperation, modelcalltest.CreateRow(s.one, "m"), modelcalltest.CreateRow(s.one, "n"))
	s.world.Provider.FailAlways(addressOne, tryNext(connectiondomain.FailureReasonUnavailable, 0))

	for call := 1; call <= 2; call++ {
		_, err := s.complete(t)

		if err == nil || err.Error() != "First: unavailable; First: unavailable" {
			t.Errorf("err = %v, want both rows unavailable", err)
		}
		if got := callsToFirst(s); got != 2*call {
			t.Errorf("the connection was called %d times after %d calls, want one try and its retry for each", got, call)
		}
	}
}
