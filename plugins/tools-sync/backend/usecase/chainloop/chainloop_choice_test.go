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

	if err := NewLoop(Deps{Publish: publish, Adopt: adopt, Clock: clock, Health: health}).Execute(t.Context()); !errors.Is(err, errFakeWaitStop) {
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
