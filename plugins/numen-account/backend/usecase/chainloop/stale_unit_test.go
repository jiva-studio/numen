package chainloop

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
)

// staleAfter names a longer chain of the server from the round after the one given.
type staleAfter struct {
	publish *fakeCourier
	round   int
	length  uint32
}

func (s staleAfter) GetStaleChainLength() uint32 {
	if s.publish.calls > s.round {
		return s.length
	}
	return 0
}

func TestLoop_AdoptsAtOnceWhenTheCoreNamesALongerChainOfTheServer(t *testing.T) {
	t.Parallel()
	publish, adopt := &fakeCourier{}, &fakeCourier{}

	err := NewLoop(Deps{
		Publish: publish, Stale: staleAfter{publish: publish, round: 2, length: 9}, Adopt: adopt, Clock: &fakeClock{stopAt: 5},
		Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: &fakeHealth{},
	}).Execute(t.Context())
	if !errors.Is(err, errFakeWaitStop) {
		t.Fatalf("err = %v, want %v", err, errFakeWaitStop)
	}

	if adopt.calls != 2 {
		t.Errorf("adopt ran %d times in 5 rounds, want 2: at the start and once for the longer chain", adopt.calls)
	}
}

func TestLoop_AdoptsAgainAfterEachSignIn(t *testing.T) {
	t.Parallel()
	publish, adopt, signIns := &fakeCourier{}, &fakeCourier{}, newCountedSignIns()
	publish.failOn = func(call int) error {
		if call == 2 {
			signIns.signIn()
		}
		return nil
	}

	err := NewLoop(Deps{
		Publish: publish, Stale: noStale{}, Adopt: adopt, Clock: &fakeClock{stopAt: 4}, Jitter: stubJitter{}, SignIns: signIns, Health: &fakeHealth{},
	}).Execute(t.Context())
	if !errors.Is(err, errFakeWaitStop) {
		t.Fatalf("err = %v, want %v", err, errFakeWaitStop)
	}

	if adopt.calls != 2 {
		t.Errorf("adopt ran %d times in 4 rounds, want 2: at the start and after the sign-in", adopt.calls)
	}
}

func TestLoop_WaitsForAnIdentityOrTheChoiceWithoutAFailure(t *testing.T) {
	t.Parallel()
	for _, missing := range []error{session.ErrNoIdentity, session.ErrNotChosen} {
		health := &fakeHealth{}
		publish := &fakeCourier{failOn: func(int) error { return missing }}
		adopt := &fakeCourier{failOn: func(int) error { return missing }}

		err := NewLoop(Deps{
			Publish: publish, Stale: noStale{}, Adopt: adopt, Clock: &fakeClock{stopAt: 3}, Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: health,
		}).Execute(t.Context())

		if !errors.Is(err, errFakeWaitStop) || errors.Is(err, missing) {
			t.Fatalf("%v: err = %v, want only the end of the wait", missing, err)
		}
		if len(health.reported) != 0 || adopt.calls != 3 {
			t.Errorf("%v: reported %v and adopted %d times, want no failure and an adopt each round", missing, health.reported, adopt.calls)
		}
	}
}

func TestLoop_AdoptsAtOnceWhenTheCoreNamesALongerChainOfOneDevice(t *testing.T) {
	t.Parallel()
	publish, adopt := &fakeCourier{}, &fakeCourier{}

	err := NewLoop(Deps{
		Publish: publish, Stale: staleAfter{publish: publish, round: 2, length: 1}, Adopt: adopt, Clock: &fakeClock{stopAt: 5},
		Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: &fakeHealth{},
	}).Execute(t.Context())
	if !errors.Is(err, errFakeWaitStop) {
		t.Fatalf("err = %v, want %v", err, errFakeWaitStop)
	}

	if adopt.calls != 2 {
		t.Errorf("adopt ran %d times in 5 rounds, want 2: at the start and once for the longer chain", adopt.calls)
	}
}

// staleUntil names a longer chain of the server in the rounds before the one given, and none after.
type staleUntil struct {
	publish *fakeCourier
	round   int
	length  uint32
}

func (s staleUntil) GetStaleChainLength() uint32 {
	if s.publish.calls < s.round {
		return s.length
	}
	return 0
}

func TestLoop_AdoptsNoMoreOnceTheCoreNamesNoLongerChain(t *testing.T) {
	t.Parallel()
	publish, adopt := &fakeCourier{}, &fakeCourier{}

	err := NewLoop(Deps{
		Publish: publish, Stale: staleUntil{publish: publish, round: 3, length: 9}, Adopt: adopt, Clock: &fakeClock{stopAt: 5},
		Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: &fakeHealth{},
	}).Execute(t.Context())
	if !errors.Is(err, errFakeWaitStop) {
		t.Fatalf("err = %v, want %v", err, errFakeWaitStop)
	}

	if adopt.calls != 1 {
		t.Errorf("adopt ran %d times in 5 rounds, want 1: the longer chain was named from the start", adopt.calls)
	}
}
