package chainloop

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
)

func TestLoop_RaisesNoItemAndKeepsTheIntervalWhileNumenSyncIsNotChosen(t *testing.T) {
	t.Parallel()
	notChosen := func(int) error { return fmt.Errorf("publish: %w", session.ErrSyncNotChosen) }
	publish, adopt := &fakeCourier{failOn: notChosen}, &fakeCourier{failOn: notChosen}
	clock, health := &fakeClock{stopAt: 4}, &fakeHealth{}

	if err := NewLoop(Deps{Publish: publish, Adopt: adopt, Clock: clock, Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: health}).Execute(t.Context()); !errors.Is(err, errFakeWaitStop) {
		t.Fatalf("err = %v, want %v", err, errFakeWaitStop)
	}

	if len(health.reported) != 0 {
		t.Errorf("health items = %+v, want none while Numen Sync is not chosen", health.reported)
	}
	want := []time.Duration{publishInterval, publishInterval, publishInterval, publishInterval}
	if !slices.Equal(clock.waits, want) {
		t.Errorf("waits = %v, want %v: a round without the choice is not a failure", clock.waits, want)
	}
}

func TestLoop_AdoptsAtTheRoundAfterARoundWithoutTheChoice(t *testing.T) {
	t.Parallel()
	chosenAfterFirst := func(call int) error {
		if call == 1 {
			return fmt.Errorf("adopt: %w", session.ErrSyncNotChosen)
		}
		return nil
	}
	publish, adopt := &fakeCourier{}, &fakeCourier{failOn: chosenAfterFirst}
	clock := &fakeClock{stopAt: 4}

	if err := NewLoop(Deps{Publish: publish, Adopt: adopt, Clock: clock, Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: &fakeHealth{}}).Execute(t.Context()); !errors.Is(err, errFakeWaitStop) {
		t.Fatalf("err = %v, want %v", err, errFakeWaitStop)
	}

	if adopt.calls != 2 {
		t.Errorf("adopt ran %d times in 4 rounds, want 2: at round 0 without the choice, at round 1 once chosen, then not before an hour", adopt.calls)
	}
}
