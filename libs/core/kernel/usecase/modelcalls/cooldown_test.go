package modelcalls_test

import (
	"errors"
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

func TestTheNextCallRetriesAModelDownloadAfterTheOtherRowAnswered(t *testing.T) {
	s := newSetup(t, modelcalltest.CompleteOperation)
	s.world.Provider.Fail(addressOne, tryNext(connectiondomain.FailureReasonModelDownloadNetwork, 0))
	first, err := s.complete(t)
	if err != nil || first.Text != "answer from "+addressTwo || callsToFirst(s) != 1 {
		t.Fatalf("first call = %v, %v after %d calls to the first row", first, err, callsToFirst(s))
	}
	second, err := s.complete(t)
	if err != nil || second.Text != "answer from "+addressOne || callsToFirst(s) != 2 {
		t.Errorf("second call = %v, %v after %d calls to the first row", second, err, callsToFirst(s))
	}
}

func TestTheFirstRowIsTriedAgainOnEveryCallUntilItRecovers(t *testing.T) {
	s := newSetup(t, modelcalltest.CompleteOperation)
	unavailable := tryNext(connectiondomain.FailureReasonUnavailable, 0)
	s.world.Provider.Fail(addressOne, unavailable, unavailable, unavailable, unavailable)
	for range 2 {
		result, err := s.complete(t)
		if err != nil || result.Text != "answer from "+addressTwo {
			t.Fatalf("Complete = %v, %v, want the second row", result, err)
		}
	}
	if got := callsToFirst(s); got != 4 {
		t.Errorf("the first row was called %d times, want one call and one retry for each request", got)
	}
	if got := s.world.Notices.List(); len(got) != 1 {
		t.Errorf("notices = %v, want one during the failure", got)
	}

	result, err := s.complete(t)
	if err != nil || result.Text != "answer from "+addressOne {
		t.Fatalf("Complete = %v, %v, want the first row as soon as it recovers", result, err)
	}
	s.world.Provider.Fail(addressOne, unavailable, unavailable)
	s.attempt(t)
	if got := s.world.Notices.List(); len(got) != 2 {
		t.Errorf("notices = %v, want another notice after the recovery", got)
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

func TestAnUnavailableConnectionKeepsTheWaitEvenWhenEveryOtherRowFails(t *testing.T) {
	s := newSetup(t, modelcalltest.CompleteOperation)
	s.world.Provider.Fail(addressOne, tryNext(connectiondomain.FailureReasonUnavailable, 5*time.Second))
	s.attempt(t)
	s.world.Provider.FailAlways(addressTwo, tryNext(connectiondomain.FailureReasonRateLimited, 0))
	s.world.Clock.Advance(time.Second)

	_, err := s.complete(t)

	var failed *connectiondomain.AllFailedError
	if !errors.As(err, &failed) || len(failed.Failures) != 2 || failed.Failures[0].RetryAfter != 4*time.Second {
		t.Fatalf("err = %v, want the remaining wait of the first row and the failure of the second", err)
	}
	if got := callsToFirst(s); got != 1 {
		t.Fatalf("the first row was called %d times, want one call before the wait ends", got)
	}
	s.world.Clock.Advance(4 * time.Second)
	result, err := s.complete(t)
	if err != nil || result.Text != "answer from "+addressOne {
		t.Errorf("Complete = %v, %v, want the first connection after its wait", result, err)
	}
}
